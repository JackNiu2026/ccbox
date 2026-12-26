package workbench

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"al.essio.dev/pkg/shellescape"
	"github.com/sylvinus/agent-vm/internal/paths"
)

//go:embed share_guard.py
var shareGuard string

func shareRepairEligible(layout, container bool, b guestObservation) bool {
	return layout && !container && !b.SharedFile && b.SharedFileStatus == "missing" && b.PrivateFile == "unreachable"
}

// The client cannot supply a path. Every request repeats the live checks under
// the lifecycle lock with the network gate closed, even after a recent report.
func (s *Server) repairShare(w http.ResponseWriter, r *http.Request) {
	if !s.hasTrustedView(r) {
		http.Error(w, "请在已信任的 CCBox 窗口重新连接共享目录", http.StatusForbidden)
		return
	}
	if !readJSON(w, r, &struct{}{}) {
		return
	}
	s.launch(w, "safety", func() error { return s.runSafetyCheckWithRepair(true) })
}

func shareRepairScript(target, root string) string {
	// Only the read-only guard runs as root. Never detach an existing mount.
	return "test \"$(id -u)\" -gt 0 && sudo -n /usr/bin/python3 -I -S -B -c " + shellescape.Quote(shareGuard) + " " + shellescape.Quote(target) + " >/dev/null && exec sshfs " + shellescape.Quote(":"+filepath.ToSlash(root)) + " " + shellescape.Quote(target) + " -o " + projectShareOptions(false)
}

func shareAlive(p *projectShare) bool {
	if p == nil {
		return false
	}
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

func (s *Server) keepRepair(ctx context.Context, p *projectShare) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil || s.closing || shareAlive(s.repairedShare) || !shareAlive(p) {
		return false
	}
	s.repairedShare = p
	return true
}

func (s *Server) recoverMissingShare(parent context.Context, root string, probe *os.File, challenge string) error {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	checked, err := validateWorkspace(root, s.profile)
	if err != nil || !paths.Equal(checked, root) || root != s.environmentDir() || filepath.Dir(probe.Name()) != root {
		return errors.New("共享目录已变化，请核对原目录")
	}
	original, err := probe.Stat()
	current, statErr := os.Lstat(probe.Name())
	if err != nil || statErr != nil || !current.Mode().IsRegular() || !os.SameFile(original, current) {
		return errors.New("共享目录校验文件已变化，请重新检测")
	}
	s.mu.Lock()
	busy := s.closing || shareAlive(s.repairedShare)
	s.mu.Unlock()
	if busy || ctx.Err() != nil {
		return errors.New("已有共享连接或操作已取消")
	}
	target := guestPath(root)
	cmd := s.sshCommand(s.lifetimeContext(), "-T", s.sshTarget(), "--", shareRepairScript(target, checked))
	p, err := startProjectTransport(cmd, checked, false)
	if err != nil {
		return errors.New("无法连接共享目录，原有文件和会话已保留")
	}
	adopted := false
	defer func() {
		if !adopted {
			p.close()
		}
	}()
	verify := "mountpoint -q " + shellescape.Quote(target) + " && test \"$(cat " + shellescape.Quote(guestPath(probe.Name())) + ")\" = " + shellescape.Quote(challenge)
	for {
		select {
		case <-ctx.Done():
			return errors.New("共享目录恢复超时，已保留原目录与会话")
		case <-p.done:
			return errors.New("无法确认共享目录为空且未被占用，请检查目录和挂载状态")
		case <-time.After(150 * time.Millisecond):
			if _, err = s.guestQuick(ctx, verify); err == nil {
				adopted = s.keepRepair(ctx, p)
				if !adopted {
					return errors.New("共享连接已变化，请重新检测")
				}
				return nil
			}
		}
	}
}
