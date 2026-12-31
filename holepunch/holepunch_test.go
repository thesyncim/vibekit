package holepunch

import (
	"errors"
	"os"
	"testing"
	"time"
)

func TestAppendOffsetWindowAndIndexWindow(t *testing.T) {
	src := []Extent{
		{Offset: 4096, Length: 4096, RetiredGeneration: 1},
		{Offset: 8192, Length: 4096, RetiredGeneration: 2},
		{Offset: 16384, Length: 4096, RetiredGeneration: 3},
	}
	dst := make([]Extent, 0, 2)
	got, next := AppendOffsetWindow(dst, src, 0, 2)
	if len(got) != 2 || next != 16384 {
		t.Fatalf("first window = (%v, %d)", got, next)
	}
	got, next = AppendOffsetWindow(dst, src, next, 2)
	if len(got) != 1 || got[0].Offset != 16384 || next != OffsetSweepDone {
		t.Fatalf("second window = (%v, %d)", got, next)
	}
	got, next = AppendOffsetWindow(dst, src, next, 2)
	if len(got) != 0 || next != OffsetSweepDone {
		t.Fatalf("done window = (%v, %d)", got, next)
	}
	idx, cursor := AppendIndexWindow(dst, src, 0, 2)
	if len(idx) != 2 || cursor != 2 {
		t.Fatalf("first index window = (%v, %d)", idx, cursor)
	}
	idx, cursor = AppendIndexWindow(dst, src, cursor, 2)
	if len(idx) != 1 || cursor != 3 {
		t.Fatalf("second index window = (%v, %d)", idx, cursor)
	}
}

func TestValidateExtentAndCandidatePrefix(t *testing.T) {
	ok := Extent{Offset: 8192, Length: 4096, RetiredGeneration: 2}
	if err := ValidateExtent(ok, 4096, 4096, 16384); err != nil {
		t.Fatalf("valid extent rejected: %v", err)
	}
	bad := []Extent{
		{Offset: 0, Length: 4096, RetiredGeneration: 1},
		{Offset: 8192, Length: 0, RetiredGeneration: 1},
		{Offset: 8192, Length: 4096, RetiredGeneration: 0},
		{Offset: 8193, Length: 4096, RetiredGeneration: 1},
		{Offset: 8192, Length: 16384, RetiredGeneration: 1},
	}
	for i, e := range bad {
		if err := ValidateExtent(e, 4096, 4096, 16384); !errors.Is(err, ErrCorruptExtent) {
			t.Fatalf("bad[%d] err = %v, want ErrCorruptExtent", i, err)
		}
	}
	seq := []Extent{
		{Offset: 4096, Length: 4096, RetiredGeneration: 1},
		{Offset: 8192, Length: 4096, RetiredGeneration: 1},
		{Offset: 16384, Length: 4096, RetiredGeneration: 1},
		{Offset: 24576, Length: 4096, RetiredGeneration: 1},
	}
	completed := []bool{false, true, false, false}
	ids, runs := CandidatePrefix(seq, completed, 2)
	if ids != 3 || runs != 2 {
		t.Fatalf("CandidatePrefix = (%d, %d), want (3, 2)", ids, runs)
	}
}

