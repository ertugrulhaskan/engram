package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/ertugrulhaskan/engram/internal/config"
	"github.com/ertugrulhaskan/engram/internal/memory"
	"github.com/ertugrulhaskan/engram/internal/plan"
	"github.com/ertugrulhaskan/engram/internal/team"
)

// Update is the Bubble Tea entry point: it applies one message to the model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	hidden := m.statusHidden()
	next, cmd := m.update(msg)
	after, ok := next.(Model)
	if !ok || !hidden || after.statusHidden() || !after.statusHeld {
		return next, cmd
	}
	// The palette or the filter just closed over a status that arrived while it
	// was open. It is on screen from now, so its time starts now. A status the
	// closing action set itself is newer and has replaced it, timer and all.
	after.statusHeld = false
	if after.status == "" {
		return after, cmd
	}
	return after, tea.Batch(cmd, after.statusTimer())
}

// update handles one message. Update wraps it for the one thing that depends
// on the model before and after: releasing a held status.
func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
		// The resolve confirm sizes its diff to the frame, so a resize while it
		// is open leaves rows budgeted for the old one — the too-tall dialog the
		// budget exists to prevent. Re-cap the alignment it kept; only the row
		// budget depends on the frame, so nothing is re-diffed here.
		if m.mode == modeResolveConfirm {
			m.setResolveDiff()
		}
		return withStoreTimeFetch(m, nil)

	case tea.ColorProfileMsg:
		m.colorProfile = msg.Profile
		return m, nil

	case storeTimeMsg:
		// The store's last-change time for one behind memory came back. On
		// failure the stamp stays omitted (asked-marker prevents a retry loop).
		if msg.err == nil {
			if m.storeTimes == nil {
				m.storeTimes = map[string]time.Time{}
			}
			m.storeTimes[msg.id] = msg.t
		}
		return m, nil

	case resolveFinishedMsg:
		if msg.err != nil {
			team.AbortConflictResolve(msg.tmpPath)
			return m, m.setDanger("editor error: " + msg.err.Error())
		}
		resolved, err := team.FinishConflictResolve(msg.memPath, msg.tmpPath)
		if err != nil {
			return m, m.setDanger("resolve: " + err.Error())
		}
		if !resolved {
			return m, m.setStatus("resolve aborted — nothing changed")
		}
		return m, tea.Batch(m.setStatus("merge written back — re-anchored as synced"), reloadCmd())

	case editorFinishedMsg:
		if msg.err != nil {
			return m, m.setDanger("editor error: " + msg.err.Error())
		}
		// Editing the config file (via /settings): re-read it and apply theme +
		// editor, rather than treating it as a memory.
		if cp, _ := config.Path(); msg.path != "" && msg.path == cp {
			cfg, err := config.Read()
			if err != nil {
				// Keep the settings the session already has rather than the
				// defaults a failed parse would hand back.
				return m, m.setDanger("settings not applied — " + configErr(err))
			}
			m.editorOverride = strings.TrimSpace(cfg.Editor)
			// The scan policy is read here too: it was left behind before, so a
			// promote kept using the policy the session started with while the
			// status line said the settings had been applied.
			m.scanAction, m.scanPII = cfg.ScanAction(), cfg.ScanPII()
			// This is a settings write of its own as far as the poll is
			// concerned: a tick already in flight read the file before the
			// editor saved it, so bump the generation to discard it.
			m.settingsGen++
			var dropped []string
			m.aliases, dropped = team.CleanAliases(cfg.ProjectAliases)
			m.aliasDropped = dropped
			// Only switch when the value resolves — an unknown or empty theme in a
			// hand-edited config keeps the current theme instead of resetting it.
			// Applied, not saved: the file just read is the source of truth.
			if idx, ok := resolveTheme(cfg.Theme); ok {
				m.applyTheme(idx)
			}
			if len(dropped) > 0 {
				return m, m.setDanger("settings updated — projectAliases entries ignored: " + strings.Join(dropped, "; "))
			}
			return m, m.setStatus("settings updated")
		}
		// Keep the folder's MEMORY.md index in sync with the new/edited file
		// (best-effort; the reload reflects the files regardless). The toast is
		// deliberately non-committal — the editor may have exited without saving.
		if msg.path != "" {
			_ = memory.UpsertIndexForPath(msg.path)
			return m, tea.Batch(m.setStatus("back from $EDITOR — MEMORY.md refreshed"), reloadCmd())
		}
		return m, reloadCmd()

	case assistantFinishedMsg:
		// The assistant may have edited many memory/plan files (and the index),
		// so don't touch a single path — just reload. Reset the drift cache so
		// the "out of sync" badge recomputes (mirrors the R-key handler).
		m.driftDir = ""
		who := msg.label
		if who == "" {
			who = "the assistant"
		}
		if msg.err != nil {
			return m, tea.Batch(m.setDanger(who+" exited: "+msg.err.Error()), reloadCmd())
		}
		return m, tea.Batch(m.setStatus("reloaded after "+who), reloadCmd())

	case scanFinishedMsg:
		// A pre-promote secret scan came back — promote, block, or warn per policy.
		return m.applyScanResult(msg)

	case initFinishedMsg:
		// `>init` finished cloning/scaffolding the team store; reload so sync state
		// (and the badge column) recomputes now that a store exists.
		m.driftDir = ""
		if msg.err != nil {
			return m, m.setDanger("init-team: " + msg.err.Error())
		}
		return m, tea.Batch(m.setStatus("team store ready"), reloadCmd())

	case withdrawFinishedMsg:
		m.driftDir = ""
		switch {
		case msg.err != nil:
			return m, tea.Batch(m.setDanger("withdraw failed: "+msg.err.Error()), reloadCmd())
		case !msg.pushed:
			// Withdraw keeps the memory team-scoped until the removal reaches the
			// remote, so it is still readable by the team and the same withdraw
			// retries cleanly — say exactly that, not "withdrawn".
			return m, tea.Batch(m.setDanger("not withdrawn yet — couldn't reach the git remote, so the team can still read it; withdraw again when online"), reloadCmd())
		default:
			return m, tea.Batch(m.setStatus("withdrawn · tombstone pushed"), reloadCmd())
		}

	case batchScanFinishedMsg:
		return m.applyBatchScanResult(msg)

	case promoteFinishedMsg:
		// A promote stamps the local file (engram frontmatter), so reload to reflect
		// it. Reset the drift cache like the assistant handler does.
		m.driftDir = ""
		// A batch that went through has spent its marks — clear them, so the next
		// promote isn't silently aimed at a set the user already acted on. A batch
		// that FAILED keeps them: PromoteBatch prepares every item before the
		// first write, so a failure in that phase wrote nothing, and a failure
		// partway through the writes is idempotent to retry. Either way the user
		// fixes the cause and presses promote again rather than re-marking.
		if msg.count > 0 && msg.err == nil {
			m.marks = nil
			m.disarmBatch()
		}
		switch {
		case msg.err != nil:
			return m, tea.Batch(m.setDanger("promote failed: "+msg.err.Error()), reloadCmd())
		case !msg.pushed:
			// The suffixes belong here too. A batch that skipped or overrode a
			// flagged memory and then failed to push is the most partial
			// outcome there is; without them it read as the cleanest.
			return m, tea.Batch(m.setDanger(promoteNoun(msg)+" locally; push failed — check your git remote/creds"+
				overrodeSuffix(msg.overrode)+skippedSuffix(msg.skipped)+flaggedSuffix(msg.flagged)), reloadCmd())
		case msg.override:
			return m, tea.Batch(m.setStatus("promoted with an override — pushed"), reloadCmd())
		case msg.flagged != "":
			// Danger, like the warning it replaces: a flagged memory is now in
			// the shared store, which is not the neutral outcome.
			return m, tea.Batch(m.setDanger(promoteNoun(msg)+" to the team store · pushed"+
				flaggedSuffix(msg.flagged)), reloadCmd())
		default:
			return m, tea.Batch(m.setStatus(promoteNoun(msg)+" to the team store · pushed"+
				overrodeSuffix(msg.overrode)+skippedSuffix(msg.skipped)), reloadCmd())
		}

	case keysResolvedMsg:
		// git has named the project keys a promote or >alias asked for.
		return m.applyKeys(msg)

	case pullPlanMsg:
		// The background PullPlan accounting is in — open the confirm (or say
		// why there is nothing to confirm).
		return m.applyPullPlan(msg)

	case pullFinishedMsg:
		m.driftDir = ""
		m.pullTargets = nil // the plan is spent, whatever the outcome
		if msg.err != nil {
			return m, tea.Batch(m.setDanger("pull failed: "+msg.err.Error()), reloadCmd())
		}
		// The toast names what moved; the full accounting was already confirmed
		// in the pull dialog.
		r := msg.res
		var parts []string
		if r.Placed > 0 {
			parts = append(parts, fmt.Sprintf("%d new", r.Placed))
		}
		if r.Updated > 0 {
			parts = append(parts, fmt.Sprintf("%d project memor%s fast-forwarded", r.Updated, pick(r.Updated == 1, "y", "ies")))
		}
		if r.Removed > 0 {
			parts = append(parts, fmt.Sprintf("%d withdrawn removed", r.Removed))
		}
		if r.Demoted > 0 {
			parts = append(parts, fmt.Sprintf("%d marked personal", r.Demoted))
		}
		if r.Conflicts > 0 {
			parts = append(parts, fmt.Sprintf("%d conflict%s left alone", r.Conflicts, plural(r.Conflicts)))
		}
		if len(parts) == 0 {
			parts = append(parts, fmt.Sprintf("nothing to pull — %d up to date", r.UpToDate))
		}
		summary := strings.Join(parts, " · ")
		if r.Conflicts > 0 {
			return m, tea.Batch(m.setDanger(summary), reloadCmd())
		}
		return m, tea.Batch(m.setStatus(summary), reloadCmd())

	case disconnectFinishedMsg:
		m.disconnecting = false
		m.driftDir = "" // memories were rewritten (scope flipped)
		if msg.err != nil {
			s := "disconnect: " + msg.err.Error()
			if msg.kept > 0 {
				s += fmt.Sprintf(" (%d already kept as personal)", msg.kept)
			}
			return m, tea.Batch(m.setDanger(s), reloadCmd())
		}
		return m, tea.Batch(m.setStatus(disconnectSummary(msg.kept)), reloadCmd())

	case reloadMsg:
		if msg.err != nil {
			// One more try, then wait for a change. The first failure sets a
			// baseline no poll reports, so the next poll that can read the disk
			// reloads: a read that failed in passing is not left stale. A second
			// failure in a row adopts the signature it ran for, so the poll stops
			// there. Left on the old baseline, every tick saw a change, reloaded,
			// failed and put this line back, every two seconds for as long as
			// the cause lasted.
			switch {
			case !m.reloadFailed:
				m.fsSig = reloadRetrySig
			case msg.sig != "":
				m.fsSig = msg.sig
			}
			m.reloadFailed = true
			return m, m.setDanger("reload failed: " + msg.err.Error())
		}
		m.reloadFailed = false
		// Capture the selection before rebuilding (rebuildRows re-clamps the
		// cursor by index), then restore it by path so a background reload
		// doesn't make the selection jump.
		prevPath, prevCursor := "", m.cursor
		if mm, ok := m.selected(); ok {
			prevPath = mm.Path
		}
		m.memories = msg.mems
		if msg.plansErr == nil {
			m.plans = msg.plans // on an error keep the plans already shown
		}
		m.docs = msg.docs
		m.syncStates = msg.sync
		m.storeURL = msg.store
		m.fsSig = msg.sig
		// A mark whose memory left the list is dead weight that still arms the
		// batch — drop it here, where the list is replaced.
		//
		// Doing that under an open batch scope dialog has to cancel the dialog,
		// not just thin the set. With batchItems emptied, the enter branch in
		// updatePromoteScope stops reading as a batch and falls through to the
		// single-memory path, which promotes m.promotePath — unset for a batch,
		// so it fails with "open :". A partial prune is worse than the error: the
		// dialog would go on to promote a set the user never chose.
		wasBatch := m.mode == modePromoteScope && len(m.batchItems) > 0
		var markCmd tea.Cmd
		if dropped := m.pruneMarks(msg.mems); dropped > 0 && wasBatch {
			m.mode = modeNormal
			m.disarmBatch()
			markCmd = m.setCancel("marked memories changed on disk — batch cancelled")
		}
		// Once per failure, not on every reload: a reload follows every
		// promote, delete, edit and pull, so the warning replaced each of their
		// results while the plans stayed unreadable. A clean read re-arms it.
		switch {
		case msg.plansErr == nil:
			m.plansWarned = false
		case !m.plansWarned && markCmd == nil:
			markCmd = m.setDanger("plans not reloaded: " + msg.plansErr.Error())
			m.plansWarned = true
		}
		m.previewCache = nil
		m.driftDir = "" // index may have changed — recompute on next syncPreview
		// Store timestamps go stale with the states (a pull moves the store),
		// so drop both caches and let the selected row re-ask.
		m.storeTimes, m.storeTimeAsked = nil, nil
		m.rebuildRows()
		if prevPath != "" {
			if m.hasRow(prevPath) {
				m.selectByPath(prevPath)
			} else {
				// The selected memory is gone (deleted, here or elsewhere): land
				// on the memory just above where it was, not the top of the list.
				// Only here — a search or a source switch keeps "first match".
				// Start one row up: after the delete, the old index usually holds
				// the NEXT memory, and the place to land is the one above.
				m.cursor = m.nearestMemRow(clampIdx(prevCursor-1, len(m.rows)))
				m.ensureVisible()
				m.syncPreview()
			}
		}
		return withStoreTimeFetch(m, markCmd)

	case startupWarningMsg:
		// No timer: it stays on the first screen until the first key, which
		// clears any status (updateNormal), so it is not gone before it is read.
		m.setDanger(msg.text)
		return m, nil

	case clearStatusMsg:
		if msg.seq == m.statusSeq {
			m.status = ""
		}
		return m, nil

	case pollResultMsg:
		// The poll loop re-arms here and nowhere else.
		//
		// Settings are adopted before the reload branches below, and outside
		// them: a settings change is not a filesystem one, so it must land even
		// on a tick whose signature is unchanged.
		//
		// Gated on parsed, not on the map being non-nil — a config whose last
		// alias was just cleared parses to a nil map, and treating that as
		// "couldn't read it" would keep the deleted alias for the life of the
		// session. And gated on the generation, so a tick that read the file
		// before an in-session >alias write is discarded rather than undoing it.
		if msg.parsed && msg.gen == m.settingsGen {
			m.aliases, m.aliasDropped = msg.aliases, msg.dropped
			m.scanAction, m.scanPII = msg.cfg.ScanAction(), msg.cfg.ScanPII()
			m.editorOverride = strings.TrimSpace(msg.cfg.Editor)
		}
		switch {
		case msg.err != nil:
			// Transient FS error — ignore so the footer doesn't churn.
		case m.fsSig == "":
			m.fsSig = msg.sig // first poll: adopt the baseline, don't reload
		case msg.sig != m.fsSig && m.mode != modeNew && m.mode != modeConfirm && m.mode != modePalette && m.mode != modeHelp && m.mode != modePromoteScope && m.mode != modeSecretWarn && m.mode != modeWithdrawConfirm && m.mode != modeDisconnectConfirm && m.mode != modePullConfirm && m.mode != modeResolveConfirm && m.mode != modeReconcileConfirm:
			// Changed on disk and no modal is open → reload. Don't update fsSig
			// here; reloadMsg sets it atomically with the new memories.
			return m, tea.Batch(reloadCmd(), pollCmd(m.settingsGen))
		}
		return m, pollCmd(m.settingsGen)

	case tea.KeyPressMsg:
		return withStoreTimeFetch(m.dispatchKey(msg))

	case tea.PasteMsg:
		return withStoreTimeFetch(m.dispatchPaste(msg))
	}
	return m, nil
}

