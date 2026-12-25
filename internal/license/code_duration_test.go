package license

import (
	"errors"
	"testing"
	"time"
)

func TestWeeklyCodeDeviceAndLinkedAccount(t *testing.T) {
	store, pub := accountStore(t)
	const day = 24 * time.Hour
	_, codes, err := store.IssueLabeledForDays(4, "weekly", 7, t0)
	if err != nil {
		t.Fatal(err)
	}
	// Issuance does not consume any paid time. Reopen the ledger before redeeming.
	store = NewStore(store.dir, store.key)
	start := t0.Add(12 * day)
	redeem := func(index int, now, want time.Time) {
		t.Helper()
		token, err := store.Redeem(codes[index], deviceA, now)
		if err != nil {
			t.Fatal(err)
		}
		grant, err := Verify(pub, token, deviceA)
		if err != nil || grant.Expires != want.Unix() {
			t.Fatalf("grant expiry %d, want %d: %v", grant.Expires, want.Unix(), err)
		}
	}
	redeem(0, start, start.Add(7*day))
	redeem(0, start.Add(day), start.Add(7*day))
	if _, err = store.Redeem(codes[0], deviceB, start); !errors.Is(err, ErrUsed) {
		t.Fatalf("reused code: %v", err)
	}
	token, account, err := store.Register("weekly", "password1", deviceA, DeviceMeta{}, start.Add(day))
	if err != nil || account.Expires != start.Add(7*day).Unix() {
		t.Fatal("incorrect imported entitlement", err)
	}
	redeem(1, start.Add(2*day), start.Add(14*day))
	info, err := store.Account(token, deviceA, start.Add(2*day))
	if err != nil || info.Expires != start.Add(14*day).Unix() {
		t.Fatal("linked account term", err)
	}
	redeem(2, start.Add(20*day), start.Add(27*day))
	if err = store.Revoke(CodeID(codes[3]), start); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Redeem(codes[3], deviceA, start); !errors.Is(err, ErrRevoked) {
		t.Fatalf("revoked code: %v", err)
	}
}

func TestWeeklyAndLegacyAccountTerms(t *testing.T) {
	store, _ := accountStore(t)
	token, _, err := store.Register("mixed", "password1", deviceA, DeviceMeta{}, t0)
	if err != nil {
		t.Fatal(err)
	}
	_, codes, err := store.IssueLabeledForDays(3, "", 7, t0)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := store.Issue()
	if err != nil {
		t.Fatal(err)
	}
	const day = 24 * time.Hour
	apply := func(code string, when, want time.Time) {
		t.Helper()
		info, err := store.RedeemToAccount(token, deviceA, code, when)
		if err != nil || info.Expires != want.Unix() {
			t.Fatalf("account expiry %d, want %d: %v", info.Expires, want.Unix(), err)
		}
	}
	apply(codes[0], t0, t0.Add(7*day))
	if _, err = store.RedeemToAccount(token, deviceA, codes[0], t0); !errors.Is(err, ErrRedeemedHere) {
		t.Fatalf("repeat redemption: %v", err)
	}
	apply(legacy, t0.Add(day), t0.Add(37*day))
	apply(codes[1], t0.Add(2*day), t0.Add(44*day))
	apply(codes[2], t0.Add(45*day), t0.Add(52*day))
}
