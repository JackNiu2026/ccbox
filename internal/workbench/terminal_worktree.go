package workbench

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/gitguard"
	"github.com/sylvinus/agent-vm/internal/paths"
)

var (
	treeName       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
	deviceName     = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])$`)
	errTreeLost    = errors.New("独立工作树已移动、缺失或不再属于原项目。请恢复原目录后重试，会话历史已保留。")
	errTreeProject = errors.New("独立工作树需要可写的 Git 主仓库根目录和已提交的版本。")
	errTreeBusy    = errors.New("此工作树名称已被使用，请换一个名称或重新打开原会话。")
)

func validWorktreeName(name string) bool {
	return treeName.MatchString(name) && strings.Trim(name, "0123456789") != "" && !deviceName.MatchString(name)
}

func (r *terminalRequest) normalizeWorktree(launcher string) error {
	if r.Worktree == nil {
		return nil
	}
	if r.Kind != "claude" || r.sharedID != "" || launcher != "claude" {
		return errors.New("独立工作树仅支持新建使用官方 claude 命令的终端。")
	}
	name := *r.Worktree
	if name == "" {
		name = "task-" + randomToken()[:12]
	}
	if !validWorktreeName(name) {
		return errors.New("工作树名称请使用 1 至 64 个英文字母、数字、短横线或下划线，以字母或数字开头，避免纯数字和系统保留名。")
	}
	r.Worktree = &name
	return nil
}

func (m *terminalManager) usesWorktree(workspace, name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.sessions {
		t.mu.Lock()
		used := !t.closed && !t.conversationEnded && paths.Equal(t.workspace, workspace) && strings.EqualFold(t.worktree, name)
		t.mu.Unlock()
		if used {
			return true
		}
	}
	return false
}

func discoveredWorktree(root, cwd string) string {
	if root == "" || cwd == "" || !path.IsAbs(root) || path.Clean(cwd) != cwd {
		return ""
	}
	rest, ok := strings.CutPrefix(cwd, path.Join(root, ".claude", "worktrees")+"/")
	name, _, _ := strings.Cut(rest, "/")
	if !ok || !validWorktreeName(name) {
		return ""
	}
	return name
}

// Project authorization stays on the parent. Only the launch cwd and the
// session record are bound to the child. Never infer a replacement cwd.
func (s *Server) checkWorktree(ctx context.Context, workspace, name, cwd string, fresh bool) error {
	if s.macosGuest != nil || s.windowsGuest != nil {
		return errors.New("独立工作树需要 Linux 客机。")
	}
	base := s.cliWorkspace(workspace)
	if !validWorktreeName(name) || !fresh && discoveredWorktree(base, cwd) != name {
		return errTreeLost
	}
	if s.terminals.usesWorktree(workspace, name) {
		return errTreeBusy
	}
	if !isClientMountPath(workspace) {
		ro, err := s.fileAccess(workspace, false)
		if err != nil {
			return err
		}
		if ro {
			return errTreeProject
		}
		if fi, err := os.Lstat(filepath.Join(workspace, ".git")); err != nil || !fi.IsDir() {
			return errTreeProject
		}
		if fresh {
			if err := checkTreeGit(ctx, workspace); err != nil {
				return err
			}
		}
	}
	// Remote folders exist only inside the Linux guest. Check both sides of
	// the Git registration there, before handing a session to a new terminal.
	query := map[string]any{"worktree_base": base, "worktree": name, "workspace": cwd, "new_worktree": fresh}
	var state struct {
		Status string `json:"status"`
	}
	if err := s.runCLIChannel(ctx, "worktree", query, &state); err != nil {
		return err
	}
	switch state.Status {
	case "ok":
		return nil
	case "busy":
		return errTreeBusy
	}
	if fresh {
		return errTreeProject
	}
	return errTreeLost
}

func checkTreeGit(ctx context.Context, workspace string) error {
	deadline, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	home, err := os.UserHomeDir()
	if err != nil {
		return errTreeProject
	}
	shares := gitguard.Shares(workspace, nil)
	if len(shares) != 1 {
		return errTreeProject
	}
	scan := gitguard.Scan(deadline, shares, home)
	if deadline.Err() != nil || len(scan.Hooks) > 0 || len(scan.Risks(scan.Names())) > 0 {
		return errors.New("Git 共享检查未通过，请检查项目的钩子、配置与共享权限。")
	}
	return nil
}

func (s *Server) bindWorktree(r *mobileRecord, payload map[string]any) {
	if r.Worktree != "" {
		payload["worktree_base"] = s.cliWorkspace(r.Workspace)
		payload["worktree"] = r.Worktree
		payload["workspace"] = r.GuestWorkspace
	}
}
