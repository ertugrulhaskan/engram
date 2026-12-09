package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Promote asks git for the project key off the UI thread: the action itself
// leaves the model in normal mode with a request pending, and only the answer
// opens the scope picker.
func TestPromoteResolvesTheKeyOffTheUIThread(t *testing.T) {
	gitIsolated(t)
	fakeStore(t)
	m := ready(t)
	remoteless(t, &m)

	tm, cmd := m.actionPromote()
	got := tm.(Model)
	if got.mode != modeNormal || got.pendingKeys == nil || cmd == nil {
		t.Fatalf("after P: mode=%v pending=%v cmd=%v, want normal mode with a request in flight", got.mode, got.pendingKeys != nil, cmd != nil)
	}
	if got.status == "" {
		t.Error("after P: no status says git is being asked")
	}
	if got = settleKeys(got).(Model); got.mode != modePromoteScope {
		t.Errorf("after the answer: mode = %v, want modePromoteScope", got.mode)
	}
	if got.status != "" {
		t.Errorf("after the answer: status = %q, want the checking line cleared", got.status)
	}
}

// Pressing P twice before git answers opens one picker: the first answer is
// stale and dropped.
func TestStaleKeyAnswerIsDropped(t *testing.T) {
	gitIsolated(t)
	fakeStore(t)
	m := ready(t)
	remoteless(t, &m)

	tm, _ := m.actionPromote()
	first := *tm.(Model).pendingKeys
	tm, _ = tm.(Model).actionPromote()
	tm, _ = tm.Update(first.resolve())
	if got := tm.(Model); got.mode != modeNormal || got.pendingKeys == nil {
		t.Fatalf("a stale answer acted: mode=%v pending=%v", got.mode, got.pendingKeys != nil)
	}
	if got := settleKeys(tm).(Model); got.mode != modePromoteScope {
		t.Errorf("the current answer did not open the picker: mode = %v", got.mode)
	}
}

// An answer that lands while another view is open never replaces it.
func TestKeyAnswerBehindAnotherViewDoesNotStompIt(t *testing.T) {
	gitIsolated(t)
	fakeStore(t)
	m := ready(t)
	remoteless(t, &m)

	tm, _ := m.actionPromote()
	other := tm.(Model)
	other.mode = modeHelp
	got := settleKeys(other).(Model)
	if got.mode != modeHelp {
		t.Errorf("mode = %v, want the open view (modeHelp) left alone", got.mode)
	}
	if got.statusKind != statusCancel {
		t.Errorf("status = %q, want a cancel note saying to press P again", got.status)
	}
}

// Unmarking everything while git answers (esc) cancels the batch rather than
// opening a picker for memories the user let go of.
func TestBatchUnmarkedWhileResolvingIsCancelled(t *testing.T) {
	fakeStore(t)
	m := ready(t)
	m.marks = map[string]bool{sampleMemories()[0].Path: true}

	tm, _ := m.actionPromoteBatch()
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	got := settleKeys(tm).(Model)
	if got.mode != modeNormal || len(got.batchItems) != 0 {
		t.Errorf("a cancelled batch was revived: mode=%v items=%d", got.mode, len(got.batchItems))
	}
}

// A P pressed while >alias waits on git must not drop the alias: the two wait
// in separate slots, and both answers land.
func TestPromoteDoesNotDropAPendingAlias(t *testing.T) {
	gitIsolated(t)
	fakeStore(t) // also gives the alias write its own config dir
	m := ready(t)
	memDir := remoteless(t, &m)

	tm, _ := m.actionAlias("nimbus")
	tm, _ = tm.(Model).actionPromote()
	got := settleKeys(tm).(Model)
	if got.aliases[memDir] != "nimbus" {
		t.Errorf("the alias was dropped by the promote pressed meanwhile: aliases = %v", got.aliases)
	}
	if got.mode != modePromoteScope {
		t.Errorf("the promote did not open its picker: mode = %v status = %q pending=%v", got.mode, got.status, got.pendingKeys != nil)
	}
}

// A memory deleted while git answers is not offered for promotion.
func TestPromoteOfAMemoryDeletedMeanwhileIsCancelled(t *testing.T) {
	gitIsolated(t)
	fakeStore(t)
	m := ready(t)
	remoteless(t, &m)

	tm, _ := m.actionPromote()
	gone := tm.(Model)
	gone.memories = gone.memories[:0]
	got := settleKeys(gone).(Model)
	if got.mode != modeNormal || got.statusKind != statusCancel {
		t.Errorf("mode=%v status=%q, want a cancel and no picker", got.mode, got.status)
	}
}

// esc while a promote waits on git cancels it: the picker never opens later,
// over whatever the user moved on to.
func TestEscCancelsAPendingPromote(t *testing.T) {
	gitIsolated(t)
	fakeStore(t)
	m := ready(t)
	remoteless(t, &m)

	tm, _ := m.actionPromote()
	req := *tm.(Model).pendingKeys
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	tm, _ = tm.Update(req.resolve())
	if got := tm.(Model); got.mode != modeNormal {
		t.Errorf("the picker opened after esc: mode = %v", got.mode)
	}
}
