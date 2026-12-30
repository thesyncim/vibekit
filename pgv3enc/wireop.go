package pgv3enc

import (
	"errors"

	"github.com/thesyncim/vibekit/pgproto"
)

// WireOp identifies a resolved PostgreSQL column type and wire format
// operation. Resolving a column once per result lets encoders dispatch each
// cell with a single branch.
type WireOp uint8

const (
	OpUnknown WireOp = iota
	// OpString emits a string cell's bytes verbatim in both text and binary formats.
	OpString
	// OpBPChar emits blank-padded CHAR(n) text format.
	OpBPChar
	OpJSON
	OpJSONBBinary
	OpInt2
	OpInt2Binary
	OpInt4
	OpInt4Binary
	OpInt8
	OpInt8Binary
	OpFloat8
	OpFloat8Binary
	OpBool
	OpBoolBinary
	OpNumeric
	OpNumericBinary
	OpBytea
	OpByteaBinary
	OpTimestamp
	OpTimestampTZ
	OpTimestampBinary
	OpTimestampTZBinary
	OpDateBinary
	OpTimeBinary
	OpTimeTZBinary
	OpIntervalBinary
	OpUUIDBinary
	OpArray
)

// PostgreSQL wire protocol constants shared by row and parameter encoders.
const (
	MaxDataRowBytes  = pgproto.MaxDataRowBytes
	MaxResultColumns = pgproto.MaxResultColumns
	MsgDataRow       = pgproto.MsgDataRow
	FormatText       = pgproto.FormatText
	FormatBinary     = pgproto.FormatBinary

	// EncodeSlack is the spare capacity kept free for a fixed-width value or
	// decimal number including its 4-byte length prefix.
	EncodeSlack = 32

	// PGEpochUnix is 2000-01-01 00:00:00 UTC in Unix seconds (PostgreSQL's
	// binary date/timestamp epoch).
	PGEpochUnix int64 = 946684800
	// PGEpochDays is 2000-01-01 in days since the Unix epoch (1970-01-01).
	PGEpochDays int64 = 10957
)

// PostgreSQL type OIDs used by WireOpFor beyond pgproto's common set.
const (
	OIDBytea   = 17
	OIDName    = 19
	OIDFloat8  = 701
	OIDBPChar  = 1042
	OIDVarchar = 1043
)

var (
	// ErrRowTooLarge reports an encoded field that would exceed the PostgreSQL
	// DataRow message size bound.
	ErrRowTooLarge = errors.New("pgv3enc: result row exceeds PostgreSQL message bound")
	// ErrCellNotBinary reports a value that cannot be represented in the
	// requested PostgreSQL binary wire format.
	ErrCellNotBinary = errors.New("pgv3enc: invalid value for binary wire format")
)

// wireOps caches WireOpFor for scalar OIDs through pgproto.OIDJSONB.
var wireOps = func() (ops [2][pgproto.OIDJSONB + 1]WireOp) {
	for oid := range ops[FormatText] {
		ops[FormatText][oid] = WireOpFor(int32(oid), FormatText)
		ops[FormatBinary][oid] = WireOpFor(int32(oid), FormatBinary)
	}
	return ops
}()

// WireOpFor resolves a PostgreSQL type OID and wire format code (FormatText or
// FormatBinary) to its WireOp. Unknown OIDs return OpUnknown.
func WireOpFor(oid int32, format int16) WireOp {
	text, bin := OpUnknown, OpUnknown
	switch oid {
	case pgproto.OIDText, OIDVarchar, OIDName, OIDBPChar:
		text, bin = OpString, OpString
	case pgproto.OIDJSON:
		text, bin = OpJSON, OpJSON // json_send emits text
	case pgproto.OIDJSONB:
		text, bin = OpJSON, OpJSONBBinary
	case pgproto.OIDInt2:
		text, bin = OpInt2, OpInt2Binary
	case pgproto.OIDInt4:
		text, bin = OpInt4, OpInt4Binary
	case pgproto.OIDInt8:
		text, bin = OpInt8, OpInt8Binary
	case OIDFloat8:
		text, bin = OpFloat8, OpFloat8Binary
	case pgproto.OIDBool:
		text, bin = OpBool, OpBoolBinary
	case pgproto.OIDNumeric:
		text, bin = OpNumeric, OpNumericBinary
	case OIDBytea:
		text, bin = OpBytea, OpByteaBinary
	case pgproto.OIDTimestamp:
		text, bin = OpTimestamp, OpTimestampBinary
	case pgproto.OIDTimestamptz:
		text, bin = OpTimestampTZ, OpTimestampTZBinary
	case pgproto.OIDDate:
		text, bin = OpString, OpDateBinary
	case pgproto.OIDTime:
		text, bin = OpString, OpTimeBinary
	case pgproto.OIDTimetz:
		text, bin = OpString, OpTimeTZBinary
	case pgproto.OIDInterval:
		text, bin = OpString, OpIntervalBinary
	case pgproto.OIDUUID:
		text, bin = OpString, OpUUIDBinary
	}
	if format == FormatBinary {
		return bin
	}
	return text
}

// FastWireOp looks up the WireOp for oid and format (masked with &1) in a
// precomputed table for scalar OIDs up to pgproto.OIDJSONB.
func FastWireOp(oid int32, format int16) WireOp {
	if uint32(oid) < uint32(len(wireOps[0])) {
		return wireOps[format&1][oid]
	}
	return OpUnknown
}

// FormatFor returns the PostgreSQL format code for column or parameter index.
func FormatFor(codes []int16, index int) int16 {
	return pgproto.FormatFor(codes, index)
}
