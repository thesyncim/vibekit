package pgv3enc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"strconv"
	"testing"

	"github.com/thesyncim/vibekit/pgproto"
)

func TestWireOpForAndFastWireOp(t *testing.T) {
	oids := []int32{
		pgproto.OIDBool, pgproto.OIDInt2, pgproto.OIDInt4, pgproto.OIDInt8,
		pgproto.OIDText, OIDVarchar, OIDName, OIDBPChar, OIDFloat8, OIDBytea,
		pgproto.OIDJSON, pgproto.OIDJSONB, pgproto.OIDNumeric,
		pgproto.OIDDate, pgproto.OIDTime, pgproto.OIDTimetz,
		pgproto.OIDTimestamp, pgproto.OIDTimestamptz, pgproto.OIDInterval,
		pgproto.OIDUUID, 99999, -1,
	}
	for _, oid := range oids {
		for _, fmtCode := range []int16{FormatText, FormatBinary} {
			got := WireOpFor(oid, fmtCode)
			fast := FastWireOp(oid, fmtCode)
			if fast != got {
				t.Errorf("oid=%d fmt=%d: FastWireOp=%d WireOpFor=%d", oid, fmtCode, fast, got)
			}
		}
	}
	if WireOpFor(pgproto.OIDJSON, FormatBinary) != OpJSON {
		t.Fatal("json binary must emit OpJSON")
	}
	if WireOpFor(pgproto.OIDJSONB, FormatBinary) != OpJSONBBinary {
		t.Fatal("jsonb binary must emit OpJSONBBinary")
	}
	if FormatFor([]int16{FormatBinary}, 5) != FormatBinary {
		t.Fatal("single format code should broadcast")
	}
	if FormatFor(nil, 0) != FormatText {
		t.Fatal("empty format codes should default to text")
	}
}

func TestIntFieldAndParseASCIIInt64(t *testing.T) {
	vals := []int64{
		0, 1, 9, 10, 42, 99, 100, 999, 1000, 9999, 10000,
		-1, -9, -10, -99, -100, -9999, -10000,
		math.MaxInt32, math.MinInt32, math.MaxInt64, math.MinInt64,
	}
	buf := make([]byte, 0, 64)
	for _, v := range vals {
		got := AppendIntField(buf[:0], v)
		wantText := strconv.FormatInt(v, 10)
		if int(binary.BigEndian.Uint32(got[:4])) != len(wantText) || string(got[4:]) != wantText {
			t.Errorf("AppendIntField(%d) = %q (len %d), want %q", v, got[4:], binary.BigEndian.Uint32(got[:4]), wantText)
		}
		parsed, err := ParseASCIIInt64(got[4:])
		if err != nil || parsed != v {
			t.Errorf("ParseASCIIInt64(%q) = (%d, %v), want (%d, nil)", got[4:], parsed, err, v)
		}
	}
	// Verify tight buffer grows cleanly instead of panicking.
	if got := AppendIntField(nil, math.MinInt64); string(got[4:]) != "-9223372036854775808" {
		t.Fatalf("AppendIntField(nil, MinInt64) = %q", got[4:])
	}
	// Sign and errors.
	if v, err := ParseASCIIInt64("+12345"); err != nil || v != 12345 {
		t.Fatalf("ParseASCIIInt64(+12345) = %d, %v", v, err)
	}
	for _, bad := range []string{"", "+", "-", "12a", " 1"} {
		if _, err := ParseASCIIInt64(bad); !errors.Is(err, strconv.ErrSyntax) {
			t.Errorf("ParseASCIIInt64(%q) err = %v, want ErrSyntax", bad, err)
		}
	}
	for _, ov := range []string{"9223372036854775808", "-9223372036854775809", "99999999999999999999"} {
		if _, err := ParseASCIIInt64(ov); !errors.Is(err, strconv.ErrRange) {
			t.Errorf("ParseASCIIInt64(%q) err = %v, want ErrRange", ov, err)
		}
	}
	if !HasExponent([]byte("1e5")) || !HasExponent([]byte("1E-3")) || HasExponent([]byte("123.45")) {
		t.Fatal("HasExponent mismatch")
	}
	if !IsZeroNumber([]byte("0.000")) || !IsZeroNumber([]byte("-0e5")) || IsZeroNumber([]byte("0.001")) {
		t.Fatal("IsZeroNumber mismatch")
	}
	if Pow10(0) != 1 || Pow10(19) != 1e19 {
		t.Fatal("Pow10 mismatch")
	}
}

