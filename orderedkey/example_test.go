package orderedkey_test

import (
	"bytes"
	"fmt"

	"github.com/thesyncim/vibekit/orderedkey"
)

func ExampleAppendNumber() {
	a, _ := orderedkey.AppendNumber(nil, []byte("-10"), orderedkey.Ascending)
	b, _ := orderedkey.AppendNumber(nil, []byte("2"), orderedkey.Ascending)
	c, _ := orderedkey.AppendNumber(nil, []byte("10.0"), orderedkey.Ascending)
	d, _ := orderedkey.AppendNumber(nil, []byte("1e1"), orderedkey.Ascending)
	fmt.Println(bytes.Compare(a, b) < 0, bytes.Compare(b, c) < 0, bytes.Equal(c, d))
	// Output:
	// true true true
}

func ExampleDecodeComponent() {
	key, _ := orderedkey.AppendString(nil, []byte("hello"), orderedkey.Ascending)
	comp, buf, next, err := orderedkey.DecodeComponent(nil, key, 0)
	fmt.Println(err, comp.Kind == orderedkey.KindString, string(buf[comp.PayloadStart:comp.PayloadEnd]), next == len(key))
	// Output:
	// <nil> true hello true
}
