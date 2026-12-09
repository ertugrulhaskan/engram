package tui

import (
	"strings"

	"github.com/ertugrulhaskan/engram/internal/memory"
	"github.com/ertugrulhaskan/engram/internal/team"
)

// switchSource changes the active source, remembering the per-source cursor and
// clearing the (per-source) filter.
func (m *Model) switchSource(k srcKind) {
	if k == m.srcKind {
		return
	}
	m.cursors[m.srcKind] = m.cursor
	m.srcKind = k
	m.search.SetValue("")
	m.cursor = m.cursors[k]
	m.rebuildRows() // clamps the remembered cursor if it's now out of range
}

// nearestMemRow is the memory row at or above i, for the reload handler when
// the selected memory vanished: its old index now holds the next group's
// spacer or header, or is past the end, and the top of the list would throw the
// user's place away. (Search narrowing deliberately keeps "first match".)
func (m *Model) nearestMemRow(i int) int {
	for j := min(i, len(m.rows)-1); j >= 0; j-- {
		if m.rows[j].kind == rowMemory {
			return j
		}
	}
	return m.firstMemRow()
}

func (m *Model) firstMemRow() int {
	for i, r := range m.rows {
		if r.kind == rowMemory {
			return i
		}
	}
	return 0
}

// move steps the cursor by delta, skipping header and spacer rows.
func (m *Model) move(delta int) {
	i := m.cursor
	for {
		j := i + delta
		if j < 0 || j >= len(m.rows) {
			return
		}
		i = j
		if m.rows[i].kind == rowMemory {
			m.cursor = i
			m.ensureVisible()
			m.syncPreview()
			return
		}
	}
}

// page jumps the cursor about one screen in dir (-1 up, +1 down), snapping to
// the nearest memory row.
func (m *Model) page(dir int) {
	if len(m.rows) == 0 {
		return
	}
	h := m.listRows() - m.bannerRows()
	if h < 1 {
		h = 1
	}
	target := m.cursor + dir*h
	if target < 0 {
		target = 0
	}
	if target > len(m.rows)-1 {
		target = len(m.rows) - 1
	}
	j := target
	for j >= 0 && j < len(m.rows) && m.rows[j].kind != rowMemory { // prefer dir
		j += dir
	}
	if j < 0 || j >= len(m.rows) { // fall back to the opposite direction
		for j = target; j >= 0 && j < len(m.rows) && m.rows[j].kind != rowMemory; j -= dir {
		}
	}
	if j >= 0 && j < len(m.rows) && m.rows[j].kind == rowMemory {
		m.cursor = j
		m.ensureVisible()
		m.syncPreview()
	}
}

// shownCount is the number of memory rows currently displayed (post-filter).
func (m Model) shownCount() int {
	n := 0
	for _, r := range m.rows {
		if r.kind == rowMemory {
			n++
		}
	}
	return n
}

func (m *Model) ensureVisible() {
	h := m.listRows() - m.bannerRows()
	if h < 1 {
		return
	}
	if m.cursor < m.top {
		m.top = m.cursor
	}
	if m.cursor >= m.top+h {
		m.top = m.cursor - h + 1
	}
	// Pull the group header above the cursor into view when it fits.
	if m.cursor > 0 && m.rows[m.cursor-1].kind == rowHeader && m.cursor-1 < m.top {
		m.top = m.cursor - 1
	}
	// Never scroll past the last full page. The checks above only move top
	// toward the cursor, so a list that grew a taller window or shrank under a
	// filter kept its old offset and hid rows above blank space.
	if mx := len(m.rows) - h; m.top > mx {
		m.top = mx
	}
	if m.top < 0 {
		m.top = 0
	}
}

func (m Model) selected() (Item, bool) {
	if m.cursor >= 0 && m.cursor < len(m.rows) && m.rows[m.cursor].kind == rowMemory {
		return m.rows[m.cursor].item, true
	}
	return Item{}, false
}

// rowOf returns the index of the memory row with the given path, or -1.
func (m Model) rowOf(path string) int {
	for i, r := range m.rows {
		if r.kind == rowMemory && r.item.Path == path {
			return i
		}
	}
	return -1
}

// hasRow reports whether a memory row with the given path is in the list.
func (m Model) hasRow(path string) bool { return m.rowOf(path) >= 0 }

// selectByPath moves the cursor to the item with the given path, if it's still
// present. If not found (e.g. it was deleted) the clamped cursor is left as-is.
func (m *Model) selectByPath(path string) {
	if i := m.rowOf(path); i >= 0 {
		m.cursor = i
		m.ensureVisible()
		m.syncPreview()
	}
}

