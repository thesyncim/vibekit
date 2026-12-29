// Package freeext implements durable free-space extent tracking, a zero-alloc
// 64-way max-length first-fit hierarchy (ExtentIndex), chained segment-index
// pages, and an image-plus-delta free log with deterministic bounded replay.
package freeext

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/thesyncim/vibekit/crc32c"
)

const (
	PageHeaderSize  = 64
	PageTrailerSize = 8
	PageRefSize     = 32

	DevelopmentFormatVersion = uint32(0)

	pageMagic   = "SJPAGE00"
	pageVersion = uint16(DevelopmentFormatVersion)

	physicalPageQuantum     = 4096
	MaxPhysicalPageSize     = 64 << 10
	superblockCopies        = 2
	MaterializationJnlSize  = 4096
	materializationJnlCount = 2
	maxSuperblockFileOffset = math.MaxInt64
)

var (
	// ErrInvalidWrite reports an invalid page or free-extent write request.
	ErrInvalidWrite = errors.New("freeext: invalid write")
	// ErrPageCorrupt reports a malformed or checksum-invalid page.
	ErrPageCorrupt = errors.New("freeext: corrupt page")
	// ErrRetiredExtentCapacity reports exceeding the fixed caller-provided extent arena.
	ErrRetiredExtentCapacity = errors.New("freeext: retired extent capacity exceeded")
)

// PageLease represents one pinned page payload returned by a PageStore.
type PageLease interface {
	Page() []byte
	Release()
}

// PageStore provides read-only access to authenticated immutable pages by PageRef.
type PageStore interface {
	Acquire(ref PageRef) (PageLease, error)
}

// InlineFreeDeltaSource abstracts the small cumulative delta run embedded in a
// superblock ahead of the external delta chain.
type InlineFreeDeltaSource interface {
	ExternalPrev() PageRef
	IndexHead() PageRef
	Len() int
	DeltaAt(rank int) (FreeDelta, bool)
}

// PageKind identifies the durable payload schema inside a common page.
type PageKind uint8

const (
	PageOverflow PageKind = iota + 1
	PageIndexPosting
	PageFreeImage
	PageFreeDelta
	PageFreeIndex
)

// PageRef locates an immutable physical page inside a store file.
type PageRef struct {
	Offset     uint64
	LogicalID  uint64
	Generation uint64
	Length     uint32
	Kind       PageKind
}

func (ref PageRef) fitsIn(fileEnd uint64) bool {
	length := uint64(ref.Length)
	return length <= fileEnd && ref.Offset <= fileEnd-length
}

// PageHeader is the decoded identity of one immutable physical page.
type PageHeader struct {
	StoreID       [16]byte
	Generation    uint64
	LogicalID     uint64
	PageSize      uint32
	PayloadLength uint32
	Kind          PageKind
}

func (h *PageHeader) matchesRef(ref PageRef) bool {
	return h.LogicalID == ref.LogicalID && h.Generation == ref.Generation &&
		h.PageSize == ref.Length && h.Kind == ref.Kind
}

func (h *PageHeader) validate() error {
	if !validPhysicalPageSize(h.PageSize) || h.StoreID == ([16]byte{}) || h.Generation == 0 ||
		h.LogicalID == 0 || h.Kind == 0 ||
		uint64(PageHeaderSize)+uint64(h.PayloadLength)+uint64(PageTrailerSize) > uint64(h.PageSize) {
		return fmt.Errorf("%w: invalid page header", ErrInvalidWrite)
	}
	return nil
}

// MutableStoreFileLayout describes the allocator-excluded prefix of a store file.
type MutableStoreFileLayout struct {
	RootOffsets                   [superblockCopies]uint64
	MaterializationJournalOffsets [materializationJnlCount]uint64
	DataStart                     uint64
}

// MutableStoreLayout returns the fixed prefix layout for pageSize.
func MutableStoreLayout(pageSize uint32) (MutableStoreFileLayout, error) {
	if !validPhysicalPageSize(pageSize) {
		return MutableStoreFileLayout{}, fmt.Errorf("%w: invalid page size=%d", ErrInvalidWrite, pageSize)
	}
	quantum := uint64(pageSize)
	journalStart := uint64(superblockCopies) * quantum
	journalEnd := journalStart + uint64(materializationJnlCount*MaterializationJnlSize)
	dataStart := (journalEnd + quantum - 1) &^ (quantum - 1)
	return MutableStoreFileLayout{
		RootOffsets: [superblockCopies]uint64{0, quantum},
		MaterializationJournalOffsets: [materializationJnlCount]uint64{
			journalStart,
			journalStart + MaterializationJnlSize,
		},
		DataStart: dataStart,
	}, nil
}

