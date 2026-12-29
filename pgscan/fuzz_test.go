package pgscan

import "testing"

func FuzzScannerAndRewrite(f *testing.F) {
	f.Add("SELECT $1, 'it''s', $$a;b$$ /* /* nested */ */ -- end\n; SELECT $2")
	f.Add("SET \"a.b\" = 'unterminated")
	f.Add("")
	f.Fuzz(func(t *testing.T, src string) {
		s := New(src, nil)
		for range 16 {
			w := s.Word()
			if w == "" {
				s.Skip()
				if s.Pos >= len(s.Src) {
					break
				}
				s.Pos++
			}
		}
		it := NewStatementIterator(src, nil)
		for range 64 {
			_, ok, err := it.Next()
			if err != nil || !ok {
				break
			}
		}
		out, _, _, err := RewriteNumberedParameters(src, nil)
		if err == nil && len(out) != len(src) {
			t.Fatalf("byte length changed: got %d, want %d", len(out), len(src))
		}
	})
}
