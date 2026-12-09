package tui

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/ertugrulhaskan/engram/internal/config"
	"github.com/ertugrulhaskan/engram/internal/memory"
	"github.com/ertugrulhaskan/engram/internal/plan"
	"github.com/ertugrulhaskan/engram/internal/secrets"
	"github.com/ertugrulhaskan/engram/internal/team"
)

// Model is the root Bubble Tea model.
type Model struct {
	memories []memory.Memory  // full memory set, unfiltered
	plans    []plan.Plan      // full plan set
	docs     []memory.DocFile // read-only instruction files + MEMORY.md indexes
	srcKind  srcKind          // which source is being browsed
	cursors  [srcCount]int    // remembered cursor (row index) per source

	rows   []row // computed display rows (headers + items + spacers)
	cursor int   // index into rows; always points at a rowMemory
	top    int   // first visible row index (scroll offset)

	viewport  viewport.Model
	search    textinput.Model
	palette   textinput.Model // command palette input (Ctrl+P)
	palRows   []palItem       // palette candidates
	palCursor int             // selected palette candidate
	palTop    int             // first visible palette candidate (scroll)
	input     textinput.Model // new-memory title
	renderer  *glamour.TermRenderer
	// colorProfile is the terminal's colour profile, as Bubble Tea v2 reports it
	// in a ColorProfileMsg at start-up (and again if it learns the terminal can do
	// more). Rendering never reads it: Bubble Tea downsamples the frame itself.
	// Only the dialog scrim does (dimFrame), which stays truecolor-only. Unknown
	// until the message arrives, so the scrim is off until then.
	colorProfile colorprofile.Profile
	previewCache map[string]string         // rendered body keyed by path; cleared on resize/theme/reload
	previewPath  string                    // path the preview viewport is showing; its scroll resets only when this changes
	syncStates   map[string]team.SyncState // memory path -> team sync state; recomputed on load/reload

	// Store-timestamp cache for the sync strip's "store advanced …" stamp:
	// engram id -> last store commit time, fetched lazily for the selected row
	// (storeTimeCmd) and cleared on reload. storeTimeAsked marks ids already
	// requested this cycle — including failures, so a broken lookup is asked
	// once and the stamp is simply omitted, never fabricated or retried hot.
	storeTimes     map[string]time.Time
	storeTimeAsked map[string]bool

	themeIdx       int
	editorOverride string            // optional editor command from config; "" = use env/host
	aliases        map[string]string // config projectAliases: memory dir → alias, for projects with no git remote
	// aliasDropped is what team.CleanAliases had to ignore in that map — a
	// malformed name, or one two memory dirs both claim. Kept so >alias can say
	// *why* a project the config names has no key, instead of reporting it as a
	// project nobody ever aliased.
	aliasDropped []string
	// settingsGen counts in-session writes to the config. A poll tick carries
	// the value it was launched with, and the handler drops a tick whose value
	// is stale — the tick reads the file first and delivers after a full
	// filesystem scan, so without this a >alias handled in between would be
	// overwritten by the pre-write snapshot, and the next promote would place
	// against the map the user had just changed.
	settingsGen uint64
	// installedAsst is the assistant registry filtered to the CLIs on $PATH,
	// resolved once at startup. Resolving it per call put four exec.LookPath
	// sweeps of $PATH on the event loop for every keystroke in the palette,
	// since the unprefixed query matches assistants too.
	installedAsst  []assistant
	typeIdx        int
	groupBy        groupMode
	focus          focus
	mode           mode
	status         string
	statusKind     statusKind      // severity of the current status, picks its color
	statusSeq      int             // generation, so an old auto-dismiss timer can't clear a newer status
	statusHeld     bool            // the status arrived behind the palette or the filter; its timer starts when that closes
	reloadFailed   bool            // the last reload failed; a second failure in a row stops the poll from retrying
	helpTop        int             // first line of the key list shown in the ? overlay, when it is too tall for the frame
	fsSig          string          // last-seen filesystem fingerprint; "" until the first poll baselines it
	driftDir       string          // memory dir the drift flag was computed for (cache key)
	driftOut       bool            // selected project's MEMORY.md is out of sync with its files
	driftUnindexed []string        // memory files on disk with no MEMORY.md bullet (added without an index line)
	driftDangling  []string        // MEMORY.md bullets whose .md file is gone (deleted/renamed without updating the index)
	driftDismissed map[string]bool // memory dirs whose banner was esc-dismissed; session-only, lazily initialized
	driftErr       error           // the drift check itself failed — "couldn't check" is not "in sync", and R must not claim it is

	// pull confirm (modePullConfirm)
	pullPlan    team.PullResult      // the accounting shown pre-confirm; y applies this same walk
	pullTargets []team.ProjectTarget // the targets that walk resolved; y applies these, never a fresh snapshot, so a poll tick adopting a new alias mid-dialog cannot change what y does

	// resolve confirm (modeResolveConfirm)
	resolvePath string // the conflicted memory
	resolveTmp  string // merge temp file BeginConflictResolve wrote (removed on cancel)
	// The sides BeginConflictResolve merged are deliberately NOT kept. They were,
	// back when a resize re-diffed them; resolveAligned below now holds the only
	// part a resize needs, so holding two whole memory bodies for the life of the
	// confirm bought nothing. A 4,000-line memory is the case that showed it.
	resolveIdent bool // the sides' shared content is byte-identical (only the anchor differs)
	// resolveAligned is the frame-independent half of the diff — the LCS
	// alignment with context collapsed — computed once per conflict, so a
	// resize re-caps it instead of re-running an O(n*m) table on the event loop.
	resolveAligned []diffRow
	resolveChanged bool            // the two sides differ at all (alignDiff's verdict)
	resolveRows    []diffRow       // the capped view of resolveAligned, drawn in the confirm
	resolveSame    resolveSameness // when the diff shows nothing, why

	width, height           int
	listW, previewW, panesH int // layout, recomputed in resize (sole writer)
	ready                   bool

	// Batch promote: paths of memories marked with space. Empty (the common case)
	// means promote acts on the cursor row, exactly as it always has — marking is
	// an opt-in mode, not a state every promote has to reason about.
	marks map[string]bool

	// Batch promote (marks). batchItems is the marked set resolved for promotion;
	// scanFlagged is the subset the secret scan objected to, walked one memory at
	// a time so each gets its own decision. Everything is decided before the first
	// write, so the accepted memories still land as one commit.
	batchItems   []batchItem     // marked memories, each carrying its own project key
	batchGen     int             // counts armed batches, so a late scan result can tell if it is still the current one
	pendingKeys  *keyRequest     // the promote waiting on git for project keys (keys.go)
	pendingAlias *keyRequest     // the >alias waiting on git to classify the remote
	keyGen       int             // counts key requests, so only the latest answer is used
	scanFlagged  []flaggedMemory // memories the scan flagged, awaiting a per-memory call
	scanIdx      int             // which flagged memory the modal is asking about
	scanAccepted []batchItem     // clean or overridden, waiting for the single commit
	scanSkipped  int             // flagged memories the user declined
	scanOverrode int             // flagged memories the user included anyway

	// promote scope picker (modePromoteScope)
	promotePath  string // memory file being promoted
	promoteTitle string // its title, for the modal header
	promoteKey   string // resolved project key, or "" when the project has no key
	// promoteState is why it has none: no remote (>alias would help), the home
	// folder (nothing would help), gone, reserved, or git couldn't say. It is
	// the dialog's whole answer — team.ClassifyRemote separates the home folder
	// from an ordinary remoteless project, so no flag rides alongside it.
	promoteState  team.RemoteState
	promoteCursor int // 0 = this project, 1 = global

	// disconnecting is set from the confirm until the background disconnect
	// reports back, so a second >disconnect can't race the first.
	disconnecting bool
	// storeURL is the connected team store's remote, "" when none: refreshed with
	// the sync states, so the palette can show it without running git per keystroke.
	storeURL string
	// withdraw confirm (modeWithdrawConfirm)
	withdrawPath  string           // memory being withdrawn
	withdrawTitle string           // its title, for the modal header
	withdrawOwner team.OwnerStatus // owner-guard inputs, so the modal can say the check was skipped

	// secret-scan guard on promote
	scanAction      string            // config policy: block | block-strict | warn | off
	scanPII         bool              // also flag PII when scanning
	secretFindings  []secrets.Finding // findings that blocked the pending promote (modeSecretWarn)
	secretTitle     string            // the flagged memory's title (batch walk); "" for a single promote
	secretPath      string            // the scanned memory path to promote if the user overrides
	secretPlacement string            // placement to promote to if the user overrides

	version string // release version for the help/about footer; "" → "dev"

	startupWarning string // what main could not load, shown on the first frame (WithStartupWarning)
	plansWarned    bool   // "plans not reloaded" was shown for the current failure; a clean read clears it
}

