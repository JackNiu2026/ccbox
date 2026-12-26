package workbench

import (
	"errors"
	"time"
)

type transferOwner struct {
	slot    string
	image   bool
	pid     int32
	window  uint32
	surface string
}

type pendingTransfer struct {
	owner   transferOwner
	expires time.Time
}

func desktopTransferSocket(slot string) (string, error) {
	if slot == "" {
		return "/run/cage-desktop/files.sock", nil
	}
	if id, ok := numberedDesktopSlot(slot); ok {
		return id.runtime() + "/files.sock", nil
	}
	return "", errors.New("桌面实例无效")
}

func (s *Server) bindTransfer(id string, owner transferOwner, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.transfers == nil {
		s.transfers = make(map[string]pendingTransfer)
	}
	for k, v := range s.transfers {
		if !now.Before(v.expires) {
			delete(s.transfers, k)
		}
	}
	if _, ok := s.transfers[id]; ok || len(s.transfers) >= 256 {
		return false
	}
	s.transfers[id] = pendingTransfer{owner, now.Add(35 * time.Minute)}
	return true
}

func (s *Server) takeTransfer(id string, owner transferOwner, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.transfers[id]
	if !ok || v.owner != owner {
		return false
	}
	delete(s.transfers, id)
	return now.Before(v.expires)
}

// The primary Linux chooser starts inside the guest, unlike host paste/drop.
// Accept only IDs observed on that socket. A stale upload must never fall back
// to the primary desktop after an instance has consumed its own binding.
func (s *Server) rememberDesktopChoosers(result map[string]any) {
	if s.macosGuest != nil || s.windowsGuest != nil {
		return
	}
	items, _ := result["uploads"].([]any)
	for _, v := range items {
		item, _ := v.(map[string]any)
		id, _ := item["id"].(string)
		kind, _ := item["kind"].(string)
		if browserFileID.MatchString(id) && (kind == "" || kind == "chooser") {
			s.bindTransfer(id, transferOwner{}, time.Now())
		}
	}
}

func (s *Server) fileTransferSlot(id string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.transfers[id]
	return v.owner.slot, ok && !v.owner.image && time.Now().Before(v.expires)
}

func (input imageInputRequest) owner() transferOwner {
	return transferOwner{slot: input.Desktop, image: true, window: input.Window, pid: input.PID, surface: input.Surface}
}
