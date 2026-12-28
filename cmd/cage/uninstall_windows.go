package main

import (
	"errors"

	"github.com/sylvinus/agent-vm/internal/cage"
)

func uninstallDebian(profile string) int {
	err := cage.ConfirmDebianRemoval(profile)
	if errors.Is(err, cage.ErrRemovalCancelled) {
		return 3
	}
	if err != nil {
		return fail(err)
	}
	return 0
}
