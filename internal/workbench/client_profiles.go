package workbench

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/sylvinus/agent-vm/internal/cage"
)

const aiProfileFile = cage.ClientProfileIndex

var (
	aiID          = regexp.MustCompile("^[a-f0-9]{24}$")
	aiRequestID   = regexp.MustCompile("^[A-Za-z0-9_-]{8,96}$")
	errAIIndex    = errors.New("客户端资料索引损坏或无法读取，已保留原文件")
	errAIConflict = errors.New("资料或会话已变化，请刷新后重试")
)

func aiProvider(value string) bool {
	return value == "codex" || value == "antigravity" || value == "grok"
}

type aiProfile struct {
	CreatedAt   int64  `json:"createdAt,omitempty"`
	ArchivedAt  int64  `json:"archivedAt,omitempty"`
	ConfirmedAt int64  `json:"confirmedAt,omitempty"`
	Fresh       bool   `json:"fresh,omitempty"`
	Purging     bool   `json:"purging,omitempty"`
	PurgeID     string `json:"purgeId,omitempty"`
	ID          string `json:"id"`
	Provider    string `json:"provider"`
	Label       string `json:"label"`
	Archived    bool   `json:"archived"`
	Confirmed   bool   `json:"confirmed"` // User confirmation, never a vendor identity check.
}
type aiIndex struct {
	Binding  bool              `json:"binding,omitempty"`
	Disk     string            `json:"disk,omitempty"`
	Version  int               `json:"version"`
	Revision uint64            `json:"revision"`
	Profiles []aiProfile       `json:"profiles"`
	Defaults map[string]string `json:"defaultByProvider"`
	Last     map[string]string `json:"lastByProvider,omitempty"`
}

func (idx aiIndex) find(id string) *aiProfile {
	for i := range idx.Profiles {
		if idx.Profiles[i].ID == id {
			return &idx.Profiles[i]
		}
	}
	return nil
}
func (idx aiIndex) valid() bool {
	if idx.Binding && idx.Disk == "" || idx.Disk != "" && !aiID.MatchString(idx.Disk) {
		return false
	}
	if idx.Version != 1 || idx.Revision >= 1<<53 || idx.Profiles == nil || len(idx.Profiles) > 128 || idx.Defaults == nil {
		return false
	}
	ids := map[string]bool{}
	for i, p := range idx.Profiles {
		if p.Purging != (p.PurgeID != "") || p.Purging && (!p.Archived || !aiID.MatchString(p.PurgeID)) || p.Fresh && p.Confirmed {
			return false
		}
		if !aiProvider(p.Provider) || !aiID.MatchString(p.ID) || ids[p.ID] || p.Label == "" || strings.TrimSpace(p.Label) != p.Label || utf8.RuneCountInString(p.Label) > 48 ||
			strings.IndexFunc(p.Label, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) }) != -1 {
			return false
		}
		ids[p.ID] = true
		for _, other := range idx.Profiles[:i] {
			if !p.Archived && !other.Archived && p.Provider == other.Provider && strings.EqualFold(other.Label, p.Label) {
				return false
			}
		}
	}
	for _, choices := range []map[string]string{idx.Defaults, idx.Last} {
		for provider, id := range choices {
			p := idx.find(id)
			if p == nil || p.Archived || p.Provider != provider {
				return false
			}
		}
	}
	return true
}

func loadAIIndex(profile string) (aiIndex, error) {
	path := filepath.Join(profile, aiProfileFile)
	fi, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return aiIndex{Version: 1, Profiles: []aiProfile{}, Defaults: map[string]string{}}, nil
	}
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 128<<10 {
		return aiIndex{}, errAIIndex
	}
	data, err := os.ReadFile(path)
	var idx aiIndex
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err != nil || !utf8.Valid(data) || d.Decode(&idx) != nil || d.Decode(new(any)) != io.EOF || !idx.valid() {
		return aiIndex{}, errAIIndex
	}
	return idx, nil
}

type aiMutation struct {
	Ticket    string  `json:"ticket,omitempty"`
	RequestID string  `json:"requestId"`
	Revision  *uint64 `json:"revision"`
	Provider  string  `json:"provider"`
	Label     string  `json:"label"`
	Action    string  `json:"action"`
}

