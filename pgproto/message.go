package pgproto

import "errors"

var (
	// ErrUnknownMessage reports a frontend tag not defined in PGv3.
	ErrUnknownMessage = errors.New("pgproto: unknown frontend message tag")
	// ErrUnimplementedSubprotocol reports FunctionCall or Copy subprotocol tags.
	ErrUnimplementedSubprotocol = errors.New("pgproto: unimplemented frontend subprotocol message")
	// ErrBadFormat reports a format code other than FormatText (0) or FormatBinary (1).
	ErrBadFormat = errors.New("pgproto: invalid format code")
	// ErrBadTarget reports a Describe/Close target other than TargetStatement ('S') or TargetPortal ('P').
	ErrBadTarget = errors.New("pgproto: Describe/Close target must be 'S' or 'P'")
	// ErrBadRowLimit reports a negative Execute row limit.
	ErrBadRowLimit = errors.New("pgproto: Execute row limit must not be negative")
)

// FrontendMessage holds one decoded PostgreSQL v3 frontend message. Callers
// reuse instances across messages to avoid per-message slice allocations.
type FrontendMessage struct {
	Tag           byte
	Name          string
	Portal        string
	Query         string
	Target        byte
	MaxRows       int32
	ParamOIDs     []int32
	ParamFormats  []int16
	ResultFormats []int16
	Params        [][]byte
	Payload       []byte
}

// Reset clears all decoded fields and zeroes slice backing capacity holding
// views into the message body so oversized bodies are never pinned.
func (m *FrontendMessage) Reset() {
	m.ReleaseBodyViews()
	m.Tag = 0
	m.Target = 0
	m.MaxRows = 0
	m.ParamOIDs = m.ParamOIDs[:0]
	m.ParamFormats = m.ParamFormats[:0]
	m.ResultFormats = m.ResultFormats[:0]
}

// ReleaseBodyViews drops every slice or string aliasing the current body.
func (m *FrontendMessage) ReleaseBodyViews() {
	clear(m.Params[:cap(m.Params)])
	m.Params = m.Params[:0]
	m.Name = ""
	m.Portal = ""
	m.Payload = nil
	m.Query = ""
}

// Decode validates the wire shape of one tagged frontend message body into m.
func (m *FrontendMessage) Decode(tag byte, body []byte) error {
	m.Reset()
	m.Tag = tag
	f := Fields{b: body}
	switch tag {
	case MsgQuery:
		m.Query = f.CString()

	case MsgParse:
		m.Name = f.Name()
		m.Query = f.CString()
		n := f.Count(4)
		m.ParamOIDs = m.ParamOIDs[:0]
		for range n {
			m.ParamOIDs = append(m.ParamOIDs, f.Int32())
		}

	case MsgBind:
		m.Portal = f.Name()
		m.Name = f.Name()
		var err error
		if m.ParamFormats, err = f.decodeFormats(m.ParamFormats); err != nil {
			return err
		}
		n := f.Count(4)
		m.Params = m.Params[:0]
		for range n {
			size := f.Int32()
			if size == -1 {
				m.Params = append(m.Params, nil)
				continue
			}
			m.Params = append(m.Params, f.Slice(int(size)))
		}
		if m.ResultFormats, err = f.decodeFormats(m.ResultFormats); err != nil {
			return err
		}

	case MsgDescribe, MsgClose:
		m.Target = f.Uint8()
		name := f.Name()
		if m.Target == TargetPortal {
			m.Portal = name
		} else {
			m.Name = name
		}
		if !f.Bad() && m.Target != TargetStatement && m.Target != TargetPortal {
			return ErrBadTarget
		}

	case MsgExecute:
		m.Portal = f.Name()
		m.MaxRows = f.Int32()
		if !f.Bad() && m.MaxRows < 0 {
			return ErrBadRowLimit
		}

	case MsgSync, MsgFlush, MsgTerminate:
		// Bodiless messages; End rejects any trailing bytes.

	case MsgPasswordOrSASL:
		m.Payload = f.Slice(len(f.b))

	case MsgFunctionCall, MsgCopyData, MsgCopyDone, MsgCopyFail:
		return ErrUnimplementedSubprotocol

	default:
		return ErrUnknownMessage
	}
	return f.End()
}

func (f *Fields) decodeFormats(dst []int16) ([]int16, error) {
	n := f.Count(2)
	dst = dst[:0]
	for range n {
		code := f.Int16()
		if f.Bad() {
			break
		}
		if code != FormatText && code != FormatBinary {
			return dst, ErrBadFormat
		}
		dst = append(dst, int16(code))
	}
	return dst, nil
}

// FormatFor returns the PGv3 format code for item index under the three-case
// protocol rule: empty codes -> FormatText, 1 code -> broadcast, else indexed.
func FormatFor(codes []int16, index int) int16 {
	switch len(codes) {
	case 0:
		return FormatText
	case 1:
		return codes[0]
	default:
		if index < 0 || index >= len(codes) {
			return FormatText
		}
		return codes[index]
	}
}
