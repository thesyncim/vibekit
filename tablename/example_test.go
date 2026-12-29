package tablename_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/tablename"
)

func ExampleEncode() {
	filename, ok := tablename.Encode("users")
	decoded, decOK := tablename.Decode(filename)
	fmt.Println(ok, filename, decOK, decoded)
	// Output:
	// true c-7573657273.vjc true users
}
