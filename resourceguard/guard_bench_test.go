package resourceguard

import (
	"runtime/debug"
	"runtime/metrics"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// newSteadyStateGuard returns a guard whose interval never elapses inside a
// benchmark, so AdmitRead and AdmitWrite exercise only the cached fast path.
func newSteadyStateGuard() *Guard {
	return New(Options{
		MaxMemoryBytes:   1 << 40,
		DiskPath:         "/",
		MinFreeDiskBytes: 1,
		SampleInterval:   time.Hour,
		sampleMemory:     func() uint64 { return 1 << 20 },
		sampleDisk:       func(string) (uint64, error) { return 1 << 30, nil },
	})
}

func TestGuardAdmitFastPathAllocatesNothing(t *testing.T) {
	g := newSteadyStateGuard()
	if allocs := testing.AllocsPerRun(1000, func() {
		if g.AdmitRead() != nil || g.AdmitWrite() != nil {
			t.Fatal("steady-state guard rejected")
		}
	}); allocs != 0 {
		t.Fatalf("Admit fast path allocations = %v, want 0", allocs)
	}
}

func TestDefaultMemorySampleIncludesOffHeapArenas(t *testing.T) {
	var live atomic.Uint64
	SetOffHeapMappedBytes(live.Load)
	defer SetOffHeapMappedBytes(nil)

	base := OffHeapMappedBytes()
	const want = uint64(64 << 20)
	live.Store(want)
	if got := OffHeapMappedBytes() - base; got != want {
		t.Fatalf("off-heap delta = %d, want %d", got, want)
	}
	if sample := portableMemoryBytes(new([2]metrics.Sample)); sample < OffHeapMappedBytes() || sample < want {
		t.Fatalf("memory sample %d omits %d off-heap bytes", sample, OffHeapMappedBytes())
	}
	if allocs := testing.AllocsPerRun(100, func() { _ = OffHeapMappedBytes() }); allocs != 0 {
		t.Fatalf("OffHeapMappedBytes allocations = %v, want 0", allocs)
	}
	live.Store(0)
	if got := OffHeapMappedBytes(); got != 0 {
		t.Fatalf("off-heap after reset = %d, want 0", got)
	}
}

func TestSetOffHeapMappedBytesConcurrent(t *testing.T) {
	defer SetOffHeapMappedBytes(nil)
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Go(func() {
			for j := range 200 {
				if j%2 == 0 {
					v := uint64(i*1000 + j)
					SetOffHeapMappedBytes(func() uint64 { return v })
				} else {
					SetOffHeapMappedBytes(nil)
				}
				_ = OffHeapMappedBytes()
			}
		})
	}
	wg.Wait()
}

var releasedSampleSink [][]byte

// A sample that included heap/released pages would be a high-water mark: a
// guard tripped by a transient peak would stay tripped after the garbage is
// collected and scavenged.
func TestDefaultMemorySampleFallsAfterHeapRelease(t *testing.T) {
	const chunks = 256
	for range chunks {
		releasedSampleSink = append(releasedSampleSink, make([]byte, 1<<20))
	}
	peak := portableMemoryBytes(new([2]metrics.Sample))
	releasedSampleSink = nil
	debug.FreeOSMemory()
	after := portableMemoryBytes(new([2]metrics.Sample))
	if after+chunks/2<<20 > peak {
		t.Fatalf("sample after release = %d MiB, peak %d MiB: released heap still counted", after>>20, peak>>20)
	}
}

func BenchmarkGuardAdmitRead(b *testing.B) {
	g := newSteadyStateGuard()
	b.ReportAllocs()
	for b.Loop() {
		if g.AdmitRead() != nil {
			b.Fatal("rejected")
		}
	}
}

func BenchmarkGuardAdmitWrite(b *testing.B) {
	g := newSteadyStateGuard()
	b.ReportAllocs()
	for b.Loop() {
		if g.AdmitWrite() != nil {
			b.Fatal("rejected")
		}
	}
}

func BenchmarkGuardAdmitReadParallel64(b *testing.B) {
	g := newSteadyStateGuard()
	b.ReportAllocs()
	b.SetParallelism(4)
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if g.AdmitRead() != nil {
				b.Error("rejected")
				return
			}
		}
	})
}

func BenchmarkGuardAdmitWriteParallel64(b *testing.B) {
	g := newSteadyStateGuard()
	b.ReportAllocs()
	b.SetParallelism(4)
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if g.AdmitWrite() != nil {
				b.Error("rejected")
				return
			}
		}
	})
}
