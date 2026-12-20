package appupdate

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestReuseVerifiedArchive(t *testing.T) {
	a, body, sum, file := resumeFixture(t)
	src := &rangeSource{content: body}
	for i := 0; i < 3; i++ {
		if i == 2 {
			if err := os.WriteFile(file, []byte(strings.Repeat("x", len(body))), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := download(context.Background(), &http.Client{Transport: src}, a, sum, file, func(int64) {}, func() {}); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(file)
		if err != nil || string(data) != body {
			t.Fatal("invalid archive")
		}
		if n := len(src.requests); n != []int{1, 1, 2}[i] {
			t.Errorf("round %d requests=%d", i, n)
		}
	}
}
