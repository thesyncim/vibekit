package txnmarker

import "os"

// Exported geometry and header-flag constants matching the on-disk txn.vtm
// layout.
const (
	TxnMarkerHeaderSlots          = txnMarkerHeaderSlots
	TxnMarkerRegionStart          = txnMarkerRegionStart
	TxnMarkerFlagSealedCapacity   = txnMarkerFlagSealedCapacity
	TxnMarkerFlagPortableCapacity = txnMarkerFlagPortableCapacity
)

// ErrTxnMarkerTruncatableTail distinguishes damage consistent with an
// interrupted tail write from authenticated semantic corruption.
var ErrTxnMarkerTruncatableTail = errTxnMarkerTruncatableTail

// Record is one decoded decision-log record.
type Record = txnMarkerRecord

// CheckedDecisionPaddedSize returns the sector-aligned byte length of a
// decision record holding targetCount participant references.
func CheckedDecisionPaddedSize(targetCount int) (int, bool) {
	return checkedTxnDecisionPaddedSize(targetCount)
}

// EncodeDecisionRecord writes a checksummed decision record into dst and
// returns its padded byte length.
func EncodeDecisionRecord(dst []byte, sequence, txnID uint64, targets []TxnTableRef) (int, error) {
	return encodeTxnDecisionRecord(dst, sequence, txnID, targets)
}

// EncodeRetirementRecord writes a checksummed retirement record into dst and
// returns its padded byte length.
func EncodeRetirementRecord(dst []byte, sequence uint64, storeID [16]byte) (int, error) {
	return encodeTxnRetirementRecord(dst, sequence, storeID)
}

// DecodeRecord decodes one decision-log record from src at expectedSequence.
func DecodeRecord(src []byte, expectedSequence uint64) (Record, int, error) {
	return decodeTxnMarkerRecord(src, expectedSequence)
}

// DecodeRecordInto decodes one decision-log record from src at
// expectedSequence, reusing scratch for decision participant references when
// large enough.
func DecodeRecordInto(src []byte, expectedSequence uint64, scratch []TxnTableRef) (Record, int, error) {
	return decodeTxnMarkerInto(src, expectedSequence, scratch)
}

// File returns the underlying marker file descriptor. Callers must not close
// or mutate the file offset outside TxnMarker.
func (m *TxnMarker) File() *os.File {
	if m == nil {
		return nil
	}
	return m.file
}

// HasBufferedWrites reports whether buffered record bytes have not yet been
// flushed to the underlying file.
func (m *TxnMarker) HasBufferedWrites() bool {
	return m != nil && len(m.writeBuf) != 0
}

// RegionOffset returns the absolute byte offset immediately past the last
// appended record (TxnMarkerRegionStart + Cursor). Returns 0 for a nil receiver.
func (m *TxnMarker) RegionOffset() uint64 {
	if m == nil {
		return 0
	}
	return uint64(txnMarkerRegionStart) + m.cursor
}

// SetStrictAllocationDataSync replaces the durability sync hook used between
// strict physical allocation proof and the post-sync EOF check. It returns a
// function that restores the previous hook. Tests must not call it concurrently
// with open/create operations that rely on a different hook.
func SetStrictAllocationDataSync(fn func(*os.File) error) (restore func()) {
	prev := strictAllocationDataSync
	if fn == nil {
		strictAllocationDataSync = dataSync
	} else {
		strictAllocationDataSync = fn
	}
	return func() {
		strictAllocationDataSync = prev
	}
}
