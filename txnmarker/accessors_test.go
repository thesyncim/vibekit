package txnmarker

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestTxnMarkerAccessorsAndRecordCodec(t *testing.T) {
	if TxnMarkerHeaderSlots != 2 || TxnMarkerRegionStart != TxnMarkerHeaderSize*2 {
		t.Fatalf("unexpected header geometry: slots=%d start=%d", TxnMarkerHeaderSlots, TxnMarkerRegionStart)
	}
	if TxnMarkerFlagSealedCapacity != 1 || TxnMarkerFlagPortableCapacity != 2 {
		t.Fatalf("unexpected flag values: sealed=%d portable=%d", TxnMarkerFlagSealedCapacity, TxnMarkerFlagPortableCapacity)
	}

	var nilMarker *TxnMarker
	if nilMarker.File() != nil || nilMarker.HasBufferedWrites() || nilMarker.RegionOffset() != 0 {
		t.Fatalf("nil marker accessors must return zero values")
	}

	targets := []TxnTableRef{testTableRef(1, 10), testTableRef(2, 20)}
	wantPad, ok := CheckedDecisionPaddedSize(len(targets))
	if !ok || wantPad%TxnMarkerMinSectorSize != 0 {
		t.Fatalf("CheckedDecisionPaddedSize(%d) = (%d, %v)", len(targets), wantPad, ok)
	}

	buf := make([]byte, wantPad)
	dn, err := EncodeDecisionRecord(buf, 5, 42, targets)
	if err != nil || dn != wantPad {
		t.Fatalf("EncodeDecisionRecord = (%d, %v), want %d", dn, err, wantPad)
	}
	rec, n, err := DecodeRecord(buf[:dn], 5)
	if err != nil || n != dn || rec.Kind != TxnMarkerRecordKindDecision || rec.TxnID != 42 || len(rec.Targets) != 2 {
		t.Fatalf("DecodeRecord = (%+v, %d, %v)", rec, n, err)
	}
	scratch := make([]TxnTableRef, TxnMarkerMaxTables)
	recInto, nInto, err := DecodeRecordInto(buf[:dn], 5, scratch)
	if err != nil || nInto != dn || recInto.TxnID != 42 || recInto.Targets[0] != targets[0] || recInto.Targets[1] != targets[1] {
		t.Fatalf("DecodeRecordInto = (%+v, %d, %v)", recInto, nInto, err)
	}
	if _, _, err := DecodeRecord(buf[:dn], 6); !errors.Is(err, ErrTxnMarkerTruncatableTail) {
		t.Fatalf("mismatched sequence err = %v, want ErrTxnMarkerTruncatableTail", err)
	}

	var retiredID [16]byte
	retiredID[0] = 0x7a
	rn, err := EncodeRetirementRecord(buf, 6, retiredID)
	if err != nil {
		t.Fatalf("EncodeRetirementRecord: %v", err)
	}
	rrec, rlen, err := DecodeRecord(buf[:rn], 6)
	if err != nil || rlen != rn || rrec.Kind != TxnMarkerRecordKindRetirement || rrec.StoreID != retiredID {
		t.Fatalf("DecodeRecord(retirement) = (%+v, %d, %v)", rrec, rlen, err)
	}

	path := filepath.Join(t.TempDir(), "accessors.vtm")
	m, err := CreateTxnMarker(path, TxnMarkerOptions{Capacity: 64 << 10})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if m.File() == nil {
		t.Fatal("File() returned nil for open marker")
	}
	if m.RegionOffset() != TxnMarkerRegionStart {
		t.Fatalf("RegionOffset = %d, want %d", m.RegionOffset(), TxnMarkerRegionStart)
	}
	if err := m.SetBufferedWrites(true); err != nil {
		t.Fatal(err)
	}
	if _, err := m.AppendDecision(7, targets[:1]); err != nil {
		t.Fatal(err)
	}
	if !m.HasBufferedWrites() {
		t.Fatal("expected HasBufferedWrites() == true before Flush")
	}
	if err := m.Flush(); err != nil {
		t.Fatal(err)
	}
	if m.HasBufferedWrites() {
		t.Fatal("expected HasBufferedWrites() == false after Flush")
	}
	if m.RegionOffset() != TxnMarkerRegionStart+m.Cursor() {
		t.Fatalf("RegionOffset = %d, want %d", m.RegionOffset(), TxnMarkerRegionStart+m.Cursor())
	}

	// Verify SetStrictAllocationDataSync replaces and restores cleanly.
	sentinel := errors.New("sync sentinel")
	restore := SetStrictAllocationDataSync(func(*os.File) error { return sentinel })
	if err := strictAllocationDataSync(m.File()); !errors.Is(err, sentinel) {
		restore()
		t.Fatalf("replaced hook err = %v, want sentinel", err)
	}
	restore()
	if err := strictAllocationDataSync(m.File()); err != nil {
		t.Fatalf("restored hook err = %v, want nil", err)
	}
}