// dispatchPaste hands a bracketed paste to the text input that has focus. Bubble
// Tea v2 delivers a paste as its own message, not as a key press (v1 sent a key
// message with a Paste flag, which reached the inputs through dispatchKey), so
// without this a paste into the filter, the palette or the new-memory title was
// dropped. Anywhere else a paste does nothing, as before: no key binding matched
// a v1 paste either.
func (m Model) dispatchPaste(msg tea.PasteMsg) (tea.Model, tea.Cmd) {
	switch m.mode {
	case modeFilter:
		return m.editFilter(msg)
	case modeNew:
		return m.editNew(msg)
	case modePalette:
		return m.editPalette(msg)
	}
	return m, nil
}

// dispatchKey routes a keypress to the active mode's handler.
func (m Model) dispatchKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch m.mode {
	case modeFilter:
		return m.updateFilter(msg)
	case modeNew:
		return m.updateNew(msg)
	case modeConfirm:
		return m.updateConfirm(msg)
	case modePalette:
		return m.updatePalette(msg)
	case modeHelp:
		return m.updateHelp(msg)
	case modePromoteScope:
		return m.updatePromoteScope(msg)
	case modeSecretWarn:
		return m.updateSecretWarn(msg)
	case modeWithdrawConfirm:
		return m.updateWithdrawConfirm(msg)
	case modeDisconnectConfirm:
		return m.updateDisconnectConfirm(msg)
	case modePullConfirm:
		return m.updatePullConfirm(msg)
	case modeResolveConfirm:
		return m.updateResolveConfirm(msg)
	case modeReconcileConfirm:
		return m.updateReconcileConfirm(msg)
	default:
		return m.updateNormal(msg)
	}
}

