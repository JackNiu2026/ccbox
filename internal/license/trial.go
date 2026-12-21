package license

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const TrialDuration = 6 * time.Hour
const MaxTrialMinutes = 30 * 24 * 60

func (state *ledger) trialMinutes() int {
	if state.TrialMinutes == 0 {
		return int(TrialDuration / time.Minute)
	}
	return state.TrialMinutes
}

func (s *Store) SetTrialMinutes(minutes int) error {
	if minutes < 1 || minutes > MaxTrialMinutes {
		return errors.New("试用时长应为 1 至 43200 分钟")
	}
	return s.update(func(state *ledger) (bool, error) {
		state.TrialMinutes = minutes
		return true, nil
	})
}

// Trials have a distinct signed payload. Never write a trial into a paid
// grant, the account term, or the legacy device activation ledger.
type Trial struct {
	Device, Account, State string
	Issued, Expires        int64
	Minutes                int `json:"minutes,omitempty"`
}

// DeviceTrialSubject is distinct from every account ID. No user, password
// or login session is created by a device-only trial.
func DeviceTrialSubject(device string) string { return "device:" + device }

func (s *Store) DeviceTrialGrant(device string, start bool, now time.Time) (string, error) {
	if !ValidDevice(device) {
		return "", ErrInvalid
	}
	var result Trial
	err := s.update(func(state *ledger) (bool, error) {
		return result.issue(state, DeviceTrialSubject(device), device, start, now), nil
	})
	return s.signTrial(result, err)
}

// When a user signs in, keep the device's original deadline, including
// already expired trials. Never move a trial between two accounts.
func (state *ledger) linkDeviceTrial(device, id string) {
	index := -1
	for i, r := range state.Trials {
		if r.Account == id {
			return
		}
		if r.Device == device && r.Account == DeviceTrialSubject(device) {
			index = i
		}
	}
	if index >= 0 {
		state.Trials[index].Account = id
	}
}

func (result *Trial) issue(state *ledger, id, device string, start bool, now time.Time) bool {
	*result = Trial{Device: device, Account: id, State: "unavailable", Issued: now.Unix()}
	if state.Users[id].Expires != 0 || state.Expires[device] != 0 || state.Users[state.Owners[device]].Expires != 0 {
		return false
	}
	for _, code := range state.Codes {
		if code.Device == device && code.Redeemed > 0 {
			return false
		}
	}
	for _, r := range state.Trials {
		if r.Account == id || r.Device == device {
			if r.Account == id && r.Device == device {
				result.Expires = r.Expires
				result.State = "trial_expired"
				if r.Expires > now.Unix() {
					result.State = "trial"
				}
			}
			return false
		}
	}
	minutes := state.trialMinutes()
	if minutes < 1 || minutes > MaxTrialMinutes {
		return false
	}
	if !start {
		result.Minutes = minutes
		result.State = "eligible"
		return false
	}
	result.Expires = now.Add(time.Duration(minutes) * time.Minute).Unix()
	result.State = "trial"
	state.Trials = append(state.Trials, *result)
	return true
}

func (s *Store) TrialGrant(token, device string, start bool, now time.Time) (string, error) {
	var result Trial
	err := s.withSession(token, device, now, func(state *ledger, id string, _ *userRecord) (bool, error) {
		return result.issue(state, id, device, start, now), nil
	})
	return s.signTrial(result, err)
}

func (s *Store) signTrial(result Trial, err error) (string, error) {
	if err != nil {
		return "", err
	}
	data, _ := json.Marshal(result)
	return encoding.EncodeToString(data) + "." + encoding.EncodeToString(ed25519.Sign(s.key, data)), nil
}

func VerifyTrial(key ed25519.PublicKey, token, device, account string) (Trial, error) {
	invalid := errors.New("试用凭证无效，请重新登录后重试")
	if len(key) != ed25519.PublicKeySize || len(token) > 2048 || account == "" || !ValidDevice(device) {
		return Trial{}, invalid
	}
	left, right, ok := strings.Cut(token, ".")
	data, e := encoding.DecodeString(left)
	sig, e2 := encoding.DecodeString(right)
	var trial Trial
	if !ok || e != nil || e2 != nil || !ed25519.Verify(key, data, sig) || json.Unmarshal(data, &trial) != nil ||
		trial.Device != device || trial.Account != account || trial.Issued <= 0 {
		return Trial{}, invalid
	}
	switch trial.State {
	case "trial":
		if trial.Expires <= trial.Issued || trial.Expires-trial.Issued > MaxTrialMinutes*60 {
			return Trial{}, invalid
		}
	case "eligible":
		if trial.Minutes < 0 || trial.Minutes > MaxTrialMinutes {
			return Trial{}, invalid
		}
	case "unavailable", "trial_expired":
	default:
		return Trial{}, invalid
	}
	return trial, nil
}