func TestSchedulerCoalescePartialAndBackoff(t *testing.T) {
	const page = uint64(4096)
	var s Scheduler
	var punched []Extent
	s.SetPunchFunc(func(_ *os.File, offset, length uint64) (bool, error) {
		punched = append(punched, Extent{Offset: offset, Length: length})
		return true, nil
	})
	scratch := make([]Extent, 0, CandidateWindow)
	var batch Batch
	in := BatchInput{
		Scratch:            scratch,
		DataStart:          page,
		PageSize:           page,
		PhysicalFileEnd:    64 << 20,
		LogicalFileEnd:     64 << 20,
		CurrentGeneration:  10,
		FallbackGeneration: 10,
		Reusable: []Extent{
			{Offset: page, Length: page, RetiredGeneration: 1},
			{Offset: 2 * page, Length: page, RetiredGeneration: 2},
			{Offset: 3 * page, Length: 30 << 20, RetiredGeneration: 3},
		},
	}
	s.Discover(&batch, in)
	if err := s.Execute(nil, &batch, page, page); err != nil {
		t.Fatalf("Execute pass 1: %v", err)
	}
	if len(punched) != 1 || punched[0].Offset != 3*page || punched[0].Length != SelectedBytes {
		t.Fatalf("pass 1 punched = %+v, want 1 partial chunk of %d bytes at %d", punched, SelectedBytes, 3*page)
	}
	// Pass 2 finishes the remaining 10 MiB partial chunk and punches the coalesced 2-page run.
	punched = punched[:0]
	s.Discover(&batch, in)
	if err := s.Execute(nil, &batch, page, page); err != nil {
		t.Fatalf("Execute pass 2: %v", err)
	}
	if len(punched) != 2 {
		t.Fatalf("pass 2 punched = %+v, want 2 calls (remaining partial + coalesced run)", punched)
	}
	if punched[0].Offset != 3*page+SelectedBytes || punched[0].Length != (30<<20)-SelectedBytes {
		t.Fatalf("pass 2 first punch = %+v, want remaining partial", punched[0])
	}
	if punched[1].Offset != page || punched[1].Length != 2*page {
		t.Fatalf("pass 2 second punch = %+v, want coalesced 2-page run at %d", punched[1], page)
	}
	if s.Metrics().Bytes != (30<<20)+2*page {
		t.Fatalf("total punched bytes = %d, want %d", s.Metrics().Bytes, (30<<20)+2*page)
	}
	// Test transient error backoff and recovery.
	now := time.Unix(1000, 0)
	s.SetNowFunc(func() time.Time { return now })
	s.SetBaseBackoff(100 * time.Millisecond)
	s.SetPunchFunc(func(_ *os.File, _, _ uint64) (bool, error) {
		return true, errors.New("temporary EIO")
	})
	if ok := s.PunchExtent(nil, Extent{Offset: 40 << 20, Length: page, RetiredGeneration: 9}); ok {
		t.Fatal("expected transient failure")
	}
	if !s.InBackoff() || s.Disabled() {
		t.Fatalf("expected backoff without permanent disable: inBackoff=%v disabled=%v", s.InBackoff(), s.Disabled())
	}
	now = now.Add(150 * time.Millisecond)
	if s.InBackoff() {
		t.Fatal("expected backoff to expire")
	}
	// Unsupported disables permanently.
	s.SetPunchFunc(func(_ *os.File, _, _ uint64) (bool, error) {
		return false, nil
	})
	if ok := s.PunchExtent(nil, Extent{Offset: 40 << 20, Length: page, RetiredGeneration: 9}); ok {
		t.Fatal("expected unsupported failure")
	}
	if !s.Disabled() {
		t.Fatal("expected permanent disable on unsupported")
	}
}

func TestSchedulerFairThreeSourceAndRewind(t *testing.T) {
	const page = uint64(4096)
	var s Scheduler
	var punched []Extent
	s.SetPunchFunc(func(_ *os.File, offset, length uint64) (bool, error) {
		punched = append(punched, Extent{Offset: offset, Length: length})
		return true, nil
	})
	pending := []Extent{{Offset: 10 * page, Length: page, RetiredGeneration: 2}}
	var batch Batch
	in := BatchInput{
		Scratch:            make([]Extent, 0, CandidateWindow),
		DataStart:          page,
		PageSize:           page,
		PhysicalFileEnd:    32 * page,
		LogicalFileEnd:     32 * page,
		CurrentGeneration:  10,
		FallbackGeneration: 10,
		Reusable:           []Extent{{Offset: 2 * page, Length: page, RetiredGeneration: 1}},
		Absorbed:           []Extent{{Offset: 20 * page, Length: page, RetiredGeneration: 3}},
		AppendPending: func(dst []Extent, _, _ uint64, cursor Cursor, limit int) ([]Extent, Cursor, bool) {
			if cursor.After.Offset != 0 || limit <= 0 {
				return dst, cursor, true
			}
			dst = append(dst, pending[0])
			return dst, Cursor{After: pending[0]}, true
		},
	}
	s.Discover(&batch, in)
	if err := s.Execute(nil, &batch, page, page); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(punched) != 3 {
		t.Fatalf("punched = %+v, want 3 calls (one per source)", punched)
	}
	if s.ReusableCursor() != OffsetSweepDone {
		t.Fatalf("reusable cursor = %d, want OffsetSweepDone", s.ReusableCursor())
	}
	s.RewindReusable(2 * page)
	if s.ReusableCursor() != 2*page {
		t.Fatalf("rewound cursor = %d, want %d", s.ReusableCursor(), 2*page)
	}
}

