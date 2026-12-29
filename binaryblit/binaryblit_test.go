package binaryblit

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strconv"
	"testing"
)

func appendTextDataRowsRef(dst []byte, cols []Column, nRows int) ([]byte, error) {
	width := len(cols)
	var uuidHex [36]byte
	uuidHex[8], uuidHex[13], uuidHex[18], uuidHex[23] = '-', '-', '-', '-'
	for r := range nRows {
		start := len(dst)
		dst = append(dst, msgDataRow, 0, 0, 0, 0, byte(width>>8), byte(width))
		for c := range cols {
			col := &cols[c]
			if isNullAt(col.Nulls, r) {
				dst = append(dst, 0xff, 0xff, 0xff, 0xff)
				continue
			}
			at := len(dst)
			dst = append(dst, 0, 0, 0, 0)
			switch col.Kind {
			case Int32:
				var v int32
				if col.Raw != nil {
					v = int32(binary.LittleEndian.Uint32(col.Raw[r*4:]))
				} else {
					v = col.Int32[r]
				}
				dst = strconv.AppendInt(dst, int64(v), 10)
			case Int64:
				var v int64
				if col.Raw != nil {
					v = int64(binary.LittleEndian.Uint64(col.Raw[r*8:]))
				} else {
					v = col.Int64[r]
				}
				dst = strconv.AppendInt(dst, v, 10)
			case Float64:
				var v float64
				if col.Raw != nil {
					v = math.Float64frombits(binary.LittleEndian.Uint64(col.Raw[r*8:]))
				} else {
					v = col.Float64[r]
				}
				dst = strconv.AppendFloat(dst, v, 'g', -1, 64)
			case UUID:
				u := col.UUIDData[r*16 : r*16+16]
				hex.Encode(uuidHex[0:8], u[0:4])
				hex.Encode(uuidHex[9:13], u[4:6])
				hex.Encode(uuidHex[14:18], u[6:8])
				hex.Encode(uuidHex[19:23], u[8:10])
				hex.Encode(uuidHex[24:36], u[10:16])
				dst = append(dst, uuidHex[:]...)
			case Text:
				lo, hi := col.TextOffsets[r], col.TextOffsets[r+1]
				dst = append(dst, col.TextData[lo:hi]...)
			}
			binary.BigEndian.PutUint32(dst[at:at+4], uint32(len(dst)-at-4))
		}
		binary.BigEndian.PutUint32(dst[start+1:start+5], uint32(len(dst)-start-1))
	}
	return dst, nil
}

func buildBlitTestDataset(n int, withNulls bool) ([]Column, []Column) {
	i32 := make([]int32, n)
	i32Raw := make([]byte, n*4)
	i64 := make([]int64, n)
	i64Raw := make([]byte, n*8)
	f64 := make([]float64, n)
	f64Raw := make([]byte, n*8)
	uuids := make([]byte, n*16)
	var textData []byte
	textOffsets := make([]uint32, n+1)
	var nulls []byte
	if withNulls {
		nulls = make([]byte, (n+7)>>3)
	}

	specialFloats := []float64{
		0,
		math.Copysign(0, -1),
		math.NaN(),
		math.Inf(1),
		math.Inf(-1),
		math.SmallestNonzeroFloat64,
		-12345.6789012345,
		3.141592653589793,
	}

	for r := range n {
		switch r {
		case 0:
			i32[r] = math.MinInt32
			i64[r] = math.MinInt64
		case 1:
			i32[r] = math.MaxInt32
			i64[r] = math.MaxInt64
		case 2:
			i32[r] = -42
			i64[r] = -9876543210123
		default:
			i32[r] = int32(r*37 - 500)
			i64[r] = int64(r)*1_000_003 - 500_000
		}
		binary.LittleEndian.PutUint32(i32Raw[r*4:], uint32(i32[r]))
		binary.LittleEndian.PutUint64(i64Raw[r*8:], uint64(i64[r]))
		fv := specialFloats[r%len(specialFloats)]
		f64[r] = fv
		binary.LittleEndian.PutUint64(f64Raw[r*8:], math.Float64bits(fv))
		for k := range 16 {
			uuids[r*16+k] = byte(r*17 + k)
		}
		textOffsets[r] = uint32(len(textData))
		switch r % 5 {
		case 0:
		case 1:
			textData = append(textData, "café-naïve"...)
		default:
			textData = append(textData, fmt.Sprintf("row-%04d-payload", r)...)
		}
		if withNulls && (r == 0 || r == 5 || r == n-1 || r%7 == 0) {
			nulls[r>>3] |= 1 << (uint(r) & 7)
		}
	}
	textOffsets[n] = uint32(len(textData))

	typedCols := []Column{
		{Kind: Int32, Int32: i32, Nulls: nulls},
		{Kind: Int64, Int64: i64, Nulls: nulls},
		{Kind: Float64, Float64: f64, Nulls: nulls},
		{Kind: UUID, UUIDData: uuids, Nulls: nulls},
		{Kind: Text, TextData: textData, TextOffsets: textOffsets, Nulls: nulls},
	}
	rawCols := []Column{
		{Kind: Int32, Raw: i32Raw, Nulls: nulls},
		{Kind: Int64, Raw: i64Raw, Nulls: nulls},
		{Kind: Float64, Raw: f64Raw, Nulls: nulls},
		{Kind: UUID, UUIDData: uuids, Nulls: nulls},
		{Kind: Text, TextData: textData, TextOffsets: textOffsets, Nulls: nulls},
	}
	return typedCols, rawCols
}

