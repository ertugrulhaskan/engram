package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// shortToasts lets a status message's timer run out in a few milliseconds, so
// a test can see what the timer does.
func shortToasts(t *testing.T) {
	t.Helper()
	old := statusTTL
	statusTTL = 5 * time.Millisecond
	t.Cleanup(func() { statusTTL = old })
}

// afterTimers runs cmd and hands the model every status timer that fires.
func afterTimers(m Model, cmd tea.Cmd) Model {
	for _, msg := range msgsOf(cmd) {
		if c, ok := msg.(clearStatusMsg); ok {
			next, _ := m.Update(c)
			m = next.(Model)
		}
	}
	return m
}

// The palette and the filter show their own key hints in the footer, where a
// status message goes. A message that arrives while one of them is open (a
// scan or a pull check that finished in the background) used to run out its two
// seconds behind those hints and was never seen. It now waits: it shows when
// the view closes, and its timer starts then.
func TestStatusSetBehindThePaletteOrFilterShowsWhenItCloses(t *testing.T) {
	shortToasts(t)
	esc, enter := tea.KeyPressMsg{Code: tea.KeyEscape}, tea.KeyPressMsg{Code: tea.KeyEnter}
	for _, tc := range []struct {
		name  string
		mode  mode
		close tea.KeyPressMsg
	}{
		{"palette closed with esc", modePalette, esc},
		{"filter cleared with esc", modeFilter, esc},
		{"filter applied with enter", modeFilter, enter},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := ready(t)
			m.scanAction = "block"
			m.mode = tc.mode
			next, cmd := m.Update(scanFinishedMsg{path: "/nowhere/a.md", findings: oneFinding(), placement: "global"})
			// The view stays open for longer than a message lasts, and is used.
			m = afterTimers(next.(Model), cmd)
			next, cmd = m.Update(key("a"))
			m = afterTimers(next.(Model), cmd)
			if m.mode != tc.mode {
				t.Fatalf("setup: typing closed the view (mode %v)", m.mode)
			}
			if bar := ansi.Strip(m.bottomBar()); strings.Contains(bar, "possible secret") {
				t.Fatalf("the message replaced the open view's hints: %q", bar)
			}

			next, cmd = m.Update(tc.close)
			m = next.(Model)
			if m.mode != modeNormal {
				t.Fatalf("mode = %v after closing, want normal", m.mode)
			}
			if bar := ansi.Strip(m.bottomBar()); !strings.Contains(bar, "possible secret") || !strings.Contains(bar, "press P again") {
				t.Errorf("the message was never shown; footer after closing: %q", bar)
			}
			// From here it is a message like any other: it goes after its time.
			if m = afterTimers(m, cmd); m.status != "" {
				t.Errorf("the message stayed after its time: %q", m.status)
			}
		})
	}
}

// With nothing in its way a message keeps the timer it always had.
func TestStatusInNormalModeStillClearsOnItsOwn(t *testing.T) {
	shortToasts(t)
	m := ready(t)
	cmd := m.setStatus("saved")
	if bar := ansi.Strip(m.bottomBar()); !strings.Contains(bar, "saved") {
		t.Fatalf("footer = %q, want the message", bar)
	}
	if m = afterTimers(m, cmd); m.status != "" {
		t.Errorf("the message stayed after its time: %q", m.status)
	}
}

// A message that was already showing when the palette opened is not held: its
// timer is running, and it ends on time behind the hints.
func TestStatusShownBeforeThePaletteOpensIsNotHeld(t *testing.T) {
	shortToasts(t)
	m := ready(t)
	cmd := m.setStatus("saved")
	m.mode = modePalette
	m = afterTimers(m, cmd)
	next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := next.(Model).status; got != "" {
		t.Errorf("an old message came back when the palette closed: %q", got)
	}
}

// The footer and the hold rule must agree on which views hide a message: one
// that holds where the footer shows would delay a visible message for nothing,
// and the reverse is the bug above. Checked for every mode.
func TestStatusIsHeldExactlyWhereTheFooterHidesIt(t *testing.T) {
	for md := modeNormal; md < modeCount; md++ {
		m := ready(t)
		m.mode = md
		m.status = "a message"
		shown := strings.Contains(ansi.Strip(m.bottomBar()), "a message")
		if shown == m.statusHidden() {
			t.Errorf("mode %v: footer shows the message = %v, statusHidden = %v", md, shown, m.statusHidden())
		}
	}
}
