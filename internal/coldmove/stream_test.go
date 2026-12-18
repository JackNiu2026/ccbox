package coldmove

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
)

func TestSealedStream(t *testing.T) {
	ctx := t.Context()
	password := []byte("correct horse battery staple")
	message := bytes.Repeat([]byte("private VM content, do not expose"), 50000)
	message = append(message, make([]byte, 2<<20)...)
	var data bytes.Buffer
	if err := Seal(ctx, &data, password, func(w io.Writer) error {
		_, err := w.Write(message)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data.Bytes(), message[:10]) || data.Len() >= len(message)/2 {
		t.Fatal("not encrypted or not compressed")
	}
	open := func(b, pass []byte) error {
		return Open(ctx, bytes.NewReader(b), pass, func(r io.Reader) error {
			got, err := io.ReadAll(r)
			if err != nil {
				return err
			}
			if !bytes.Equal(got, message) {
				return errors.New("content mismatch")
			}
			return nil
		})
	}
	if err := open(data.Bytes(), password); err != nil {
		t.Fatal(err)
	}
	if err := open(data.Bytes(), []byte("incorrect password")); err == nil {
		t.Fatal("wrong password accepted")
	}
	for _, cut := range []int{0, 9, data.Len() / 2, data.Len() - 1} {
		if err := open(data.Bytes()[:cut], password); err == nil {
			t.Fatal("truncation accepted")
		}
	}
	if err := open(append(bytes.Clone(data.Bytes()), 1), password); err == nil {
		t.Fatal("suffix accepted")
	}
	for _, i := range []int{0, 12, 30, data.Len() / 2, data.Len() - 1} {
		damaged := bytes.Clone(data.Bytes())
		damaged[i] ^= 1
		if err := open(damaged, password); err == nil {
			t.Fatal("mutation accepted", i)
		}
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if err := Seal(canceled, io.Discard, password, func(io.Writer) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
