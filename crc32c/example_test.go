package crc32c_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/crc32c"
)

func ExampleChecksum() {
	full := crc32c.Checksum([]byte("123456789"))
	inc := crc32c.Update(0, []byte("1234"))
	inc = crc32c.Update(inc, []byte("56789"))
	fmt.Printf("0x%08x %v\n", full, full == inc)
	// Output:
	// 0xe3069283 true
}
