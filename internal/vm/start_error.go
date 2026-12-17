package vm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/diagnostics"
)

// Keep the first QEMU stderr messages from this failed start visible through
// the CLI and desktop job, rather than only the later hostagent exit error.
func vmStartError(cause error, instanceDir string, since time.Time) error {
	if cause == nil || errors.Is(cause, context.Canceled) {
		return cause
	}
	b := recentBootLog(filepath.Join(instanceDir, "ha.stderr.log"), since)
	if len(b) == 0 {
		return cause
	}
	// Keep the bounded hostagent log available in the existing diagnostic
	// export, including failures which happened before the guest could boot.
	stream := diagnostics.NewStream(diagnostics.Default(), "vm/start", "error", nil)
	_, _ = stream.Write(b)
	_ = stream.Close()
	var messages []string
	for _, line := range strings.Split(string(b), "\n") {
		var record struct {
			Message string `json:"msg"`
		}
		if json.Unmarshal([]byte(line), &record) == nil && record.Message != "" {
			line = record.Message
		}
		_, message, ok := strings.Cut(line, "qemu[loader]")
		if !ok {
			_, message, ok = strings.Cut(line, "qemu[stderr]")
		}
		if !ok {
			continue
		}
		message = strings.TrimSpace(strings.TrimLeft(message, "]: \""))
		if message == "" || strings.Contains(strings.ToLower(message), "warning:") {
			continue
		}
		messages = append(messages, diagnostics.Redact(message))
		if len(messages) == 6 {
			break
		}
	}
	if len(messages) == 0 {
		return cause
	}
	summary := strings.Join(messages, "；")
	if len(summary) > 2048 {
		summary = strings.ToValidUTF8(summary[:2048], "")
	}
	return fmt.Errorf("QEMU 启动失败：%s；%w", summary, cause)
}

// Only read this start's regular log files. As before, drop the first
// potentially partial record at the cutoff to avoid exporting credentials.
func recentBootLog(path string, since time.Time) []byte {
	entry, err := os.Lstat(path)
	if err != nil || !entry.Mode().IsRegular() {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(entry, info) || info.ModTime().Before(since) {
		return nil
	}
	const limit = 64 << 10
	start := max(int64(0), info.Size()-limit)
	b, err := io.ReadAll(io.NewSectionReader(f, start, limit))
	if err != nil {
		return nil
	}
	if start > 0 {
		_, b, _ = bytes.Cut(b, []byte{'\n'})
	}
	return b
}