// --- normal-mode keys ---

func (m Model) updateNormal(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Any normal-mode key clears a lingering status (e.g. "deleted"), so the
	// footer reverts to the key hints — the status line is a transient toast.
	m.status = ""
	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "1", "2", "3":
		idx := int(msg.String()[0] - '1')
		return m, m.setTheme(idx)
	case "tab":
		if m.focus == focusList {
			m.focus = focusPreview
		} else {
			m.focus = focusList
		}
		return m, nil
	case "shift+tab":
		// Cycle the source strip. Works from either focus; per-source cursor,
		// type filter, and group mode persist (switchSource clears only the search).
		m.switchSource((m.srcKind + 1) % srcCount)
		return m, nil
	case "up", "k":
		if m.focus == focusPreview {
			m.viewport.ScrollUp(1)
		} else {
			m.move(-1)
		}
		return m, nil
	case "down", "j":
		if m.focus == focusPreview {
			m.viewport.ScrollDown(1)
		} else {
			m.move(1)
		}
		return m, nil
	case "pgup":
		if m.focus == focusPreview {
			m.viewport.HalfPageUp()
		} else {
			m.page(-1)
		}
		return m, nil
	case "pgdown":
		if m.focus == focusPreview {
			m.viewport.HalfPageDown()
		} else {
			m.page(1)
		}
		return m, nil
	case "g":
		if m.srcKind != srcMemories {
			return m, nil
		}
		if m.groupBy == groupProject {
			m.groupBy = groupType
		} else {
			m.groupBy = groupProject
		}
		m.rebuildRowsKeepingSelection()
		return m, nil
	case "t":
		if m.srcKind != srcMemories {
			return m, nil
		}
		m.typeIdx = (m.typeIdx + 1) % len(typeCycle)
		m.rebuildRowsKeepingSelection()
		return m, nil
	case "/":
		m.mode = modeFilter
		m.focus = focusList
		return m, m.search.Focus()
	case "space", "shift+space":
		// Space marks the row for a batch promote — a sharing affordance, so it
		// follows the Share capability (memories only today: plans and the
		// read-only files source have nothing to promote).
		// Bubble Tea v2 asks the terminal to report modified keys, and one that
		// does sends Space with Shift held as its own key, "shift+space".
		if !m.caps().Share {
			return m, nil
		}
		it, ok := m.selected()
		if !ok {
			return m, nil
		}
		if m.marks == nil {
			m.marks = map[string]bool{}
		}
		if m.marks[it.Path] {
			delete(m.marks, it.Path)
		} else {
			m.marks[it.Path] = true
		}
		m.move(1) // marking a run of rows shouldn't need a keystroke between each
		return m, nil
	case "a":
		// Mark every memory the filters left — the whole list, not just the rows
		// on screen. The type filter is the selection, so
		// promoting every `feedback` memory is `t` until the chip reads feedback,
		// then `a` — no per-row marking, and no separate "promote a type" path to
		// keep in step with the batch one.
		if !m.caps().Share {
			return m, nil
		}
		return m.toggleMarkList()
	case "esc":
		// A promote still waiting on git goes first: left pending, its scope
		// picker would open whenever git answered, over whatever the user had
		// moved on to. (A pending >alias is not cancelled: it is a command the
		// user typed out, and its answer only reports or saves the alias.)
		if m.pendingKeys != nil {
			m.pendingKeys = nil
			return m, m.setCancel("promote cancelled")
		}
		// Marks come first: they are the most transient state esc can clear, and
		// leaving them set after an esc would arm a batch the user thinks is gone.
		// Only where they are shown, though: marks are a Share affordance, and
		// on a source that draws no mark column esc would otherwise announce
		// clearing state the user never saw — they wait for the return instead,
		// where the column draws them again and a batch promote confirms its
		// count before anything moves.
		if len(m.marks) > 0 && m.caps().Share {
			n := len(m.marks)
			m.marks = nil
			m.disarmBatch()
			return m, m.setCancel(pluralLine(n, "1 mark cleared", "%d marks cleared"))
		}
		if m.search.Value() != "" {
			m.search.SetValue("")
			m.rebuildRows()
			return m, nil
		}
		// No filter to clear — dismiss the drift banner for this project until
		// the session ends (the status bar keeps offering R while drift lasts).
		if _, ok := m.driftBannerItem(); ok {
			if m.driftDismissed == nil {
				m.driftDismissed = map[string]bool{}
			}
			m.driftDismissed[m.driftDir] = true
			m.ensureVisible() // the list window grew a row back
		}
		return m, nil
	case "e":
		if !m.caps().Edit {
			return m.denyWrite()
		}
		if mm, ok := m.selected(); ok {
			return m, m.editCmd(mm.Path)
		}
		return m, nil
	case "n":
		if !m.caps().Create {
			return m.denyWrite()
		}
		// A new memory goes into the selected memory's project ("in this
		// project", the dialog says), so with nothing selected there is no
		// project to name — say so instead of guessing one.
		if m.currentMemDir() == "" {
			if m.search.Value() != "" || m.typeIdx != 0 {
				return m, m.setDanger("nothing selected — clear the filter, then select a memory in the project to add to")
			}
			return m, m.setDanger("select a memory in the project to add to")
		}
		m.mode = modeNew
		m.input.SetValue("")
		m.sizeNewInput()
		return m, m.input.Focus()
	case "d":
		if !m.caps().Delete {
			return m.denyWrite()
		}
		if _, ok := m.selected(); ok {
			m.mode = modeConfirm
		}
		return m, nil
	case "ctrl+p", "ctrl+k":
		// Two aliases for one palette: ^P is the legacy opener, ^K the spec's.
		// Inside the palette ctrl+k keeps meaning "move up" (updatePalette).
		return m, m.openPalette("")
	case "P":
		// Direct team keys mirror the `>` palette verbs; the action methods
		// self-guard (source, git, store, state) with the same messages.
		return m.actionPromote()
	case "p":
		return m.actionPull()
	case "r":
		return m.actionResolve()
	case "@":
		// Open the palette filtered to assistants rather than launching one
		// outright: with several providers installed there is no single right
		// answer, and choosing silently would start a session the user never
		// picked. One rule for every install combination — and when none is on
		// $PATH the rows still list them all, each carrying its install hint.
		return m, m.openPalette("@")
	case "?":
		m.mode = modeHelp
		m.helpTop = 0
		return m, nil
	case "R":
		// Rebuild the current project's MEMORY.md index — behind a confirm that
		// names the drifted files (updateReconcileConfirm does the write).
		if m.srcKind != srcMemories {
			return m, nil
		}
		dir := m.currentMemDir()
		if dir == "" {
			return m, nil
		}
		if dir == m.driftDir && m.driftErr != nil {
			// The check failed, so we don't know whether the index is in sync.
			// Saying it is would be a claim we can't back.
			return m, m.setDanger("could not check the index: " + m.driftErr.Error())
		}
		if dir != m.driftDir || len(m.driftUnindexed)+len(m.driftDangling) == 0 {
			return m, m.setStatus("index already in sync — nothing to write")
		}
		m.mode = modeReconcileConfirm
		return m, nil
	}
	return m, nil
}

