package managedproxy

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestReadinessRejectsLateSuccess(t *testing.T) {
	now := time.Now()
	err := waitForCoreReady(context.Background(), make(chan struct{}), 250*time.Millisecond, func(context.Context) error { time.Sleep(300 * time.Millisecond); return nil })
	t.Logf("timeout=250ms elapsed=%s err=%v", time.Since(now), err)
	if err == nil {
		t.Error("late probe incorrectly accepted")
	}
}
func TestImportLegacyUserID(t *testing.T) {
	for _, typ := range []string{"vless", "vmess"} {
		for _, key := range []string{"uid", "uuid"} {
			body := fmt.Sprintf("proxies: [{name: x, type: %s, server: a.example, port: 443, %s: 11111111-2222-3333-4444-555555555555}]", typ, key)
			n, err := Parse([]byte(body), "fixture")
			if err != nil || len(n) != 1 {
				t.Fatal(err)
			}
			t.Logf("%s key=%s uuidPresent=%t", typ, key, n[0].Config["uuid"] != nil)
			if n[0].Config["uuid"] == nil {
				t.Errorf("missing uuid for legacy alias")
			}
		}
	}
}
func TestLegacyAliasConflict(t *testing.T) {
	const base = "proxies: [{name: x, type: vless, server: a.example, port: 443, "
	for _, bad := range []string{"uid: a, UID: b", "uid: []", "uid: ''"} {
		if _, err := Parse([]byte(base+bad+"}]"), "fixture"); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	n, err := Parse([]byte(base+"uuid: original, uid: ignored}]"), "fixture")
	if err != nil || len(n) != 1 || n[0].Config["uuid"] != "original" {
		t.Fatal(n, err)
	}
}
