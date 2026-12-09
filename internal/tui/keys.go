package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/ertugrulhaskan/engram/internal/team"
)

// Promote and >alias need a project's store key, and naming it shells out to
// git (remote get-url, rev-parse). On the Bubble Tea event loop a slow network
// mount or a stuck git lock froze the whole UI until git returned, so the
// actions record a keyRequest and git runs in a command; the answer comes back
// as a keysResolvedMsg stamped with the request's generation, and only the
// latest request's answer is used.

type keyKind int

const (
	keyPromote keyKind = iota // single-memory promote: open the scope picker
	keyBatch                  // marked-set promote: open the scope picker
	keyAlias                  // >alias: classify the remote, then report or set
)

// keySource is one memory whose project needs a key.
type keySource struct {
	path, title, dir, memDir, alias string
}

// keyRequest is what an action asked git, copied out of the model so the
// command never reads model state from another goroutine.
type keyRequest struct {
	gen   int
	kind  keyKind
	items []keySource // one for keyPromote and keyAlias; the marked set for keyBatch
	name  string      // keyAlias: the name typed after >alias

	statusSeq int // the status the request set, cleared by the answer unless a newer one replaced it
}

// keysResolvedMsg carries the answer: for keyPromote and keyAlias, the key and
// state of items[0]'s project (err from ClassifyRemote for keyAlias); for
// keyBatch, keys parallel to items.
type keysResolvedMsg struct {
	req   keyRequest
	key   string
	state team.RemoteState
	err   error
	keys  []string
}

// resolve runs the git lookups. It is what the command runs, and what tests
// call to settle a request without a program loop.
func (r keyRequest) resolve() keysResolvedMsg {
	msg := keysResolvedMsg{req: r}
	switch r.kind {
	case keyAlias:
		msg.key, msg.state, msg.err = team.ClassifyRemote(r.items[0].dir)
	case keyPromote:
		msg.key, msg.state = team.ResolveKey(r.items[0].dir, r.items[0].alias)
	case keyBatch:
		// Marked memories cluster into far fewer projects than there are
		// marks, so resolve per memory dir (the project's stable identity: two
		// memory dirs can decode to one best-effort project dir) and reuse it.
		byDir := make(map[string]string, 8)
		msg.keys = make([]string, len(r.items))
		for i, it := range r.items {
			key, seen := byDir[it.memDir]
			if !seen {
				key, _ = team.ResolveKey(it.dir, it.alias) // "" when the project has neither a remote nor an alias
				byDir[it.memDir] = key
			}
			msg.keys[i] = key
		}
	}
	return msg
}

// requestKeys records req as the pending request of its kind and returns the
// command that answers it. Promote and >alias wait in separate slots: a P pressed
// while an alias is being checked must not drop the alias the user typed.
func (m *Model) requestKeys(req keyRequest) tea.Cmd {
	m.keyGen++
	req.gen = m.keyGen
	req.statusSeq = m.statusSeq
	*m.keySlot(req.kind) = &req
	return func() tea.Msg { return req.resolve() }
}

// keySlot is where a request of this kind waits.
func (m *Model) keySlot(kind keyKind) **keyRequest {
	if kind == keyAlias {
		return &m.pendingAlias
	}
	return &m.pendingKeys
}

// applyKeys routes a resolved request. An answer to a request that is no longer
// the latest one is dropped: pressing P twice must open one picker.
func (m Model) applyKeys(msg keysResolvedMsg) (tea.Model, tea.Cmd) {
	slot := m.keySlot(msg.req.kind)
	if *slot == nil || msg.req.gen != (*slot).gen {
		return m, nil
	}
	*slot = nil
	// The "checking…" line has done its job; left set, it would resurface
	// under the picker's footer once the picker closed.
	if m.statusSeq == msg.req.statusSeq {
		m.status = ""
	}
	if msg.req.kind == keyAlias {
		return m.finishAlias(msg)
	}
	if m.mode != modeNormal {
		// Another view opened while git answered: never stomp it.
		return m, m.setCancel("promote check finished behind another view — press P again")
	}
	if msg.req.kind == keyPromote {
		if !m.hasMemory(msg.req.items[0].path) {
			// Deleted (or reloaded away) while git answered.
			return m, m.setCancel("promote cancelled — that memory is gone")
		}
		return m.openPromoteScope(msg.req.items[0], msg.key, msg.state)
	}
	return m.openBatchScope(msg.req.items, msg.keys)
}

// hasMemory reports whether path is still one of the loaded memories.
func (m Model) hasMemory(path string) bool {
	for _, mm := range m.memories {
		if mm.Path == path {
			return true
		}
	}
	return false
}
