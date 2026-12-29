package pgstat

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestNormalizeSQLAndHash(t *testing.T) {
	id1, norm1 := NormalizeSQL(nil, "SELECT col1 FROM t WHERE id = 42 AND name = 'alice'; /* c */")
	id2, norm2 := NormalizeSQL(nil, "  SELECT col1  FROM t -- x\n WHERE id = 99 AND name = E'bob\\'s'  ")
	if id1 == 0 || id1 != id2 {
		t.Fatalf("expected matching queryIDs: %d vs %d", id1, id2)
	}
	if string(norm1) != string(norm2) {
		t.Fatalf("expected matching norm: %q vs %q", norm1, norm2)
	}
	if got, ok := HashNormalizedSQL("SELECT col1 FROM t WHERE id = 123 AND name = $$zzz$$"); !ok || got != id1 {
		t.Fatalf("streaming hash mismatch: got (%d, %v), want %d", got, ok, id1)
	}
	if a := testing.AllocsPerRun(100, func() {
		_, _ = HashNormalizedSQL("SELECT a FROM t WHERE b = 42 AND c = 'x'")
	}); a != 0 {
		t.Fatalf("HashNormalizedSQL allocs/run = %.2f, want 0", a)
	}
}

func TestRegistryRecordEvictReset(t *testing.T) {
	r := New(2)
	r.Record("db", "u", "SELECT 1", 10*time.Millisecond, 1)
	r.Record("db", "u", "SELECT 2", 20*time.Millisecond, 2) // same fingerprint
	r.Record("db", "u", "SELECT a FROM t", 5*time.Millisecond, 3)
	r.Record("db", "u", "SELECT b FROM t", 1*time.Millisecond, 1) // evicts lowest-call/lowest-time entry

	snaps := r.Snapshot()
	if len(snaps) != 2 {
		t.Fatalf("want 2 entries after bounded eviction, got %d", len(snaps))
	}
	if snaps[0].Calls != 2 || snaps[0].Rows != 3 {
		t.Fatalf("expected top entry with 2 calls/3 rows, got %+v", snaps[0])
	}
	r.Reset()
	if len(r.Snapshot()) != 0 {
		t.Fatal("expected empty snapshot after Reset")
	}
}

func TestRegistryConcurrentShards(t *testing.T) {
	r := New(64)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func(shard uint64) {
			defer wg.Done()
			for i := range 200 {
				q := fmt.Sprintf("SELECT x FROM t WHERE id = %d", i)
				_, _ = r.RecordShard("db", "app", q, shard, time.Microsecond, 1)
			}
		}(uint64(g))
	}
	wg.Wait()
	snaps := r.Snapshot()
	if len(snaps) != 1 || snaps[0].Calls != 1600 || snaps[0].Rows != 1600 {
		t.Fatalf("unexpected concurrent snapshot: %+v", snaps)
	}
}