// rebuildRowsKeepingSelection rebuilds the list after a change of order or of
// filter (g, t) and puts the cursor back on the memory it was on. rebuildRows
// keeps the row number, which after a regroup is a different memory: the
// preview and the next e, d or space then acted on one the user never picked.
// When the memory is no longer listed the clamped row stands.
func (m *Model) rebuildRowsKeepingSelection() {
	prev, had := m.selected()
	m.rebuildRows()
	if had {
		m.selectByPath(prev.Path)
	}
}

// currentMemDir is the memory dir of the selected memory's project, or "" when
// nothing is selected. It used to fall back to the first project in discovery
// order, so "n" under a filter that matched nothing created the memory in an
// unrelated project, and "R" offered to reconcile one. Its callers handle "".
func (m Model) currentMemDir() string {
	if it, ok := m.selected(); ok && it.MemDir != "" {
		return it.MemDir
	}
	return ""
}

// stripRows is how many preview rows the sync strip band occupies for an item:
// two band lines plus a separating blank, or none for rows without sync state.
func (m Model) stripRows(it Item) int {
	if it.Kind == "memory" && it.Sync != team.StateNone {
		return 3
	}
	return 0
}

func (m *Model) syncPreview() {
	if !m.ready {
		return
	}
	it, ok := m.selected()
	if !ok {
		m.viewport.SetContent("")
		m.previewPath = ""
		return
	}
	// Scroll to the top only when a different item is shown. syncPreview also
	// runs on every reload (the 2s poll), theme switch, resize and filter key,
	// and resetting there threw away the reader's place in a long memory;
	// SetContent already clamps the offset if the content got shorter.
	newItem := it.Path != m.previewPath
	m.previewPath = it.Path
	// The sync strip sits between the preview header and the body, so the
	// viewport shrinks by its rows only while a stateful memory is selected
	// (resize sets the 3-line-header baseline; this is the sole other writer).
	m.viewport.SetHeight(max(m.panesH-3-m.stripRows(it), 1))
	// Index drift applies to memories only; refresh the flag when the selected
	// project changes (cached by memory dir so it only touches disk on a switch).
	if it.Kind == "memory" {
		if it.MemDir != m.driftDir {
			m.driftDir = it.MemDir
			un, dang, err := memory.IndexDrift(it.MemDir)
			m.driftErr = err
			if err == nil {
				m.driftUnindexed, m.driftDangling = un, dang
			} else {
				m.driftUnindexed, m.driftDangling = nil, nil
			}
			m.driftOut = len(m.driftUnindexed) > 0 || len(m.driftDangling) > 0
		}
	} else {
		// Drop the cache key with the flag: keeping it would make the equality
		// check above skip the recompute when this project is selected again
		// after a plans/files visit, leaving the warning permanently off.
		m.driftOut = false
		m.driftDir = ""
		m.driftErr = nil
	}
	// The banner may have just appeared or vanished with the drift refresh,
	// changing the list window height — re-clamp so the cursor row stays on
	// screen (safe: ensureVisible only moves m.top, it never calls back here).
	m.ensureVisible()
	if m.previewCache == nil {
		m.previewCache = map[string]string{}
	}
	if cached, ok := m.previewCache[it.Path]; ok {
		m.viewport.SetContent(cached)
		if newItem {
			m.viewport.GotoTop()
		}
		return
	}
	// Decide the empty-body fallback before stripping, so a body that is only a
	// heading renders as empty rather than falling back to the raw frontmatter.
	body := it.Body
	if body == "" {
		body = it.Raw
	}
	// Only where that heading is the row's title, shown in the header above
	// the body: a memory or a plan. A /files row is titled by its filename, so
	// the file's own first heading appears nowhere else and has to stay.
	if it.Kind == "memory" || it.Kind == "plan" {
		body = stripFirstHeading(body)
	}
	// Strip terminal control characters before rendering: glamour passes an
	// escape sequence embedded in its input straight through to the output, and
	// /files previews files from repositories the user may only have cloned.
	// Glamour also decodes `&#27;` into an ESC, which that pass cannot see, so
	// such a reference is rewritten to show as its own text (defuseControlRefs).
	// The output is then cut down to text and SGR styling (sanitizeRendered):
	// glamour adds hyperlinks whose targets come from the same untrusted Markdown.
	body = sanitizeBody(body)
	rendered := body
	if m.renderer != nil {
		if out, err := m.renderer.Render(defuseControlRefs(body)); err == nil {
			rendered = sanitizeRendered(out)
		}
	}
	// Glamour pads its output with leading/trailing blank lines; trim them so
	// the viewport only scrolls over real content.
	rendered = trimBlankLines(rendered)
	m.previewCache[it.Path] = rendered
	m.viewport.SetContent(rendered)
	if newItem {
		m.viewport.GotoTop()
	}
}

// trimBlankLines drops leading and trailing all-whitespace lines.
func trimBlankLines(s string) string {
	lines := strings.Split(s, "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}
