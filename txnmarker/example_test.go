package txnmarker_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/txnmarker"
)

func ExampleEncodeTxnMarkerHeader() {
	var id [16]byte
	id[0] = 1
	hdr := txnmarker.TxnMarkerHeader{
		Format:       txnmarker.TxnMarkerFormat,
		MarkerID:     id,
		Epoch:        1,
		Capacity:     64 << 10,
		RecycleCount: 1,
	}
	buf, err := txnmarker.EncodeTxnMarkerHeader(make([]byte, txnmarker.TxnMarkerHeaderSize), hdr)
	if err != nil {
		panic(err)
	}
	decoded, err := txnmarker.DecodeTxnMarkerHeader(buf)
	if err != nil {
		panic(err)
	}
	fmt.Printf("epoch=%d capacity=%d\n", decoded.Epoch, decoded.Capacity)
	// Output:
	// epoch=1 capacity=65536
}
