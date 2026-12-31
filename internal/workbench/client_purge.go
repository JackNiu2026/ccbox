package workbench

import (
	"context"
	"errors"
	"net/http"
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
	if states[p.Provider].Session != nil {
		return false, errors.New("清除资料前请先停止同平台的应用")
	}
	if m.Action == "prepare-purge" {
		token := randomToken()
		s.aiClients.purge = aiPurgeTicket{id, idx.Revision, token, epoch, time.Now().Add(time.Minute)}
		jsonReply(w, map[string]string{"ticket": token})
		return false, nil
	}
	s.aiClients.purge = aiPurgeTicket{}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	// Both inputs have been validated against the persisted index, never paths.
	if _, err = s.guest(ctx, "python3 -I - "+p.Provider+" "+p.ID+" <<'CCBOX_PURGE'\n"+aiPurgeScript+"\nCCBOX_PURGE"); err != nil {
		return false, errors.New("未确认清除完成，资料仍在归档中。请检查权限、共享挂载和应用状态")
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
provider, ident = sys.argv[1:]
if provider not in ('codex','antigravity') or not re.fullmatch('[0-9a-f]{24}',ident):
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
for part in ('.local','share','ccbox','ai',provider,ident):
    parent = fd
    try:
        fd = os.open(part, flags, dir_fd=parent)
    except FileNotFoundError:
        sys.exit(0)
    verify(fd)
marker = os.open('.ccbox-profile',os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK,dir_fd=fd)
if os.read(marker,128) != (provider+':'+ident+'\n').encode():
    sys.exit(2)
def fail(err):
    raise err
for _, _, _, child in os.fwalk('.', dir_fd=fd, follow_symlinks=False,onerror=fail):
    verify(child)
if not os.path.samestat(os.fstat(fd), os.stat(ident,dir_fd=parent,follow_symlinks=False)):
    sys.exit(2)
shutil.rmtree(ident,dir_fd=parent)`
