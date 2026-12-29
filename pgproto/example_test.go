package pgproto_test

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"github.com/thesyncim/vibekit/pgproto"
)

func ExampleReader() {
	query := "SELECT 1\x00"
	var wire bytes.Buffer
	wire.WriteByte(pgproto.MsgQuery)
	wire.Write(binary.BigEndian.AppendUint32(nil, uint32(4+len(query))))
	wire.WriteString(query)

	r := pgproto.NewReader(&wire, 4096)
	tag, body, err := r.Next(pgproto.MaxMessageBody)
	if err != nil {
		panic(err)
	}
	var msg pgproto.FrontendMessage
	if err := msg.Decode(tag, body); err != nil {
		panic(err)
	}
	fmt.Printf("tag=%c query=%q\n", msg.Tag, msg.Query)
	// Output:
	// tag=Q query="SELECT 1"
}
