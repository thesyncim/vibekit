// Package pgcopy provides PostgreSQL COPY statement parsing, COPY BINARY
// framing and primitive decoders, SWAR TEXT/CSV scanners, direct epoch-2000
// date/timestamp formatters, and a zero-allocation columnar staging decoder.
//
// It reuses github.com/thesyncim/vibekit/{fastconv,pgproto,pgscan,textscan}
// with zero cgo, zero unsafe, and zero external dependencies.
package pgcopy

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"

	"github.com/thesyncim/vibekit/pgproto"
)

// PostgreSQL COPY FORMAT BINARY framing constants.
const (
	BinarySignature    = "PGCOPY\n\xff\r\n\x00"
	BinaryHeaderLen    = 11 + 4 + 4
	BinaryJSONBVersion = 1
)

// BinaryKind selects the PostgreSQL binary COPY wire encoding for one column.
type BinaryKind uint8

const (
	BinText BinaryKind = iota
	BinInt2
	BinInt4
	BinInt8
	BinFloat4
	BinFloat8
	BinFloatAny
	BinBool
	BinBytea
	BinUUID
	BinDate
	BinTimestamp
	BinTimestamptz
	BinJSON
	BinJSONB
)

// AppendBinaryHeader appends the 19-byte PGCOPY binary header (flags=0, extLen=0).
func AppendBinaryHeader(dst []byte) []byte {
	dst = append(dst, BinarySignature...)
	return append(dst, 0, 0, 0, 0, 0, 0, 0, 0)
}

// AppendBinaryTrailer appends the 2-byte PGCOPY end-of-data trailer (int16(-1)).
func AppendBinaryTrailer(dst []byte) []byte {
	return append(dst, 0xff, 0xff)
}

// ValidateBinaryHeader checks signature, flags, and extension length once at
// least BinaryHeaderLen bytes are available.
func ValidateBinaryHeader(buf []byte) (ready bool, err error) {
	if len(buf) < BinaryHeaderLen {
		return false, nil
	}
	if string(buf[:11]) != BinarySignature {
		return false, pgproto.NewError(pgproto.SQLStateBadCopyFileFormat, "COPY file signature not recognized")
	}
	if flags := binary.BigEndian.Uint32(buf[11:15]); flags != 0 {
		return false, pgproto.NewError(pgproto.SQLStateFeatureNotSupported,
			fmt.Sprintf("unsupported COPY binary flags 0x%x", flags))
	}
	if extLen := binary.BigEndian.Uint32(buf[15:19]); extLen != 0 {
		return false, pgproto.NewError(pgproto.SQLStateFeatureNotSupported,
			fmt.Sprintf("unsupported COPY binary header extension length %d", extLen))
	}
	return true, nil
}

// ConsumeBinaryHeader advances past the 19-byte PGCOPY header across chunked reads.
func ConsumeBinaryHeader(buf []byte, usingPending bool, pending *[]byte, headerDone *bool) (off int, ready bool, err error) {
	if *headerDone {
		return 0, true, nil
	}
	ready, err = ValidateBinaryHeader(buf)
	if err != nil {
		return 0, false, err
	}
	if !ready {
		if !usingPending {
			*pending = append((*pending)[:0], buf...)
		}
		return 0, false, nil
	}
	*headerDone = true
	return BinaryHeaderLen, true, nil
}

// ParseBinaryTrailer verifies that a binary COPY stream consumed its header,
// saw the -1 trailer, and has no trailing partial tuple bytes.
func ParseBinaryTrailer(buf []byte, headerDone, eofTrailer bool) error {
	if !headerDone {
		return pgproto.NewError(pgproto.SQLStateBadCopyFileFormat, "unexpected EOF in COPY binary header")
	}
	if !eofTrailer {
		return pgproto.NewError(pgproto.SQLStateBadCopyFileFormat, "unexpected EOF in COPY binary data (missing end-of-data trailer)")
	}
	if len(buf) != 0 {
		return pgproto.NewError(pgproto.SQLStateBadCopyFileFormat, "truncated tuple in COPY binary data")
	}
	return nil
}

func badBinaryLen(name string, got, want int) error {
	return pgproto.NewError(pgproto.SQLStateBadCopyFileFormat,
		fmt.Sprintf("incorrect binary data format for %s: got %d bytes, want %d", name, got, want))
}

