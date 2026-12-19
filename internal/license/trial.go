package license

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const TrialDuration = 6 * time.Hour

// Trials have a distinct signed payload. Never write a trial into a paid
// grant, the account term, or the legacy device activation ledger.
type Trial struct {
	Device, Account, State string
	Issued, Expires        int64
}

func (s *Store) TrialGrant(token, device string, start bool, now time.Time) (string, error) {
	var result Trial
	err := s.withSession(token, device, now, func(state *ledger, id string, user *userRecord) (bool, error) {
		result = Trial{Device: device, Account: id, State: "unavailable", Issued: now.Unix()}
		if user.Expires != 0 || state.Expires[device] != 0 || state.Users[state.Owners[device]].Expires != 0 {
			return false, nil
		}
		for _, code := range state.Codes {
			if code.Device == device && code.Redeemed > 0 {
				return false, nil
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
				return false, nil
			}
		}
		if !start {
			result.State = "eligible"
			return false, nil
		}
		result.Expires = now.Add(TrialDuration).Unix()
		result.State = "trial"
		state.Trials = append(state.Trials, result)
		return true, nil
	})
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
		if trial.Expires <= trial.Issued || trial.Expires-trial.Issued > int64(TrialDuration/time.Second) {
			return Trial{}, invalid
		}
	case "eligible", "unavailable", "trial_expired":
	default:
		return Trial{}, invalid
	}
	return trial, nil
}
