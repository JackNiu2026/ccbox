package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"al.essio.dev/pkg/shellescape"
	"github.com/lima-vm/sshocker/pkg/reversesshfs"
	"github.com/sylvinus/agent-vm/internal/paths"
)

// connectProject is the shared project entry point. Callers hold the lifecycle
// lock. Consumers may reconnect an existing grant; only adding a project grants
// access to a new host directory.
func (s *Server) connectProject(path string, add bool) (string, error) {
	if path == "" {
		path = s.workspace()
	}
	if isClientMountPath(path) {
		return s.clientMountWorkspace(path)
	}
	original := path
	path, err := validateWorkspace(path, s.profile)
	if err != nil {
		return "", err
	}
	if !paths.Equal(original, path) {
		p, err := s.filePlan()
		if err != nil {
			return "", err
		}
		if p.find(original) != nil {
			return "", errors.New("文件夹路径已变化，请重新授权")
		}
	}
	if !add {
		if path, err = s.projectWorkspace(path); err != nil {
			return "", err
		}
	}
	if err = s.ensureProjectShare(path); err != nil {
		return "", err
	}
	if !add {
		folders, err := s.projectFolders(path)
		if err != nil {
			return "", err
		}
		for _, folder := range folders {
			if folder != path {
				if err := s.ensureProjectShare(folder); err != nil && !errors.Is(err, errShareDisabled) {
					return "", err
				}
			}
		}
	}
	if add {
		if err = s.rememberSharedProject(path); err != nil {
			return "", err
		}
	}
	return path, nil
}

