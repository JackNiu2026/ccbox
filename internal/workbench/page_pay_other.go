//go:build !windows

package workbench

import (
	"os/exec"
	"runtime"
)

func openPagePay(target string) error { return openBrowserURL(target) }

func openBrowserURL(target string) error {
	tool := "xdg-open"
	if runtime.GOOS == "darwin" {
		tool = "/usr/bin/open"
	}
	cmd := exec.Command(tool, target)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
