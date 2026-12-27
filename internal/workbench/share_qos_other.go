//go:build !windows

package workbench

import "os"

func keepShareResponsive(*os.Process) {}
