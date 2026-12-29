package pgproto

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"testing"
)

func buildFrame(tag byte, body []byte) []byte {
	out := make([]byte, 5+len(body))
	out[0] = tag
	binary.BigEndian.PutUint32(out[1:5], uint32(4+len(body)))
	copy(out[5:], body)
	return out
}

func buildBindBody(portal, stmt string, pfmts []int16, params [][]byte, rfmts []int16) []byte {
	var b []byte
	b = append(b, portal...)
	b = append(b, 0)
	b = append(b, stmt...)
	b = append(b, 0)
	b = binary.BigEndian.AppendUint16(b, uint16(len(pfmts)))
	for _, f := range pfmts {
		b = binary.BigEndian.AppendUint16(b, uint16(f))
	}
	b = binary.BigEndian.AppendUint16(b, uint16(len(params)))
	for _, p := range params {
		if p == nil {
			b = binary.BigEndian.AppendUint32(b, 0xffffffff)
			continue
		}
		b = binary.BigEndian.AppendUint32(b, uint32(len(p)))
		b = append(b, p...)
	}
	b = binary.BigEndian.AppendUint16(b, uint16(len(rfmts)))
	for _, f := range rfmts {
		b = binary.BigEndian.AppendUint16(b, uint16(f))
	}
	return b
}

func TestReaderAndDecode(t *testing.T) {
	var stream bytes.Buffer
	stream.Write(buildFrame(MsgQuery, append([]byte("SELECT 1"), 0)))
	stream.Write(buildFrame(MsgSync, nil))

	r := NewReader(&stream, 4096)
	tag, body, err := r.Next(MaxMessageBody)
	if err != nil {
		t.Fatalf("Next Query: %v", err)
	}
	if !r.SyncFollows() {
		t.Fatal("expected SyncFollows to report true")
	}
	if !r.HasCompleteMessage() {
		t.Fatal("expected HasCompleteMessage to report true")
	}
	if !r.HasBufferedSyncOrFlush() {
		t.Fatal("expected HasBufferedSyncOrFlush to report true")
	}
	var m FrontendMessage
	if err := m.Decode(tag, body); err != nil {
		t.Fatalf("Decode Query: %v", err)
	}
	if m.Tag != MsgQuery || m.Query != "SELECT 1" {
		t.Fatalf("unexpected Query: %+v", m)
	}

	tag, body, err = r.Next(MaxMessageBody)
	if err != nil {
		t.Fatalf("Next Sync: %v", err)
	}
	if err := m.Decode(tag, body); err != nil || m.Tag != MsgSync {
		t.Fatalf("Decode Sync: tag=%c err=%v", tag, err)
	}
}

func TestReaderRejectsInvalidLengths(t *testing.T) {
	// length < 4
	bad := []byte{MsgQuery, 0, 0, 0, 3}
	if _, _, err := NewReader(bytes.NewReader(bad), 64).Next(MaxMessageBody); !errors.Is(err, ErrBadLength) {
		t.Fatalf("want ErrBadLength, got %v", err)
	}
	// length > maxBody
	tooBig := []byte{MsgQuery, 0, 0, 1, 0}
	if _, _, err := NewReader(bytes.NewReader(tooBig), 64).Next(16); !errors.Is(err, ErrMessageTooLarge) {
		t.Fatalf("want ErrMessageTooLarge, got %v", err)
	}
	// Startup packet
	var st bytes.Buffer
	st.Write(binary.BigEndian.AppendUint32(nil, 12))
	st.Write(binary.BigEndian.AppendUint32(nil, ProtocolVersion30))
	st.Write([]byte("u\x00v\x00"))
	code, payload, err := NewReader(&st, 64).Startup()
	if err != nil || code != ProtocolVersion30 || string(payload) != "u\x00v\x00" {
		t.Fatalf("Startup: code=%d payload=%q err=%v", code, payload, err)
	}
}

