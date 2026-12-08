package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ertugrulhaskan/engram/internal/config"
)

func TestHelpOverlay(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const w, h = 100, 30
	var m tea.Model = New(sampleMemories(), samplePlans(), nil, config.Config{}).WithVersion("v9.9.9")
	m, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})

	// `?` opens the help overlay.
	m, _ = m.Update(textKey("?"))
	if got := m.(Model).mode; got != modeHelp {
		t.Fatalf("after `?`, mode = %v, want modeHelp", got)
	}
	out := m.(Model).View().Content
	for _, want := range []string{"Keybindings", "palette", "team:", "engram v9.9.9", "MIT"} {
		if !strings.Contains(out, want) {
			t.Errorf("help overlay missing %q", want)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if lw := lipgloss.Width(line); lw > w {
			t.Errorf("help line wider than %d (=%d): %q", w, lw, line)
		}
	}

	if testing.Verbose() {
		t.Logf("\n%s\n", out)
	}

	// Any key dismisses it.
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := m.(Model).mode; got != modeNormal {
		t.Fatalf("after dismiss, mode = %v, want modeNormal", got)
	}
}

// helpAt opens the `?` overlay on a w by h terminal.
func helpAt(t *testing.T, w, h int) Model {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var m tea.Model = New(sampleMemories(), samplePlans(), nil, config.Config{}).WithVersion("v9.9.9")
	m, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m, _ = m.Update(textKey("?"))
	if got := m.(Model).mode; got != modeHelp {
		t.Fatalf("after `?`, mode = %v, want modeHelp", got)
	}
	return m.(Model)
}

// helpDescs is every description in helpGroups, in display order.
func helpDescs() []string {
	var out []string
	for _, g := range helpGroups {
		for _, r := range g {
			out = append(out, r.desc)
		}
	}
	return out
}

// At every terminal height the overlay keeps its frame on screen: the title,
// both borders and the about line. It used to be 28 rows whatever the terminal,
// so under 30 rows the frame cut off its bottom border and its last keys, and
// nothing could bring them back.
func TestHelpOverlayKeepsItsFrameAtEveryHeight(t *testing.T) {
	for h := 9; h <= 40; h++ {
		m := helpAt(t, 100, h)
		out := ansi.Strip(m.View().Content)
		for _, want := range []string{"Keybindings", "╭", "╰", "engram v9.9.9 · engram.im · MIT"} {
			if !strings.Contains(out, want) {
				t.Errorf("H=%d: the overlay lost %q", h, want)
			}
		}
		if n := len(strings.Split(out, "\n")); n > h-reservedRows {
			t.Errorf("H=%d: the frame is %d rows", h, n)
		}
	}
}