// InitPage clears dst, writes header, and returns the payload window.
func InitPage(dst []byte, header PageHeader) ([]byte, error) {
	if err := header.validate(); err != nil {
		return nil, err
	}
	if uint64(len(dst)) < uint64(header.PageSize) {
		return nil, fmt.Errorf("%w: page buffer has %d bytes, need %d", ErrInvalidWrite, len(dst), header.PageSize)
	}
	page := dst[:int(header.PageSize)]
	clear(page)
	copy(page[0:8], pageMagic)
	binary.LittleEndian.PutUint16(page[8:10], pageVersion)
	binary.LittleEndian.PutUint16(page[10:12], PageHeaderSize)
	page[12] = byte(header.Kind)
	binary.LittleEndian.PutUint32(page[16:20], header.PageSize)
	binary.LittleEndian.PutUint32(page[20:24], header.PayloadLength)
	binary.LittleEndian.PutUint64(page[24:32], header.Generation)
	binary.LittleEndian.PutUint64(page[32:40], header.LogicalID)
	copy(page[40:56], header.StoreID[:])
	end := PageHeaderSize + int(header.PayloadLength)
	return page[PageHeaderSize:end:end], nil
}

func decodePageHeader(src []byte) (PageHeader, bool) {
	if len(src) < PageHeaderSize || string(src[0:8]) != pageMagic ||
		binary.LittleEndian.Uint16(src[8:10]) != pageVersion ||
		binary.LittleEndian.Uint16(src[10:12]) != PageHeaderSize {
		return PageHeader{}, false
	}
	var h PageHeader
	h.Kind = PageKind(src[12])
	h.PageSize = binary.LittleEndian.Uint32(src[16:20])
	h.PayloadLength = binary.LittleEndian.Uint32(src[20:24])
	h.Generation = binary.LittleEndian.Uint64(src[24:32])
	h.LogicalID = binary.LittleEndian.Uint64(src[32:40])
	copy(h.StoreID[:], src[40:56])
	if h.validate() != nil {
		return PageHeader{}, false
	}
	return h, true
}

func sealInitializedPage(page []byte) (uint32, error) {
	header, ok := decodePageHeader(page)
	if !ok || uint64(len(page)) < uint64(header.PageSize) {
		return 0, fmt.Errorf("%w: invalid page header", ErrInvalidWrite)
	}
	page = page[:int(header.PageSize)]
	if !pageReservedZero(page) {
		return 0, fmt.Errorf("%w: non-zero page reserved bytes", ErrInvalidWrite)
	}
	trailer := len(page) - PageTrailerSize
	sum := crc32c.Checksum(page[:trailer])
	binary.LittleEndian.PutUint32(page[trailer:trailer+4], sum)
	binary.LittleEndian.PutUint32(page[trailer+4:trailer+8], ^sum)
	return sum, nil
}

// OpenPage verifies and decodes a sealed page, returning its payload view.
func OpenPage(src []byte) (PageHeader, []byte, error) {
	header, ok := decodePageHeader(src)
	if !ok || uint64(len(src)) < uint64(header.PageSize) {
		return PageHeader{}, nil, fmt.Errorf("%w: header", ErrPageCorrupt)
	}
	page := src[:int(header.PageSize)]
	trailer := len(page) - PageTrailerSize
	got := binary.LittleEndian.Uint32(page[trailer : trailer+4])
	inv := binary.LittleEndian.Uint32(page[trailer+4 : trailer+8])
	if got != ^inv || got != crc32c.Checksum(page[:trailer]) {
		return PageHeader{}, nil, fmt.Errorf("%w: checksum", ErrPageCorrupt)
	}
	if !pageReservedZero(page) {
		return PageHeader{}, nil, fmt.Errorf("%w: reserved bytes", ErrPageCorrupt)
	}
	payloadEnd := PageHeaderSize + int(header.PayloadLength)
	return header, page[PageHeaderSize:payloadEnd:payloadEnd], nil
}

func pageReservedZero(page []byte) bool {
	return page[13]|page[14]|page[15] == 0 && binary.LittleEndian.Uint64(page[56:PageHeaderSize]) == 0
}

func encodePageRef(dst []byte, ref PageRef) {
	binary.LittleEndian.PutUint64(dst[0:8], ref.Offset)
	binary.LittleEndian.PutUint64(dst[8:16], ref.LogicalID)
	binary.LittleEndian.PutUint64(dst[16:24], ref.Generation)
	binary.LittleEndian.PutUint32(dst[24:28], ref.Length)
	dst[28] = byte(ref.Kind)
	clear(dst[29:32])
}

func decodePageRef(src []byte) PageRef {
	return PageRef{
		Offset:     binary.LittleEndian.Uint64(src[0:8]),
		LogicalID:  binary.LittleEndian.Uint64(src[8:16]),
		Generation: binary.LittleEndian.Uint64(src[16:24]),
		Length:     binary.LittleEndian.Uint32(src[24:28]),
		Kind:       PageKind(src[28]),
	}
}

func pageRefReservedZero(src []byte) bool { return allZero(src[29:PageRefSize]) }

func validPhysicalPageSize(pageSize uint32) bool {
	return pageSize >= physicalPageQuantum && pageSize <= MaxPhysicalPageSize && pageSize&(pageSize-1) == 0
}

func allZero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}
