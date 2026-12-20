package workbench

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/paths"
)

const (
	shareRead  = "read"
	shareWrite = "write"
	shareOff   = "off"
)

var errShareDisabled = errors.New("文件夹共享已暂停或禁止，请在共享文件管理中恢复访问")

type sharedFolder struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
}

type fileGrant struct {
	sharedFolder
	Project   bool   `json:"project"`
	Temporary bool   `json:"temporary"`
	Internal  bool   `json:"internal,omitempty"`
	Connected bool   `json:"connected"`
	GuestPath string `json:"guest_path,omitempty"`
	Problem   string `json:"problem,omitempty"`
	Approval  string `json:"approval,omitempty"`
}

type filePlan struct {
	Saved   sharedProjects `json:"-"`
	Session []sharedFolder `json:"-"`
	Paused  bool           `json:"paused"`
	Folders []fileGrant    `json:"folders"`
}

func validShareMode(mode string) bool {
	return mode == shareRead || mode == shareWrite || mode == shareOff
}

// Keep ordinary grants out of Paths: older project code treats every path as a
// workspace (including the saved selection of profiles predating projects.json).
func (s *Server) filePlan() (filePlan, error) {
	saved, err := s.readSharedProjects()
	if err != nil {
		return filePlan{}, err
	}
	s.mu.Lock()
	current := s.preferences.Workspace
	session := slices.Clone(s.sessionFolders)
	s.mu.Unlock()
	p := filePlan{Saved: saved, Session: session, Paused: saved.Paused, Folders: []fileGrant{}}
	internal := s.environmentDir()
	for _, path := range append(slices.Clone(saved.Paths), current) {
		if path == "" || isClientMountPath(path) || p.find(path) != nil {
			continue
		}
		mode, ok := saved.Access[path]
		if !ok {
			mode = shareWrite
		}
		if !validShareMode(mode) {
			return filePlan{}, errors.New("项目共享权限无效，请检查项目配置")
		}
		p.Folders = append(p.Folders, fileGrant{sharedFolder: sharedFolder{path, mode}, Project: true, Internal: paths.Equal(path, internal)})
	}
	for i, list := range [][]sharedFolder{saved.Folders, session} {
		for _, folder := range list {
			if !filepath.IsAbs(folder.Path) || !validShareMode(folder.Mode) || p.find(folder.Path) != nil {
				return filePlan{}, errors.New("共享文件夹配置无效或重复")
			}
			p.Folders = append(p.Folders, fileGrant{sharedFolder: folder, Temporary: i == 1})
		}
	}
	return p, nil
}

func (p filePlan) find(path string) *fileGrant {
	for i := range p.Folders {
		if paths.Equal(p.Folders[i].Path, path) {
			return &p.Folders[i]
		}
	}
	return nil
}

func (p filePlan) overlaps(path string, excludeSelf bool) error {
	for _, f := range p.Folders {
		if excludeSelf && paths.Equal(f.Path, path) {
			continue
		}
		if cage.StoragePathsOverlap(path, f.Path) {
			return errors.New("此目录与已授权文件夹重叠，请先解除冲突的共享：" + f.Path)
		}
	}
	return nil
}

// Pending approvals can have a transport before the group is committed.
func (s *Server) checkActiveOverlap(path string, excludeSelf, revoking bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for other := range s.projectShares {
		if excludeSelf && other == path {
			continue
		}
		if revoking && !cage.StorageContains(other, path) {
			continue
		}
		if cage.StoragePathsOverlap(path, other) {
			return errors.New("此目录与活动共享重叠，请先结束相关共享")
		}
	}
	return nil
}

// Check the original grant as well as the resolved path. A directory replaced
// by a symlink must never inherit a more permissive mode on reconnect.
func (s *Server) fileAccess(path string, ordinary bool) (bool, error) {
	if paths.Equal(path, s.environmentDir()) && !ordinary {
		return false, nil
	}
	p, err := s.filePlan()
	if err != nil {
		return false, err
	}
	f := p.find(path)
	if p.Paused || f != nil && f.Mode == shareOff {
		return false, errShareDisabled
	}
	if ordinary && f == nil || f != nil && f.Project == ordinary {
		return false, errors.New("此目录的共享类型与授权不一致，请在共享文件管理中核对")
	}
	if f == nil {
		// Existing project flows authorize new folders only after validation.
		if err := p.overlaps(path, false); err != nil {
			return false, err
		}
		return false, s.checkActiveOverlap(path, true, false)
	}
	return f.Mode == shareRead, nil
}

