package workbench

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"time"
)

type aiPurgeTicket struct {
	id       string
	revision uint64
	token    string
	epoch    context.Context
	until    time.Time
}

func (ticket aiPurgeTicket) permits(p *aiProfile, revision uint64, token string, epoch context.Context) bool {
	return p != nil && p.Archived && p.ID == ticket.id && ticket.revision == revision &&
		epoch != nil && ticket.epoch == epoch && epoch.Err() == nil && time.Now().Before(ticket.until) && equalSecret(ticket.token, token)
}

// A lost reply or a failed final host write must leave the same operation
// resumable, never a restorable row pointing at a partly deleted directory.
func (s *Server) recordPurge(idx *aiIndex, p *aiProfile) error {
	if p.Purging {
		return nil
	}
	p.Purging = true
	p.PurgeID = randomToken()[:24]
	idx.Revision++
	if !idx.valid() || writePrivate(filepath.Join(s.profile, aiProfileFile), idx) != nil {
		return errAIIndex
	}
	return nil
}

// Called with Server.op held. The second request must independently confirm
// the same archived profile, revision, unlocked workspace, and idle provider.
func (s *Server) purgeAI(w http.ResponseWriter, r *http.Request, idx *aiIndex, id string, m aiMutation) (bool, error) {
	p := idx.find(id)
	epoch, _ := r.Context().Value(aiEpochKey{}).(context.Context)
	if p == nil || !p.Archived || epoch == nil || epoch.Err() != nil || m.Revision == nil || *m.Revision != idx.Revision || m.Label != "" || m.Provider != "" || !s.vmRunning() {
		return false, errAIConflict
	}
	if m.Action == "purge" && !s.aiClients.purge.permits(p, idx.Revision, m.Ticket, epoch) {
		return false, errAIConflict
	}
	states, err := s.aiSnapshot(r.Context())
	if err != nil {
		return false, err
	}
	if states[p.Provider].Unavailable || states[p.Provider].Session != nil {
		return false, errors.New("清除资料前请先停止同平台的应用")
	}
	if m.Action == "prepare-purge" {
		token := randomToken()
		s.aiClients.purge = aiPurgeTicket{id, idx.Revision, token, epoch, time.Now().Add(time.Minute)}
		jsonReply(w, map[string]string{"ticket": token})
		return false, nil
	}
	if !s.aiClients.purge.permits(p, idx.Revision, m.Ticket, epoch) {
		return false, errAIConflict
	}
	s.aiClients.purge = aiPurgeTicket{}
	if err := s.recordPurge(idx, p); err != nil {
		return false, err
	}
	disk := idx.Disk
	if disk == "" {
		disk = "-"
	}
	args := fmt.Sprintf("%s %s %s %s %t", p.Provider, p.ID, p.PurgeID, disk, p.Fresh)
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	// Both inputs have been validated against the persisted index, never paths.
	if _, err = s.guest(ctx, "python3 -I - "+args+" <<'CCBOX_PURGE'\n"+aiPurgeScript+"\nCCBOX_PURGE"); err != nil {
		return false, errors.New("未确认清除完成，请检查磁盘、权限及挂载后重试清除")
	}
	for i := range idx.Profiles {
		if idx.Profiles[i].ID == id {
			idx.Profiles = append(idx.Profiles[:i], idx.Profiles[i+1:]...)
			break
		}
	}
	idx.Revision++
	return true, nil
}

// No root privileges. Refuse directory links, mount crossings (including
// bind mounts on the same device), foreign owners, or a missing marker.
const aiPurgeScript = `import os, re, shutil, sys
provider, ident, tx, disk, fresh = sys.argv[1:]
if not re.fullmatch("[0-9a-f]{24}", tx): sys.exit(2)
if provider not in ('codex','antigravity','grok') or not re.fullmatch('[0-9a-f]{24}',ident):
    sys.exit(2)
def mount(fd):
    with open('/proc/self/fdinfo/'+str(fd)) as f:
        return next(line for line in f if line.startswith('mnt_id:'))
def verify(fd):
    if os.fstat(fd).st_uid != os.getuid() or mount(fd) != base_mount:
        sys.exit(2)
flags = os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW
home = os.environ['HOME']
if os.path.realpath(home) != home or not shutil.rmtree.avoids_symlink_attacks:
    sys.exit(2)
fd = os.open(home, flags)
base_mount = mount(fd)
def read(parent, name):
    h = os.open(name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=parent)
    try:
        verify(h)
        return os.read(h, 128)
    finally:
        os.close(h)
def child(parent, name):
    h = os.open(name, flags, dir_fd=parent)
    verify(h)
    return h
for part in ('.local','share','ccbox','ai',provider):
    try:
        fd = child(fd, part)
    except FileNotFoundError:
        if fresh == "true": sys.exit(0)
        raise
    if part == 'ai' and disk != '-':
        try:
            if read(fd,'.ccbox-disk') != (disk+'\n').encode(): sys.exit(2)
        except FileNotFoundError:
            if fresh != "true": raise
parent = fd
trash = '.purge-' + tx
receipt = trash + '.started'
def present(name):
    try: os.stat(name, dir_fd=parent, follow_symlinks=False)
    except FileNotFoundError: return False
    return True
if present(ident):
    if present(trash) or present(receipt): sys.exit(2)
    fd = child(parent, ident)
    if read(fd,'.ccbox-profile') != (provider+':'+ident+'\n').encode(): sys.exit(2)
    for _, _, _, sub in os.fwalk('.', dir_fd=fd, follow_symlinks=False, onerror=lambda e: sys.exit(2)):
        verify(sub)
    os.rename(ident,trash,src_dir_fd=parent,dst_dir_fd=parent)
    if not os.path.samestat(os.fstat(fd),os.stat(trash,dir_fd=parent,follow_symlinks=False)): sys.exit(2)
if not present(trash):
    if fresh == 'true' or re.fullmatch(ident.encode()+rb":[0-9]+:[0-9]+",read(parent,receipt)): sys.exit(0)
    sys.exit(2)
fd = child(parent,trash)
info = os.fstat(fd)
proof = f"{ident}:{info.st_dev}:{info.st_ino}".encode()
if not present(receipt):
    if read(fd,'.ccbox-profile') != (provider+':'+ident+'\n').encode(): sys.exit(2)
    tmp = receipt + '.' + os.urandom(8).hex()
    h = os.open(tmp,os.O_CREAT|os.O_EXCL|os.O_WRONLY,0o600,dir_fd=parent)
    try:
        if os.write(h,proof) != len(proof): sys.exit(2)
        os.fsync(h)
        os.link(tmp,receipt,src_dir_fd=parent,dst_dir_fd=parent,follow_symlinks=False)
    finally:
        os.close(h)
        os.unlink(tmp,dir_fd=parent)
    os.fsync(parent)
if read(parent,receipt)!=proof: sys.exit(2)
import stat
def clean(root):
    for name in os.listdir(root):
        st = os.stat(name, dir_fd=root, follow_symlinks=False)
        if stat.S_ISDIR(st.st_mode):
            sub = child(root,name)
            try:
                if not os.path.samestat(st,os.fstat(sub)): sys.exit(2)
                clean(sub)
            finally: os.close(sub)
            os.rmdir(name, dir_fd=root)
        else:
            os.unlink(name, dir_fd=root)
clean(fd)
if not os.path.samestat(info,os.stat(trash,dir_fd=parent,follow_symlinks=False)): sys.exit(2)
os.rmdir(trash,dir_fd=parent)
os.fsync(parent)`
