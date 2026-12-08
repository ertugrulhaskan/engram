package tui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/ertugrulhaskan/engram/internal/config"
)

// What main could not load reaches the first frame as a danger status. On
// stderr alone it was wiped by the alt screen as the TUI started, and nothing
// reloads until a file changes, so a source sat empty with no reason given.
func TestStartupWarningShowsOnTheFirstFrame(t *testing.T) {
	m := New(sampleMemories(), nil, nil, config.Config{}).WithStartupWarning("plans not loaded: not a directory")
	msg, ok := startupMsgFrom(m.Init())
	if !ok {
		t.Fatal("Init sent no startup warning")
	}
	next, cmd := m.Update(msg)
	got := next.(Model)
	if got.status != "plans not loaded: not a directory" || got.statusKind != statusDanger {
		t.Errorf("status = %q (kind %v), want the warning as danger", got.status, got.statusKind)
	}
	// No timer: it stays until the first key, so it cannot run out unread.
	if cmd != nil {
		t.Error("the warning got a command, want none (no timer)")
	}
	next, _ = got.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if s := next.(Model).status; s != "" {
		t.Errorf("status = %q after a key, want the warning gone", s)
	}

	// With nothing to report, Init sends no warning.
	if _, ok := startupMsgFrom(New(sampleMemories(), nil, nil, config.Config{}).Init()); ok {
		t.Error("Init sent a startup warning with none set")
	}
}

// startupMsgFrom runs cmd and the commands of a batch it returns, and reports
// the startupWarningMsg among their messages. A command still running after a
// moment (the poll's tick) is left to finish on its own.
func startupMsgFrom(cmd tea.Cmd) (startupWarningMsg, bool) {
	if cmd == nil {
		return startupWarningMsg{}, false
	}
	cmds := []tea.Cmd{cmd}
	if batch, ok := cmd().(tea.BatchMsg); ok {
		cmds = batch
	}
	got := make(chan tea.Msg, len(cmds))
	for _, c := range cmds {
		if c != nil {
			go func(c tea.Cmd) { got <- c() }(c)
		}
	}
	timeout := time.After(200 * time.Millisecond)
	for {
		select {
		case msg := <-got:
			if w, ok := msg.(startupWarningMsg); ok {
				return w, true
			}
		case <-timeout:
			return startupWarningMsg{}, false
		}
	}
}
