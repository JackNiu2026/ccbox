//go:build ignore

// Resolve the exact same image as the installed backend.
package main

import (
	"encoding/json"
	"log"
	"os"

	"github.com/sylvinus/agent-vm/internal/hostimage"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("expected architecture and Debian template")
	}
	template, err := os.ReadFile(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	plan, err := hostimage.PinnedLinux(hostimage.Identity{System: "debian-13", Version: "13", Arch: os.Args[1]}, template)
	if err != nil {
		log.Fatal(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(plan); err != nil {
		log.Fatal(err)
	}
}
