package pgproto

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

var (
	// ErrMessageTooLarge reports a declared message length above the configured limit.
	ErrMessageTooLarge = errors.New("pgproto: frontend message is larger than accepted limit")
	// ErrBadLength reports a negative or < 4 (or < 8 for startup) message length.
	ErrBadLength = errors.New("pgproto: frontend message length field is invalid")
	// ErrTruncated reports a message body ending inside a field.
	ErrTruncated = errors.New("pgproto: frontend message body ended inside a field")
	// ErrUnterminated reports a string field missing its terminating NUL byte.
	ErrUnterminated = errors.New("pgproto: frontend message string field is not NUL-terminated")
	// ErrTrailing reports unexpected bytes left over after decoding a message.
	ErrTrailing = errors.New("pgproto: frontend message has trailing bytes after its last field")
	// ErrNameTooLong reports a statement or portal name exceeding MaxIdentifier.
	ErrNameTooLong = errors.New("pgproto: prepared statement or portal name is too long")
	// ErrImpossibleCount reports a declared element count larger than the remaining body can hold.
	ErrImpossibleCount = errors.New("pgproto: frontend message declares more elements than its body can hold")
)

const initialReaderBody = 4 << 10

// Reader decodes framed PostgreSQL v3 frontend messages from one connection.
// It is not safe for concurrent use.
type Reader struct {
	br       *bufio.Reader
	buf      []byte
	hdr      [5]byte
	pending  int
	received int64
}

// NewReader creates a Reader over r with an internal buffer of bufSize bytes.
func NewReader(r io.Reader, bufSize int) *Reader {
	return &Reader{br: bufio.NewReaderSize(r, bufSize)}
}

// Reset binds r to a new source and clears any borrowed zero-copy frame length.
func (r *Reader) Reset(src io.Reader) {
	r.br.Reset(src)
	r.pending = 0
}

// Received returns the total bytes of tagged messages read so far.
func (r *Reader) Received() int64 { return r.received }

// DiscardPending releases any zero-copy frame previously borrowed from the buffer.
func (r *Reader) DiscardPending() {
	if r.pending != 0 {
		_, _ = r.br.Discard(r.pending)
		r.pending = 0
	}
}

// Buffered reports how many unread bytes are already buffered without issuing I/O.
func (r *Reader) Buffered() int {
	return r.br.Buffered() - r.pending
}

// HasCompleteMessage reports whether a full tagged frontend frame is buffered
// without issuing I/O.
func (r *Reader) HasCompleteMessage() bool {
	if r == nil || r.br == nil {
		return false
	}
	rem := r.br.Buffered() - r.pending
	if rem < 5 {
		return false
	}
	peek, err := r.br.Peek(r.pending + 5)
	if err != nil || len(peek) < r.pending+5 {
		return false
	}
	length := int32(binary.BigEndian.Uint32(peek[r.pending+1:]))
	if length < 4 {
		return false
	}
	return int64(length)+1 <= int64(rem)
}

// HasBufferedSyncOrFlush reports whether a complete Sync, Flush, or Terminate
// frame is buffered without issuing I/O.
func (r *Reader) HasBufferedSyncOrFlush() bool {
	if r == nil || r.br == nil {
		return false
	}
	avail := r.br.Buffered()
	if avail-r.pending < 5 {
		return false
	}
	buf, err := r.br.Peek(avail)
	if err != nil {
		return false
	}
	pos := r.pending
	for len(buf)-pos >= 5 {
		tag := buf[pos]
		length := int32(binary.BigEndian.Uint32(buf[pos+1:]))
		if length < 4 {
			return false
		}
		frame := int64(length) + 1
		if frame > int64(len(buf)-pos) {
			return false
		}
		if tag == MsgSync || tag == MsgFlush || tag == MsgTerminate {
			return length == 4
		}
		pos += int(frame)
	}
	return false
}

// SyncFollows reports whether the next buffered frontend message is a valid
// Sync frame without issuing I/O.
func (r *Reader) SyncFollows() bool {
	if r == nil || r.br == nil || r.br.Buffered() < r.pending+5 {
		return false
	}
	peek, err := r.br.Peek(r.pending + 5)
	return err == nil && peek[r.pending] == MsgSync && binary.BigEndian.Uint32(peek[r.pending+1:]) == 4
}

func (r *Reader) body(size int) []byte {
	if size > RetainedBuffer {
		return make([]byte, size)
	}
	if cap(r.buf) < size {
		grow := initialReaderBody
		for grow < size {
			grow <<= 1
		}
		if grow > RetainedBuffer {
			grow = RetainedBuffer
		}
		r.buf = make([]byte, grow)
	}
	return r.buf[:size]
}