// All writers, including cold migration, serialize on Server.op. The disk
// revision also guards retries after process restart. No guest files are
// removed by archiving, nor does creating a profile change the default.
func (idx *aiIndex) apply(id string, m aiMutation, active string) error {
	if m.Revision == nil || *m.Revision != idx.Revision {
		return errAIConflict
	}
	invalid := errors.New("请检查操作和资料名称，名称须在同平台内唯一且不超过 48 个字符")
	if id == "" {
		if m.Action != "" || !aiProvider(m.Provider) || len(idx.Profiles) >= 128 {
			return invalid
		}
		idx.Profiles = append(idx.Profiles, aiProfile{Fresh: true, CreatedAt: time.Now().Unix(), ID: randomToken()[:24], Provider: m.Provider, Label: strings.TrimSpace(m.Label)})
	} else {
		p := idx.find(id)
		if p == nil || m.Provider != "" || (m.Action != "rename" && m.Label != "") || p.Purging || (m.Action != "rename" && p.Archived != (m.Action == "restore")) {
			return invalid
		}
		switch m.Action {
		case "rename":
			p.Label = strings.TrimSpace(m.Label)
		case "set-default":
			idx.Defaults[p.Provider] = id
		case "confirm":
			if active != id {
				return errAIConflict
			}
			p.Fresh = false
			p.Confirmed = true
			p.ConfirmedAt = time.Now().Unix()
		case "unconfirm":
			p.Confirmed = false
			p.ConfirmedAt = 0
		case "archive":
			if active == id {
				return errors.New("请先停止正在使用这份资料的客户端")
			}
			p.Archived = true
			p.ConfirmedAt = 0
			p.ArchivedAt = time.Now().Unix()
			p.Confirmed = false
			if idx.Last[p.Provider] == id {
				delete(idx.Last, p.Provider)
			}
			if idx.Defaults[p.Provider] == id {
				delete(idx.Defaults, p.Provider)
			}
		case "restore":
			p.Archived = false
			p.ArchivedAt = 0
		default:
			return invalid
		}
	}
	idx.Revision++
	if !idx.valid() {
		return invalid
	}
	return nil
}

func (s *Server) aiProfiles(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		idx, err := loadAIIndex(s.profile)
		if err != nil {
			http.Error(w, errAIIndex.Error(), 409)
			return
		}
		jsonReply(w, idx)
		return
	}
	var m aiMutation
	if !readJSON(w, r, &m) {
		return
	}
	if !aiRequestID.MatchString(m.RequestID) {
		http.Error(w, "请求编号无效", 400)
		return
	}
	if !s.op.TryLock() {
		http.Error(w, "另一项工作正在进行，请稍后重试", 409)
		return
	}
	defer s.op.Unlock()
	idx, err := loadAIIndex(s.profile)
	if err != nil {
		http.Error(w, errAIIndex.Error(), 409)
		return
	}
	id := r.PathValue("id")
	body, _ := json.Marshal(m)
	digest := sha256.Sum256(append(body, id...))
	last := s.aiClients.last
	if last.id == m.RequestID {
		if digest != last.digest || idx.Revision != last.revision {
			http.Error(w, errAIConflict.Error(), 409)
			return
		}
		jsonReply(w, idx)
		return
	}
	var active string
	if p := idx.find(id); p != nil && (m.Action == "confirm" || m.Action == "archive") && s.vmRunning() {
		state, err := s.aiSnapshot(r.Context())
		if err != nil {
			http.Error(w, err.Error(), 503)
			return
		}
		if state[p.Provider].Unavailable {
			http.Error(w, errAIProbe.Error(), 503)
			return
		}
		if session := state[p.Provider].Session; session != nil {
			active = session.ProfileID
		}
	}
	if m.Action == "prepare-purge" || m.Action == "purge" {
		done, problem := s.purgeAI(w, r, &idx, id, m)
		if problem != nil {
			http.Error(w, problem.Error(), 409)
			return
		}
		if !done {
			return
		}
	} else if m.Ticket != "" {
		http.Error(w, "无效的确认票据", 400)
		return
	} else if err = idx.apply(id, m, active); err != nil {
		http.Error(w, err.Error(), 409)
		return
	}
	// Once guest cleanup has succeeded, finish the matching index transaction
	// even if the caller closed its window in the meantime.
	if r.Context().Err() != nil && m.Action != "purge" {
		return
	}
	if writePrivate(filepath.Join(s.profile, aiProfileFile), idx) != nil {
		http.Error(w, "资料未保存，请检查存储空间和权限", 500)
		return
	}
	saved, err := loadAIIndex(s.profile)
	if err != nil || idx.Revision != saved.Revision {
		http.Error(w, errAIIndex.Error(), 500)
		return
	}
	s.aiClients.last = aiReplay{m.RequestID, digest, saved.Revision}
	jsonReply(w, saved)
}

type aiReplay struct {
	id       string
	digest   [32]byte
	revision uint64
}