func TestBPCharAndByteaHelpers(t *testing.T) {
	got, err := AppendBPCharField(nil, []byte("hi"), 5, 100)
	if err != nil || string(got[4:]) != "hi   " {
		t.Fatalf("AppendBPCharField ASCII = %q, %v", got, err)
	}
	// UTF-8 rune count: "é" is 2 bytes, 1 rune; width 3 adds 2 spaces.
	got, err = AppendBPCharField(nil, []byte("é"), 3, 100)
	if err != nil || string(got[4:]) != "é  " {
		t.Fatalf("AppendBPCharField UTF-8 = %q, %v", got, err)
	}
	if _, err := AppendBPCharField(nil, []byte("hello"), 10, 8); !errors.Is(err, ErrRowTooLarge) {
		t.Fatalf("expected ErrRowTooLarge, got %v", err)
	}

	if !IsHexBytea([]byte(`\xdeadBEEF`)) || !IsHexBytea([]byte(`\X00`)) || IsHexBytea([]byte(`\xabc`)) || IsHexBytea([]byte(`\xzz`)) {
		t.Fatal("IsHexBytea mismatch")
	}
	// hex -> binary
	b, err := AppendByteaField(nil, []byte(`\xdeadbeef`), true, 100)
	if err != nil || !bytes.Equal(b[4:], []byte{0xde, 0xad, 0xbe, 0xef}) {
		t.Fatalf("hex->bin = %x, %v", b, err)
	}
	// raw -> text
	b, err = AppendByteaField(nil, []byte{0xde, 0xad}, false, 100)
	if err != nil || string(b[4:]) != `\xdead` {
		t.Fatalf("raw->text = %q, %v", b, err)
	}
	// hex -> text passthrough
	b, err = AppendByteaField(nil, []byte(`\xdead`), false, 100)
	if err != nil || string(b[4:]) != `\xdead` {
		t.Fatalf("hex->text = %q, %v", b, err)
	}
	// raw -> binary passthrough
	b, err = AppendByteaField(nil, []byte{0xca, 0xfe}, true, 100)
	if err != nil || !bytes.Equal(b[4:], []byte{0xca, 0xfe}) {
		t.Fatalf("raw->bin = %x, %v", b, err)
	}
	if _, err := AppendByteaField(nil, []byte("abcd"), false, 8); !errors.Is(err, ErrRowTooLarge) {
		t.Fatalf("expected ErrRowTooLarge, got %v", err)
	}

	// NormalizeTextByteaHex
	out, canon, err := NormalizeTextByteaHex(nil, []byte(`\xdeadbeef`))
	if err != nil || !canon || len(out) != 0 {
		t.Fatalf("canonical bytea = (%q, %v, %v)", out, canon, err)
	}
	out, canon, err = NormalizeTextByteaHex(nil, []byte("\\XDE AD\tbe EF"))
	if err != nil || canon || string(out) != `\xdeadbeef` {
		t.Fatalf("normalized bytea = (%q, %v, %v)", out, canon, err)
	}
	if _, _, err := NormalizeTextByteaHex(nil, []byte(`\xabc`)); !errors.Is(err, ErrOddByteaHexDigits) {
		t.Fatalf("expected ErrOddByteaHexDigits, got %v", err)
	}
	if _, _, err := NormalizeTextByteaHex(nil, []byte(`\xzz`)); !errors.Is(err, ErrInvalidByteaHexDigit) {
		t.Fatalf("expected ErrInvalidByteaHexDigit, got %v", err)
	}
}