func TestSchedulerRejectsOverlap(t *testing.T) {
	const page = uint64(4096)
	var s Scheduler
	s.SetPunchFunc(func(_ *os.File, _, _ uint64) (bool, error) {
		t.Fatal("punch must not be called on overlapping candidates")
		return true, nil
	})
	var batch Batch
	in := BatchInput{
		Scratch:            make([]Extent, 0, CandidateWindow),
		DataStart:          page,
		PageSize:           page,
		PhysicalFileEnd:    16 * page,
		LogicalFileEnd:     16 * page,
		CurrentGeneration:  5,
		FallbackGeneration: 5,
		Reusable:           []Extent{{Offset: 2 * page, Length: 2 * page, RetiredGeneration: 1}},
		Absorbed:           []Extent{{Offset: 3 * page, Length: 2 * page, RetiredGeneration: 2}},
	}
	s.Discover(&batch, in)
	if err := s.Execute(nil, &batch, page, page); !errors.Is(err, ErrCorruptExtent) {
		t.Fatalf("overlap Execute err = %v, want ErrCorruptExtent", err)
	}
}

func FuzzAppendOffsetWindow(f *testing.F) {
	f.Add(uint64(0), 4, 16)
	f.Add(uint64(4096), 2, 16)
	f.Fuzz(func(t *testing.T, cursor uint64, limit, count int) {
		if count < 0 {
			count = 0
		}
		if count > 64 {
			count = 64
		}
		src := make([]Extent, count)
		for i := range src {
			src[i] = Extent{Offset: uint64(i+1) * 4096, Length: 4096, RetiredGeneration: uint64(i + 1)}
		}
		dst := make([]Extent, 0, 16)
		got, next := AppendOffsetWindow(dst, src, cursor, limit)
		for _, e := range got {
			if cursor != OffsetSweepDone && e.Offset < cursor {
				t.Fatalf("returned extent %+v before cursor %d", e, cursor)
			}
		}
		if len(got) > max(limit, 0) {
			t.Fatalf("returned %d > limit %d", len(got), limit)
		}
		_ = next
	})
}

func discoveryInput() BatchInput {
	const page = 4096
	return BatchInput{
		Scratch:            make([]Extent, 0, SourceCount),
		CurrentGeneration:  10,
		FallbackGeneration: 8,
		Reusable:           []Extent{{Offset: page, Length: page, RetiredGeneration: 1}},
		Absorbed:           []Extent{{Offset: 7 * page, Length: page, RetiredGeneration: 3}},
		AppendPending: func(dst []Extent, _, _ uint64, cursor Cursor, limit int) ([]Extent, Cursor, bool) {
			if cursor.After.Offset != 0 || limit == 0 {
				return dst, cursor, true
			}
			e := Extent{Offset: 4 * page, Length: page, RetiredGeneration: 2}
			return append(dst, e), Cursor{After: e}, true
		},
	}
}

func BenchmarkDiscover(b *testing.B) {
	var s Scheduler
	var batch Batch
	in := discoveryInput()
	b.ReportAllocs()
	for b.Loop() {
		s.Discover(&batch, in)
	}
}

func TestDiscoverZeroAlloc(t *testing.T) {
	var s Scheduler
	var batch Batch
	in := discoveryInput()
	for i := range SourceCount {
		s.candidateSource = uint8(i)
		if got := testing.AllocsPerRun(100, func() {
			s.Discover(&batch, in)
		}); got != 0 {
			t.Fatalf("source %d: %g allocations", i, got)
		}
		if len(batch.Ranges) != SourceCount || batch.Ranges[0].Offset != uint64(1+3*i)*4096 {
			t.Fatalf("source %d: %v", i, batch.Ranges)
		}
	}
}