// DecodeBinaryInt decodes a big-endian binary smallint, integer, or bigint field.
func DecodeBinaryInt(raw []byte, kind BinaryKind) (int64, error) {
	switch kind {
	case BinInt2:
		if len(raw) != 2 {
			return 0, badBinaryLen("smallint", len(raw), 2)
		}
		return int64(int16(binary.BigEndian.Uint16(raw))), nil
	case BinInt4:
		if len(raw) != 4 {
			return 0, badBinaryLen("integer", len(raw), 4)
		}
		return int64(int32(binary.BigEndian.Uint32(raw))), nil
	default:
		if len(raw) != 8 {
			return 0, badBinaryLen("bigint", len(raw), 8)
		}
		return int64(binary.BigEndian.Uint64(raw)), nil
	}
}

// DecodeBinaryFloat decodes a big-endian IEEE-754 real or double precision field,
// rejecting NaN and Inf fail-closed.
func DecodeBinaryFloat(raw []byte, kind BinaryKind) (float64, error) {
	var v float64
	name := "float"
	switch kind {
	case BinFloat4:
		if len(raw) != 4 {
			return 0, badBinaryLen("real", len(raw), 4)
		}
		v, name = float64(math.Float32frombits(binary.BigEndian.Uint32(raw))), "real"
	case BinFloat8:
		if len(raw) != 8 {
			return 0, badBinaryLen("double precision", len(raw), 8)
		}
		v, name = math.Float64frombits(binary.BigEndian.Uint64(raw)), "double precision"
	default:
		switch len(raw) {
		case 4:
			v = float64(math.Float32frombits(binary.BigEndian.Uint32(raw)))
		case 8:
			v = math.Float64frombits(binary.BigEndian.Uint64(raw))
		default:
			return 0, pgproto.NewError(pgproto.SQLStateBadCopyFileFormat,
				fmt.Sprintf("incorrect binary data format for float: got %d bytes, want 4 or 8", len(raw)))
		}
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, pgproto.NewError(pgproto.SQLStateNumericValueOutOfRange, "non-finite "+name+" value is not supported")
	}
	return v, nil
}

// DecodeBinaryBool decodes a 1-byte PostgreSQL binary boolean field (0 or 1).
func DecodeBinaryBool(raw []byte) (bool, error) {
	if len(raw) != 1 || raw[0] > 1 {
		return false, pgproto.NewError(pgproto.SQLStateBadCopyFileFormat, "incorrect binary data format for boolean")
	}
	return raw[0] != 0, nil
}

func appendBinaryUUID(dst, raw []byte) ([]byte, error) {
	if len(raw) != 16 {
		return dst, badBinaryLen("uuid", len(raw), 16)
	}
	var buf [36]byte
	hex.Encode(buf[0:8], raw[0:4])
	buf[8] = '-'
	hex.Encode(buf[9:13], raw[4:6])
	buf[13] = '-'
	hex.Encode(buf[14:18], raw[6:8])
	buf[18] = '-'
	hex.Encode(buf[19:23], raw[8:10])
	buf[23] = '-'
	hex.Encode(buf[24:36], raw[10:16])
	return append(dst, buf[:]...), nil
}

// AppendBinaryBytes decodes one non-null byte/text-represented binary COPY
// field into dst, returning the appended slice and whether the payload is JSON.
// When validateJSON is nil, encoding/json.Valid is used for JSON/JSONB checks.
func AppendBinaryBytes(dst, raw []byte, kind BinaryKind, tsCache *TimestampCache, validateJSON func([]byte) bool) ([]byte, bool, error) {
	switch kind {
	case BinBytea:
		return hex.AppendEncode(append(dst, '\\', 'x'), raw), false, nil
	case BinUUID:
		out, err := appendBinaryUUID(dst, raw)
		return out, false, err
	case BinDate:
		out, err := AppendPGDateDaysDirect(dst, raw)
		return out, false, err
	case BinTimestamp, BinTimestamptz:
		out, err := AppendPGTimestampMicrosCached(dst, raw, kind == BinTimestamptz, tsCache)
		return out, false, err
	case BinJSON:
		valid := json.Valid
		if validateJSON != nil {
			valid = validateJSON
		}
		if !valid(raw) {
			return dst, false, pgproto.NewError(pgproto.SQLStateInvalidTextRepresentation, "invalid input syntax for type json")
		}
		return append(dst, raw...), true, nil
	case BinJSONB:
		if len(raw) < 1 || raw[0] != BinaryJSONBVersion {
			return dst, false, pgproto.NewError(pgproto.SQLStateBadCopyFileFormat, "unsupported jsonb version number in COPY binary data")
		}
		payload := raw[1:]
		valid := json.Valid
		if validateJSON != nil {
			valid = validateJSON
		}
		if !valid(payload) {
			return dst, false, pgproto.NewError(pgproto.SQLStateInvalidTextRepresentation, "invalid input syntax for type jsonb")
		}
		return append(dst, payload...), true, nil
	default:
		return append(dst, raw...), false, nil
	}
}