func (m Model) updateFilter(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeNormal
		m.search.SetValue("")
		m.search.Blur()
		m.rebuildRows()
		return m, nil
	case "enter":
		m.mode = modeNormal
		m.search.Blur()
		return m, nil
	}
	return m.editFilter(msg)
}

// editFilter passes a key press or a paste to the filter input and re-filters.
func (m Model) editFilter(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	m.search, cmd = m.search.Update(msg)
	m.rebuildRows()
	return m, cmd
}

func (m Model) updateNew(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "ctrl+c":
		m.mode = modeNormal
		m.input.Blur()
		return m, m.setCancel("cancelled")
	case "enter":
		title := strings.TrimSpace(m.input.Value())
		m.mode = modeNormal
		m.input.Blur()
		if title == "" {
			return m, m.setCancel("cancelled")
		}
		// Only the memories source has a create routine, and the Create gate
		// lets no other source open this prompt — so any other source here is
		// a wiring gap. Refuse it, and refuse an empty currentMemDir (nothing
		// selected): there is no project to name, and guessing one used to plant
		// the memory somewhere unrelated.
		if m.srcKind != srcMemories {
			return m, m.setDanger("can't create from this source")
		}
		dir := m.currentMemDir()
		if dir == "" {
			return m, m.setDanger("no project to add to")
		}
		path, err := memory.Create(dir, title)
		if err != nil {
			return m, m.setDanger("create failed: " + err.Error())
		}
		return m, m.editCmd(path)
	}
	return m.editNew(msg)
}

