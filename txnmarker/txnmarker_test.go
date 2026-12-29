package txnmarker

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func testTableRef(seed byte, gen uint64) TxnTableRef {
	var ref TxnTableRef
	ref.StoreID[0] = seed
	ref.JournalID[0] = seed ^ 0xaa
	ref.PreparedGeneration = gen
	return ref
}

func TestTxnMarkerLifecycleAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "txn.vtm")
	opts := TxnMarkerOptions{
		Capacity:         64 << 10,
		SealedCapacity:   true,
		PortableCapacity: true,
	}
	m, err := CreateTxnMarker(path, opts)
	if err != nil {
		t.Fatalf("CreateTxnMarker: %v", err)
	}
	hdr := m.Header()
	if hdr.Capacity != opts.Capacity || !hdr.SealedCapacity || !hdr.PortableCapacity {
		t.Fatalf("unexpected header: %+v", hdr)
	}

	targets := []TxnTableRef{testTableRef(1, 10), testTableRef(2, 11)}
	dcsn1, err := m.AppendDecision(42, targets)
	if err != nil {
		t.Fatalf("AppendDecision: %v", err)
	}
	var retiredID [16]byte
	retiredID[0] = 99
	dcsn2, err := m.AppendRetirement(retiredID)
	if err != nil {
		t.Fatalf("AppendRetirement: %v", err)
	}
	if dcsn2 <= dcsn1 {
		t.Fatalf("expected monotonic sequence: %d <= %d", dcsn2, dcsn1)
	}
	if err := m.Sync(); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if err := m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Read-only inspection sees the exact committed records.
	insp, decisions, err := InspectTxnMarker(path)
	if err != nil {
		t.Fatalf("InspectTxnMarker: %v", err)
	}
	got, ok := decisions.Lookup(hdr.MarkerID, hdr.Epoch, 42)
	if !ok || len(got) != 2 || got[0] != targets[0] || got[1] != targets[1] {
		t.Fatalf("Lookup(42) = (%+v, %v), want %+v", got, ok, targets)
	}
	if !decisions.Retired(retiredID) || decisions.RetirementCount() != 1 {
		t.Fatalf("expected retired store ID, count=%d", decisions.RetirementCount())
	}
	if decisions.MaxTxnID() != 42 || decisions.MaxDCSN() != dcsn2 {
		t.Fatalf("unexpected high-water marks: txn=%d dcsn=%d", decisions.MaxTxnID(), decisions.MaxDCSN())
	}
	if err := insp.Close(); err != nil {
		t.Fatalf("insp.Close: %v", err)
	}

	// Reopen and recycle to a fresh epoch.
	m2, dec2, err := OpenTxnMarker(path, opts)
	if err != nil {
		t.Fatalf("OpenTxnMarker: %v", err)
	}
	defer m2.Close()
	if _, ok := dec2.Lookup(hdr.MarkerID, hdr.Epoch, 42); !ok {
		t.Fatal("expected decision 42 on reopen")
	}
	if err := m2.Recycle(hdr.Epoch + 1); err != nil {
		t.Fatalf("Recycle: %v", err)
	}
	if m2.Header().Epoch != hdr.Epoch+1 || m2.Header().RecycleCount != hdr.RecycleCount+1 {
		t.Fatalf("unexpected header after recycle: %+v", m2.Header())
	}
}

func TestTxnMarkerFaultTornAppendAndRecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fault.vtm")
	opts := TxnMarkerOptions{Capacity: 64 << 10}
	m, err := CreateTxnMarker(path, opts)
	if err != nil {
		t.Fatal(err)
	}
	hdr := m.Header()
	fm := NewFaultTxnMarker(m)

	// Append 1 succeeds, append 2 tears mid-record.
	fm.Program(TxnMarkerFaultPlan{Phase: TxnMarkerFaultTornAppend, AppendIndex: 1})
	if _, err := m.AppendDecision(1, []TxnTableRef{testTableRef(1, 1)}); err != nil {
		t.Fatalf("first append failed: %v", err)
	}
	if _, err := m.AppendDecision(2, []TxnTableRef{testTableRef(2, 2)}); err == nil {
		t.Fatal("expected torn append error")
	}
	if !fm.Faulted() {
		t.Fatal("expected Faulted() == true")
	}
	_ = m.Close()

	// Reopen must recover txn 1 and ignore torn txn 2.
	m2, dec, err := OpenTxnMarker(path, opts)
	if err != nil {
		t.Fatalf("OpenTxnMarker after torn append: %v", err)
	}
	if _, ok := dec.Lookup(hdr.MarkerID, hdr.Epoch, 1); !ok {
		t.Fatal("lost committed decision 1")
	}
	if _, ok := dec.Lookup(hdr.MarkerID, hdr.Epoch, 2); ok {
		t.Fatal("torn decision 2 should not be visible")
	}

	// Torn recycle must leave the previous header slot authoritative.
	fm2 := NewFaultTxnMarker(m2)
	fm2.Program(TxnMarkerFaultPlan{Phase: TxnMarkerFaultTornRecycle})
	if err := m2.Recycle(hdr.Epoch + 1); err == nil {
		t.Fatal("expected torn recycle error")
	}
	_ = m2.Close()

	m3, dec3, err := OpenTxnMarker(path, opts)
	if err != nil {
		t.Fatalf("OpenTxnMarker after torn recycle: %v", err)
	}
	defer m3.Close()
	if m3.Header().Epoch != hdr.Epoch {
		t.Fatalf("epoch changed after torn recycle: got %d want %d", m3.Header().Epoch, hdr.Epoch)
	}
	if _, ok := dec3.Lookup(hdr.MarkerID, hdr.Epoch, 1); !ok {
		t.Fatal("lost decision 1 after torn recycle")
	}
}

func TestTxnMarkerHeaderCorruptDetection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "corrupt.vtm")
	m, err := CreateTxnMarker(path, TxnMarkerOptions{Capacity: 64 << 10})
	if err != nil {
		t.Fatal(err)
	}
	_ = m.Close()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Flip a byte in both header slots so neither validates.
	data[20] ^= 0xff
	data[TxnMarkerHeaderSize+20] ^= 0xff
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := OpenTxnMarker(path, TxnMarkerOptions{}); !errors.Is(err, ErrTxnMarkerNoValidHeader) {
		t.Fatalf("got err=%v, want ErrTxnMarkerNoValidHeader", err)
	}
}

func TestTxnMarkerHeaderEncodeDecode(t *testing.T) {
	var id [16]byte
	id[0] = 0x11
	id[15] = 0xee
	want := TxnMarkerHeader{
		Format:           TxnMarkerFormat,
		MarkerID:         id,
		Epoch:            7,
		BaseSequence:     100,
		Capacity:         64 << 10,
		SealedCapacity:   true,
		PortableCapacity: true,
		RecycleCount:     3,
	}
	enc, err := EncodeTxnMarkerHeader(make([]byte, TxnMarkerHeaderSize), want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeTxnMarkerHeader(enc)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("header round-trip mismatch: got %+v want %+v", got, want)
	}
}
