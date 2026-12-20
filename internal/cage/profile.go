package cage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/lima-vm/lima/v2/pkg/osutil"
)

func processStartToken(pid int) string { return osutil.ProcessStartToken(pid) }

type runningProfile struct {
	PID         int    `json:"pid"`
	Started     string `json:"started,omitempty"`
	Fingerprint string `json:"fingerprint"`
	JobID       string `json:"job_id,omitempty"`
}

// ProcessStartMatches reports false when pid now belongs to a process started
// at a different time than the record. After a reboot or crash the recorded
// PID can be reused by an unrelated process. Records from older versions carry
// no start time and keep the previous PID-only behavior. Where the platform
// exposes start times, Cage can always read those of its own processes; an
// unreadable one belongs to another account or a protected system process,
// such as a Windows service that took over the PID after a reboot.
func ProcessStartMatches(pid int, started string) bool {
	if started == "" {
		return true
	}
	current := processStartToken(pid)
	if current == "" {
		return processStartToken(os.Getpid()) == ""
	}
	return current == started
}

func (r runningProfile) alive() bool {
	return r.PID > 0 && profileProcessAlive(r.PID) && ProcessStartMatches(r.PID, r.Started)
}

func (c Config) Fingerprint() string {
	c.ExitPolicy = c.ExitPolicy.Normalized()
	b, _ := json.Marshal(c)
	h := sha256.New()
	h.Write(b)
	if c.DNS != (DNSOptions{}) {
		extra, _ := json.Marshal(dnsOptionsFile{FallbackURLs: c.DNS.FallbackURLs(), BootstrapURLs: c.DNS.BootstrapURLs(), PublicFallback: c.DNS.PublicFallback})
		h.Write([]byte{'\n'})
		h.Write(extra)
	}
	if c.TLSClientHelloSplit {
		h.Write([]byte("\ntls_client_hello_split=1"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (c Config) RecordRunning(state, name string) error {
	if filepath.Base(name) != name {
		return errors.New("invalid cage instance name")
	}
	dir := filepath.Join(state, "lima", name)
	return c.RecordRunningAt(dir)
}

// RecordRunningAt records the network owner's identity in the runtime's real
// instance directory; container environments do not create Lima metadata.
func (c Config) RecordRunningAt(dir string) error {
	pid := os.Getpid()
	b, _ := json.Marshal(runningProfile{PID: pid, Started: processStartToken(pid), Fingerprint: c.Fingerprint(), JobID: os.Getenv(JobEnv)})
	f, err := os.CreateTemp(dir, ".running-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, "cage-running.json"))
}

// InstanceDirectories treats profile names literally, including brackets.
// A missing runtime is normal. An unreadable directory is not proof of a stop.
func InstanceDirectories(root string) ([]string, error) {
	info, err := os.Stat(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("invalid instance directory %s", root)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, entry := range entries {
		if !entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		if entry.Type()&os.ModeSymlink != 0 {
			target, err := os.Stat(dir)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if !target.IsDir() {
				continue
			}
		}
		paths = append(paths, dir)
	}
	return paths, nil
}

func InstanceRecords(root, filename string) ([]string, error) {
	dirs, err := InstanceDirectories(root)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, dir := range dirs {
		path := filepath.Join(dir, filename)
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	return paths, nil
}

// CheckRunning prevents a profile edit from silently leaving a running VM on
// its previous proxy or locale. Stopping and listing remain possible.
func (c Config) CheckRunning(state string) error {
	files, err := InstanceRecords(filepath.Join(state, "lima"), "cage-running.json")
	if err != nil {
		return err
	}
	containerRecords, err := InstanceRecords(filepath.Join(state, "container"), "cage-running.json")
	if err != nil {
		return err
	}
	files = append(files, containerRecords...)
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		var r runningProfile
		if json.Unmarshal(b, &r) != nil {
			return errors.New("invalid running cage profile record")
		}
		if r.alive() && r.Fingerprint != c.Fingerprint() {
			return fmt.Errorf("cage configuration changed while a VM is running; run cage stop before restarting")
		}
	}
	return nil
}