// WithVersion sets the version string shown in the `?` help overlay's about
// footer. It's optional (the TUI runs fine without it), so it's a chainable
// setter rather than a New() parameter — keeps the many New() call sites simple.
func (m Model) WithVersion(v string) Model {
	m.version = v
	return m
}

// WithStartupWarning names what main could not load before the TUI started (a
// source, the config). Printed to stderr only, it was wiped by the alt screen
// the same instant, and nothing reloads until a file changes, so the user saw
// a source empty with no reason. The first frame shows it as a danger status.
func (m Model) WithStartupWarning(s string) Model {
	m.startupWarning = s
	return m
}

// startupWarningMsg carries WithStartupWarning's text into Update, where a
// status can be set with its timer.
type startupWarningMsg struct{ text string }

// New builds the initial model from the discovered memories, plans, and
// read-only docs, applying persisted settings (theme, editor override).
func New(mems []memory.Memory, plans []plan.Plan, docs []memory.DocFile, cfg config.Config) Model {
	themeIdx := resolveThemeIdx(cfg.Theme)
	// The poll's scanRoots fallback starts from the config already read here,
	// rather than from a zero Config until the first tick lands (see seedConfig).
	seedConfig(cfg)

	se := textinput.New()
	se.Prompt = "/ "
	se.CharLimit = 64

	pal := textinput.New()
	pal.Prompt = "" // the box header renders the "engram:" label
	pal.Placeholder = palPlaceholder
	// Room for a real command line: ">init <git-url>" takes the URL from here,
	// and at 64 a long https or subgroup URL was cut silently and then run.
	pal.CharLimit = 1024

	ti := textinput.New()
	ti.Prompt = "› "
	ti.CharLimit = 120
	ti.SetWidth(44) // bound the visible field so dialogs stay dialog-sized

	aliases, aliasDropped := team.CleanAliases(cfg.ProjectAliases)
	m := Model{
		memories:       mems,
		plans:          plans,
		docs:           docs,
		themeIdx:       themeIdx,
		editorOverride: strings.TrimSpace(cfg.Editor),
		aliases:        aliases,
		aliasDropped:   aliasDropped,
		installedAsst:  installedAssistants(),
		search:         se,
		palette:        pal,
		input:          ti,
		focus:          focusList,
		mode:           modeNormal,
		groupBy:        groupProject,
		scanAction:     cfg.ScanAction(),
		scanPII:        cfg.ScanPII(),
	}
	m.styleInputs()
	m.syncStates, _ = team.SyncStates(mems) // best-effort; empty when no team store
	m.storeURL = team.Remote()              // "" when no team store
	m.rebuildRows()
	return m
}

