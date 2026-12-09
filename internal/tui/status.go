package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// clearStatusMsg auto-dismisses a transient status after its timer elapses.
type clearStatusMsg struct{ seq int }

// statusKind is the severity of a transient footer message; it selects the
// color the message renders in (see statusStyle).
type statusKind int

const (
	statusInfo   statusKind = iota // neutral, theme foreground on the bar
	statusDanger                   // warnings & destructive results: white on red
	statusCancel                   // aborted actions: dark brown on emerald
)

// statusTTL is how long a transient footer message stays. A variable so a test
// can let the timer run out without waiting two seconds.
var statusTTL = 2 * time.Second

// setStatus shows a neutral transient footer message. setDanger and setCancel
// are the colored variants; all three share flashStatus.
func (m *Model) setStatus(s string) tea.Cmd { return m.flashStatus(s, statusInfo) }
func (m *Model) setDanger(s string) tea.Cmd { return m.flashStatus(s, statusDanger) }
func (m *Model) setCancel(s string) tea.Cmd { return m.flashStatus(s, statusCancel) }

// flashStatus stores the message and its kind, then returns a command that
// clears it after a short delay (unless a newer status replaces it first).
//
// A message that arrives while the footer is showing another view's key hints
// (statusHidden) is held instead: it keeps its text and gets no timer, so it
// cannot run out unseen. Update starts the timer when that view closes.
func (m *Model) flashStatus(s string, k statusKind) tea.Cmd {
	// The status bar renders m.status into the frame with no clip, and most of
	// what lands here is an err.Error() — including git output captured from a
	// remote engram does not control. Sanitizing at the one setter every status
	// goes through covers all of them at once.
	m.status = sanitizeLine(s)
	m.statusKind = k
	m.statusSeq++
	m.statusHeld = m.statusHidden()
	if m.statusHeld {
		return nil
	}
	return m.statusTimer()
}

// statusTimer returns the command that clears the current status after
// statusTTL, unless a newer one has replaced it by then.
func (m Model) statusTimer() tea.Cmd {
	seq := m.statusSeq
	return tea.Tick(statusTTL, func(time.Time) tea.Msg {
		return clearStatusMsg{seq: seq}
	})
}

// statusHidden reports whether the open view shows its own key hints in the
// footer, where a status message would go (see bottomBar; a test keeps the two
// in step for every mode).
func (m Model) statusHidden() bool { return m.mode == modePalette || m.mode == modeFilter }
