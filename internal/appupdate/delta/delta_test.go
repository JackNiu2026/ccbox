package delta

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"math/rand/v2"
	"testing"
)

func sample(t *testing.T) ([]byte, []byte, []byte) {
	t.Helper()
	old := make([]byte, 2<<20)
	rng := rand.NewChaCha8([32]byte{33})
	_, _ = rng.Read(old)
	next := append([]byte("new signed header"), old[:1<<20]...)
	next = append(next, bytes.Repeat([]byte{3}, 4096)...)
	next = append(next, old[(1<<20)+1024:]...)
	var patch bytes.Buffer
	if err := Build(bytes.NewReader(old), bytes.NewReader(next), &patch); err != nil {
		t.Fatal(err)
	}
	return old, next, patch.Bytes()
}

func TestDeltaRebuildAfterInsertions(t *testing.T) {
	old, next, patch := sample(t)
	var out bytes.Buffer
	if err := Apply(t.Context(), bytes.NewReader(old), bytes.NewReader(patch), &out, int64(len(next)), sha256.Sum256(next)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), next) || len(patch) > len(next)/3 {
		t.Fatal("lost reuse across shifts")
	}
	t.Logf("%d -> %d transfer bytes", len(next), len(patch))
}

func TestRejectCorruptOrUnrelatedInputs(t *testing.T) {
	old, next, patch := sample(t)
	bad := bytes.Clone(patch)
	bad[len(bad)-1] ^= 77
	for i, tc := range []struct{ base, delta []byte }{
		{next, patch}, {old[:len(old)-1], patch}, {old, bad}, {old, patch[:len(patch)-1]}, {old, append(bytes.Clone(patch), 0)}, {old, patch[:20]},
		{old, append(bytes.Clone(patch[:80]), make([]byte, 8)...)},
	} {
		var out bytes.Buffer
		if err := Apply(t.Context(), bytes.NewReader(tc.base), bytes.NewReader(tc.delta), &out, int64(len(next)), sha256.Sum256(next)); err == nil || out.Len() > len(next) {
			t.Fatalf("invalid input %d accepted", i)
		}
	}
	var out bytes.Buffer
	if err := Apply(t.Context(), bytes.NewReader(old), bytes.NewReader(patch), &out, int64(len(next)), sha256.Sum256(old)); err == nil || out.Len() != 0 {
		t.Fatal("accepted unrelated target")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Apply(ctx, bytes.NewReader(old), bytes.NewReader(patch), &out, int64(len(next)), sha256.Sum256(next)); !errors.Is(err, context.Canceled) || out.Len() != 0 {
		t.Fatal(err)
	}
}