func (m Model) theme() Theme { return themes[m.themeIdx] }

// styleInputs (re)applies theme colors to the text inputs. The palette and
// new-memory inputs live inside opaque dialogs, so their text and placeholder
// carry the panel background; the filter input sits on the normal surface.
// Bubbles v2 keeps a focused and a blurred style set and switches on focus; both
// get the same styles here, as Bubbles v1 had one set for both states. Its cursor
// takes only a colour (the panel background under it is the one paintLine
// re-asserts before it, as it was in v1, where the cursor style carried it).
func (m *Model) styleInputs() {
	t := m.theme()
	panel := lipgloss.Color(t.Sel)
	// Explicit text colors: the filter input sits on the header band (painted
	// t.Bg2 by sourceStrip), so terminal-default foreground text could be
	// invisible on it (white on Paperback's near-white).
	m.search.SetStyles(inputStyles(fgb(t.Accent), fg(t.Fg), fg(t.Faint), t.Accent))
	m.palette.SetStyles(inputStyles(lipgloss.NewStyle(), fg(t.Fg).Background(panel), fg(t.Dim).Background(panel), t.Accent))
	m.input.SetStyles(inputStyles(fgb(t.Accent).Background(panel), fg(t.Fg).Background(panel), bubblesPlaceholder, t.Accent))
}

