package freeext

import (
	"bytes"
	"errors"
	"math"
	"testing"
)

type memLease []byte

func (m memLease) Page() []byte { return m }
func (m memLease) Release()     {}

type memStore map[uint64][]byte

func (m memStore) Acquire(ref PageRef) (PageLease, error) {
	return memLease(m[ref.Offset]), nil
}

func TestExtentIndexFirstFitAndUpdate(t *testing.T) {
	extents := []FreeExtent{
		{Offset: 16384, Length: 4096, RetiredGeneration: 1},
		{Offset: 24576, Length: 16384, RetiredGeneration: 2},
		{Offset: 49152, Length: 8192, RetiredGeneration: 3},
	}
	storage := make([]uint64, FreeExtentIndexCapacity(len(extents)))
	var idx FreeExtentIndex
	if !idx.Rebuild(extents, storage) {
		t.Fatal("Rebuild failed")
	}
	got, ok := idx.FirstFit(extents, 8192)
	if !ok || got != 1 {
		t.Fatalf("FirstFit(8192) = (%d, %v), want (1, true)", got, ok)
	}
	extents[1].Length = 4096
	if !idx.Update(extents, 1) {
		t.Fatal("Update failed")
	}
	got, ok = idx.FirstFit(extents, 8192)
	if !ok || got != 2 {
		t.Fatalf("FirstFit(8192) after update = (%d, %v), want (2, true)", got, ok)
	}
	if _, ok := idx.FirstFit(extents, 65536); ok {
		t.Fatal("expected no fit for oversized request")
	}
}

func TestFreeLogReplayRoundTrip(t *testing.T) {
	const pageSize = uint32(4096)
	var storeID [16]byte
	storeID[0] = 0x55
	layout, err := MutableStoreLayout(pageSize)
	if err != nil {
		t.Fatal(err)
	}
	const fileEnd = uint64(1 << 20)
	const nextLogicalID = uint64(100)
	bounds := FreeLogBounds{
		FileEnd:       fileEnd,
		NextLogicalID: nextLogicalID,
	}

	// Build 1 image segment page.
	imgOff := layout.DataStart
	imgHeader := FreeLogHeader{StoreID: storeID, Generation: 1, LogicalID: 1, PageSize: pageSize}
	imgRef := PageRef{Offset: imgOff, LogicalID: 1, Generation: 1, Length: pageSize, Kind: PageFreeImage}
	e1 := FreeExtent{Offset: layout.DataStart + 16*uint64(pageSize), Length: 8192, RetiredGeneration: 1}
	e2 := FreeExtent{Offset: layout.DataStart + 32*uint64(pageSize), Length: 4096, RetiredGeneration: 1}
	imgPage, err := EncodeFreeImagePage(make([]byte, pageSize), imgHeader, []FreeExtent{e1, e2}, fileEnd, nextLogicalID)
	if err != nil {
		t.Fatal(err)
	}

	// Build 1 index page naming the image segment.
	idxOff := layout.DataStart + uint64(pageSize)
	idxHeader := FreeLogHeader{StoreID: storeID, Generation: 1, LogicalID: 2, PageSize: pageSize}
	idxRef := PageRef{Offset: idxOff, LogicalID: 2, Generation: 1, Length: pageSize, Kind: PageFreeIndex}
	seg := FreeSegment{Ref: imgRef, FirstOffset: e1.Offset, LargestFree: e1.Length, Count: 2}
	idxPage, err := EncodeFreeIndexPage(make([]byte, pageSize), idxHeader, []FreeSegment{seg}, PageRef{}, fileEnd, nextLogicalID)
	if err != nil {
		t.Fatal(err)
	}

	// Build 1 delta page deleting e2 and adding e3.
	deltaOff := layout.DataStart + 2*uint64(pageSize)
	deltaHeader := FreeLogHeader{StoreID: storeID, Generation: 2, LogicalID: 3, PageSize: pageSize}
	deltaRef := PageRef{Offset: deltaOff, LogicalID: 3, Generation: 2, Length: pageSize, Kind: PageFreeDelta}
	e3 := FreeExtent{Offset: layout.DataStart + 48*uint64(pageSize), Length: 12288, RetiredGeneration: 2}
	deltas := []FreeDelta{
		{Op: FreeOpDelete, Extent: FreeExtent{Offset: e2.Offset}},
		{Op: FreeOpSet, Extent: e3},
	}
	deltaPage, err := EncodeFreeDeltaPage(make([]byte, pageSize), deltaHeader, deltas, PageRef{}, idxRef, fileEnd, nextLogicalID)
	if err != nil {
		t.Fatal(err)
	}

	store := memStore{imgOff: imgPage, idxOff: idxPage, deltaOff: deltaPage}
	got, pages, err := ReplayExternalFreeLog(store, deltaRef, bounds, make([]FreeExtent, 0, 8), 8, FreeLogMaxFoldSegments)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages.Segments) != 1 || len(pages.Index) != 1 || len(pages.Delta) != 1 {
		t.Fatalf("unexpected pages: %+v", pages)
	}
	if len(got) != 2 || got[0] != e1 || got[1] != e3 {
		t.Fatalf("unexpected replayed extents: %+v", got)
	}

	// ProtectedExtent rejects replaying a delta that overlaps a reserved run.
	protectedBounds := bounds
	protectedBounds.ProtectedExtent = FreeExtent{Offset: e3.Offset, Length: e3.Length}
	if _, _, err := ReplayExternalFreeLog(store, deltaRef, protectedBounds, make([]FreeExtent, 0, 8), 8, FreeLogMaxFoldSegments); err == nil {
		t.Fatal("expected error when replaying delta overlapping protected extent")
	}

	// Verify page checksum validation catches tampering.
	bad := bytes.Clone(imgPage)
	bad[PageHeaderSize+8] ^= 0xff
	if _, _, err := OpenPage(bad); err == nil {
		t.Fatal("expected checksum failure on tampered page")
	}
}

func TestCollectFreeLogIndexRejectsInvalidPageSize(t *testing.T) {
	bounds := FreeLogBounds{FileEnd: 1 << 20, NextLogicalID: 100}
	for _, length := range []uint32{0, 3000, math.MaxUint32} {
		var pages FreeLogPages
		ref := PageRef{Offset: 4096, LogicalID: 1, Generation: 1, Length: length, Kind: PageFreeIndex}
		err := collectFreeLogIndex(memStore{}, ref, bounds, &pages)
		if !errors.Is(err, ErrFreeLogCorrupt) {
			t.Fatalf("length=%d: got err %v, want ErrFreeLogCorrupt", length, err)
		}
		if pages.Segments != nil {
			t.Fatalf("length=%d: expected no Segments allocation", length)
		}
	}
}
