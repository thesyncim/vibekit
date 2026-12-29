package pgproto

import "testing"

func FuzzFrontendMessage(f *testing.F) {
	f.Add(byte(MsgQuery), []byte("SELECT 1\x00"))
	f.Add(byte(MsgBind), buildBindBody("p", "s", []int16{0}, [][]byte{[]byte("42")}, nil))
	f.Add(byte(MsgParse), []byte("s\x00SELECT $1\x00\x00\x01\x00\x00\x00\x14"))
	f.Add(byte(MsgDescribe), []byte("Ss\x00"))
	f.Add(byte(MsgExecute), []byte("p\x00\x00\x00\x00\x00"))
	f.Add(byte(MsgSync), []byte{})
	f.Fuzz(func(t *testing.T, tag byte, body []byte) {
		var m FrontendMessage
		_ = m.Decode(tag, body)
		var v BindView
		if ParseBindView(body, &v) {
			for i := range int(v.ParamCount) {
				_, _, _ = v.DecodeInt64(body, i, 0)
			}
			_ = v.Portal(body)
			_ = v.StmtName(body)
		}
	})
}
