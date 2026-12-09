package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ertugrulhaskan/engram/internal/team"
)

// msgsOf runs cmd and the commands it batches, and returns the messages that
// come back promptly. A status toast's clear timer is a two-second tick; it is
// left to run out on its own.
func msgsOf(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	got := make(chan tea.Msg, 1)
	go func() { got <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-got:
	case <-time.After(300 * time.Millisecond):
		return nil
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range batch {
			out = append(out, msgsOf(c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

// Under the warn policy a flagged memory is promoted anyway, and the toast for
// the finished push still says what was in it. The finding used to be dropped
// on the way: the "possible secret" toast showed only while the push ran, and
// the one that replaced it read as a clean promote.
func TestWarnPolicyPromoteToastKeepsTheFinding(t *testing.T) {
	m := ready(t)
	m.scanAction = "warn"
	next, cmd := m.applyScanResult(scanFinishedMsg{path: "/nowhere/a.md", findings: oneFinding(), placement: "global"})
	if !strings.Contains(next.(Model).status, "possible secret (aws-access-key-id)") {
		t.Errorf("no warning while the push runs: %q", next.(Model).status)
	}
	var done *promoteFinishedMsg
	for _, msg := range msgsOf(cmd) {
		if p, ok := msg.(promoteFinishedMsg); ok {
			done = &p
		}
	}
	if done == nil {
		t.Fatal("the warn policy did not start a promote")
	}
	if done.flagged != "possible secret (aws-access-key-id)" {
		t.Errorf("the promote result lost the finding: flagged = %q", done.flagged)
	}

	for _, pushed := range []bool{true, false} {
		after, _ := next.(Model).Update(promoteFinishedMsg{pushed: pushed, flagged: done.flagged})
		if got := after.(Model).status; !strings.Contains(got, "possible secret (aws-access-key-id)") {
			t.Errorf("pushed=%v: the result toast reads as a clean promote: %q", pushed, got)
		}
	}
	// A clean promote says nothing of the kind.
	clean, _ := ready(t).Update(promoteFinishedMsg{pushed: true})
	if got := clean.(Model).status; strings.Contains(got, "secret") {
		t.Errorf("a clean promote mentions a secret: %q", got)
	}
}

// A scan result that needs the block dialog arrives after the user has opened
// something else (typing a new memory's title, the palette). It must not take
// the screen: the open view keeps its state, nothing is promoted, and the
// status line says why.
func TestScanResultDoesNotReplaceAnOpenView(t *testing.T) {
	m := ready(t)
	m.scanAction = "block"
	m.mode = modeNew
	m.input.SetValue("half-typed title")

	next, cmd := m.applyScanResult(scanFinishedMsg{path: "/nowhere/a.md", findings: oneFinding(), placement: "global"})
	got := next.(Model)
	if got.mode != modeNew || got.input.Value() != "half-typed title" {
		t.Errorf("the scan result replaced the open view: mode=%v input=%q", got.mode, got.input.Value())
	}
	if len(got.secretFindings) != 0 {
		t.Error("the block dialog was armed behind the open view")
	}
	if !strings.Contains(got.status, "possible secret") || !strings.Contains(got.status, "P again") {
		t.Errorf("status = %q, want the reason and what to do", got.status)
	}
	if bar := ansi.Strip(got.bottomBar()); !strings.Contains(bar, "press P again") {
		t.Errorf("the footer under the open dialog does not show it: %q", bar)
	}
	for _, msg := range msgsOf(cmd) {
		if _, ok := msg.(promoteFinishedMsg); ok {
			t.Error("a flagged memory was promoted without the dialog")
		}
	}

	// The batch scan, the same.
	b := ready(t)
	b.scanAction = "block"
	b.mode = modePalette
	flagged := []flaggedMemory{{item: batchItem{path: "/nowhere/x.md", title: "x", placement: "global"}, findings: oneFinding()}}
	next, cmd = b.applyBatchScanResult(batchScanFinishedMsg{flagged: flagged})
	got = next.(Model)
	if got.mode != modePalette || len(got.scanFlagged) != 0 {
		t.Errorf("the batch scan result replaced the open view: mode=%v flagged=%d", got.mode, len(got.scanFlagged))
	}
	if !strings.Contains(got.status, "possible secret") {
		t.Errorf("status = %q, want the reason", got.status)
	}
	for _, msg := range msgsOf(cmd) {
		if _, ok := msg.(promoteFinishedMsg); ok {
			t.Error("a flagged batch was promoted without the dialog")
		}
	}

	// With nothing else open the dialog still opens, as before.
	n := ready(t)
	n.scanAction = "block"
	next, _ = n.applyScanResult(scanFinishedMsg{path: "/nowhere/a.md", findings: oneFinding(), placement: "global"})
	if next.(Model).mode != modeSecretWarn {
		t.Error("the block dialog did not open in the normal view")
	}
}

// A pull plan that lands while another view is open is not applied and not
// shown, which is right, but it used to vanish without a word and leave
// "checking the team store…" as the last thing said.
func TestPullPlanDroppedBehindAnotherViewSaysSo(t *testing.T) {
	m := ready(t)
	m.mode = modeHelp
	next, _ := m.applyPullPlan(pullPlanMsg{res: team.PullResult{Placed: 2}})
	got := next.(Model)
	if got.mode != modeHelp {
		t.Errorf("the plan changed the open view: mode=%v", got.mode)
	}
	if !strings.Contains(got.status, "p again") {
		t.Errorf("status = %q, want it to say the plan was dropped and how to get it back", got.status)
	}
	// A failed check is still reported, as it is in the normal view.
	next, _ = m.applyPullPlan(pullPlanMsg{err: errors.New("could not reach the remote")})
	if got := next.(Model).status; !strings.Contains(got, "could not reach the remote") {
		t.Errorf("status = %q, want the pull error", got)
	}
}

// g and t rebuild the list in another order. The selection follows the memory,
// not the row number: staying on the row put the cursor, the preview and the
// next e, d or space on a different memory than the one the user had picked.
func TestRegroupKeepsTheSelectedMemory(t *testing.T) {
	var tm tea.Model = ready(t)
	for i := 0; i < 3; i++ {
		tm, _ = tm.Update(textKey("j"))
	}
	before, ok := tm.(Model).selected()
	if !ok {
		t.Fatal("nothing selected")
	}
	tm, _ = tm.Update(textKey("g"))
	if after, ok := tm.(Model).selected(); !ok || after.Path != before.Path {
		t.Errorf("after g the selection moved from %q to %q", before.Title, after.Title)
	}
	tm, _ = tm.Update(textKey("g"))
	if after, ok := tm.(Model).selected(); !ok || after.Path != before.Path {
		t.Errorf("after a second g the selection moved from %q to %q", before.Title, after.Title)
	}

	// t narrows the list by type. Whatever is selected stays selected for as
	// long as the new filter still lists it; when it is filtered out the
	// selection moves on, and the check follows it from there.
	kept := 0
	for i := 0; i < 2*len(typeCycle); i++ {
		was, had := tm.(Model).selected()
		tm, _ = tm.Update(textKey("t"))
		m := tm.(Model)
		if !had || !m.hasRow(was.Path) {
			continue
		}
		kept++
		if after, ok := m.selected(); !ok || after.Path != was.Path {
			t.Errorf("type filter %d: %q is still listed but %q is selected", m.typeIdx, was.Title, after.Title)
		}
	}
	if kept == 0 {
		t.Fatal("no t press kept the selected memory listed, so nothing was checked")
	}
}

// The new-memory dialog is boxWidth wide, and its input is sized to it when
// the dialog opens. A resize while it was open re-sized the input to the
// preview pane instead, so that one row ran far past the dialog's border.
func TestResizeKeepsTheNewMemoryInputInsideItsDialog(t *testing.T) {
	var tm tea.Model = ready(t)
	tm, _ = tm.Update(textKey("n"))
	if tm.(Model).mode != modeNew {
		t.Fatalf("n did not open the dialog: mode=%v", tm.(Model).mode)
	}
	for _, w := range []int{200, 100, 60, 44} {
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: w, Height: 30})
		m := tm.(Model)
		if got, limit := m.input.Width(), m.boxWidth()-5; got > limit {
			t.Errorf("at %d columns the input is %d wide, the dialog leaves it %d", w, got, limit)
		}
		box := m.boxWidth() + 2 // the dialog's borders
		for _, ln := range strings.Split(ansi.Strip(m.newModal()), "\n") {
			if lw := ansi.StringWidth(ln); lw > box {
				t.Errorf("at %d columns a dialog row is %d cells, the dialog is %d: %q", w, lw, box, ln)
			}
		}
	}
}

// A reload that fails is tried once more on the next poll, and then left until
// something changes. Left on the old baseline for good, every poll tick saw
// "changed", reloaded, failed and put the error back on the status line, every
// two seconds for as long as the cause lasted. Adopting the new signature at the
// first failure was the opposite mistake: a read that failed once in passing
// (out of file handles, say) was never tried again, and the change that started
// it never reached the list.
func TestFailedReloadIsRetriedOnceThenWaitsForAChange(t *testing.T) {
	failed := reloadMsg{err: errors.New("permission denied"), sig: "NEW"}
	// retryArmed says the baseline is one no poll can report, so the next poll
	// that reads the disk reloads whatever it finds. Not empty: an empty
	// baseline is adopted by the next poll without a reload. (The poll's own
	// command is not run here: it reads $HOME.)
	retryArmed := func(m Model) bool {
		return m.fsSig != "" && m.fsSig != "OLD" && m.fsSig != "NEW" && m.fsSig != "GOOD"
	}

	m := ready(t)
	m.fsSig = "OLD"
	next, _ := m.Update(failed)
	got := next.(Model)
	if !strings.Contains(got.status, "reload failed") {
		t.Errorf("status = %q, want the failure", got.status)
	}
	if !retryArmed(got) {
		t.Errorf("fsSig = %q after the first failure, want the retry baseline", got.fsSig)
	}

	// The retry fails too: now wait for the disk to change.
	next, _ = got.Update(failed)
	got = next.(Model)
	if got.fsSig != "NEW" {
		t.Errorf("fsSig = %q after the second failure in a row, want the signature it ran for", got.fsSig)
	}
	// The next change fails again: one line for it, no second try.
	next, _ = got.Update(reloadMsg{err: errors.New("permission denied"), sig: "NEWER"})
	if got := next.(Model).fsSig; got != "NEWER" {
		t.Errorf("fsSig = %q after a later failure, want NEWER", got)
	}

	// A reload that works ends the run: the next failure gets its one retry.
	next, _ = got.Update(reloadMsg{mems: sampleMemories(), docs: sampleDocs(), sig: "GOOD"})
	got = next.(Model)
	if got.fsSig != "GOOD" {
		t.Fatalf("fsSig = %q after a good reload, want GOOD", got.fsSig)
	}
	next, _ = got.Update(failed)
	if !retryArmed(next.(Model)) {
		t.Errorf("fsSig = %q: the first failure after a good reload got no retry", next.(Model).fsSig)
	}

	// A second failure that carries no signature has nothing to adopt.
	next, _ = next.(Model).Update(reloadMsg{err: errors.New("no home directory")})
	if !retryArmed(next.(Model)) {
		t.Errorf("fsSig = %q after a failure with no signature", next.(Model).fsSig)
	}
}

// Plans that fail to load do not hold back the memories: the reload applies
// what it read, keeps the plans it had, and says so.
func TestReloadWithoutPlansStillReloadsMemories(t *testing.T) {
	m := ready(t)
	plansBefore := len(m.plans)
	mems := sampleMemories()[:2]
	next, _ := m.Update(reloadMsg{mems: mems, docs: sampleDocs(), plansErr: errors.New("not a directory"), sig: "S"})
	got := next.(Model)
	if len(got.memories) != 2 {
		t.Errorf("memories = %d, want the 2 that were read", len(got.memories))
	}
	if len(got.plans) != plansBefore {
		t.Errorf("plans = %d, want the %d it already had", len(got.plans), plansBefore)
	}
	if !strings.Contains(got.status, "plans") || !strings.Contains(got.status, "not a directory") {
		t.Errorf("status = %q, want it to say the plans were not reloaded and why", got.status)
	}
	if got.fsSig != "S" {
		t.Errorf("fsSig = %q, want S", got.fsSig)
	}

	// Once per failure: a reload follows every promote, delete and edit, and
	// the warning replaced each of their results while the plans stayed
	// unreadable.
	got.status = "promoted to the team store · pushed"
	next, _ = got.Update(reloadMsg{mems: mems, docs: sampleDocs(), plansErr: errors.New("not a directory"), sig: "T"})
	if s := next.(Model).status; s != "promoted to the team store · pushed" {
		t.Errorf("a second reload with the same failure replaced the status with %q", s)
	}
	// A clean read re-arms it for the next failure.
	next, _ = next.(Model).Update(reloadMsg{mems: mems, plans: samplePlans(), docs: sampleDocs(), sig: "U"})
	next, _ = next.(Model).Update(reloadMsg{mems: mems, docs: sampleDocs(), plansErr: errors.New("permission denied"), sig: "V"})
	if s := next.(Model).status; !strings.Contains(s, "permission denied") {
		t.Errorf("status = %q after a new failure, want it reported", s)
	}
}

// The ? overlay names every team verb the palette has, and at the dialog's full
// width no row is clipped. Two were: the team row ended "withdraw · ini…", so
// init and alias were never readable there.
func TestHelpListsEveryTeamVerbUnclipped(t *testing.T) {
	m := ready(t)
	if m.boxWidth() != 68 {
		t.Fatalf("fixture dialog is %d wide, want the full 68", m.boxWidth())
	}
	out := ansi.Strip(m.helpModal())
	for _, verb := range []string{"promote", "pull", "resolve", "withdraw", "init", "alias", "disconnect"} {
		if !strings.Contains(out, verb) {
			t.Errorf("the help overlay does not mention >%s", verb)
		}
	}
	for _, ln := range strings.Split(out, "\n") {
		if strings.Contains(ln, "…") {
			t.Errorf("a help row is cut off at full width: %q", ln)
		}
	}
	// The limit comes from the layout, not from a number kept here.
	avail := m.boxWidth() - 2 - helpKeyCol() - 1
	for _, g := range helpGroups {
		for _, r := range g {
			if w := ansi.StringWidth(r.desc); w > avail {
				t.Errorf("%q: description is %d cells, the column holds %d", r.key, w, avail)
			}
		}
	}
}

// A scan result that lands late belongs to the batch it was started for. With a
// second batch's scope picker open, the first batch's flagged result used to
// disarm the second one: Enter then took the single-memory path with an empty
// path and reported "secret scan failed".
func TestLateBatchScanResultLeavesTheNextBatchAlone(t *testing.T) {
	m := ready(t)
	m.scanAction = "block"
	m.marks = map[string]bool{sampleMemories()[0].Path: true}

	// Batch 1: scope picked, its scan is in flight. The marks stay set.
	next, _ := m.actionPromoteBatch()
	next = settleKeys(next)
	m = next.(Model)
	scanned := m.batchGen
	m.mode = modeNormal

	// The user presses P again: batch 2's scope picker opens.
	next, _ = m.actionPromoteBatch()
	next = settleKeys(next)
	m = next.(Model)
	if m.mode != modePromoteScope || len(m.batchItems) != 1 {
		t.Fatalf("setup: second batch not armed (mode=%v items=%d)", m.mode, len(m.batchItems))
	}

	// Batch 1's scan returns with a finding.
	flagged := []flaggedMemory{{item: batchItem{path: "/nowhere/x.md", title: "x", placement: "global"}, findings: oneFinding()}}
	next, _ = m.applyBatchScanResult(batchScanFinishedMsg{gen: scanned, flagged: flagged})
	m = next.(Model)
	if m.mode != modePromoteScope || len(m.batchItems) != 1 {
		t.Errorf("the late result disarmed the second batch: mode=%v items=%d", m.mode, len(m.batchItems))
	}
}

// A batch cancelled while its scan runs must stay cancelled. Esc clears the
// marks and the batch, but the scan was already off the UI thread; its clean
// result used to promote the memories the user had just cancelled.
func TestCancelledBatchScanResultDoesNothing(t *testing.T) {
	m := ready(t)
	m.scanAction = "block"
	m.marks = map[string]bool{sampleMemories()[0].Path: true}

	next, _ := m.actionPromoteBatch()
	next = settleKeys(next)
	m = next.(Model)
	scanned := m.batchGen
	items := m.batchItems
	m.mode = modeNormal // Enter was pressed: the scan is in flight

	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = next.(Model)
	if len(m.marks) != 0 || len(m.batchItems) != 0 {
		t.Fatalf("setup: esc did not cancel the batch (marks=%d items=%d)", len(m.marks), len(m.batchItems))
	}

	next, cmd := m.applyBatchScanResult(batchScanFinishedMsg{gen: scanned, clean: items})
	got := next.(Model)
	if cmd != nil {
		t.Error("a cancelled batch's clean scan result started a promote")
	}
	if got.mode != modeNormal {
		t.Errorf("mode = %v, want the normal view", got.mode)
	}

	// Flagged and failed results of a cancelled batch are dropped too.
	flagged := []flaggedMemory{{item: items[0], findings: oneFinding()}}
	for name, msg := range map[string]batchScanFinishedMsg{
		"flagged": {gen: scanned, flagged: flagged},
		"error":   {gen: scanned, err: errors.New("unreadable")},
	} {
		next, cmd = m.applyBatchScanResult(msg)
		if cmd != nil || next.(Model).mode != modeNormal || next.(Model).status != m.status {
			t.Errorf("%s result of a cancelled batch was not dropped", name)
		}
	}
}
