package histcheck

import (
	"math"
	"strconv"
)

// Timestamp is a pointer-free Hybrid Logical Clock timestamp value matching
// the {WallTime, Logical} layout so callers can convert directly without
// coupling histcheck to a specific clock implementation.
type Timestamp struct {
	WallTime int64
	Logical  int32
}

// Compare returns -1 if t < other, 0 if t == other, and +1 if t > other.
func (t Timestamp) Compare(other Timestamp) int {
	if t.WallTime < other.WallTime {
		return -1
	}
	if t.WallTime > other.WallTime {
		return 1
	}
	if t.Logical < other.Logical {
		return -1
	}
	if t.Logical > other.Logical {
		return 1
	}
	return 0
}

// Less reports whether t is strictly less than other.
func (t Timestamp) Less(other Timestamp) bool {
	return t.WallTime < other.WallTime || (t.WallTime == other.WallTime && t.Logical < other.Logical)
}

// LessEq reports whether t is less than or equal to other.
func (t Timestamp) LessEq(other Timestamp) bool {
	return t.WallTime < other.WallTime || (t.WallTime == other.WallTime && t.Logical <= other.Logical)
}

// Equal reports whether t and other have identical WallTime and Logical components.
func (t Timestamp) Equal(other Timestamp) bool {
	return t.WallTime == other.WallTime && t.Logical == other.Logical
}

// IsEmpty reports whether t is the zero Timestamp.
func (t Timestamp) IsEmpty() bool {
	return t.WallTime == 0 && t.Logical == 0
}

// Next returns the smallest Timestamp strictly greater than t, saturating at
// {math.MaxInt64, math.MaxInt32}.
func (t Timestamp) Next() Timestamp {
	if t.Logical < math.MaxInt32 {
		return Timestamp{WallTime: t.WallTime, Logical: t.Logical + 1}
	}
	if t.WallTime < math.MaxInt64 {
		return Timestamp{WallTime: t.WallTime + 1, Logical: 0}
	}
	return Timestamp{WallTime: math.MaxInt64, Logical: math.MaxInt32}
}

// Prev returns the largest Timestamp strictly less than t within the HLC domain.
// The zero Timestamp saturates at zero, and {math.MinInt64, math.MinInt32} saturates at itself.
func (t Timestamp) Prev() Timestamp {
	if t.WallTime == 0 && t.Logical == 0 {
		return Timestamp{}
	}
	if t.Logical > 0 {
		return Timestamp{WallTime: t.WallTime, Logical: t.Logical - 1}
	}
	if t.Logical == 0 {
		if t.WallTime > math.MinInt64 {
			return Timestamp{WallTime: t.WallTime - 1, Logical: math.MaxInt32}
		}
		return Timestamp{WallTime: math.MinInt64, Logical: 0}
	}
	if t.Logical > math.MinInt32 {
		return Timestamp{WallTime: t.WallTime, Logical: t.Logical - 1}
	}
	if t.WallTime > math.MinInt64 {
		return Timestamp{WallTime: t.WallTime - 1, Logical: math.MaxInt32}
	}
	return Timestamp{WallTime: math.MinInt64, Logical: math.MinInt32}
}

// String returns a human-readable "wall,logical" representation of t.
func (t Timestamp) String() string {
	var buf [32]byte
	b := strconv.AppendInt(buf[:0], t.WallTime, 10)
	b = append(b, ',')
	b = strconv.AppendInt(b, int64(t.Logical), 10)
	return string(b)
}
