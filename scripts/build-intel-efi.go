//go:build ignore

// Run with go run scripts/build-intel-efi.go <EFI directory> <new .img.gz>.
package main

import (
	"log"
	"os"

	"github.com/sylvinus/agent-vm/internal/intelefi"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("expected an EFI directory and a new output file")
	}
	if err := intelefi.Build(os.Args[1], os.Args[2]); err != nil {
		log.Fatal(err)
	}
}