func refEncodeBinaryDataRows(t *testing.T, cols []Column, nRows int) []byte {
	t.Helper()
	var want []byte
	for r := range nRows {
		start := len(want)
		want = append(want, msgDataRow, 0, 0, 0, 0, byte(len(cols)>>8), byte(len(cols)))
		for c := range cols {
			col := &cols[c]
			if isNullAt(col.Nulls, r) {
				want = append(want, 0xff, 0xff, 0xff, 0xff)
				continue
			}
			switch col.Kind {
			case Int32:
				var v uint32
				if col.Raw != nil {
					v = binary.LittleEndian.Uint32(col.Raw[r*4:])
				} else {
					v = uint32(col.Int32[r])
				}
				want = binary.BigEndian.AppendUint32(want, 4)
				want = binary.BigEndian.AppendUint32(want, v)
			case Int64:
				var v uint64
				if col.Raw != nil {
					v = binary.LittleEndian.Uint64(col.Raw[r*8:])
				} else {
					v = uint64(col.Int64[r])
				}
				want = binary.BigEndian.AppendUint32(want, 8)
				want = binary.BigEndian.AppendUint64(want, v)
			case Float64:
				var v uint64
				if col.Raw != nil {
					v = binary.LittleEndian.Uint64(col.Raw[r*8:])
				} else {
					v = math.Float64bits(col.Float64[r])
				}
				want = binary.BigEndian.AppendUint32(want, 8)
				want = binary.BigEndian.AppendUint64(want, v)
			case UUID:
				want = binary.BigEndian.AppendUint32(want, 16)
				want = append(want, col.UUIDData[r*16:r*16+16]...)
			case Text:
				lo, hi := col.TextOffsets[r], col.TextOffsets[r+1]
				want = binary.BigEndian.AppendUint32(want, hi-lo)
				want = append(want, col.TextData[lo:hi]...)
			}
		}
		binary.BigEndian.PutUint32(want[start+1:start+5], uint32(len(want)-start-1))
	}
	return want
}

func TestBinaryBlitRoundTrip(t *testing.T) {
	for _, n := range []int{0, 1, 3, 7, 8, 9, 17, 64, 131} {
		for _, withNulls := range []bool{false, true} {
			typedCols, rawCols := buildBlitTestDataset(n, withNulls)
			want := refEncodeBinaryDataRows(t, typedCols, n)

			gotTyped, err := DataRowsInto(nil, typedCols, n)
			if err != nil {
				t.Fatalf("n=%d nulls=%v typed: %v", n, withNulls, err)
			}
			if !bytes.Equal(gotTyped, want) {
				t.Fatalf("n=%d nulls=%v typed mismatch", n, withNulls)
			}
			gotRaw, err := DataRowsInto(nil, rawCols, n)
			if err != nil {
				t.Fatalf("n=%d nulls=%v raw: %v", n, withNulls, err)
			}
			if !bytes.Equal(gotRaw, want) {
				t.Fatalf("n=%d nulls=%v raw mismatch", n, withNulls)
			}
			if !withNulls {
				// Fixed-width zero-NULL fast path + single-column fast path
				wantFixed := refEncodeBinaryDataRows(t, typedCols[:4], n)
				gotFixed, err := DataRowsInto(nil, typedCols[:4], n)
				if err != nil || !bytes.Equal(gotFixed, wantFixed) {
					t.Fatalf("n=%d fixed4 mismatch err=%v", n, err)
				}
				for _, idx := range []int{0, 1, 2} {
					wantSingle := refEncodeBinaryDataRows(t, rawCols[idx:idx+1], n)
					gotSingle, err := DataRowsInto(nil, rawCols[idx:idx+1], n)
					if err != nil || !bytes.Equal(gotSingle, wantSingle) {
						t.Fatalf("n=%d single raw col %d mismatch err=%v", n, idx, err)
					}
				}
			}
		}
	}
}

