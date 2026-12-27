//go:build !windows && !linux && !darwin

package host

import "context"

func probeNativePlatform(context.Context) VirtualizationReport { return readyReport() }
