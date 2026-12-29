package settings_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/settings"
)

func ExampleLookup() {
	s, ok := settings.Lookup("Work_Mem")
	if !ok {
		panic("missing work_mem")
	}
	v, err := s.Parse("64MB")
	if err != nil {
		panic(err)
	}
	fmt.Println(s.Name, s.FormatInt(v.Int), s.Bytes(v.Int))
	// Output:
	// work_mem 64MB 67108864
}
