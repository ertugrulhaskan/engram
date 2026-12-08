package tui

import (
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// helpGroups is the keybinding reference shown by the `?` overlay, in display
// order, split into logical groups. A blank line is drawn between groups so the
// list has vertical rhythm and stays scannable. It's the full set; the
// bottom-bar hints show only the context-relevant subset, so this overlay is the
// one place that lists everything.
//
// A description has to fit the column the dialog leaves it at full width (see
// helpRow): a longer one is clipped with "…" for every user. The `>` row
// follows the P · p · r row so it can name only the verbs that row has not,
// which is what keeps it inside that column.
var helpGroups = [][]struct{ key, desc string }{
	{
		{"↑ ↓ · j k", "move selection"},
		{"pgup pgdn", "page up / down"},
		{"⇥ tab", "switch list ⇄ preview"},
		{"⇧⇥ shift+tab", "next source: memories · plans · files"},
	},
	{
		{"/", "filter"},
		{"e", "edit in $EDITOR"},
		{"n", "new memory"},
		{"d", "delete"},
		{"R", "rebuild MEMORY.md index"},
	},
	{
		{"space · a", "mark one · mark the whole list · esc clears"},
		{"t", "cycle type filter"},
		{"g", "group by project ⇄ type"},
		{"1–3", "switch theme"},
	},
	{
		{"^P · ^K", "palette · / sources · @ assistants · > team"},
		{"P · p · r", "promote · pull · resolve — offered per row"},
		{">", "team: also withdraw · init · alias · disconnect"},
		{"@", "pick an assistant for the selected project"},
		{"?", "this help"},
		{"q · ^C", "quit"},
	},
}

// helpModal renders the keybinding cheat-sheet as a floating dialog, in the same
// opaque style as the palette and confirm modals, with an about footer carrying
// the version.
//
// Where the frame is too short for the whole list, the title and the about line
// stay put and the list between them scrolls (helpTop; see updateHelp). The
// title row then says which way there is more. Where the list fits, the overlay
// is drawn as it always was.
func (m Model) helpModal() string {
	t := m.theme()
	cw := m.boxWidth()
	panel := m.panelBg()
	pst := func(c string) lipgloss.Style { return fg(c).Background(lipgloss.Color(panel)) }

	keyCol := helpKeyCol()
	body := make([]string, 0, helpBodyLen())
	for gi, group := range helpGroups {
		if gi > 0 {
			body = append(body, padBG("", cw, panel)) // breathing room between groups
		}
		for _, r := range group {
			body = append(body, m.helpRow(r.key, r.desc, cw, keyCol))
		}
	}

	title := pst(t.Accent).Bold(true).Render(" Keybindings")
	if maxTop := m.helpMaxTop(); maxTop > 0 {
		top, endTop := m.helpShownTop(), m.helpEndTop()
		rows := m.helpBodyRows()
		body = body[top:min(top+rows, len(body))]
		for len(body) < rows {
			body = append(body, padBG("", cw, panel)) // the gap moved below the end (helpEndTop)
		}
		// An arrow is drawn only when that way has more, each in its own cell,
		// so the hint reads without color and does not move as the list scrolls.
		up, down := " ", " "
		if top > 0 {
			up = "↑"
		}
		if top < endTop {
			down = "↓"
		}
		hint := pst(t.Accent).Render(up+" "+down) + pst(t.Dim).Render(" scroll ")
		if gap := cw - ansi.StringWidth(title) - ansi.StringWidth(hint); gap >= 1 {
			title += pst(t.Dim).Render(spaces(gap)) + hint
		}
	}

	v := m.version
	if v == "" {
		v = "dev"
	}
	about := "engram " + v + " · engram.im · MIT"
	lines := append([]string{padBG(title, cw, panel), m.ruleLine(cw)}, body...)
	lines = append(lines,
		m.ruleLine(cw),
		padBG(pst(t.Dim).Render("  "+clip(about, cw-2)), cw, panel),
	)
	return m.frameLines(lines, cw, t.Accent, nil)
}

// helpKeyCol is the key-column width, derived from the widest key in helpGroups
// plus a fixed gap, so descriptions stay aligned and nothing truncates as the
// table grows (rather than a hand-maintained magic width).
func helpKeyCol() int {
	w := 0
	for _, g := range helpGroups {
		for _, r := range g {
			if x := ansi.StringWidth(r.key); x > w {
				w = x
			}
		}
	}
	return w + 5 // gap between the key column and the description
}

// helpRow lays out one key→description line: the key in the accent color in a
// keyCol-wide column, then the dim description, all carrying the panel
// background. The description is clipped so the row never exceeds cw.
func (m Model) helpRow(key, desc string, cw, keyCol int) string {
	t := m.theme()
	panel := m.panelBg()
	if w := ansi.StringWidth(key); w > keyCol {
		key = ansi.Truncate(key, keyCol, "")
	}
	gap := keyCol - ansi.StringWidth(key) // ≥ 0
	avail := cw - 2 - keyCol - 1          // 2 indent + key column + 1 separating space
	if avail < 4 {
		avail = 4
	}
	bg := lipgloss.Color(panel)
	line := fg(t.Accent).Background(bg).Render("  "+key) +
		fg(t.Dim).Background(bg).Render(spaces(gap+1)+clip(desc, avail))
	return padBG(line, cw, panel)
}

// helpChromeRows is what the overlay draws around the key list: the title and
// its rule, the rule and the about line under the list, and the two border
// rows. A test checks it against the drawn overlay.
const helpChromeRows = 6

// helpBodyLen is the height of the key list: one line per key, and one blank
// line between groups.
func helpBodyLen() int {
	n := len(helpGroups) - 1
	for _, g := range helpGroups {
		n += len(g)
	}
	return n
}

// helpBodyRows is how many lines of the key list the overlay shows: all of
// them where the frame allows, otherwise what is left of the tallest dialog the
// frame holds (dialogRows) after the overlay's own rows.
func (m Model) helpBodyRows() int {
	all := helpBodyLen()
	if m.height <= 0 {
		return all // not sized yet: nothing to fit into
	}
	return min(all, max(m.dialogRows()-helpChromeRows, 1))
}

// helpMaxTop is the furthest the key list scrolls: the index of the first line
// shown when its last line is on screen. 0 when the whole list fits.
func (m Model) helpMaxTop() int { return helpBodyLen() - m.helpBodyRows() }

// helpEndTop is the top the list stops at when scrolled to its end:
// helpMaxTop, or one line past it where helpMaxTop is the blank line between
// two groups. There the last key is drawn one row above the rule and the blank
// line goes below it, where it reads as the end of the list, not at the top,
// where it reads as an empty section.
func (m Model) helpEndTop() int {
	if maxTop := m.helpMaxTop(); maxTop > 0 && helpSeparator(maxTop) {
		return maxTop + 1
	}
	return m.helpMaxTop()
}

// helpShownTop is the first line of the key list the overlay draws: helpTop,
// kept inside the range a resize may have moved, and off a group's blank line.
func (m Model) helpShownTop() int {
	return helpOffSeparator(min(max(m.helpTop, 0), m.helpEndTop()), 1)
}

// helpOffSeparator moves top one line in dir (+1 down, -1 up) when it is the
// blank line between two groups, so the scrolled list never starts on a gap.
// Moving the way the list was going is what keeps a key from looking dead:
// stepped back down, ↑ onto a blank line would show the same rows again. The
// line it lands on is a key and inside the range: groups are never empty, the
// first line is a key, and so is helpEndTop.
func helpOffSeparator(top, dir int) int {
	if helpSeparator(top) {
		return top + dir
	}
	return top
}

// helpSeparator reports whether line i of the key list is the blank line
// helpModal draws between two groups.
func helpSeparator(i int) bool {
	n := 0
	for gi, g := range helpGroups {
		if gi > 0 {
			if i == n {
				return true
			}
			n++
		}
		n += len(g)
	}
	return false
}
