package license

import (
	"testing"
	"time"
)

func TestFirstUseTrial(t *testing.T) {
	s, pub := accountStore(t)
	token, acct, err := s.Register("first-user", "password1", deviceA, DeviceMeta{}, t0)
	if err != nil {
		t.Fatal(err)
	}
	get := func(start bool, at time.Time) Trial {
		signed, err := s.TrialGrant(token, deviceA, start, at)
		if err != nil {
			t.Fatal(err)
		}
		grant, err := VerifyTrial(pub, signed, deviceA, acct.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Verify(pub, signed, deviceA); err == nil {
			t.Fatal("trial must never authorize an old paid client")
		}
		if _, err := VerifyTrial(pub, signed, deviceB, acct.ID); err == nil {
			t.Fatal("wrong device")
		}
		return grant
	}
	if get(false, t0).State != "eligible" {
		t.Fatal("preparation should not consume a trial")
	}
	ready := t0.Add(9 * time.Hour)
	first := get(true, ready)
	if first.State != "trial" || first.Expires != ready.Add(6*time.Hour).Unix() {
		t.Fatal(first)
	}
	if get(true, ready.Add(time.Hour)).Expires != first.Expires {
		t.Fatal("retry extended trial")
	}
	other, _, _ := s.Login("first-user", "password1", deviceB, DeviceMeta{}, ready)
	signed, _ := s.TrialGrant(other, deviceB, true, ready)
	if g, e := VerifyTrial(pub, signed, deviceB, acct.ID); e != nil || g.State != "unavailable" {
		t.Fatal("second device", g, e)
	}
	other, acct2, _ := s.Register("new-name", "password1", deviceA, DeviceMeta{}, ready)
	signed, _ = s.TrialGrant(other, deviceA, true, ready)
	if g, e := VerifyTrial(pub, signed, deviceA, acct2.ID); e != nil || g.State != "unavailable" {
		t.Fatal("second account", g, e)
	}
	if get(true, ready.Add(6*time.Hour)).State != "trial_expired" {
		t.Fatal("expiry")
	}
	if _, _, err := s.AccountGrant(token, deviceA, ready); err == nil {
		t.Fatal("paid term accidentally granted")
	}
	codes, _ := s.IssueBatch(1)
	info, err := s.RedeemToAccount(token, deviceA, codes[0], ready)
	if err != nil || info.Expires != ready.Add(Duration).Unix() {
		t.Fatal(info, err)
	}
	if get(true, ready).State != "unavailable" {
		t.Fatal("already paid")
	}
}

func TestPaidDeviceCannotRestartAsNewUser(t *testing.T) {
	s, pub := accountStore(t)
	token, _, e := s.Register("paid-user", "password1", deviceA, DeviceMeta{}, t0)
	if e != nil {
		t.Fatal(e)
	}
	codes, _ := s.IssueBatch(1)
	if _, e := s.RedeemToAccount(token, deviceA, codes[0], t0); e != nil {
		t.Fatal(e)
	}
	other, id, e := s.Register("other-user", "password1", deviceA, DeviceMeta{}, t0)
	if e != nil {
		t.Fatal(e)
	}
	signed, e := s.TrialGrant(other, deviceA, true, t0)
	if e != nil {
		t.Fatal(e)
	}
	if g, e := VerifyTrial(pub, signed, deviceA, id.ID); e != nil || g.State != "unavailable" {
		t.Fatal(g, e)
	}
}

func TestDeviceTrialExpiresAndSurvivesReopening(t *testing.T) {
	s, pub := accountStore(t)
	get := func(at time.Time) Trial {
		signed, err := s.DeviceTrialGrant(deviceA, true, at)
		if err != nil {
			t.Fatal(err)
		}
		if _, e := VerifyTrial(pub, signed, deviceB, DeviceTrialSubject(deviceA)); e == nil {
			t.Fatal("accepted another device")
		}
		trial, err := VerifyTrial(pub, signed, deviceA, DeviceTrialSubject(deviceA))
		if err != nil {
			t.Fatal(err)
		}
		return trial
	}
	first := get(t0)
	s = NewStore(s.dir, s.key)
	if g := get(t0.Add(TrialDuration)); g.State != "trial_expired" || g.Expires != first.Expires {
		t.Fatal(g)
	}
	code, err := s.Issue()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Redeem(code, deviceA, t0.Add(TrialDuration)); err != nil {
		t.Fatal(err)
	}
	if g := get(t0.Add(TrialDuration + Duration)); g.State != "unavailable" {
		t.Fatal(g)
	}
}