func (s *Server) describeShares(p *filePlan) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range p.Folders {
		f := &p.Folders[i]
		for _, e := range s.projectErrors {
			if e.Path == f.Path {
				f.Problem = e.Message
			}
		}
		if f.Internal || f.Mode == shareOff || p.Paused {
			continue
		}
		share := s.projectShares[f.Path]
		if share == nil {
			continue
		}
		select {
		case <-share.done:
			continue
		default:
		}
		f.Approval = share.approval
		if !s.ready || f.Approval != "" || share.readOnly != (f.Mode == shareRead) {
			continue
		}
		f.Connected = true
		switch {
		case share.windowsProject != nil:
			f.GuestPath = share.windowsProject.Path
		case s.macosGuest != nil:
			f.GuestPath = macOSProjectPath(s.macosGuest.User, f.Path)
		default:
			f.GuestPath = guestPath(f.Path)
		}
	}
}

type fileChange struct {
	Action    string `json:"action"`
	Path      string `json:"path"`
	Mode      string `json:"mode"`
	Temporary bool   `json:"temporary"`
}

func (s *Server) fileSharesHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.hasTrustedView(r) || s.desktopEntry || !s.localVMStorage() || s.windowsGuest != nil && s.windowsGuest.Remote() {
		http.Error(w, "共享文件管理仅限本机 CCBox 窗口", http.StatusForbidden)
		return
	}
	var change fileChange
	if r.Method == http.MethodPost {
		if !readJSON(w, r, &change) {
			return
		}
		if !s.op.TryLock() {
			http.Error(w, "环境正在处理其他操作，请稍后重试", 409)
			return
		}
		defer s.op.Unlock()
		s.mu.Lock()
		closing, ready := s.closing, s.ready
		s.mu.Unlock()
		if closing || s.busy() {
			http.Error(w, "环境正在处理其他操作，请稍后重试", 409)
			return
		}
		if err := s.requireStorageReady(); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		if err := s.changeFileShare(r.Context(), change, ready); err != nil {
			requestError(w, err)
			return
		}
	}
	p, err := s.filePlan()
	if err != nil {
		requestError(w, err)
		return
	}
	s.describeShares(&p)
	jsonReply(w, p)
}

