package saslprep_test

import (
	"errors"
	"fmt"

	"github.com/thesyncim/vibekit/saslprep"
)

func ExampleNormalize() {
	for _, in := range []string{"user", "USER", "I\u00ADX", "\u2168", "caf\u0065\u0301"} {
		out, err := saslprep.Normalize(in)
		fmt.Printf("%q -> %q (err=%v)\n", in, out, err)
	}
	_, err := saslprep.Normalize("\u0007")
	fmt.Println("prohibited:", errors.Is(err, saslprep.ErrProhibited))
	_, err = saslprep.Normalize("\u0627\u0031")
	fmt.Println("invalid bidi:", errors.Is(err, saslprep.ErrInvalidBidi))
	// Output:
	// "user" -> "user" (err=<nil>)
	// "USER" -> "USER" (err=<nil>)
	// "I\u00adX" -> "IX" (err=<nil>)
	// "Ⅸ" -> "IX" (err=<nil>)
	// "café" -> "café" (err=<nil>)
	// prohibited: true
	// invalid bidi: true
}