func TestDecodeMessagesAndErrors(t *testing.T) {
	var m FrontendMessage

	// Parse
	var parseBody []byte
	parseBody = append(parseBody, "s1\x00SELECT $1\x00"...)
	parseBody = binary.BigEndian.AppendUint16(parseBody, 1)
	parseBody = binary.BigEndian.AppendUint32(parseBody, OIDInt8)
	if err := m.Decode(MsgParse, parseBody); err != nil || m.Name != "s1" || len(m.ParamOIDs) != 1 || m.ParamOIDs[0] != OIDInt8 {
		t.Fatalf("Parse failed: %+v err=%v", m, err)
	}

	// Describe 'S' / invalid target
	if err := m.Decode(MsgDescribe, []byte("Ss1\x00")); err != nil || m.Target != TargetStatement || m.Name != "s1" {
		t.Fatalf("Describe failed: %+v err=%v", m, err)
	}
	if err := m.Decode(MsgDescribe, []byte("Xs1\x00")); !errors.Is(err, ErrBadTarget) {
		t.Fatalf("want ErrBadTarget, got %v", err)
	}

	// Execute valid & negative limit
	if err := m.Decode(MsgExecute, []byte("p1\x00\x00\x00\x00\x0a")); err != nil || m.Portal != "p1" || m.MaxRows != 10 {
		t.Fatalf("Execute failed: %+v err=%v", m, err)
	}
	if err := m.Decode(MsgExecute, []byte("p1\x00\xff\xff\xff\xff")); !errors.Is(err, ErrBadRowLimit) {
		t.Fatalf("want ErrBadRowLimit, got %v", err)
	}

	// Subprotocol & unknown tag
	if err := m.Decode(MsgCopyData, nil); !errors.Is(err, ErrUnimplementedSubprotocol) {
		t.Fatalf("want ErrUnimplementedSubprotocol, got %v", err)
	}
	if err := m.Decode('?', nil); !errors.Is(err, ErrUnknownMessage) {
		t.Fatalf("want ErrUnknownMessage, got %v", err)
	}

	// Impossible count
	var lie []byte
	lie = append(lie, "\x00\x00"...)
	lie = binary.BigEndian.AppendUint16(lie, 0)
	lie = binary.BigEndian.AppendUint16(lie, 100) // claims 100 params with 0 bytes left
	if err := m.Decode(MsgBind, lie); !errors.Is(err, ErrImpossibleCount) {
		t.Fatalf("want ErrImpossibleCount, got %v", err)
	}

	// Error & SQLStateOr
	err := NewErrorAt(SQLStateSyntaxError, "bad sql", 4)
	if SQLStateOr(err, SQLStateInternalError) != SQLStateSyntaxError || err.Position != 4 {
		t.Fatalf("unexpected Error behavior: %+v", err)
	}
	if SQLStateOr(errors.New("plain"), SQLStateInternalError) != SQLStateInternalError {
		t.Fatal("expected fallback SQLSTATE")
	}
}

func TestBindViewZeroAllocs(t *testing.T) {
	i64Bin := binary.BigEndian.AppendUint64(nil, uint64(42))
	body := buildBindBody("p1", "s1", []int16{FormatText, FormatBinary, FormatText}, [][]byte{
		[]byte("-9876543210123"),
		i64Bin,
		nil,
	}, []int16{FormatBinary})

	var view BindView
	if !ParseBindView(body, &view) {
		t.Fatal("ParseBindView rejected valid Bind")
	}
	if string(view.Portal(body)) != "p1" || string(view.StmtName(body)) != "s1" {
		t.Fatalf("bad names: portal=%q stmt=%q", view.Portal(body), view.StmtName(body))
	}
	if v, isNull, ok := view.DecodeInt64(body, 0, OIDInt8); !ok || isNull || v != -9876543210123 {
		t.Fatalf("param 0: v=%d null=%v ok=%v", v, isNull, ok)
	}
	if v, isNull, ok := view.DecodeInt64(body, 1, OIDInt8); !ok || isNull || v != 42 {
		t.Fatalf("param 1: v=%d null=%v ok=%v", v, isNull, ok)
	}
	if _, isNull, ok := view.DecodeInt64(body, 2, OIDInt8); !ok || !isNull {
		t.Fatalf("param 2: expected NULL, got null=%v ok=%v", isNull, ok)
	}
	if !view.ResultFormatsValidFor(5) {
		t.Fatal("broadcast result format should be valid for 5 columns")
	}
	var rf [4]int16
	if got, ok := view.CopyResultFormats(rf[:], body); !ok || len(got) != 1 || got[0] != FormatBinary {
		t.Fatalf("CopyResultFormats: %v ok=%v", got, ok)
	}

	if a := testing.AllocsPerRun(100, func() {
		if !ParseBindView(body, &view) {
			t.Fatal("unexpected fail")
		}
		_, _, _ = view.DecodeInt64(body, 0, OIDInt8)
		_, _, _ = view.DecodeInt64(body, 1, OIDInt8)
	}); a != 0 {
		t.Fatalf("BindView allocs/run = %.2f, want 0", a)
	}
}

func TestParseFusedInt64ParamBounds(t *testing.T) {
	cases := []struct {
		raw  string
		want int64
		ok   bool
	}{
		{"0", 0, true},
		{"-0", 0, true},
		{"9223372036854775807", math.MaxInt64, true},
		{"-9223372036854775808", math.MinInt64, true},
		{"9223372036854775808", 0, false},
		{"-9223372036854775809", 0, false},
		{"-", 0, false},
		{"", 0, false},
		{"12a", 0, false},
	}
	for _, tc := range cases {
		got, ok := ParseFusedInt64Param([]byte(tc.raw), FormatText, OIDInt8)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("ParseFusedInt64Param(%q) = (%d, %v), want (%d, %v)", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
}

func TestFormatFor(t *testing.T) {
	if FormatFor(nil, 3) != FormatText {
		t.Fatal("empty codes must default to FormatText")
	}
	if FormatFor([]int16{FormatBinary}, 7) != FormatBinary {
		t.Fatal("single code must broadcast")
	}
	if FormatFor([]int16{FormatText, FormatBinary}, 1) != FormatBinary {
		t.Fatal("indexed code mismatch")
	}
	if FormatFor([]int16{FormatText, FormatBinary}, 9) != FormatText {
		t.Fatal("out-of-range index must fall back to FormatText")
	}
}
