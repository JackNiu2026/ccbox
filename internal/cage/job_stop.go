package cage

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/lima-vm/lima/v2/pkg/limatype/filenames"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const JobEnv = "CLAUDE_CAGE_JOB_ID"

var jobIDPattern = regexp.MustCompile(`^[a-f0-9]{12,64}$`)

// RequestJobStop covers detached hostagents which may initialize after their
// launching command was cancelled. The private marker belongs to one job;
// it cannot cancel a subsequent start with a fresh ID.
func RequestJobStop(profile, id string) error {
	if !jobIDPattern.MatchString(id) {
		return errors.New("invalid CCBox job identifier")
	}
	dir := filepath.Join(profile, "stopped-jobs")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return f.Close()
}

func InstanceJobID(state, name string) string {
	if filepath.Base(name) != name {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(state, "lima", name, "cage-running.json"))
	if err != nil || len(data) > 4096 {
		return ""
	}
	var record runningProfile
	if json.Unmarshal(data, &record) != nil || !jobIDPattern.MatchString(record.JobID) {
		return ""
	}
	return record.JobID
}

// InstanceRunning checks the controller, launch marker and driver records.
// A job ID may be missing on older installations or outlive a crashed process.
func InstanceRunning(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		name := entry.Name()
		if name != "cage-running.json" && !strings.HasSuffix(name, ".pid") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		var record runningProfile
		switch name {
		case "cage-running.json":
			err = json.Unmarshal(data, &record)
		case filenames.HostAgentStartingPID:
			_, err = fmt.Sscan(string(data), &record.PID, &record.Started)
		default:
			record.PID, err = strconv.Atoi(strings.TrimSpace(string(data)))
		}
		if err != nil || record.PID <= 0 {
			return false, fmt.Errorf("无法核验虚拟机进程记录 %s", name)
		}
		if record.alive() {
			return true, nil
		}
	}
	return false, nil
}

// WatchJobStop is installed before starting the VM driver. onStop signals
// this hostagent itself; it never guesses or signals another process's PID.
func WatchJobStop(profile, id string, onStop func()) (func(), error) {
	if id == "" {
		return func() {}, nil
	}
	if !jobIDPattern.MatchString(id) {
		return nil, errors.New("invalid CCBox job identifier")
	}
	path := filepath.Join(profile, "stopped-jobs", id)
	stopped := func() bool { _, err := os.Lstat(path); return err == nil || !os.IsNotExist(err) }
	if stopped() {
		return nil, errors.New("CCBox startup was cancelled")
	}
	done := make(chan struct{})
	var once sync.Once
	stop := func() { once.Do(func() { close(done) }) }
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if stopped() {
					onStop()
					return
				}
			}
		}
	}()
	return stop, nil
}