func TestBinaryBlitSIMDKernels(t *testing.T) {
	for _, count := range []int{0, 1, 2, 3, 4, 5, 7, 8, 9, 15, 16, 17, 63, 128, 257} {
		src32 := make([]byte, count*4)
		src64 := make([]byte, count*8)
		wantSwap32 := make([]byte, count*4)
		wantSwap64 := make([]byte, count*8)
		wantFrame32 := make([]byte, count*8)
		wantFrame64 := make([]byte, count*12)
		for i := range count {
			v32 := uint32(0x11223344 ^ (i * 0x01030507))
			v64 := uint64(0x0102030405060708 ^ (uint64(i) * 0x0101010102030507))
			binary.LittleEndian.PutUint32(src32[i*4:], v32)
			binary.BigEndian.PutUint32(wantSwap32[i*4:], v32)
			binary.BigEndian.PutUint32(wantFrame32[i*8:], 4)
			binary.BigEndian.PutUint32(wantFrame32[i*8+4:], v32)

			binary.LittleEndian.PutUint64(src64[i*8:], v64)
			binary.BigEndian.PutUint64(wantSwap64[i*8:], v64)
			binary.BigEndian.PutUint32(wantFrame64[i*12:], 8)
			binary.BigEndian.PutUint64(wantFrame64[i*12+4:], v64)
		}
		if got, err := SwapInt32LEToBEInto(nil, src32, count); err != nil || !bytes.Equal(got, wantSwap32) {
			t.Fatalf("count=%d SwapInt32 mismatch err=%v", count, err)
		}
		if got, err := SwapInt64LEToBEInto(nil, src64, count); err != nil || !bytes.Equal(got, wantSwap64) {
			t.Fatalf("count=%d SwapInt64 mismatch err=%v", count, err)
		}
		if got, err := FrameInt32LEInto(nil, src32, count); err != nil || !bytes.Equal(got, wantFrame32) {
			t.Fatalf("count=%d FrameInt32 mismatch err=%v", count, err)
		}
		if got, err := FrameInt64LEInto(nil, src64, count); err != nil || !bytes.Equal(got, wantFrame64) {
			t.Fatalf("count=%d FrameInt64 mismatch err=%v", count, err)
		}
	}
}

func TestBinaryBlitErrors(t *testing.T) {
	if _, err := DataRowsInto(nil, []Column{{Kind: 99}}, 1); !errors.Is(err, ErrInvalidKind) {
		t.Fatalf("want ErrInvalidKind, got %v", err)
	}
	if _, err := DataRowsInto(nil, []Column{{Kind: Int32, Int32: []int32{1}}}, 2); !errors.Is(err, ErrShortColumn) {
		t.Fatalf("want ErrShortColumn, got %v", err)
	}
	if _, err := DataRowsInto(nil, []Column{{Kind: Int32, Int32: []int32{1, 2, 3, 4, 5, 6, 7, 8, 9}, Nulls: []byte{0}}}, 9); !errors.Is(err, ErrShortNulls) {
		t.Fatalf("want ErrShortNulls, got %v", err)
	}
	if _, err := DataRowsInto(nil, []Column{{Kind: Text, TextData: []byte("abc"), TextOffsets: []uint32{0, 2, 1}}}, 2); !errors.Is(err, ErrInvalidOffsets) {
		t.Fatalf("want ErrInvalidOffsets (non-monotonic), got %v", err)
	}
	if _, err := DataRowsInto(nil, []Column{{Kind: Text, TextData: []byte("abc"), TextOffsets: []uint32{0, 4}}}, 1); !errors.Is(err, ErrInvalidOffsets) {
		t.Fatalf("want ErrInvalidOffsets (oob), got %v", err)
	}
	if _, err := DataRowsInto(nil, make([]Column, maxResultColumns+1), 1); !errors.Is(err, ErrTooManyColumns) {
		t.Fatalf("want ErrTooManyColumns, got %v", err)
	}
	if _, err := SwapInt32LEToBEInto(nil, []byte{1, 2, 3}, 1); !errors.Is(err, ErrShortColumn) {
		t.Fatalf("want ErrShortColumn for swap32, got %v", err)
	}
	if _, err := FrameInt64LEInto(nil, []byte{1, 2, 3, 4}, 1); !errors.Is(err, ErrShortColumn) {
		t.Fatalf("want ErrShortColumn for frame64, got %v", err)
	}
}

