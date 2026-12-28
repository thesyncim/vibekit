package flatmap

import (
	"encoding/binary"
	"testing"
)

func FuzzFlatMapModel(f *testing.F) {
	f.Add([]byte{0, 0, 1, 1, 0, 0, 0, 2, 1, 0, 0, 0})
	f.Add([]byte{0, 0, 0, 3, 2, 0, 0, 1, 3, 0, 0, 2, 4})
	f.Fuzz(func(t *testing.T, ops []byte) {
		tbl := NewTable[uint64, uint64](0)
		ref := make(map[uint64]uint64)

		for i := 0; i+1 < len(ops); {
			op := ops[i] % 6
			i++
			var k uint64
			if i+2 <= len(ops) {
				k = uint64(binary.LittleEndian.Uint16(ops[i:i+2]) % 64)
				i += 2
			} else {
				k = uint64(ops[i] % 64)
				i++
			}
			// Exercise zero key explicitly as well as clustered keys.
			switch op {
			case 0: // Put
				v := uint64(i) + k*7
				prevRef, okRef := ref[k]
				prevGot, okGot := tbl.Put(k, v)
				if okGot != okRef || (okRef && prevGot != prevRef) {
					t.Fatalf("Put(%d): got (%d, %v), want (%d, %v)", k, prevGot, okGot, prevRef, okRef)
				}
				ref[k] = v
			case 1: // PutIfAbsent
				v := uint64(i)*3 + 1
				gotV, inserted := tbl.PutIfAbsent(k, v)
				if cur, ok := ref[k]; ok {
					if inserted || gotV != cur {
						t.Fatalf("PutIfAbsent(%d) existing: got (%d, %v), want (%d, false)", k, gotV, inserted, cur)
					}
				} else {
					if !inserted || gotV != v {
						t.Fatalf("PutIfAbsent(%d) new: got (%d, %v), want (%d, true)", k, gotV, inserted, v)
					}
					ref[k] = v
				}
			case 2: // DeleteGet
				prevRef, okRef := ref[k]
				prevGot, okGot := tbl.DeleteGet(k)
				if okGot != okRef || (okRef && prevGot != prevRef) {
					t.Fatalf("DeleteGet(%d): got (%d, %v), want (%d, %v)", k, prevGot, okGot, prevRef, okRef)
				}
				delete(ref, k)
			case 3: // Get / Has
				gotV, okGot := tbl.Get(k)
				wantV, okWant := ref[k]
				if okGot != okWant || (okWant && gotV != wantV) || tbl.Has(k) != okWant {
					t.Fatalf("Get/Has(%d): got (%d, %v), want (%d, %v)", k, gotV, okGot, wantV, okWant)
				}
			case 4: // Reset
				if len(ops)%5 == 0 {
					tbl.Reset()
					clear(ref)
				}
			case 5: // Reserve + Set
				v := k ^ uint64(i)
				tbl.Reserve(len(ref) + 2)
				tbl.Set(k, v)
				ref[k] = v
			}
			if tbl.Len() != len(ref) {
				t.Fatalf("Len() = %d, want %d", tbl.Len(), len(ref))
			}
		}

		// Final full equivalence check in both directions.
		seen := 0
		tbl.Range(func(k, v uint64) bool {
			seen++
			if want, ok := ref[k]; !ok || want != v {
				t.Fatalf("Range saw unexpected (%d, %d); ref=(%d, %v)", k, v, want, ok)
			}
			return true
		})
		if seen != len(ref) {
			t.Fatalf("Range visited %d entries, want %d", seen, len(ref))
		}
		for k, want := range ref {
			if got, ok := tbl.Get(k); !ok || got != want {
				t.Fatalf("Get(%d) = (%d, %v), want (%d, true)", k, got, ok, want)
			}
		}
	})
}