// Called under s.op. Persist restrictions before reconnecting and never fall
// back to an older writable mount if a new connection cannot be established.
func (s *Server) changeFileShare(ctx context.Context, c fileChange, ready bool) error {
	p, err := s.filePlan()
	if err != nil {
		return err
	}
	saved := p.Saved
	// A selected pre-groups workspace may never have been written to Paths.
	// Keep it discoverable if switching workspaces while it is disabled.
	for _, f := range p.Folders {
		if f.Project && !f.Internal && !slices.Contains(saved.Paths, f.Path) {
			saved.Paths = append(saved.Paths, f.Path)
		}
	}
	session := p.Session
	sessionOnly := false
	path := c.Path
	var detach []string
	var connect []fileGrant
	checkIdle := func(path string) error {
		folders, err := s.projectFolders(path)
		if err != nil {
			return err
		}
		return s.checkProjectFoldersIdle(ctx, folders, ready)
	}
	switch c.Action {
	case "add":
		if c.Mode == "" {
			c.Mode = shareRead
		}
		if strings.TrimSpace(path) == "" || !filepath.IsAbs(path) || c.Mode != shareRead && c.Mode != shareWrite {
			return errors.New("请选择本机文件夹和共享权限")
		}
		if c.Temporary && (!ready || p.Paused) {
			return errors.New("请先启动环境并恢复共享，再添加临时授权")
		}
		path, err = validateWorkspace(path, s.profile)
		if err != nil {
			return err
		}
		if cage.StoragePathsOverlap(path, s.environmentDir()) {
			return errors.New("不能共享环境内部传输目录或其上级目录")
		}
		if err := p.overlaps(path, false); err != nil {
			return err
		}
		if err := s.checkActiveOverlap(path, false, false); err != nil {
			return err
		}
		folder := sharedFolder{path, c.Mode}
		sessionOnly = c.Temporary
		if c.Temporary {
			session = append(session, folder)
		} else {
			saved.Folders = append(saved.Folders, folder)
		}
		connect = append(connect, fileGrant{sharedFolder: folder})
	case "mode", "remove", "retry":
		f := p.find(path)
		if f == nil || f.Internal {
			return errors.New("请选择已授权的本机文件夹")
		}
		path = f.Path
		if c.Action == "retry" {
			if !ready || p.Paused || f.Mode == shareOff {
				return errShareDisabled
			}
			err := s.ensureFolder(path, !f.Project)
			s.setProjectError(path, err)
			if errors.Is(err, errMacOSProjectApproval) {
				ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
				defer cancel()
				_, err = s.guestControl(ctx, "/usr/bin/open -a /Applications/CageProjectAccess.app", "macos-project-approval")
			}
			return err
		}
		if c.Action == "remove" && f.Project {
			return errors.New("请通过编辑项目解除绑定或移除项目")
		}
		if c.Action == "mode" {
			if !validShareMode(c.Mode) {
				return errors.New("无效的共享权限")
			}
			if c.Mode == f.Mode {
				return nil
			}
			if cage.StoragePathsOverlap(path, s.environmentDir()) {
				return errors.New("不能单独调整环境内部传输目录的权限")
			}
			// Older profiles may already contain nested projects. Allow
			// revoking the ancestor while preserving independent child grants.
			// An enabled ancestor would still expose a restricted child.
			for _, other := range p.Folders {
				if paths.Equal(other.Path, path) {
					continue
				}
				if other.Mode != shareOff && cage.StorageContains(other.Path, path) ||
					c.Mode != shareOff && cage.StorageContains(path, other.Path) {
					return errors.New("此目录与已授权文件夹重叠，请先解除冲突的共享：" + other.Path)
				}
			}
			if err := s.checkActiveOverlap(path, true, c.Mode == shareOff); err != nil {
				return err
			}
			if c.Mode != shareOff {
				current, err := validateWorkspace(path, s.profile)
				if err != nil {
					return err
				}
				if !paths.Equal(path, current) {
					return errors.New("文件夹路径已变化，请重新授权")
				}
			}
		}
		if f.Project && !p.Paused && f.Mode != shareOff {
			if err := checkIdle(path); err != nil {
				return err
			}
		}
		detach = []string{path}
		if f.Project {
			if saved.Access == nil {
				saved.Access = map[string]string{}
			}
			if c.Mode == shareWrite {
				delete(saved.Access, path)
			} else {
				saved.Access[path] = c.Mode
			}
		} else {
			folders := &saved.Folders
			if f.Temporary {
				folders = &session
				sessionOnly = true
			}
			i := slices.IndexFunc(*folders, func(item sharedFolder) bool { return item.Path == path })
			if i < 0 {
				return errors.New("文件夹已移除")
			}
			if c.Action == "remove" {
				*folders = slices.Delete(*folders, i, i+1)
			} else {
				(*folders)[i].Mode = c.Mode
			}
		}
		if c.Action == "mode" && c.Mode != shareOff {
			connect = append(connect, *f)
		}
	case "pause", "resume":
		saved.Paused = c.Action == "pause"
		if saved.Paused == p.Paused {
			return nil
		}
		if saved.Paused {
			s.mu.Lock()
			for path := range s.projectShares {
				if !paths.Equal(path, s.environmentDir()) {
					detach = append(detach, path)
				}
			}
			s.mu.Unlock()
		}
		var projects []string
		for _, f := range p.Folders {
			if f.Internal {
				continue
			}
			if saved.Paused {
				if f.Project && f.Mode != shareOff {
					projects = append(projects, f.Path)
				}
				if !slices.Contains(detach, f.Path) {
					detach = append(detach, f.Path)
				}
			} else if f.Mode != shareOff {
				connect = append(connect, f)
			}
		}
		if err := s.checkProjectFoldersIdle(ctx, projects, ready); err != nil {
			return err
		}
	default:
		return errors.New("未知的共享操作")
	}
	if sessionOnly {
		s.mu.Lock()
		s.sessionFolders = session
		s.mu.Unlock()
	} else if err := writePrivate(filepath.Join(s.profile, "projects.json"), saved); err != nil {
		return err
	}
	s.detachProjectFolders(detach)
	if ready && !saved.Paused {
		for _, f := range connect {
			err := s.ensureFolder(f.Path, !f.Project)
			s.setProjectError(f.Path, err)
		}
	}
	return nil
}
