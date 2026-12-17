package cage

import "github.com/sylvinus/agent-vm/internal/host"

// Windows can bind a socket under AppData or Temp but then fail to open
// or protect it. Use the same private location policy as the proxy, leaving
// space for MkdirTemp's random suffix and the per-run endpoint.
func gateTempDir(profile string) (string, error) {
	return host.PrivateSocketDir(profile, len(`\cage-gate-1234567890\control.sock`), true)
}