func TestBinaryBlitZeroAllocs(t *testing.T) {
	const n = 256
	typedCols, rawCols := buildBlitTestDataset(n, true)
	fixedTyped, fixedRaw := buildBlitTestDataset(n, false)
	dst := make([]byte, 0, 64<<10)

	check := func(name string, fn func()) {
		t.Helper()
		for range 3 {
			fn()
		}
		if a := testing.AllocsPerRun(50, fn); a != 0 {
			t.Fatalf("%s: got %.2f allocs/run, want 0", name, a)
		}
	}
	check("mixed_typed_nulls", func() {
		var err error
		if dst, err = DataRowsInto(dst[:0], typedCols, n); err != nil {
			t.Fatal(err)
		}
	})
	check("mixed_raw_nulls", func() {
		var err error
		if dst, err = DataRowsInto(dst[:0], rawCols, n); err != nil {
			t.Fatal(err)
		}
	})
	check("fixed_nonull", func() {
		var err error
		if dst, err = DataRowsInto(dst[:0], fixedTyped[:4], n); err != nil {
			t.Fatal(err)
		}
	})
	check("single_int32_raw", func() {
		var err error
		if dst, err = DataRowsInto(dst[:0], fixedRaw[0:1], n); err != nil {
			t.Fatal(err)
		}
	})
	check("swap_int32_simd", func() {
		var err error
		if dst, err = SwapInt32LEToBEInto(dst[:0], fixedRaw[0].Raw, n); err != nil {
			t.Fatal(err)
		}
	})
	check("swap_int64_simd", func() {
		var err error
		if dst, err = SwapInt64LEToBEInto(dst[:0], fixedRaw[1].Raw, n); err != nil {
			t.Fatal(err)
		}
	})
	check("frame_int32_simd", func() {
		var err error
		if dst, err = FrameInt32LEInto(dst[:0], fixedRaw[0].Raw, n); err != nil {
			t.Fatal(err)
		}
	})
	check("frame_int64_simd", func() {
		var err error
		if dst, err = FrameInt64LEInto(dst[:0], fixedRaw[1].Raw, n); err != nil {
			t.Fatal(err)
		}
	})
}

func BenchmarkBinaryBlit(b *testing.B) {
	const n = 1000
	fixedCols, rawCols := buildBlitTestDataset(n, false)
	mixedCols, _ := buildBlitTestDataset(n, true)
	dst := make([]byte, 0, 256<<10)

	b.Run("fixed_4col/binary_blit", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			var err error
			dst, err = DataRowsInto(dst[:0], fixedCols[:4], n)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("fixed_4col/text_strconv", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			var err error
			dst, err = appendTextDataRowsRef(dst[:0], fixedCols[:4], n)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("mixed_5col_nulls/binary_blit", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			var err error
			dst, err = DataRowsInto(dst[:0], mixedCols, n)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("swap_int32_1000", func(b *testing.B) {
		b.SetBytes(int64(n * 4))
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			var err error
			dst, err = SwapInt32LEToBEInto(dst[:0], rawCols[0].Raw, n)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("swap_int64_1000", func(b *testing.B) {
		b.SetBytes(int64(n * 8))
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			var err error
			dst, err = SwapInt64LEToBEInto(dst[:0], rawCols[1].Raw, n)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("frame_int32_1000", func(b *testing.B) {
		b.SetBytes(int64(n * 8))
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			var err error
			dst, err = FrameInt32LEInto(dst[:0], rawCols[0].Raw, n)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("frame_int64_1000", func(b *testing.B) {
		b.SetBytes(int64(n * 12))
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			var err error
			dst, err = FrameInt64LEInto(dst[:0], rawCols[1].Raw, n)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}
