package pgcopy

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/thesyncim/vibekit/pgproto"
)

func TestParseCommandVariants(t *testing.T) {
	cmd, err := ParseCommand(`COPY public.events (id, "Payload") FROM STDIN WITH (FORMAT csv, HEADER true, DELIMITER '|', NULL 'NA', FORCE_NULL (id))`)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Dir != FromStdin || cmd.Table != "events" || cmd.Format != FormatCSV || !cmd.Header || cmd.Delimiter != '|' || cmd.NullStr != "NA" {
		t.Fatalf("unexpected cmd: %+v", cmd)
	}
	if !slices.Equal(cmd.Columns, []string{"id", "Payload"}) || !slices.Equal(cmd.ForceNull, []string{"id"}) {
		t.Fatalf("unexpected cols/force: %+v", cmd)
	}
	flags, err := ResolveForceFlags(cmd.Columns, cmd.ForceNull)
	if err != nil || !slices.Equal(flags, []bool{true, false}) {
		t.Fatalf("ResolveForceFlags: %v err=%v", flags, err)
	}

	toCmd, err := ParseCommand(`COPY (SELECT 1, 'a') TO STDOUT WITH (FORMAT binary)`)
	if err != nil || toCmd.Dir != ToStdout || toCmd.Format != FormatBinary || toCmd.Query != "SELECT 1, 'a'" {
		t.Fatalf("COPY query failed: %+v err=%v", toCmd, err)
	}

	// Reject unsupported file / PROGRAM / SELECT INTO / bad options.
	for _, bad := range []string{
		`COPY t FROM '/tmp/x'`,
		`COPY t FROM PROGRAM 'cat'`,
		`COPY (SELECT 1 INTO x) TO STDOUT`,
		`COPY t FROM STDIN WITH (FORMAT text, FORCE_NULL (a))`,
		`COPY t FROM STDIN WITH (DELIMITER '\')`,
	} {
		if _, err := ParseCommand(bad); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
}

func TestColumnarStageTextCSVBinary(t *testing.T) {
	specs := []ColumnSpec{SpecInt(64), SpecFloat64(), SpecBool(), SpecText()}

	// TEXT with escapes, NULL (\N), and \. trailer, split byte-by-byte across chunks.
	textStream := []byte("id\tval\tok\tname\n1\t3.5\tt\thello\\tworld\n-42\t\\N\tf\tline\\n2\n\\.\n")
	st, err := NewColumnarStage(specs, StageOptions{Format: FormatText, Header: true, BatchRows: 2})
	if err != nil {
		t.Fatal(err)
	}
	var textRows int
	cb := func(cols []ColumnSlab, rows int) error {
		for r := range rows {
			if textRows == 0 {
				if cols[0].Ints[r] != 1 || cols[1].Floats[r] != 3.5 || !cols[2].Bools[r] || string(cols[3].BytesAt(r)) != "hello\tworld" {
					t.Fatalf("TEXT row 0 mismatch")
				}
			} else {
				if cols[0].Ints[r] != -42 || !cols[1].IsNull(r) || cols[2].Bools[r] || string(cols[3].BytesAt(r)) != "line\n2" {
					t.Fatalf("TEXT row 1 mismatch")
				}
			}
			textRows++
		}
		return nil
	}
	for i := range textStream {
		if err := st.Feed(textStream[i:i+1], cb); err != nil {
			t.Fatalf("TEXT byte %d: %v", i, err)
		}
	}
	if err := st.Finish(cb); err != nil || textRows != 2 {
		t.Fatalf("TEXT Finish: rows=%d err=%v", textRows, err)
	}

	// CSV with quotes, doubled quotes, embedded newline, empty NULL.
	csvStream := []byte("id,val,ok,name\n7,,true,\"a,\"\"b\"\"\nc\"\n8,1.25,FALSE,plain\n")
	cst, err := NewColumnarStage(specs, StageOptions{Format: FormatCSV, Header: true, BatchRows: 8})
	if err != nil {
		t.Fatal(err)
	}
	var csvRows int
	csvCB := func(cols []ColumnSlab, rows int) error {
		for r := range rows {
			if csvRows == 0 {
				if cols[0].Ints[r] != 7 || !cols[1].IsNull(r) || !cols[2].Bools[r] || string(cols[3].BytesAt(r)) != "a,\"b\"\nc" {
					t.Fatalf("CSV row 0 mismatch: name=%q", cols[3].BytesAt(r))
				}
			} else {
				if cols[0].Ints[r] != 8 || cols[1].Floats[r] != 1.25 || cols[2].Bools[r] || string(cols[3].BytesAt(r)) != "plain" {
					t.Fatalf("CSV row 1 mismatch")
				}
			}
			csvRows++
		}
		return nil
	}
	if err := cst.Feed(csvStream[:19], csvCB); err != nil {
		t.Fatal(err)
	}
	if err := cst.Feed(csvStream[19:], csvCB); err != nil {
		t.Fatal(err)
	}
	if err := cst.Finish(csvCB); err != nil || csvRows != 2 {
		t.Fatalf("CSV Finish: rows=%d err=%v", csvRows, err)
	}

	// BINARY with int, float, bool, text, uuid, date, timestamptz, bytea, jsonb.
	binSpecs := []ColumnSpec{
		SpecInt(32), SpecFloat64(), SpecBool(), SpecText(), SpecUUID(), SpecDate(), SpecTimestamptz(), SpecBytea(), SpecJSONB(),
	}
	var bin []byte
	bin = AppendBinaryHeader(bin)
	bin = binary.BigEndian.AppendUint16(bin, uint16(len(binSpecs)))
	// int32 = -99
	bin = binary.BigEndian.AppendUint32(bin, 4)
	i32 := int32(-99)
	bin = binary.BigEndian.AppendUint32(bin, uint32(i32))
	// float64 = 2.5
	bin = binary.BigEndian.AppendUint32(bin, 8)
	bin = binary.BigEndian.AppendUint64(bin, math.Float64bits(2.5))
	// bool = true
	bin = binary.BigEndian.AppendUint32(bin, 1)
	bin = append(bin, 1)
	// text = "ok"
	bin = binary.BigEndian.AppendUint32(bin, 2)
	bin = append(bin, "ok"...)
	// uuid
	bin = binary.BigEndian.AppendUint32(bin, 16)
	bin = append(bin, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15)
	// date = 2000-01-01 (0 days)
	bin = binary.BigEndian.AppendUint32(bin, 4)
	bin = binary.BigEndian.AppendUint32(bin, 0)
	// timestamptz = 2000-01-01T00:00:01.25Z
	bin = binary.BigEndian.AppendUint32(bin, 8)
	bin = binary.BigEndian.AppendUint64(bin, 1_250_000)
	// bytea = 0xde 0xad
	bin = binary.BigEndian.AppendUint32(bin, 2)
	bin = append(bin, 0xde, 0xad)
	// jsonb = version 1 + {"a":1}
	bin = binary.BigEndian.AppendUint32(bin, 8)
	bin = append(bin, BinaryJSONBVersion)
	bin = append(bin, `{"a":1}`...)
	bin = AppendBinaryTrailer(bin)

	bst, err := NewColumnarStage(binSpecs, StageOptions{Format: FormatBinary, BatchRows: 8})
	if err != nil {
		t.Fatal(err)
	}
	var gotBin int
	binCB := func(cols []ColumnSlab, rows int) error {
		gotBin += rows
		if cols[0].Ints[0] != -99 || cols[1].Floats[0] != 2.5 || !cols[2].Bools[0] ||
			string(cols[3].BytesAt(0)) != "ok" ||
			string(cols[4].BytesAt(0)) != "00010203-0405-0607-0809-0a0b0c0d0e0f" ||
			string(cols[5].BytesAt(0)) != "2000-01-01" ||
			string(cols[6].BytesAt(0)) != "2000-01-01T00:00:01.25Z" ||
			string(cols[7].BytesAt(0)) != `\xdead` ||
			string(cols[8].BytesAt(0)) != `{"a":1}` {
			t.Fatalf("BINARY decode mismatch")
		}
		return nil
	}
	if err := bst.Feed(bin[:11], binCB); err != nil {
		t.Fatal(err)
	}
	if err := bst.Feed(bin[11:], binCB); err != nil {
		t.Fatal(err)
	}
	if err := bst.Finish(binCB); err != nil || gotBin != 1 {
		t.Fatalf("BINARY Finish: rows=%d err=%v", gotBin, err)
	}
}

func TestSWARAndTemporalHelpers(t *testing.T) {
	if got, ok := ParseInt64SWAR([]byte("-9223372036854775808")); !ok || got != math.MinInt64 {
		t.Fatalf("MinInt64: (%d, %v)", got, ok)
	}
	if got, ok := ParseInt64SWAR([]byte("9223372036854775807")); !ok || got != math.MaxInt64 {
		t.Fatalf("MaxInt64: (%d, %v)", got, ok)
	}
	if _, ok := ParseInt64SWAR([]byte("9223372036854775808")); ok {
		t.Fatal("expected overflow rejection")
	}
	if got := FindTextEscape([]byte("plain-text-no-escape\\x"), '\t'); got != 20 {
		t.Fatalf("FindTextEscape = %d, want 20", got)
	}
	if got := FindCSVRecord([]byte("\"a\nb\",c\nnext"), ',', '"', '"'); got != 7 {
		t.Fatalf("FindCSVRecord = %d, want 7", got)
	}

	// Verify TimestampCache matches time.Time across pre-2000 and post-2000 values.
	var cache TimestampCache
	pgEpoch := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, us := range []int64{-86_400_000_001, -1, 0, 123_456, 1_000_000, 1_500_000, 86_400_000_000} {
		raw := binary.BigEndian.AppendUint64(nil, uint64(us))
		got, err := AppendPGTimestampMicrosCached(nil, raw, true, &cache)
		if err != nil {
			t.Fatalf("us=%d: %v", us, err)
		}
		want := pgEpoch.Add(time.Duration(us) * time.Microsecond).Format("2006-01-02T15:04:05.999999Z")
		if string(got) != want {
			t.Fatalf("us=%d: got %q, want %q", us, got, want)
		}
	}

	// Reject bad signature with SQLSTATE 22P04.
	if _, err := ValidateBinaryHeader(make([]byte, BinaryHeaderLen)); pgproto.SQLStateOr(err, "") != pgproto.SQLStateBadCopyFileFormat {
		t.Fatalf("want 22P04, got %v", err)
	}
}

func TestColumnarStageWarmZeroAllocs(t *testing.T) {
	specs := []ColumnSpec{SpecInt(64), SpecFloat64(), SpecBool(), SpecText()}
	var buf bytes.Buffer
	for range 128 {
		buf.WriteString("42,3.14,true,hello-world\n")
	}
	payload := buf.Bytes()
	st, err := NewColumnarStage(specs, StageOptions{Format: FormatCSV, BatchRows: 128})
	if err != nil {
		t.Fatal(err)
	}
	cb := func([]ColumnSlab, int) error { return nil }
	// Warm once.
	st.Reset()
	if err := st.Feed(payload, cb); err != nil {
		t.Fatal(err)
	}
	if a := testing.AllocsPerRun(50, func() {
		st.Reset()
		if err := st.Feed(payload, cb); err != nil {
			t.Fatal(err)
		}
	}); a != 0 {
		t.Fatalf("warm CSV Feed allocs/run = %.2f, want 0", a)
	}
}