func TestNumericEncodeDecodeRoundTrip(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"0", "0"},
		{"0.00", "0.00"},
		{"-0.00", "0.00"},
		{"1", "1"},
		{"-1", "-1"},
		{"12345.67890", "12345.67890"},
		{"-0.00001234", "-0.00001234"},
		{"100000000", "100000000"},
		{"1.23e5", "123000"},
		{"1.23e-5", "0.0000123"},
		{"99999999999999999999999999.123456789", "99999999999999999999999999.123456789"},
	}
	for _, tc := range cases {
		enc, err := AppendNumericBinary(nil, tc.in)
		if err != nil {
			t.Fatalf("AppendNumericBinary(%q): %v", tc.in, err)
		}
		maxLen := BinaryNumericMaxLen(enc)
		dec, err := AppendDecodedBinaryNumeric(nil, enc)
		if err != nil {
			t.Fatalf("AppendDecodedBinaryNumeric(%q): %v", tc.in, err)
		}
		if string(dec) != tc.want {
			t.Errorf("round-trip %q -> %q, want %q", tc.in, dec, tc.want)
		}
		if len(dec) > maxLen {
			t.Errorf("BinaryNumericMaxLen(%q) = %d < decoded len %d", tc.in, maxLen, len(dec))
		}
	}

	// NaN encoding and decoding error.
	nanSpec, err := ParseNumericSpec("NaN")
	if err != nil || !nanSpec.IsNaN() || nanSpec.Sign() != NumericNaN || nanSpec.WireLen() != 8 {
		t.Fatalf("ParseNumericSpec(NaN) = (%+v, %v)", nanSpec, err)
	}
	nanEnc := AppendNumericBinarySpec(nil, nanSpec)
	if BinaryNumericMaxLen(nanEnc) != 0 {
		t.Fatal("BinaryNumericMaxLen(NaN) must be 0")
	}
	if _, err := AppendDecodedBinaryNumeric(nil, nanEnc); !errors.Is(err, ErrNumericNaN) {
		t.Fatalf("expected ErrNumericNaN, got %v", err)
	}

	// Infinity decoding error.
	infEnc := []byte{0, 0, 0, 0, 0xD0, 0x00, 0, 0}
	if _, err := AppendDecodedBinaryNumeric(nil, infEnc); !errors.Is(err, ErrNumericInfinity) {
		t.Fatalf("expected ErrNumericInfinity, got %v", err)
	}

	// AppendNumericField parity with AppendNumericBinaryField.
	f1 := AppendNumericField(nil, true, 123456, 2)
	f2, err := AppendNumericBinaryField(nil, []byte("-1234.56"), 100)
	if err != nil || !bytes.Equal(f1, f2) {
		t.Fatalf("AppendNumericField=%x vs AppendNumericBinaryField=%x (err=%v)", f1, f2, err)
	}
	f3 := AppendNumericBinaryUnchecked(nil, []byte("-1234.56"))
	if !bytes.Equal(f1, f3) {
		t.Fatalf("AppendNumericBinaryUnchecked=%x vs AppendNumericField=%x", f3, f1)
	}
	if _, err := AppendNumericBinaryField(nil, []byte("12345"), 6); !errors.Is(err, ErrRowTooLarge) {
		t.Fatalf("expected ErrRowTooLarge, got %v", err)
	}
	if _, err := AppendNumericBinaryField(nil, []byte("bad"), 100); !errors.Is(err, ErrCellNotBinary) {
		t.Fatalf("expected ErrCellNotBinary, got %v", err)
	}
}

func TestTemporalHelpers(t *testing.T) {
	// Civil <-> Days round-trip across leap years and centuries.
	for _, date := range [][3]int{
		{1, 1, 1}, {1970, 1, 1}, {2000, 1, 1}, {2000, 2, 29},
		{2024, 2, 29}, {2026, 12, 31}, {9999, 12, 31},
	} {
		z := DaysFromCivil(date[0], date[1], date[2])
		y, m, d := CivilFromDays(z)
		if y != date[0] || m != date[1] || d != date[2] {
			t.Errorf("CivilFromDays(DaysFromCivil(%v)) = (%d,%d,%d)", date, y, m, d)
		}
	}
	if got := DaysFromCivil(2000, 1, 1); got != PGEpochDays {
		t.Fatalf("2000-01-01 = %d days, want %d", got, PGEpochDays)
	}
	if got, ok := ParsePGDateDays([]byte("0001-01-01")); !ok || got != MinISODateDays {
		t.Fatalf("0001-01-01 = (%d, %v), want %d", got, ok, MinISODateDays)
	}
	if got, ok := ParsePGDateDays([]byte("9999-12-31")); !ok || got != MaxISODateDays {
		t.Fatalf("9999-12-31 = (%d, %v), want %d", got, ok, MaxISODateDays)
	}
	if _, _, _, ok := ParseISODateStrict([]byte("2023-02-29")); ok {
		t.Fatal("non-leap 2023-02-29 must fail")
	}

	if got := string(AppendISODate(nil, 2026, 3, 7)); got != "2026-03-07" {
		t.Fatalf("AppendISODate = %q", got)
	}
	if got := string(AppendISOTime(nil, 9, 5, 3, 120000)); got != "09:05:03.12" {
		t.Fatalf("AppendISOTime = %q", got)
	}
	if got := string(AppendISOTime(nil, 24, 0, 0, 0)); got != "24:00:00" {
		t.Fatalf("AppendISOTime 24h = %q", got)
	}

	if us, ok := ParsePGTimeText([]byte("24:00:00.00000000")); !ok || us != MaxPGTimeMicros {
		t.Fatalf("24:00:00 = (%d, %v)", us, ok)
	}
	if _, ok := ParsePGTimeText([]byte("24:00:00.0000001")); ok {
		t.Fatal("24:00:00.0000001 must fail")
	}

	at, frac, ok := ParseISOTimestamp([]byte("2026-04-15T12:34:56.780Z"))
	if !ok {
		t.Fatal("ParseISOTimestamp failed")
	}
	us1 := at.Micros(frac)
	us2, ok2 := ParsePGTimestampMicros([]byte("2026-04-15T12:34:56.780Z"), true)
	if !ok2 || us1 != us2 {
		t.Fatalf("ISOTime.Micros=%d vs ParsePGTimestampMicros=%d (%v)", us1, us2, ok2)
	}
	if _, _, ok := ParseISOTimestamp([]byte("2026-04-30T12:34:56Z")); ok {
		t.Fatal("ParseISOTimestamp must reject day > 28")
	}

	out, ok := AppendTimestampText(nil, []byte("2026-04-15T12:34:56.780000Z"), true)
	if !ok || string(out) != "2026-04-15 12:34:56.78+00" {
		t.Fatalf("AppendTimestampText fast = (%q, %v)", out, ok)
	}
	out, ok = AppendTimestampText(nil, []byte("2026-04-30T01:00:00+02:00"), true)
	if !ok || string(out) != "2026-04-29 23:00:00+00" {
		t.Fatalf("AppendTimestampText tz shift = (%q, %v)", out, ok)
	}
	if !IsPGInfinity([]byte("INFINITY")) || !IsPGInfinity([]byte("-infinity")) || IsPGInfinity([]byte("finite")) {
		t.Fatal("IsPGInfinity mismatch")
	}
}

