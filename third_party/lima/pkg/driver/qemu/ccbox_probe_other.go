// SPDX-License-Identifier: Apache-2.0
//go:build !windows

package qemu

import "context"

func prepareDisplay(_ context.Context, exe string, args []string, _ string) (string, displayPlan) {
	return exe, displayPlan{args: args}
}
