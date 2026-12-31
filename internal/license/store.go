package license

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sylvinus/agent-vm/internal/host"
	"github.com/sylvinus/agent-vm/internal/payment"
)

var (
	ErrInvalid        = errors.New("激活码无效")
	ErrCodeDuration   = errors.New("请选择支持的激活码授权时长")
	ErrAccountRenewal = errors.New("线上账户的期限更长，请在用户页调整账户期限或发放普通激活码")
	ErrUsed           = errors.New("激活码已被其他设备使用")
	// ErrRedeemedHere is a code already counted in the same online account.
	ErrRedeemedHere = errors.New("此激活码已兑换到当前账户，期限已计入")
	ErrRevoked      = errors.New("激活码已停用")
	ErrNotFound     = errors.New("未找到对应记录")
)

const MaxIssueBatch = 500

const DefaultCodeDays = int(Duration / (24 * time.Hour))
const weeklyDays = 7

func CodeDurations() []int { return []int{DefaultCodeDays, weeklyDays} }

// Original ledger entries predate the duration field and always granted 30 days.
func codeDays(days int) int {
	if days == 0 {
		return DefaultCodeDays
	}
	return days
}

// Only Account and ServiceEvents may reuse a decoded ledger. Compare exact
// contents under the inter-process lock so a logout or admin edit in another
// process takes effect immediately, even for same-size atomic replacements.
type sessionCache struct {
	mu    sync.Mutex
	data  []byte
	state ledger
}

type Store struct {
	sessionReads sessionCache
	commerce     *sql.DB
	native       payment.Native
	alipay       payment.Native
	dir          string
	key          ed25519.PrivateKey
	sandbox      bool
	// MaxDevices limits devices signed in to one account; 0 uses
	// DefaultMaxDevices.
	MaxDevices int
}

// Record kinds. Ordinary codes may be redeemed by any device; transfer and
// renewal codes are bound to one device when they are issued.
const (
	KindCode     = "code"
	KindTransfer = "transfer"
	KindRenewal  = "renewal"
)

type codeRecord struct {
	DurationDays int    `json:"duration_days,omitempty"`
	Device       string `json:"device,omitempty"`
	Token        string `json:"token,omitempty"`
	Kind         string `json:"kind,omitempty"`
	Issued       int64  `json:"issued,omitempty"`
	Batch        string `json:"batch,omitempty"`
	Hint         string `json:"hint,omitempty"`
	Redeemed     int64  `json:"redeemed,omitempty"`
	Revoked      int64  `json:"revoked,omitempty"`
	From         string `json:"from,omitempty"`
	Expires      int64  `json:"expires,omitempty"`
	// Account is set when the code was redeemed into an online account.
	Account string `json:"account,omitempty"`
}

func (record codeRecord) durationSeconds() int64 {
	return int64(codeDays(record.DurationDays)) * 86400
}

type batchRecord struct {
	DurationDays int    `json:"duration_days,omitempty"`
	Created      int64  `json:"created"`
	Count        int    `json:"count"`
	Note         string `json:"note,omitempty"`
}

type ledger struct {
	Sandbox      bool                      `json:"payment_sandbox,omitempty"`
	Purchases    map[string]purchaseRecord `json:"purchases,omitempty"`
	TrialMinutes int                       `json:"trial_minutes,omitempty"`
	Trials       []Trial                   `json:"trials,omitempty"`
	Codes        map[string]codeRecord     `json:"codes"`
	Expires      map[string]int64          `json:"expires"`
	Batches      map[string]batchRecord    `json:"batches,omitempty"`
	// Online accounts. Names maps a normalized username to its user ID,
	// Sessions maps a token digest to its session, and Owners records which
	// account a device's legacy activation was moved into.
	Users    map[string]userRecord    `json:"users,omitempty"`
	Names    map[string]string        `json:"names,omitempty"`
	Sessions map[string]sessionRecord `json:"sessions,omitempty"`
	Owners   map[string]string        `json:"owners,omitempty"`
}

func NewStore(dir string, key ed25519.PrivateKey) *Store { return &Store{dir: dir, key: key} }

func (s *Store) update(change func(*ledger) (bool, error)) error {
	return s.accessLedger(nil, change)
}