func TestUUIDAndASCIIHelpers(t *testing.T) {
	raw := "550e8400-e29b-41d4-a716-446655440000"
	var u1, u2, u3, u4 [16]byte
	if !IsCanonicalLowerUUID([]byte(raw)) {
		t.Fatal("expected canonical lower UUID")
	}
	if IsCanonicalLowerUUID([]byte("550E8400-e29b-41d4-a716-446655440000")) {
		t.Fatal("uppercase must not be canonical lower")
	}
	if !ParseCanonicalUUIDBytes([]byte(raw), &u1) {
		t.Fatal("hyphenated UUID failed")
	}
	if !ParseCanonicalUUIDBytes([]byte("550e8400e29b41d4a716446655440000"), &u2) {
		t.Fatal("compact UUID failed")
	}
	if !ParseCanonicalUUIDBytes([]byte("{"+raw+"}"), &u3) {
		t.Fatal("braced UUID failed")
	}
	if !ParseUUIDBytes([]byte(raw), &u4) {
		t.Fatal("ParseUUIDBytes failed")
	}
	if u1 != u2 || u1 != u3 || u1 != u4 {
		t.Fatalf("UUID mismatch: %x %x %x %x", u1, u2, u3, u4)
	}
	if got := string(AppendUUID(nil, &u1)); got != raw {
		t.Fatalf("AppendUUID = %q, want %q", got, raw)
	}
	if ParseCanonicalUUIDBytes([]byte("550e8400-e29b-41d4-a716-44665544000g"), &u1) {
		t.Fatal("invalid hex must fail")
	}

	if !ParseBoolGUC("on") || !ParseBoolGUC("'TRUE'") || !ParseBoolGUC("1") || !ParseBoolGUC(" yes ") || ParseBoolGUC("off") {
		t.Fatal("ParseBoolGUC mismatch")
	}
	if got := TrimASCII(" \t\r\nhello\f\v "); got != "hello" {
		t.Fatalf("TrimASCII = %q", got)
	}
	trimmed := TrimASCIIBytes([]byte("  abc  "))
	if string(trimmed) != "abc" || cap(trimmed) != 3 {
		t.Fatalf("TrimASCIIBytes = %q cap=%d", trimmed, cap(trimmed))
	}
}

func TestExtendedHelpersZeroAllocs(t *testing.T) {
	buf := make([]byte, 0, 128)
	num := []byte("12345.6789")
	ts := []byte("2026-04-15T12:34:56.789Z")
	uuidBytes := []byte("550e8400-e29b-41d4-a716-446655440000")
	var u [16]byte

	allocs := testing.AllocsPerRun(1000, func() {
		dst := buf[:0]
		dst = AppendIntField(dst, -9876543210)
		dst = AppendNumericField(dst[:0], true, 1234567, 3)
		dst, _ = AppendNumericBinaryField(dst[:0], num, 128)
		dst, _ = AppendTimestampText(dst[:0], ts, true)
		dst = AppendUUID(dst[:0], &u)
		if !ParseCanonicalUUIDBytes(uuidBytes, &u) {
			t.Fatal("uuid parse failed")
		}
		_ = dst
	})
	if allocs != 0 {
		t.Fatalf("extended pgv3enc helpers allocs = %v, want 0", allocs)
	}
}
