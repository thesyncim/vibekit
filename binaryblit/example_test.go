package binaryblit_test

import (
	"encoding/binary"
	"fmt"

	"github.com/thesyncim/vibekit/binaryblit"
)

func ExampleDataRowsInto() {
	cols := []binaryblit.Column{
		{Kind: binaryblit.Int32, Int32: []int32{42, -7}},
		{Kind: binaryblit.Text, TextData: []byte("hibye"), TextOffsets: []uint32{0, 2, 5}},
	}
	wire, err := binaryblit.DataRowsInto(nil, cols, 2)
	if err != nil {
		panic(err)
	}
	firstLen := binary.BigEndian.Uint32(wire[1:5])
	fmt.Printf("tag=%c firstLen=%d totalBytes=%d\n", wire[0], firstLen, len(wire))
	// Output:
	// tag=D firstLen=20 totalBytes=43
}
