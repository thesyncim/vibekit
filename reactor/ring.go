package reactor

// Ring is a power-of-2 circular byte buffer for partial reads, short writes,
// and pipelined multi-message batching. Not safe for concurrent use.
type Ring struct {
	buf  []byte
	head int
	tail int
	mask int
}

const (
	defaultRingCap     = 4 << 10
	maxRetainedRingCap = 8 << 10
)

func nextPow2(n int) int {
	if n <= 1 {
		return 1
	}
	p := 1
	for p < n {
		p <<= 1
	}
	return p
}

func (r *Ring) ensureCap(need int) {
	curLen := r.Len()
	if len(r.buf) >= curLen+need && len(r.buf) > 0 {
		return
	}
	newCap := len(r.buf)
	if newCap == 0 {
		newCap = defaultRingCap
	}
	for newCap < curLen+need {
		newCap <<= 1
	}
	nb := make([]byte, newCap)
	if curLen > 0 {
		r.copyTo(nb[:curLen])
	}
	r.buf = nb
	r.head = 0
	r.tail = curLen
	r.mask = newCap - 1
}

// Len returns the number of unread bytes in r.
func (r *Ring) Len() int { return r.tail - r.head }

// Cap returns the current backing capacity of r.
func (r *Ring) Cap() int { return len(r.buf) }

// IsEmpty reports whether r holds zero unread bytes.
func (r *Ring) IsEmpty() bool { return r.head == r.tail }

func (r *Ring) resetEmpty() {
	r.head = 0
	r.tail = 0
	if len(r.buf) > maxRetainedRingCap {
		r.buf = nil
		r.mask = 0
	}
}

// Reset discards all unread bytes, releasing backing storage above 8 KiB.
func (r *Ring) Reset() { r.resetEmpty() }

func (r *Ring) copyTo(dst []byte) int {
	n := min(len(dst), r.Len())
	if n == 0 {
		return 0
	}
	first := r.head & r.mask
	contig := len(r.buf) - first
	if contig >= n {
		copy(dst[:n], r.buf[first:first+n])
		return n
	}
	copy(dst[:contig], r.buf[first:])
	copy(dst[contig:n], r.buf[:n-contig])
	return n
}

// Write appends all of p into r, growing to the next power of 2 when needed.
func (r *Ring) Write(p []byte) {
	if len(p) == 0 {
		return
	}
	r.ensureCap(len(p))
	pos := r.tail & r.mask
	contig := len(r.buf) - pos
	if contig >= len(p) {
		copy(r.buf[pos:], p)
	} else {
		copy(r.buf[pos:], p[:contig])
		copy(r.buf, p[contig:])
	}
	r.tail += len(p)
}

// Read copies up to len(dst) unread bytes into dst and advances head.
func (r *Ring) Read(dst []byte) int {
	n := r.copyTo(dst)
	if n == 0 {
		return 0
	}
	r.head += n
	if r.head == r.tail {
		r.resetEmpty()
	}
	return n
}

// PeekContiguous returns the longest contiguous unread slice starting at head
// without copying.
func (r *Ring) PeekContiguous() []byte {
	n := r.Len()
	if n == 0 {
		return nil
	}
	first := r.head & r.mask
	contig := len(r.buf) - first
	if contig > n {
		contig = n
	}
	return r.buf[first : first+contig]
}

// PeekPair returns one or two contiguous unread slices covering all buffered
// bytes without copying (for vectored writev drains).
func (r *Ring) PeekPair() (first, second []byte) {
	n := r.Len()
	if n == 0 {
		return nil, nil
	}
	start := r.head & r.mask
	contig := len(r.buf) - start
	if contig >= n {
		return r.buf[start : start+n], nil
	}
	return r.buf[start:], r.buf[:n-contig]
}

// Discard advances head by n bytes (clamped to Len()).
func (r *Ring) Discard(n int) {
	if n <= 0 {
		return
	}
	if n >= r.Len() {
		r.resetEmpty()
		return
	}
	r.head += n
}

// DrainInto appends all unread bytes into dst and resets r.
func (r *Ring) DrainInto(dst []byte) []byte {
	n := r.Len()
	if n == 0 {
		return dst
	}
	start := len(dst)
	if cap(dst)-start < n {
		grown := make([]byte, start, start+nextPow2(n))
		copy(grown, dst)
		dst = grown
	}
	dst = dst[:start+n]
	r.copyTo(dst[start:])
	r.resetEmpty()
	return dst
}