// editNew passes a key press or a paste to the new-memory title input.
func (m Model) editNew(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// updateHelp drives the ? overlay. Any key closes it (it is a transient
// cheat-sheet), and ctrl+c still quits the app. The one exception is a frame too
// short for the whole key list: there the movement keys scroll the list, since
// nothing else could bring its last rows on screen.
func (m Model) updateHelp(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}
	if maxTop := m.helpMaxTop(); maxTop > 0 {
		step := 0
		switch msg.String() {
		case "up", "k":
			step = -1
		case "down", "j":
			step = 1
		case "pgup":
			step = -m.helpBodyRows()
		case "pgdown":
			step = m.helpBodyRows()
		case "home":
			step = -helpBodyLen()
		case "end":
			step = helpBodyLen()
		}
		if step != 0 {
			// From where the list is drawn, not from a top a resize left
			// past the end: otherwise the first presses would do nothing.
			dir := 1
			if step < 0 {
				dir = -1
			}
			top := min(max(m.helpShownTop()+step, 0), m.helpEndTop())
			m.helpTop = helpOffSeparator(top, dir)
			return m, nil
		}
	}
	m.mode = modeNormal
	return m, nil
}

func (m Model) updateConfirm(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y":
		m.mode = modeNormal
		if it, ok := m.selected(); ok {
			// The Delete gate decides whether a source gets this far; this
			// switch decides which routine runs, with no fall-through: a kind
			// without a routine is refused, never guessed.
			var err error
			toast := ""
			switch it.Kind {
			case "plan":
				err = plan.Delete(it.Path)
				toast = "plan deleted"
			case "memory":
				if err = memory.Delete(it.Path); err == nil {
					_ = memory.RemoveIndexForPath(it.Path) // drop its MEMORY.md bullet too
				}
				toast = "memory deleted — MEMORY.md updated"
			default:
				return m, m.setDanger("can't delete " + it.Kind + " items from here")
			}
			if err != nil {
				return m, m.setDanger("delete failed: " + err.Error())
			}
			return m, tea.Batch(m.setDanger(toast), reloadCmd())
		}
		return m, nil
	default:
		m.mode = modeNormal
		return m, m.setCancel("cancelled")
	}
}

// denyWrite answers an e/n/d key the current source's capabilities refuse: the
// source's read-only hint when it has one (files), otherwise a silent no-op —
// a denied key is also absent from the controls row, so silence matches what
// the UI advertises.
func (m Model) denyWrite() (tea.Model, tea.Cmd) {
	if hint := readOnlyHint[m.srcKind]; hint != "" {
		if m.srcKind == srcFiles {
			hint = m.filesHint()
		}
		return m, m.setStatus(hint)
	}
	return m, nil
}

// denyShare answers a team action on a source without the Share capability:
// the verb names itself so the line reads the same from the palette and the
// key.
func (m Model) denyShare(verb string) (tea.Model, tea.Cmd) {
	return m, m.setStatus(verb + " applies to memories")
}
