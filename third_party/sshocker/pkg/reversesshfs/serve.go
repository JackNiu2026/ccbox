package reversesshfs

import (
	"io"
	"os"
	"time"
)

// ServeReadOnlyWithProbe allows a mount to prove it is connected to this
// transport without needing write access to the host directory. Only exact
// lookups of the current random probe at the root yield an in-memory file.
func ServeReadOnlyWithProbe(transport io.ReadWriteCloser, localPath string, virtual bool, lookup func(string) string) error {
	exported := slashPath(localPath)
	if virtual {
		exported = "/"
	}
	server, root, err := newRootedServerAt(transport, localPath, exported, true, nil)
	if err != nil {
		return err
	}
	defer root.Close()
	defer server.Close()
	root.probe = lookup
	return server.Serve()
}

type probeInfo struct {
	name, data string
}

func (p probeInfo) Name() string     { return p.name }
func (p probeInfo) Size() int64      { return int64(len(p.data)) }
func (probeInfo) Mode() os.FileMode  { return 0444 }
func (probeInfo) ModTime() time.Time { return time.Unix(1, 0) }
func (probeInfo) IsDir() bool        { return false }
func (probeInfo) Sys() any           { return nil }

// ServeConfined serves only localPath over an already secured transport. It uses
// the same root and metadata protections as builtin reverse-sshfs mounts.
func ServeConfined(transport io.ReadWriteCloser, localPath string, readonly bool, readonlyNames []string) error {
	server, root, err := newRootedServer(transport, localPath, readonly, readonlyNames)
	if err != nil {
		return err
	}
	defer root.Close()
	defer server.Close()
	return server.Serve()
}

// ServeConfinedVirtual exposes the selected directory at / without disclosing
// its host path. All reads, writes and Guard decisions use the same confined
// root and metadata protections as ServeConfined.
func ServeConfinedVirtual(transport io.ReadWriteCloser, localPath string, readonly bool, readonlyNames []string) error {
	server, root, err := newRootedServerAt(transport, localPath, "/", readonly, readonlyNames)
	if err != nil {
		return err
	}
	defer root.Close()
	defer server.Close()
	return server.Serve()
}
