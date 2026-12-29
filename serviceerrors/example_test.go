package serviceerrors_test

import (
	"errors"
	"fmt"

	"github.com/thesyncim/vibekit/serviceerrors"
)

func ExampleWithout() {
	errCanceled := errors.New("canceled")
	errDisk := errors.New("disk failure")
	joined := errors.Join(errCanceled, errDisk)
	fmt.Println(serviceerrors.Without(joined, errCanceled))
	fmt.Println(serviceerrors.Without(errCanceled, errCanceled))
	// Output:
	// disk failure
	// <nil>
}
