package pageio_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/pageio"
)

func ExampleWriteBuffer() {
	wb := pageio.NewWriteBuffer(16, 8)
	wb.Append([]byte("hello"))
	dst := wb.Reserve(3)
	copy(dst, "!!!")
	wb.Advance(3)
	fmt.Printf("%q len=%d cap=%d\n", wb.Bytes(), wb.Len(), wb.Cap())
	wb.Reset()
	fmt.Printf("after reset len=%d cap=%d\n", wb.Len(), wb.Cap())
	// Output:
	// "hello!!!" len=8 cap=16
	// after reset len=0 cap=16
}

func ExampleParseWALSyncMethod() {
	for _, s := range []string{"fsync", "fdatasync", "fsync_writethrough"} {
		m, err := pageio.ParseWALSyncMethod(s)
		fmt.Println(m, err == nil)
	}
	// Output:
	// fsync true
	// fdatasync true
	// fsync_writethrough true
}