// Next reads one tagged frontend message whose body is bounded by maxBody.
// The returned body slice is valid only until the next call on r.
func (r *Reader) Next(maxBody int) (byte, []byte, error) {
	r.DiscardPending()
	if avail := r.br.Buffered(); avail >= 5 {
		if frame, err := r.br.Peek(avail); err == nil && len(frame) >= 5 {
			length := int32(binary.BigEndian.Uint32(frame[1:5]))
			if length < 4 {
				return 0, nil, ErrBadLength
			}
			if int64(length)-4 > int64(maxBody) {
				return 0, nil, ErrMessageTooLarge
			}
			size := int(length) - 4
			total := 5 + size
			if total <= len(frame) {
				r.pending = total
				r.received += int64(length) + 1
				if size == 0 {
					return frame[0], nil, nil
				}
				return frame[0], frame[5:total], nil
			}
		}
	}
	if _, err := io.ReadFull(r.br, r.hdr[:]); err != nil {
		return 0, nil, err
	}
	length := int32(binary.BigEndian.Uint32(r.hdr[1:]))
	if length < 4 {
		return 0, nil, ErrBadLength
	}
	if int64(length)-4 > int64(maxBody) {
		return 0, nil, ErrMessageTooLarge
	}
	r.received += int64(length) + 1
	size := int(length) - 4
	if size == 0 {
		return r.hdr[0], nil, nil
	}
	body := r.body(size)
	if _, err := io.ReadFull(r.br, body); err != nil {
		return 0, nil, err
	}
	return r.hdr[0], body, nil
}

// Startup reads the untagged startup packet, bounded by MaxStartupPacket.
func (r *Reader) Startup() (int32, []byte, error) {
	r.DiscardPending()
	var head [4]byte
	if _, err := io.ReadFull(r.br, head[:]); err != nil {
		return 0, nil, err
	}
	length := int32(binary.BigEndian.Uint32(head[:]))
	if length < 8 {
		return 0, nil, ErrBadLength
	}
	if int64(length) > int64(MaxStartupPacket) {
		return 0, nil, ErrMessageTooLarge
	}
	body := r.body(int(length) - 4)
	if _, err := io.ReadFull(r.br, body); err != nil {
		return 0, nil, err
	}
	code := int32(binary.BigEndian.Uint32(body[:4]))
	return code, body[4:], nil
}

// Fields is a total, sticky-error cursor over a message body slice.
// Accessors never panic on arbitrary input bytes.
type Fields struct {
	b   []byte
	why error
}

// NewFields creates a Fields cursor over body.
func NewFields(body []byte) Fields { return Fields{b: body} }

// Remaining returns the number of unread bytes in the cursor.
func (f *Fields) Remaining() int { return len(f.b) }

func (f *Fields) fail(why error) {
	if f.why == nil {
		f.why = why
	}
	f.b = nil
}

// Bad reports whether an error has been latched on f.
func (f *Fields) Bad() bool { return f.why != nil }

// Uint8 reads one byte.
func (f *Fields) Uint8() byte {
	if len(f.b) < 1 {
		f.fail(ErrTruncated)
		return 0
	}
	v := f.b[0]
	f.b = f.b[1:]
	return v
}

// Int16 reads a signed 16-bit big-endian integer.
func (f *Fields) Int16() int {
	if len(f.b) < 2 {
		f.fail(ErrTruncated)
		return 0
	}
	v := int16(binary.BigEndian.Uint16(f.b))
	f.b = f.b[2:]
	return int(v)
}

// Int32 reads a signed 32-bit big-endian integer.
func (f *Fields) Int32() int32 {
	if len(f.b) < 4 {
		f.fail(ErrTruncated)
		return 0
	}
	v := int32(binary.BigEndian.Uint32(f.b))
	f.b = f.b[4:]
	return v
}

// CString reads a NUL-terminated string, returning an immutable copy.
func (f *Fields) CString() string {
	i := bytes.IndexByte(f.b, 0)
	if i < 0 {
		f.fail(ErrUnterminated)
		return ""
	}
	s := string(f.b[:i])
	f.b = f.b[i+1:]
	return s
}

// Name reads a NUL-terminated statement or portal name bounded by MaxIdentifier.
func (f *Fields) Name() string {
	s := f.CString()
	if len(s) > MaxIdentifier {
		f.fail(ErrNameTooLong)
		return ""
	}
	return s
}

// Slice consumes n bytes and returns a view into the underlying body slice.
func (f *Fields) Slice(n int) []byte {
	if n < 0 || n > len(f.b) {
		f.fail(ErrTruncated)
		return nil
	}
	v := f.b[:n]
	f.b = f.b[n:]
	return v
}

// Count reads an int16 element count and rejects counts whose elements (each at
// least elemBytes wide) cannot fit in the remaining body.
func (f *Fields) Count(elemBytes int) int {
	n := f.Int16()
	if f.Bad() {
		return 0
	}
	if n < 0 || n > MaxParameters || n*elemBytes > len(f.b) {
		f.fail(ErrImpossibleCount)
		return 0
	}
	return n
}

// End verifies that no error occurred and no trailing bytes remain.
func (f *Fields) End() error {
	if f.why != nil {
		return f.why
	}
	if len(f.b) != 0 {
		return ErrTrailing
	}
	return nil
}