// bubblesPlaceholder is the placeholder style Bubbles gives a text input by default
// (colour 240). The new-memory input sets no placeholder, so it never shows; it is
// kept so that input's styles stay what they were.
var bubblesPlaceholder = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))

// inputStyles builds a text input's styles: the same prompt, text and placeholder
// styles focused and blurred, and a steady block cursor in cursorColor (hex). It
// does not blink: Update does not route the cursor's blink messages back to the
// inputs, so it never blinked on Bubbles v1 either, and saying so keeps Focus from
// scheduling a blink nobody receives. A suggestion takes the placeholder style;
// engram offers none.
func inputStyles(prompt, text, placeholder lipgloss.Style, cursorColor string) textinput.Styles {
	st := textinput.StyleState{Prompt: prompt, Text: text, Placeholder: placeholder, Suggestion: placeholder}
	return textinput.Styles{
		Focused: st,
		Blurred: st,
		Cursor:  textinput.CursorStyle{Color: lipgloss.Color(cursorColor), Shape: tea.CursorBlock},
	}
}

// applyTheme switches the active theme by index for this session — restyles
// inputs and re-renders — and persists nothing; setTheme is the persisting
// variant.
// The /settings reload applies only — the file it just read is the source of
// truth there, and saving would rewrite the file the user just edited.
func (m *Model) applyTheme(idx int) bool {
	if idx < 0 || idx >= len(themes) {
		return false
	}
	m.themeIdx = idx
	m.styleInputs()
	// Order matters: rebuild the glamour renderer for the new theme BEFORE
	// clearing the cache and rebuilding rows — rebuildRows ends in syncPreview,
	// which re-renders the selected body and re-fills the cache. With the old
	// renderer still in place it would cache a stale-theme render, and the
	// preview only caught up on the next theme press.
	m.buildRenderer()
	m.previewCache = nil // glamour style changed
	m.rebuildRows()
	return true
}

// setTheme applies the theme and persists it through config.Update, which
// keeps unrelated settings and refuses to write over a file that did not
// parse; that refusal is the one thing worth a status here.
func (m *Model) setTheme(idx int) tea.Cmd {
	if !m.applyTheme(idx) {
		return nil
	}
	err := config.Update(func(c *config.Config) error {
		c.Theme = m.theme().Key // only the theme: Update keeps every other setting as the file has it
		return nil
	})
	if err != nil {
		return m.setDanger("theme not saved — " + configErr(err))
	}
	return nil
}

func (m Model) Init() tea.Cmd {
	if m.startupWarning == "" {
		return pollCmd(m.settingsGen)
	}
	warn := m.startupWarning
	return tea.Batch(pollCmd(m.settingsGen), func() tea.Msg { return startupWarningMsg{warn} })
}
