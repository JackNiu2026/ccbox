package license

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestAccountSeesExternalRevocation(t *testing.T) {
	s, _ := accountStore(t)
	token, _, err := s.Register("buyer", "password1", deviceA, DeviceMeta{}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Account(token, deviceA, t0); err != nil {
		t.Fatal(err)
	}
	if err = NewStore(s.dir, s.key).Logout(token); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Account(token, deviceA, t0); !errors.Is(err, ErrSession) {
		t.Fatal("stale session", err)
	}
	if _, _, err = s.ServiceEvents(token, deviceA, t0); !errors.Is(err, ErrSession) {
		t.Fatal("stale events", err)
	}
}

// Use a dedicated lock probe to measure contention while parallel clients
// authenticate against the same synthetic ledger.
func BenchmarkAccountReads(b *testing.B) {
	_, key, _ := ed25519.GenerateKey(nil)
	s := NewStore(b.TempDir(), key)
	token, _, err := s.Register("buyer", "password1", deviceA, DeviceMeta{}, t0)
	if err != nil {
		b.Fatal(err)
	}
	if err = s.update(func(l *ledger) (bool, error) {
		for i := range 10000 {
			l.Codes[fmt.Sprint(i)] = codeRecord{Issued: t0.Unix(), DurationDays: 7}
		}
		return true, nil
	}); err != nil {
		b.Fatal(err)
	}
	var mu sync.Mutex
	var calls, waits []time.Duration
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			start := time.Now()
			if _, err := s.Account(token, deviceA, t0); err != nil {
				b.Error(err)
				return
			}
			elapsed := time.Since(start)
			lock, err := os.OpenFile(filepath.Join(s.dir, "ledger.lock"), os.O_RDWR, 0600)
			if err != nil {
				b.Error(err)
				return
			}
			start = time.Now()
			err = lockLedger(lock)
			wait := time.Since(start)
			lock.Close()
			if err != nil {
				b.Error(err)
				return
			}
			mu.Lock()
			calls = append(calls, elapsed)
			waits = append(waits, wait)
			mu.Unlock()
		}
	})
	b.StopTimer()
	for label, values := range map[string][]time.Duration{"read": calls, "lock": waits} {
		slices.Sort(values)
		for _, p := range []int{50, 95} {
			b.ReportMetric(float64(values[(len(values)-1)*p/100].Microseconds()), fmt.Sprintf("%s-p%d-us", label, p))
		}
	}
}
