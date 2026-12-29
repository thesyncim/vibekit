package iouring_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/iouring"
)

func ExampleValidateWrite() {
	end, err := iouring.ValidateWrite(4, 4096, iouring.Write{
		Offset: 4096,
		Length: 512,
		Buffer: 1,
	})
	fmt.Println(end, err == nil)
	// Output:
	// 4608 true
}
