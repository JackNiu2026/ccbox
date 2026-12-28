//go:build !windows

package appupdate

import (
	"errors"
	"syscall"
)

func updateSpace(string) (uint64, bool) { return 0, false }
func diskFull(err error) bool           { return errors.Is(err, syscall.ENOSPC) }