// On a terminal too short for the whole list, the arrow keys scroll it and
// every key can be reached. Any other key still closes the overlay.
func TestHelpOverlayScrollsOnAShortTerminal(t *testing.T) {
	descs := helpDescs()
	first, last := descs[0], descs[len(descs)-1]
	shown := func(m Model) string { return ansi.Strip(m.View().Content) }
	// titleRow is the overlay's title line, where the scroll hint is.
	titleRow := func(out string) string {
		for _, ln := range strings.Split(out, "\n") {
			if strings.Contains(ln, "Keybindings") {
				return ln
			}
		}
		return ""
	}

	m := helpAt(t, 100, 20)
	out := shown(m)
	if !strings.Contains(out, first) || strings.Contains(out, last) {
		t.Fatalf("H=20, just opened: want the list from its top and not its end:\n%s", out)
	}
	if row := titleRow(out); !strings.Contains(row, "  ↓ scroll") || strings.Contains(row, "↑") {
		t.Errorf("at the top the title row should offer ↓ only: %q", row)
	}

	// Scroll down one row at a time to the end; every row is seen on the way.
	seen := map[string]bool{}
	note := func(out string) {
		for _, d := range descs {
			if strings.Contains(out, d) {
				seen[d] = true
			}
		}
	}
	note(out)
	steps := 0
	for ; steps < 100; steps++ {
		next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		if next.(Model).mode != modeHelp {
			t.Fatal("↓ closed the overlay while there was more to show")
		}
		if shown(next.(Model)) == out {
			break // the end: one more ↓ changes nothing
		}
		m = next.(Model)
		out = shown(m)
		note(out)
	}
	if steps == 0 || steps == 100 {
		t.Fatalf("scrolling took %d steps", steps)
	}
	for _, d := range descs {
		if !seen[d] {
			t.Errorf("row %q was never on screen", d)
		}
	}
	if !strings.Contains(out, last) || strings.Contains(out, first) {
		t.Errorf("at the end: want the last row and not the first:\n%s", out)
	}
	if row := titleRow(out); !strings.Contains(row, "↑   scroll") {
		t.Errorf("at the end the title row should offer ↑ only: %q", row)
	}

	// Back up with k, a page at a time with pgup, and the top is the top again.
	up, _ := m.Update(textKey("k"))
	if row := titleRow(shown(up.(Model))); !strings.Contains(row, "↑ ↓ scroll") {
		t.Errorf("in the middle the title row should offer both: %q", row)
	}
	m = up.(Model)
	for i := 0; i < 10; i++ {
		next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
		m = next.(Model)
	}
	if got := shown(m); !strings.Contains(got, first) || strings.Contains(titleRow(got), "↑") {
		t.Errorf("after paging up, want the top of the list:\n%s", got)
	}
	next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if got := shown(next.(Model)); next.(Model).mode != modeHelp || strings.Contains(got, first) || !strings.Contains(got, "Keybindings") {
		t.Errorf("pgdn did not move the list (mode %v):\n%s", next.(Model).mode, got)
	}

	// end and home jump to either end of the list.
	jump, _ := next.(Model).Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	if got := shown(jump.(Model)); jump.(Model).mode != modeHelp || !strings.Contains(got, last) || !strings.Contains(titleRow(got), "↑   scroll") {
		t.Errorf("end did not show the end of the list (mode %v):\n%s", jump.(Model).mode, got)
	}
	jump, _ = jump.(Model).Update(tea.KeyPressMsg{Code: tea.KeyHome})
	if got := shown(jump.(Model)); jump.(Model).mode != modeHelp || !strings.Contains(got, first) || strings.Contains(titleRow(got), "↑") {
		t.Errorf("home did not show the top of the list (mode %v):\n%s", jump.(Model).mode, got)
	}

	// A key that does not scroll closes it, and the next open starts at the top.
	closed, _ := next.(Model).Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if closed.(Model).mode != modeNormal {
		t.Fatalf("esc left mode %v", closed.(Model).mode)
	}
	again, _ := closed.(Model).Update(textKey("?"))
	if got := shown(again.(Model)); !strings.Contains(got, first) {
		t.Errorf("reopened, the list does not start at its top:\n%s", got)
	}
}

// Where the whole list fits nothing changes: no scroll hint, every row on
// screen, and any key closes the overlay, the arrows included.
func TestHelpOverlayThatFitsHasNothingToScroll(t *testing.T) {
	m := helpAt(t, 100, 30)
	out := ansi.Strip(m.View().Content)
	if strings.Contains(out, "scroll") {
		t.Errorf("a scroll hint on an overlay that fits:\n%s", out)
	}
	for _, d := range helpDescs() {
		if !strings.Contains(out, d) {
			t.Errorf("row %q is not on screen at H=30", d)
		}
	}
	next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if next.(Model).mode != modeNormal {
		t.Errorf("↓ did not close an overlay with nothing to scroll (mode %v)", next.(Model).mode)
	}
}

