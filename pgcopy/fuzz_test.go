package pgcopy

import "testing"

func FuzzCopyParsers(f *testing.F) {
	f.Add([]byte("1,2.5,true,\"hello\"\n"))
	f.Add([]byte("1\t2.5\tt\thello\n\\.\n"))
	f.Add([]byte("COPY public.t (a, b) FROM STDIN WITH (FORMAT csv, HEADER)"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ParseCommand(string(data))
		_, _ = ParseInt64SWAR(data)
		_, _ = ParseFloat64Fast(data)
		_ = FindCSVRecord(data, ',', '"', '"')
		_ = FindTextEscape(data, '\t')
		specs := []ColumnSpec{SpecInt(64), SpecFloat64(), SpecBool(), SpecText()}
		for _, fm := range []Format{FormatText, FormatCSV, FormatBinary} {
			st, err := NewColumnarStage(specs, StageOptions{Format: fm, BatchRows: 8})
			if err != nil {
				t.Fatal(err)
			}
			cb := func([]ColumnSlab, int) error { return nil }
			if err := st.Feed(data, cb); err == nil {
				_ = st.Finish(cb)
			}
		}
	})
}
