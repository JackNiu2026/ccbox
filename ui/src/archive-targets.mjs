// A refreshed list can reuse an ID with a different title or worktree.
export function archivedTargetsMatch(pending, sessions, pinnedOnly = false) {
  const byID = new Map(sessions.map(item => [item.id, item]));
  return pending.every(item => {
    const next = byID.get(item.id);
    return Boolean(next && (!pinnedOnly || next.pinned) && next.workspace === item.workspace &&
      next.worktree === item.worktree && next.title === item.title && !!next.deleting === !!item.deleting);
  });
}
