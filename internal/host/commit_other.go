//go:build !windows

package host

func WindowsCommitAvailable() (uint64, bool) { return 0, false }