func (s *Server) openProject(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Workspace string `json:"workspace"`
		Add       bool   `json:"add"`
		Activate  bool   `json:"activate"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if input.Workspace == "" {
		http.Error(w, "请选择项目文件夹", 400)
		return
	}
	if !s.op.TryLock() {
		w.Header().Set("X-Cage-Recovery", "project-operation-busy")
		http.Error(w, "另一个操作仍在进行，请稍候", 409)
		return
	}
	defer s.op.Unlock()
	s.mu.Lock()
	ready, closing, preferences := s.ready, s.closing, s.preferences
	s.mu.Unlock()
	if closing || !ready || s.busy() {
		http.Error(w, "环境尚未就绪或正在处理其他操作，请稍后重试", 409)
		return
	}
	workspace, err := s.connectProject(input.Workspace, input.Add)
	if err != nil {
		s.projectConnectionError(w, err, input.Workspace)
		return
	}
	if input.Activate && isClientMountPath(workspace) {
		s.mu.Lock()
		if m := s.clientMounts[workspace]; m == nil || !m.live() {
			s.mu.Unlock()
			requestError(w, errClientMountGone)
			return
		}
		s.clientWorkspace = workspace
		s.mu.Unlock()
	} else if input.Activate {
		preferences.Workspace = workspace
		if err = writePrivate(filepath.Join(s.profile, "workbench.json"), preferences); err != nil {
			requestError(w, err)
			return
		}
		s.mu.Lock()
		s.clientWorkspace = ""
		s.preferences.Workspace = workspace
		s.mu.Unlock()
	}
	jsonReply(w, map[string]string{"workspace": workspace})
}

type projectTransport struct {
	io.ReadCloser
	io.WriteCloser
}

func (p projectTransport) Close() error { _ = p.ReadCloser.Close(); return p.WriteCloser.Close() }

// Capture from the handle. On Windows a path-only Stat can defer reading
// the file ID until after a replacement directory has taken the old name.
func projectDirectoryIdentity(path string) (os.FileInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Stat()
}

type projectShare struct {
	origin         os.FileInfo
	readOnly       bool
	probe          atomic.Pointer[projectProbe]
	cmd            *exec.Cmd
	transport      projectTransport
	done           chan struct{}
	once           sync.Once
	detach         func()
	approval       string
	approvalTimer  *time.Timer
	windowsProject *windowsProjectBinding
	stderr         *fileControlStderr
}

type projectProbe struct {
	path, challenge string
	temporary       bool
}

func newProjectProbe(root string, readOnly bool) (*projectProbe, error) {
	p := &projectProbe{challenge: randomToken()}
	if readOnly {
		// Check that the caller can actually open the selected directory.
		dir, err := os.Open(root)
		if err != nil {
			return nil, err
		}
		_, err = dir.Readdirnames(1)
		dir.Close()
		if err != nil && err != io.EOF {
			return nil, err
		}
		p.path = filepath.Join(root, ".cage-mount-probe-"+randomToken())
		return p, nil
	}
	f, err := os.CreateTemp(root, ".cage-mount-probe-*")
	if err != nil {
		return nil, err
	}
	p.path, p.temporary = f.Name(), true
	_, err = f.WriteString(p.challenge)
	if err = errors.Join(err, f.Close()); err != nil {
		p.remove()
		return nil, err
	}
	return p, nil
}

func (p *projectProbe) remove() {
	if p.temporary {
		_ = os.Remove(p.path)
	}
}

func (p *projectShare) serveProject(root string, virtual bool) {
	if p.readOnly {
		_ = reversesshfs.ServeReadOnlyWithProbe(p.transport, root, virtual, func(name string) string {
			if probe := p.probe.Load(); probe != nil && name == filepath.Base(probe.path) {
				return probe.challenge
			}
			return ""
		})
		return
	}
	if virtual {
		_ = reversesshfs.ServeConfinedVirtual(p.transport, root, p.readOnly, nil)
	} else {
		_ = reversesshfs.ServeConfined(p.transport, root, p.readOnly, nil)
	}
}

func (p *projectShare) stop() {
	p.once.Do(func() {
		if p.cmd != nil && p.cmd.Process != nil {
			_ = p.cmd.Process.Kill()
		}
		if p.transport.ReadCloser != nil {
			_ = p.transport.Close()
		}
	})
}

func (p *projectShare) close() {
	if p.approvalTimer != nil {
		p.approvalTimer.Stop()
	}
	p.stop()
	if p.done != nil {
		<-p.done
	}
	if p.detach != nil {
		p.detach()
	}
}

// The local SFTP server owns the host authorization boundary for both macOS
// and Linux mounts. The remote shell receives only that directory's byte stream.
func startProjectTransport(cmd *exec.Cmd, path string, readOnly bool) (*projectShare, error) {
	origin, err := projectDirectoryIdentity(path)
	if err != nil {
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	input, err := cmd.StdinPipe()
	if err != nil {
		_ = output.Close()
		return nil, err
	}
	share := &projectShare{origin: origin, readOnly: readOnly, cmd: cmd, transport: projectTransport{output, input}, done: make(chan struct{})}
	if err = cmd.Start(); err != nil {
		_ = share.transport.Close()
		return nil, err
	}
	keepShareResponsive(cmd.Process)
	go func() {
		defer close(share.done)
		share.serveProject(path, false)
		share.stop()
		_ = cmd.Wait()
	}()
	return share, nil
}

// Called under the lifecycle lock. Each SFTP server is rooted in exactly the
// directory the user opened; switching projects keeps existing mounts alive.
func (s *Server) ensureProjectShare(path string) error {
	return s.ensureFolder(path, false)
}

func (s *Server) ensureFolder(path string, ordinary bool) (returned error) {
	s.mu.Lock()
	closing := s.closing
	s.mu.Unlock()
	if closing {
		return errJobsClosed
	}
	original := path
	path, err := validateWorkspace(path, s.profile)
	if err != nil {
		return err
	}
	if !paths.Equal(original, path) {
		return errors.New("文件夹路径已变化，请重新授权")
	}
	readOnly, err := s.fileAccess(path, ordinary)
	if err != nil {
		return err
	}
	defer func() {
		if returned != nil {
			if _, err := s.projectWorkspace(path); err != nil {
				return
			}
		}
		s.setProjectError(path, returned)
	}()
	s.mu.Lock()
	existing := s.projectShares[path]
	s.mu.Unlock()
	// A reconnect must not silently transfer a grant to a different folder.
	if existing != nil && existing.origin != nil {
		now, err := projectDirectoryIdentity(path)
		if err != nil {
			return err
		}
		if !os.SameFile(existing.origin, now) {
			existing.stop()
			return errors.New("文件夹路径已变化，请重新授权")
		}
	}
	if existing != nil && existing.readOnly != readOnly {
		s.detachProjectFolders([]string{path})
	}
	if s.windowsGuest != nil {
		return s.ensureWindowsProjectShare(path, readOnly)
	}
	if s.macosGuest != nil {
		return s.mountMacOSProject(path, readOnly)
	}
	if path == s.environmentDir() {
		return nil
	}

	s.mu.Lock()
	current := s.projectShares[path]
	s.mu.Unlock()
	if current != nil {
		select {
		case <-current.done:
			current.close()
		default:
			return nil
		}
	}
	ctx, cancel := context.WithTimeout(s.operationContext(), 15*time.Second)
	defer cancel()
	quoted := shellescape.Quote(guestPath(path))
	// Stale FUSE mounts can remain after a control-service restart. Only reconnect
	// this explicitly authorized path, without changing other projects' mounts.
	if _, err = s.guestQuick(ctx, "if mountpoint -q "+quoted+"; then fusermount3 -uz "+quoted+"; fi; sudo mkdir -p "+quoted+" && sudo chown \"$(id -u):$(id -g)\" "+quoted); err != nil {
		return errors.New("无法在 CCBox 中准备项目目录")
	}
	probe, err := newProjectProbe(path, readOnly)
	if err != nil {
		return fmt.Errorf("无法验证项目目录的读写权限：%w", err)
	}
	defer probe.remove()
	// Present shared files as owned by the guest user. Host UID/GID values differ
	// across platforms and otherwise make Git reject an explicitly shared repo.
	s.mu.Lock()
	cache := s.preferences.ProjectFileCache
	s.mu.Unlock()
	script := "exec sshfs " + shellescape.Quote(":"+filepath.ToSlash(path)) + " " + quoted + " -o " + projectShareOptions(cache)
	if readOnly {
		script += ",ro"
	}
	cmd := s.sshCommand(s.lifetimeContext(), "-T", s.sshTarget(), "--", script)
	share, err := startProjectTransport(cmd, path, readOnly)
	if err != nil {
		return err
	}
	share.probe.Store(probe)
	defer share.probe.Store(nil)
	for {
		if _, err = s.guestQuick(ctx, "mountpoint -q "+quoted+" && test \"$(cat "+shellescape.Quote(guestPath(probe.path))+")\" = "+shellescape.Quote(probe.challenge)); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			share.close()
			return errors.New("项目文件夹连接超时，原有环境与会话保持运行")
		case <-share.done:
			share.close()
			return errors.New("项目文件夹未能连接，原有环境与会话保持运行")
		case <-time.After(100 * time.Millisecond):
		}
	}
	s.mu.Lock()
	if s.projectShares == nil {
		s.projectShares = map[string]*projectShare{}
	}
	s.projectShares[path] = share
	s.mu.Unlock()
	return nil
}

// projectFileCacheSeconds is how long the guest may answer from what it
// already knows about a shared file before asking the host again.
const projectFileCacheSeconds = 20

// projectShareOptions are the sshfs options of a project folder in a Linux
// guest. Every lookup and attribute read is otherwise a round trip to the
// host, and tools repeat them constantly: a status check of a repository
// asks about each of its files. With the cache the guest kernel keeps names
// and attributes for projectFileCacheSeconds, so a file the host changes,
// deletes or extends can show as it was for that long; directory listings
// are always read from the host. The cache is the kernel's rather than
// sshfs's own because only the kernel's can be dropped on request
// (refreshProjectFiles).
func projectShareOptions(cache bool) string {
	options := `slave,allow_other,cache=no,nodev,nosuid,uid="$(id -u)",gid="$(id -g)"`
	if cache {
		options += fmt.Sprintf(",entry_timeout=%d,attr_timeout=%d", projectFileCacheSeconds, projectFileCacheSeconds)
	}
	return options
}

// refreshProjectFiles makes the guest forget what it cached about shared
// files, so that changes made on the host are visible at once. A file some
// process holds open keeps its cached attributes until they expire.
func (s *Server) refreshProjectFiles(w http.ResponseWriter, r *http.Request) {
	if s.windowsGuest != nil || s.macosGuest != nil {
		http.Error(w, "此环境的项目文件始终直接读取，无需刷新", 409)
		return
	}
	s.mu.Lock()
	ready, closing := s.ready, s.closing
	s.mu.Unlock()
	if closing || !ready {
		http.Error(w, "环境尚未就绪，请稍后重试", 409)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	// Unused directory entries and inodes of every filesystem; nothing is lost.
	if _, err := s.guest(ctx, "echo 2 | sudo -n tee /proc/sys/vm/drop_caches >/dev/null"); err != nil {
		http.Error(w, "项目文件未能刷新，请稍后重试", 502)
		return
	}
	jsonReply(w, map[string]bool{"refreshed": true})
}

type sharedProjects struct {
	Access  map[string]string `json:"access,omitempty"`
	Folders []sharedFolder    `json:"folders,omitempty"`
	Paused  bool              `json:"paused,omitempty"`
	Paths   []string          `json:"paths"`
	Groups  []projectGroup    `json:"groups,omitempty"`
}

type projectShareError struct {
	Path     string `json:"path"`
	Message  string `json:"message"`
	Recovery string `json:"recovery,omitempty"`
}

func (e *projectShareError) Error() string { return e.Message }

func projectShareFailure(path string, err error) projectShareError {
	value := projectShareError{Path: path, Message: err.Error()}
	var failure *projectShareError
	if errors.As(err, &failure) {
		value.Recovery = failure.Recovery
	}
	return value
}

func (s *Server) setProjectError(path string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, failure := range s.projectErrors {
		if failure.Path == path {
			if err == nil {
				s.projectErrors = append(s.projectErrors[:i], s.projectErrors[i+1:]...)
			} else {
				s.projectErrors[i] = projectShareFailure(path, err)
			}
			return
		}
	}
	if err != nil {
		s.projectErrors = append(s.projectErrors, projectShareFailure(path, err))
	}
}

// The saved directory grants are the project list. Retain a legacy current
// selection as an ordinary project, without granting the transfer directory.
func (s *Server) projectPaths() ([]string, error) {
	saved, err := s.readSharedProjects()
	if err != nil {
		return nil, err
	}
	return s.pathsForProjects(saved), nil
}

func (s *Server) pathsForProjects(saved sharedProjects) []string {
	paths := []string{}
	s.mu.Lock()
	current := s.preferences.Workspace
	s.mu.Unlock()
	for _, path := range append(saved.Paths, current) {
		found := path == ""
		for _, existing := range paths {
			found = found || path == existing
		}
		if !found {
			paths = append(paths, path)
		}
	}
	return s.appendClientMounts(paths)
}

func (s *Server) projectWorkspace(path string) (string, error) {
	if path == "" {
		path = s.workspace()
	}
	if isClientMountPath(path) {
		return s.clientMountWorkspace(path)
	}
	grants, err := s.projectPaths()
	if err != nil {
		return "", errors.New("无法读取项目列表，请检查项目配置")
	}
	for _, authorized := range grants {
		if path == authorized {
			if _, err := s.fileAccess(path, false); err != nil {
				return "", err
			}
			resolved, err := validateWorkspace(path, s.profile)
			if err == nil && !paths.Equal(path, resolved) {
				return "", errors.New("文件夹路径已变化，请重新授权")
			}
			return resolved, err
		}
	}
	return "", errors.New("请先通过打开项目添加该文件夹")
}

func (s *Server) rememberSharedProject(path string) error {
	var saved sharedProjects
	if b, err := os.ReadFile(filepath.Join(s.profile, "projects.json")); err == nil {
		if err = json.Unmarshal(b, &saved); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	for _, p := range saved.Paths {
		if p == path {
			return nil
		}
	}
	saved.Paths = append(saved.Paths, path)
	return writePrivate(filepath.Join(s.profile, "projects.json"), saved)
}
func (s *Server) restoreProjectShares() {
	saved, readErr := s.readSharedProjects()
	s.mu.Lock()
	if readErr != nil {
		s.projectErrors = []projectShareError{{Path: "projects.json", Message: "无法读取项目共享记录，已保留原文件，请检查存储位置与配置：" + readErr.Error()}}
		s.mu.Unlock()
		return
	}
	current := s.preferences.Workspace
	s.mu.Unlock()
	if current != "" {
		found := false
		for _, p := range saved.Paths {
			found = found || p == current
		}
		if !found {
			saved.Paths = append(saved.Paths, current)
		}
	}
	var failures []projectShareError
	for _, path := range saved.Paths {
		if _, err := s.fileAccess(path, false); errors.Is(err, errShareDisabled) {
			continue
		}
		if err := s.ensureProjectShare(path); err != nil {
			failures = append(failures, projectShareFailure(path, err))
		} else if err := s.rememberSharedProject(path); err != nil {
			failures = append(failures, projectShareError{Path: path, Message: "项目已连接，但未能保存项目记录：" + err.Error()})
		}
	}
	if p, err := s.filePlan(); err != nil {
		failures = append(failures, projectShareError{Path: "projects.json", Message: "无法读取文件共享配置：" + err.Error()})
	} else if !p.Paused {
		for _, f := range p.Folders {
			if f.Project || f.Mode == shareOff {
				continue
			}
			if err := s.ensureFolder(f.Path, true); err != nil {
				failures = append(failures, projectShareFailure(f.Path, err))
			}
		}
	}
	s.mu.Lock()
	s.projectErrors = failures
	s.mu.Unlock()
}
func (s *Server) closeProjectShares() {
	s.closeClientMounts()
	s.mu.Lock()
	shares := s.projectShares
	s.projectShares = nil
	repair := s.repairedShare
	s.repairedShare = nil
	for _, f := range s.sessionFolders {
		s.projectErrors = slices.DeleteFunc(s.projectErrors, func(e projectShareError) bool { return e.Path == f.Path })
	}
	s.sessionFolders = nil
	s.mu.Unlock()
	if repair != nil {
		repair.close()
	}
	for _, share := range shares {
		share.stop()
	}
	for _, share := range shares {
		share.close()
	}
}
