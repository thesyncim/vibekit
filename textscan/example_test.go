package textscan_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/textscan"
)

func ExampleFindJSONEscape() {
	fmt.Println(textscan.FindJSONEscape([]byte("plain")), textscan.FindJSONEscape([]byte(`he"llo`)))
	// Output:
	// -1 2
}

func ExampleFindEither() {
	fmt.Println(textscan.FindEither([]byte("a,b;c"), ',', ';'))
	// Output:
	// 1
}
