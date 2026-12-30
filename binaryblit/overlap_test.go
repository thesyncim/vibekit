package binaryblit

import "testing"

func TestBytesOverlap(t *testing.T) {
	buf := make([]byte, 16)
	other := make([]byte, 16)

	cases := []struct {
		name string
		a, b []byte
		want bool
	}{
		{"nil nil", nil, nil, false},
		{"nil non-empty", nil, buf[:4], false},
		{"non-empty nil", buf[:4], nil, false},
		{"empty empty", []byte{}, []byte{}, false},
		{"empty inside non-empty", buf[4:4], buf[0:8], false},
		{"non-empty around empty", buf[0:8], buf[4:4], false},
		{"disjoint allocations", buf[0:8], other[0:8], false},
		{"disjoint same backing", buf[0:4], buf[6:10], false},
		{"disjoint same backing rev", buf[6:10], buf[0:4], false},
		{"adjacent forward", buf[0:4], buf[4:8], false},
		{"adjacent reverse", buf[4:8], buf[0:4], false},
		{"identical", buf[2:6], buf[2:6], true},
		{"single byte identical", buf[5:6], buf[5:6], true},
		{"partial overlap forward", buf[0:5], buf[3:8], true},
		{"partial overlap reverse", buf[3:8], buf[0:5], true},
		{"subslice contained", buf[0:8], buf[2:6], true},
		{"subslice container", buf[2:6], buf[0:8], true},
		{"single byte boundary forward", buf[0:4], buf[3:7], true},
		{"single byte boundary reverse", buf[3:7], buf[0:4], true},
		{"prefix overlap", buf[0:8], buf[0:3], true},
		{"suffix overlap", buf[0:8], buf[5:8], true},
	}

	for _, tc := range cases {
		if got := BytesOverlap(tc.a, tc.b); got != tc.want {
			t.Errorf("%s: BytesOverlap = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestBytesOverlapZeroAllocs(t *testing.T) {
	buf := make([]byte, 32)
	a := buf[0:16]
	b := buf[8:24]
	allocs := testing.AllocsPerRun(1000, func() {
		if !BytesOverlap(a, b) {
			t.Fatal("expected overlap")
		}
	})
	if allocs != 0 {
		t.Fatalf("BytesOverlap allocs = %v, want 0", allocs)
	}
}
