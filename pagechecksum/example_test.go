package pagechecksum_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/crc32c"
	"github.com/thesyncim/vibekit/pagechecksum"
)

func ExampleChecksum() {
	data := make([]byte, 4096)
	for i := range data {
		data[i] = byte(i * 131)
	}
	fmt.Println(pagechecksum.Checksum(data) == crc32c.Checksum(data))
	// Output:
	// true
}