// A resize while the list is scrolled keeps it inside its range. Growing the
// terminal leaves no blank space under the last row, and shows everything once
// it all fits. Shrinking keeps the first line shown where it was, and the end
// can still be reached.
func TestHelpOverlayScrollSurvivesAResize(t *testing.T) {
	descs := helpDescs()
	first, last := descs[0], descs[len(descs)-1]
	down := tea.KeyPressMsg{Code: tea.KeyDown}
	resized := func(m Model, h int) (Model, string) {
		next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: h})
		out := ansi.Strip(next.(Model).View().Content)
		if !strings.Contains(out, "╰") {
			t.Errorf("H=%d: the bottom border is gone", h)
		}
		return next.(Model), out
	}

	m := helpAt(t, 100, 20)
	for i := 0; i < 50; i++ {
		next, _ := m.Update(down)
		m = next.(Model)
	}
	m, out := resized(m, 24)
	if !strings.Contains(out, last) {
		t.Errorf("H=24 after scrolling to the end at H=20: the last row left the screen")
	}
	// One ↑ moves it at once: the top is counted from what is drawn, not from
	// the position the taller list had.
	up, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if after := ansi.Strip(up.(Model).View().Content); after == out {
		t.Errorf("H=24: ↑ did nothing after the resize")
	}
	m, out = resized(m, 30)
	if !strings.Contains(out, first) || !strings.Contains(out, last) {
		t.Errorf("H=30: the whole list fits but is not all shown")
	}
	m, out = resized(m, 14)
	if strings.Contains(out, first) {
		t.Errorf("H=14: the list jumped back to its top")
	}
	for i := 0; i < 50; i++ {
		next, _ := m.Update(down)
		m = next.(Model)
	}
	if out := ansi.Strip(m.View().Content); !strings.Contains(out, last) {
		t.Errorf("H=14: the end of the list cannot be reached")
	}
}

// helpChromeRows is counted by hand, so it is checked against what is drawn:
// the overlay that fits is exactly the list plus that many rows.
func TestHelpChromeRowsMatchesTheDrawnOverlay(t *testing.T) {
	m := helpAt(t, 100, 40)
	if got, want := lipgloss.Height(m.helpModal()), helpBodyLen()+helpChromeRows; got != want {
		t.Errorf("the overlay is %d rows, list + helpChromeRows is %d", got, want)
	}
}

// A scrolled list never starts on the blank line between two groups, at any
// height: that gap at the top read as an empty section. Each ↓ and ↑ still
// moves the list, every key is reached, and at the end the gap, if any, goes
// below the last key.
func TestHelpOverlayNeverStartsOnAGroupGap(t *testing.T) {
	descs := helpDescs()
	// firstRow is the first line of the key list: two below the title, past
	// the rule under it.
	firstRow := func(m Model) string {
		lines := strings.Split(ansi.Strip(m.View().Content), "\n")
		for i, ln := range lines {
			if strings.Contains(ln, "Keybindings") && i+2 < len(lines) {
				return lines[i+2]
			}
		}
		return ""
	}
	startsOnAKey := func(row string) bool {
		for _, d := range descs {
			if strings.Contains(row, d) {
				return true
			}
		}
		return false
	}
	scrolled := 0
	// From 9 rows, the least the frame test holds the overlay to.
	for h := 9; h <= 40; h++ {
		m := helpAt(t, 100, h)
		if m.helpMaxTop() == 0 {
			continue
		}
		scrolled++
		seen := map[string]bool{}
		for _, d := range descs {
			if strings.Contains(ansi.Strip(m.View().Content), d) {
				seen[d] = true
			}
		}
		step := func(k tea.KeyPressMsg, way string) bool {
			before := ansi.Strip(m.View().Content)
			next, _ := m.Update(k)
			after := ansi.Strip(next.(Model).View().Content)
			if after == before {
				return false
			}
			m = next.(Model)
			if row := firstRow(m); !startsOnAKey(row) {
				t.Errorf("H=%d, %s to top %d: the list starts on %q", h, way, m.helpShownTop(), row)
			}
			for _, d := range descs {
				if strings.Contains(after, d) {
					seen[d] = true
				}
			}
			return true
		}
		for i := 0; i < 100 && step(tea.KeyPressMsg{Code: tea.KeyDown}, "↓"); i++ {
		}
		if !strings.Contains(ansi.Strip(m.View().Content), descs[len(descs)-1]) {
			t.Errorf("H=%d: ↓ stopped before the last key", h)
		}
		for _, d := range descs {
			if !seen[d] {
				t.Errorf("H=%d: %q was never on screen", h, d)
			}
		}
		for i := 0; i < 100 && step(tea.KeyPressMsg{Code: tea.KeyUp}, "↑"); i++ {
		}
		if m.helpShownTop() != 0 {
			t.Errorf("H=%d: ↑ stopped at top %d, not the start", h, m.helpShownTop())
		}
	}
	if scrolled == 0 {
		t.Fatal("no height needed scrolling: the test checked nothing")
	}
}
