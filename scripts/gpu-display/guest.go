// Package gpudisplay supplies the CCBox browser display for the current boot.
package gpudisplay

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/base64"
	"runtime"
	"strings"
	"sync"
)

//go:embed display.py
var launcher []byte

//go:embed boot.sh
var boot string

//go:embed provision.sh
var provision string

//go:embed debian-packages.txt
var packages string

func Provision() string {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return ""
	}
	return "\n" + strings.Replace(provision, "@CCBOX_GPU_PACKAGES@", strings.TrimSpace(packages), 1) + "\n"
}

// Compress the launcher so an SSH resume stays within Windows command limits.
// Neither the launcher nor service overrides are persisted in the image.
var Prelude = sync.OnceValue(func() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	var data bytes.Buffer
	w := gzip.NewWriter(&data)
	_, _ = w.Write(launcher)
	_ = w.Close()
	return strings.Replace(boot, "@CCBOX_DISPLAY@", base64.StdEncoding.EncodeToString(data.Bytes()), 1) + "\n"
})
