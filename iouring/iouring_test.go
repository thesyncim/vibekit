package iouring

import (
	"bytes"
	"errors"
	"testing"
)

func TestValidateWriteAndWriteBytes(t *testing.T) {
	arena := make([]byte, 3*4096)
	copy(arena[4096:], "hello-arena")
	frameArena := make([]byte, 2*4096)
	copy(frameArena[4096:], "hello-frame")

	w := Write{Offset: 8192, Length: 11, Buffer: 1}
	end, err := ValidateWrite(3, 4096, w)
	if err != nil || end != 8203 {
		t.Fatalf("ValidateWrite = (%d, %v), want (8203, nil)", end, err)
	}
	got, err := WriteBytes(arena, 4096, frameArena, 4096, w)
	if err != nil || !bytes.Equal(got, []byte("hello-arena")) {
		t.Fatalf("WriteBytes = (%q, %v)", got, err)
	}

	wf := Write{Offset: 0, Length: 11, FrameIndex: 1, FrameNative: true}
	end, err = ValidateWrite(0, 4096, wf)
	if err != nil || end != 11 {
		t.Fatalf("ValidateWrite(frame) = (%d, %v), want (11, nil)", end, err)
	}
	got, err = WriteBytes(nil, 4096, frameArena, 4096, wf)
	if err != nil || !bytes.Equal(got, []byte("hello-frame")) {
		t.Fatalf("WriteBytes(frame) = (%q, %v)", got, err)
	}

	bad := []Write{
		{Offset: -1, Length: 4, Buffer: 0},
		{Offset: 0, Length: 0, Buffer: 0},
		{Offset: 0, Length: 5000, Buffer: 0},
		{Offset: 0, Length: 4, Buffer: 3},
	}
	for i, bw := range bad {
		if _, err := ValidateWrite(3, 4096, bw); !errors.Is(err, ErrInvalidWrite) {
			t.Fatalf("bad[%d] err = %v, want ErrInvalidWrite", i, err)
		}
	}
	if _, err := WriteBytes(arena, 4096, nil, 0, wf); !errors.Is(err, ErrInvalidWrite) {
		t.Fatalf("frameSize=0 err = %v, want ErrInvalidWrite", err)
	}
	if _, err := WriteBytes(arena, 4096, frameArena, 4096, Write{FrameIndex: 2, FrameNative: true, Length: 1}); !errors.Is(err, ErrInvalidWrite) {
		t.Fatalf("frame out of bounds err = %v, want ErrInvalidWrite", err)
	}
	if _, err := WriteBytes(arena, 4096, frameArena, 4096, Write{Buffer: 3, Length: 1}); !errors.Is(err, ErrInvalidWrite) {
		t.Fatalf("buffer out of bounds err = %v, want ErrInvalidWrite", err)
	}
}

func TestCompletionErrZero(t *testing.T) {
	if err := (Completion{Result: 0}).Err(); err != nil {
		t.Fatalf("Result=0 err = %v", err)
	}
	if err := (Completion{Result: 4096}).Err(); err != nil {
		t.Fatalf("Result=4096 err = %v", err)
	}
	if err := (Completion{Result: -5}).Err(); err == nil {
		t.Fatal("negative Result returned nil err")
	}
}

func TestStubNilClose(t *testing.T) {
	var r *Ring
	if err := r.Close(); err != nil {
		t.Fatalf("nil Close = %v", err)
	}
	if r.FD() != -1 {
		t.Fatalf("nil FD = %d, want -1", r.FD())
	}
}
