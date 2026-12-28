package catalog

import (
	"strings"

	"golang.org/x/mod/semver"
)

// Only a canonical ccbox.org Windows package can have a smaller companion.
// Preview downloads and all other platforms retain the full-file workflow.
func DeltaBase(version, name string) string {
	if !semver.IsValid("v"+version) || semver.Canonical("v"+version) != "v"+version {
		return ""
	}
	from, ok := strings.CutPrefix(name, "CCBox-"+version+"-windows-amd64-from-")
	if !ok {
		return ""
	}
	from, ok = strings.CutSuffix(from, ".delta")
	if !ok || len(from) > 64 || !semver.IsValid("v"+from) || semver.Canonical("v"+from) != "v"+from || semver.Compare("v"+from, "v"+version) >= 0 {
		return ""
	}
	return from
}

func ValidDelta(version string, full, patch Asset) bool {
	if full.Name != "CCBox-"+version+"-windows-amd64-setup.exe" || full.URL != DownloadBase(version)+full.Name || full.State != "uploaded" || full.Manual || full.Size <= 0 || full.Size > 512<<20 {
		return false
	}
	if patch.Manual || patch.Size < 88 || patch.Size > full.Size*4/5 || patch.State != "uploaded" || DeltaBase(version, patch.Name) == "" || patch.URL != DownloadBase(version)+patch.Name {
		return false
	}
	_, err := DigestValue(patch.BaseDigest)
	_, hashErr := DigestValue(patch.Digest)
	return err == nil && hashErr == nil
}