func (s *Store) accessLedger(cache *sessionCache, change func(*ledger) (bool, error)) error {
	if len(s.key) != ed25519.PrivateKeySize {
		return errors.New("invalid license signing key")
	}
	if err := host.EnsurePrivateDir(s.dir); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(s.dir, "ledger.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := lockLedger(lock); err != nil {
		return err
	}
	if cache != nil {
		// Synchronize Go memory access in addition to the OS ledger lock.
		cache.mu.Lock()
		defer cache.mu.Unlock()
	}
	path := filepath.Join(s.dir, "ledger.json")
	current := ledger{Sandbox: s.sandbox, Codes: map[string]codeRecord{}, Expires: map[string]int64{}}
	data, err := os.ReadFile(path)
	if err == nil && cache != nil && len(data) > 0 && bytes.Equal(data, cache.data) {
		current = cache.state
	} else if err == nil {
		if err := json.Unmarshal(data, &current); err != nil {
			return err
		}
		if current.Sandbox != s.sandbox {
			return errCommerceMode
		}
		// Earlier test ledgers predate the marker. Mock grants must never
		// be used to renew an account under a production signing key.
		if !s.sandbox {
			for _, purchase := range current.Purchases {
				if purchase.Receipt.Channel == "mock" {
					return errCommerceMode
				}
			}
		}
		if current.Codes == nil || current.Expires == nil {
			return errors.New("invalid activation ledger")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	changed, err := change(&current)
	if cache != nil {
		// Expiration cleanup and hourly session touches can mutate maps.
		// Never reuse those maps after a failed or pending write.
		if changed || err != nil {
			cache.data, cache.state = nil, ledger{}
		} else {
			cache.data, cache.state = data, current
		}
	}
	if err != nil || !changed {
		return err
	}
	return writeLedger(s.dir, path, current)
}

func writeLedger(dir, path string, value any) error {
	file, err := os.CreateTemp(dir, ".ledger-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err = host.ProtectFile(file.Name()); err == nil {
		err = json.NewEncoder(file).Encode(value)
	}
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := replaceLedger(file.Name(), path); err != nil {
		return err
	}
	return syncLedgerDirectory(dir)
}

func codeDigest(code string) string {
	normalized := strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(code)), "-", "")
	raw, err := hex.DecodeString(normalized)
	if len(normalized) != 32 || err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (s *Store) Issue() (string, error) {
	return s.IssueForDays(DefaultCodeDays)
}

func (s *Store) IssueForDays(days int) (string, error) {
	if !slices.Contains(CodeDurations(), days) {
		return "", ErrCodeDuration
	}
	return s.issue(func(*ledger) (codeRecord, error) {
		return codeRecord{Kind: KindCode, Issued: time.Now().Unix(), DurationDays: days}, nil
	})
}

func (s *Store) issue(prepare func(*ledger) (codeRecord, error)) (string, error) {
	codes, err := s.issueBatch(1, prepare)
	if err != nil {
		return "", err
	}
	return codes[0], nil
}

func (s *Store) IssueBatch(count int) ([]string, error) {
	return s.issueBatch(count, nil)
}

// IssueLabeled issues a named batch so administrators can find its codes
// later without the service keeping the codes themselves.
func (s *Store) IssueLabeled(count int, note string, now time.Time) (string, []string, error) {
	return s.IssueLabeledForDays(count, note, DefaultCodeDays, now)
}

func (s *Store) IssueLabeledForDays(count int, note string, days int, now time.Time) (string, []string, error) {
	if !slices.Contains(CodeDurations(), days) {
		return "", nil, ErrCodeDuration
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > MaxNoteLength {
		return "", nil, errors.New("备注过长")
	}
	var id string
	codes, err := s.issueBatch(count, func(state *ledger) (codeRecord, error) {
		var suffix [3]byte
		if _, err := rand.Read(suffix[:]); err != nil {
			return codeRecord{}, err
		}
		id = now.UTC().Format("20060102") + "-" + strings.ToUpper(hex.EncodeToString(suffix[:]))
		if state.Batches == nil {
			state.Batches = map[string]batchRecord{}
		}
		state.Batches[id] = batchRecord{Created: now.Unix(), Count: count, Note: note, DurationDays: days}
		return codeRecord{Kind: KindCode, Issued: now.Unix(), Batch: id, DurationDays: days}, nil
	})
	if err != nil {
		return "", nil, err
	}
	return id, codes, nil
}

// MaxNoteLength bounds batch notes, measured in characters.
const MaxNoteLength = 80

func (s *Store) issueBatch(count int, prepare func(*ledger) (codeRecord, error)) ([]string, error) {
	if count < 1 || count > MaxIssueBatch {
		return nil, errors.New("invalid activation code quantity")
	}
	codes := make([]string, 0, count)
	err := s.update(func(state *ledger) (bool, error) {
		codes = codes[:0]
		record := codeRecord{Kind: KindCode, Issued: time.Now().Unix()}
		if prepare != nil {
			var err error
			record, err = prepare(state)
			if err != nil {
				return false, err
			}
		}
		for len(codes) < count {
			var raw [16]byte
			if _, err := rand.Read(raw[:]); err != nil {
				return false, err
			}
			hexCode := strings.ToUpper(hex.EncodeToString(raw[:]))
			code := strings.Join([]string{hexCode[:8], hexCode[8:16], hexCode[16:24], hexCode[24:]}, "-")
			digest := codeDigest(code)
			if _, exists := state.Codes[digest]; exists {
				continue
			}
			record.Hint = hexCode[28:]
			state.Codes[digest] = record
			codes = append(codes, code)
		}
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	return codes, nil
}

func (s *Store) Redeem(code, device string, now time.Time) (string, error) {
	digest := codeDigest(code)
	if digest == "" || !ValidDevice(device) {
		return "", ErrInvalid
	}
	var token string
	err := s.update(func(state *ledger) (bool, error) {
		record, ok := state.Codes[digest]
		if !ok {
			return false, ErrInvalid
		}
		if record.Revoked != 0 {
			return false, ErrRevoked
		}
		if record.Device != "" {
			if record.Device != device {
				return false, ErrUsed
			}
			token = record.Token
			return s.redeemBound(state, digest, now), nil
		}
		seconds := record.durationSeconds()
		expires := max(now.Unix(), state.Expires[device]) + seconds
		token = Grant{Version: 1, Device: device, Expires: expires}.sign(s.key)
		record.Device, record.Token, record.Redeemed, record.Expires = device, token, now.Unix(), expires
		// An older client on a device already linked to an account still
		// extends that account, so the term is not lost when it upgrades.
		if owner := state.Owners[device]; owner != "" {
			if user, ok := state.Users[owner]; ok {
				user.extend(now, seconds, SourceCode, digest[:12], "")
				state.Users[owner] = user
				record.Account = owner
			}
		}
		state.Codes[digest] = record
		state.Expires[device] = expires
		return true, nil
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

// Transfer issues the remaining term to another device. Existing signed
// offline grants remain valid until their original expiry.
func (s *Store) Transfer(from, to string, now time.Time) (string, error) {
	if !ValidDevice(from) || !ValidDevice(to) || from == to {
		return "", errors.New("invalid source or destination device")
	}
	return s.issue(func(state *ledger) (codeRecord, error) {
		expires := state.Expires[from]
		if expires <= now.Unix() || state.Expires[to] > now.Unix() {
			return codeRecord{}, errors.New("transfer requires an active source and an inactive destination")
		}
		delete(state.Expires, from)
		state.Expires[to] = expires
		return codeRecord{Kind: KindTransfer, Issued: now.Unix(), From: from, Expires: expires,
			Device: to, Token: Grant{Version: 1, Device: to, Expires: expires}.sign(s.key)}, nil
	})
}

// Renew extends one device by a full term and returns a code that only that
// device can redeem. It serves support cases such as compensation.
func (s *Store) Renew(device string, now time.Time) (string, int64, error) {
	return s.RenewForDays(device, DefaultCodeDays, now)
}

// RenewForDays reserves the new device expiry at issuance. Redemption just
// delivers the signed grant and must never extend the term a second time.
func (s *Store) RenewForDays(device string, days int, now time.Time) (string, int64, error) {
	if !slices.Contains(CodeDurations(), days) {
		return "", 0, ErrCodeDuration
	}
	if !ValidDevice(device) {
		return "", 0, errors.New("设备编号无效")
	}
	var expires int64
	code, err := s.issue(func(state *ledger) (codeRecord, error) {
		base := max(now.Unix(), state.Expires[device])
		// A bound code carries an absolute expiry. Applying it to a longer
		// account via raiseTo would silently lose part or all of the credit.
		if owner := state.Owners[device]; owner != "" && state.Users[owner].Expires > base {
			return codeRecord{}, ErrAccountRenewal
		}
		expires = base + int64(days)*86400
		state.Expires[device] = expires
		return codeRecord{Kind: KindRenewal, DurationDays: days, Issued: now.Unix(), Expires: expires,
			Device: device, Token: Grant{Version: 1, Device: device, Expires: expires}.sign(s.key)}, nil
	})
	return code, expires, err
}

// Revoke disables an unused, unbound code. Redeemed codes cannot be revoked:
// their signed grants already live offline on the device.
func (s *Store) Revoke(id string, now time.Time) error {
	return s.update(func(state *ledger) (bool, error) {
		record, ok := state.Codes[id]
		switch {
		case !ok:
			return false, ErrNotFound
		case record.Revoked != 0:
			return false, nil
		case record.Device != "":
			return false, errors.New("已兑换或绑定设备的激活码不能停用")
		}
		record.Revoked = now.Unix()
		state.Codes[id] = record
		return true, nil
	})
}

// RevokeBatch disables every unused code of a batch and reports how many
// codes changed.
func (s *Store) RevokeBatch(batch string, now time.Time) (int, error) {
	changed := 0
	err := s.update(func(state *ledger) (bool, error) {
		if _, ok := state.Batches[batch]; !ok {
			return false, ErrNotFound
		}
		for id, record := range state.Codes {
			if record.Batch == batch && record.Device == "" && record.Revoked == 0 {
				record.Revoked = now.Unix()
				state.Codes[id] = record
				changed++
			}
		}
		return changed > 0, nil
	})
	return changed, err
}

// CodeID returns the ledger identifier of a code, or "" when malformed.
func CodeID(code string) string { return codeDigest(code) }

// CodeInfo is the administrator view of a code; it never includes the code
// or the signed grant.
type CodeInfo struct {
	DurationDays int    `json:"duration_days,omitempty"`
	ID           string `json:"id"`
	Kind         string `json:"kind"`
	Status       string `json:"status"`
	Hint         string `json:"hint,omitempty"`
	Batch        string `json:"batch,omitempty"`
	Issued       int64  `json:"issued,omitempty"`
	Redeemed     int64  `json:"redeemed,omitempty"`
	Revoked      int64  `json:"revoked,omitempty"`
	Device       string `json:"device,omitempty"`
	From         string `json:"from,omitempty"`
	Expires      int64  `json:"expires,omitempty"`
	Account      string `json:"account,omitempty"`
}

type BatchInfo struct {
	DurationDays int    `json:"duration_days"`
	ID           string `json:"id"`
	Created      int64  `json:"created"`
	Count        int    `json:"count"`
	Note         string `json:"note,omitempty"`
}

type Snapshot struct {
	TrialMinutes int
	Codes        []CodeInfo
	Expires      map[string]int64
	Batches      []BatchInfo
}

// Code statuses shown to administrators.
const (
	StatusUnused   = "unused"
	StatusRedeemed = "redeemed"
	StatusPending  = "pending"
	StatusRevoked  = "revoked"
)

func (record codeRecord) info(id string) CodeInfo {
	info := CodeInfo{ID: id, Kind: record.Kind, Hint: record.Hint, Batch: record.Batch, Issued: record.Issued,
		Redeemed: record.Redeemed, Revoked: record.Revoked, Device: record.Device, From: record.From, Expires: record.Expires, Account: record.Account}
	if info.Kind == "" {
		info.Kind = KindCode
	}
	if info.Kind == KindCode || info.Kind == KindRenewal {
		info.DurationDays = codeDays(record.DurationDays)
	}
	switch {
	case record.Revoked != 0:
		info.Status = StatusRevoked
	case record.Device == "":
		info.Status = StatusUnused
	case record.Redeemed != 0 || (info.Kind == KindCode && record.Token != ""):
		info.Status = StatusRedeemed
	default:
		info.Status = StatusPending
	}
	if info.Expires == 0 && record.Token != "" {
		if data, _, ok := strings.Cut(record.Token, "."); ok {
			if payload, err := encoding.DecodeString(data); err == nil {
				var grant Grant
				if json.Unmarshal(payload, &grant) == nil {
					info.Expires = grant.Expires
				}
			}
		}
	}
	return info
}

// Snapshot reads the ledger for administration without changing it.
func (s *Store) Snapshot() (Snapshot, error) {
	var snapshot Snapshot
	err := s.update(func(state *ledger) (bool, error) {
		snapshot.TrialMinutes = state.trialMinutes()
		snapshot.Codes = make([]CodeInfo, 0, len(state.Codes))
		for id, record := range state.Codes {
			snapshot.Codes = append(snapshot.Codes, record.info(id))
		}
		snapshot.Expires = make(map[string]int64, len(state.Expires))
		for device, expires := range state.Expires {
			snapshot.Expires[device] = expires
		}
		for id, batch := range state.Batches {
			snapshot.Batches = append(snapshot.Batches, BatchInfo{ID: id, Created: batch.Created, Count: batch.Count, Note: batch.Note, DurationDays: codeDays(batch.DurationDays)})
		}
		return false, nil
	})
	return snapshot, err
}

// redeemBound records the first redemption of a device-bound code.
func (s *Store) redeemBound(state *ledger, digest string, now time.Time) bool {
	record := state.Codes[digest]
	if record.Redeemed != 0 || record.Kind == "" || record.Kind == KindCode {
		return false
	}
	record.Redeemed = now.Unix()
	state.Codes[digest] = record
	return true
}
