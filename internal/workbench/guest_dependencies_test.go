package workbench

import (
	"encoding/json"
	"os"
	"testing"
)

func TestGuestCLIDependencyKeys(t *testing.T) {
	f, err := os.Open("../../scripts/guest-os/guest-clipboard-windows/cli-dependencies.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d := json.NewDecoder(f)
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		t.Fatal("expected manifest object", err)
	}
	seen := map[string]bool{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			t.Fatal(err)
		}
		name := key.(string)
		if seen[name] {
			t.Fatalf("duplicate dependency %q", name)
		}
		seen[name] = true
		if err := d.Decode(new(json.RawMessage)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Token(); err != nil {
		t.Fatal(err)
	}
}
