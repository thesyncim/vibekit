package pgv3enc_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/pgv3enc"
)

func ExampleBeginDataRow() {
	buf, start := pgv3enc.BeginDataRow(make([]byte, 0, 64), 3)
	buf = pgv3enc.AppendInt64Text(buf, 42)
	buf = pgv3enc.AppendBoolText(buf, true)
	buf = pgv3enc.AppendNull(buf)
	buf = pgv3enc.FinishDataRow(buf, start)
	fmt.Println(string(buf[:1]), len(buf))
	// Output:
	// D 22
}
