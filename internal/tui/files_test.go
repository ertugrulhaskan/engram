package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ertugrulhaskan/engram/internal/config"
	"github.com/ertugrulhaskan/engram/internal/memory"
)

// Ctrl+P then "/files" + Enter switches to the read-only files source, and the
// selected row is an instruction/index doc (Kind "rules" or "index").
func TestPaletteFilesSwitch(t *testing.T) {
	got := toSource(t, "/files") // ready() seeds sampleDocs()
	if got.srcKind != srcFiles {
		t.Fatalf("srcKind=%v, want srcFiles", got.srcKind)
	}
	it, ok := got.selected()
	if !ok || (it.Kind != "rules" && it.Kind != "index") {
		t.Fatalf("selected is not a doc: %+v (ok=%v)", it, ok)
	}
}

// Launching @Claude from /files on the GLOBAL CLAUDE.md (which has no project of
// its own) must NOT borrow an unrelated project from the memory list: it launches
// in ~/.claude with an empty memDir/projDir.
func TestAssistantContextGlobalDoc(t *testing.T) {
	got := toSource(t, "/files") // memories present + sampleDocs (global CLAUDE.md first)
	it, ok := got.selected()
	if !ok || it.Title != "CLAUDE.md" || it.Context != "global" {
		t.Fatalf("expected the global CLAUDE.md selected, got %+v (ok=%v)", it, ok)
	}
	cwd, memDir, projDir, unresolved := got.assistantContext()
	if memDir != "" || projDir != "" || unresolved {
		t.Errorf("global doc: memDir=%q projDir=%q unresolved=%v, want empty/empty/false (must not borrow a project)", memDir, projDir, unresolved)
	}
	if cwd != claudeHome() {
		t.Errorf("global doc cwd=%q, want claudeHome %q", cwd, claudeHome())
	}
}

// In the files source, e, n and d are read-only: they surface a hint pointing
// at @Claude, never opening the editor, the new-memory input, or the
// delete-confirm modal.
func TestFilesReadOnly(t *testing.T) {
	for _, key := range []string{"e", "n", "d"} {
		m := toSource(t, "/files")
		var cmd tea.Cmd
		var tm tea.Model = m
		tm, cmd = tm.Update(textKey(key))
		got := tm.(Model)
		if got.mode != modeNormal {
			t.Errorf("key %q changed mode to %v in files source (should stay normal/read-only)", key, got.mode)
		}
		if got.status == "" {
			t.Errorf("key %q gave no read-only hint", key)
		}
		_ = cmd
	}
}

// TestDocBadgesNameTheProvider pins the /files badge rule: Claude's own rules
// read "rules", the memory index reads "index", and every other vendor's
// instruction file reads its provider name. Without this, adding a provider
// silently falls through to "rules" and a project group shows three
// indistinguishable rows.
func TestDocBadgesNameTheProvider(t *testing.T) {
	projDir := "/Users/me/code/app"
	docs := []memory.DocFile{
		{Title: "CLAUDE.md", Kind: memory.DocRules, Provider: memory.ProviderClaude, Scope: "app", ProjectDir: projDir},
		{Title: "AGENTS.md", Kind: memory.DocRules, Provider: memory.ProviderAgents, Scope: "app", ProjectDir: projDir},
		{Title: "GEMINI.md", Kind: memory.DocRules, Provider: memory.ProviderGemini, Scope: "app", ProjectDir: projDir},
		{Title: "copilot-instructions.md", Kind: memory.DocRules, Provider: memory.ProviderCopilot, Scope: "app", ProjectDir: projDir},
		{Title: "api.mdc", Kind: memory.DocRules, Provider: memory.ProviderCursor, Scope: "app", ProjectDir: projDir},
		{Title: "MEMORY.md", Kind: memory.DocIndex, Provider: memory.ProviderClaude, Scope: "app", ProjectDir: projDir},
	}
	m := New(nil, nil, docs, config.Config{})
	items := m.docItems()
	if len(items) != len(docs) {
		t.Fatalf("docItems returned %d items, want %d", len(items), len(docs))
	}

	want := []string{"rules", "agents", "gemini", "copilot", "cursor", "index"}
	for i, w := range want {
		if items[i].Badge != w {
			t.Errorf("%s badge = %q, want %q", docs[i].Title, items[i].Badge, w)
		}
	}

	// Badges must fit the column: the renderer caps it at badgeWidth and clips
	// anything longer, so a too-long provider name would be silently truncated.
	// Measured the way the renderer measures — display cells, not bytes.
	for _, it := range items {
		if w := ansi.StringWidth(it.Badge); w > badgeWidth {
			t.Errorf("badge %q is %d cells, over the %d-cell cap — it will be clipped", it.Badge, w, badgeWidth)
		}
	}

	// The non-Claude rules files share one colour (the label carries which
	// vendor); Claude's own rules and the index are each distinct from it.
	vendor := items[1].BadgeColor
	for _, i := range []int{2, 3, 4} {
		if items[i].BadgeColor != vendor {
			t.Errorf("%s badge colour = %q, want the shared vendor colour %q", docs[i].Title, items[i].BadgeColor, vendor)
		}
	}
	if items[0].BadgeColor == vendor {
		t.Errorf("CLAUDE.md badge colour matches the vendor colour %q — Claude's own rules must read differently", vendor)
	}
	if items[5].BadgeColor == vendor {
		t.Errorf("MEMORY.md badge colour matches the vendor colour %q — the index must read differently", vendor)
	}
}

// TestShortPathNoRepeatedProject covers the preview meta's location line. A file
// in the project ROOT has a parent dir whose base is the project name itself, so
// the generic "project/parent/file" shape doubled it — "acme/acme/AGENTS.md".
// That affected every project's own CLAUDE.md since the /files source shipped;
// it only became obvious once whole projects were listed from a scan root.
func TestShortPathNoRepeatedProject(t *testing.T) {
	cases := []struct {
		name string
		it   Item
		want string
	}{
		{"project-root rules file", Item{Path: "/code/acme/AGENTS.md", Context: "acme"}, "acme/AGENTS.md"},
		{"project-root CLAUDE.md", Item{Path: "/code/acme/CLAUDE.md", Context: "acme"}, "acme/CLAUDE.md"},
		{"nested keeps its parent", Item{Path: "/code/acme/.github/copilot-instructions.md", Context: "acme"}, "acme/.github/copilot-instructions.md"},
		{"memory keeps its parent", Item{Path: "/x/y/memory/thing.md", Context: "acme"}, "acme/memory/thing.md"},
		{"global doc", Item{Path: "/home/me/.claude/CLAUDE.md", Context: "global"}, "global/.claude/CLAUDE.md"},
		{"no context", Item{Path: "/code/acme/AGENTS.md"}, "AGENTS.md"},
		{"no path", Item{Context: "acme"}, ""},
	}
	for _, c := range cases {
		if got := shortPath(c.it); got != c.want {
			t.Errorf("%s: shortPath = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestFilesPreviewShowsRuleScope pins the preview meta for a rule-dir file: the
// scoping note from its frontmatter ("applies to …") renders in the line under
// the title. That line is the whole reason the frontmatter is split off the
// body — without it the one fact the file exists to state would be invisible.
func TestFilesPreviewShowsRuleScope(t *testing.T) {
	projDir := "/Users/me/code/app"
	docs := []memory.DocFile{
		{Path: projDir + "/.cursor/rules/api.mdc", Title: "api.mdc", Body: "Use named exports.\n",
			Detail: "applies to src/**/*.ts", Kind: memory.DocRules, Provider: memory.ProviderCursor,
			Scope: "app", ProjectName: "app", ProjectDir: projDir},
	}
	var tm tea.Model = New(nil, nil, docs, config.Config{})
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	tm = typeRunes(tm, "/files")
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	frame := ansi.Strip(tm.(Model).View().Content)
	if !strings.Contains(frame, "applies to src/**/*.ts") {
		t.Errorf("preview does not show the rule's scoping note:\n%s", frame)
	}
}

// A /files row is titled by its filename, so the file's own first heading is
// not a duplicate of anything on screen. The preview dropped it anyway, as it
// does for a memory (whose title IS that heading), and a CLAUDE.md that opens
// with "# Acme Billing Service" showed its name nowhere.
func TestFilesPreviewKeepsTheFilesOwnHeading(t *testing.T) {
	m := toSource(t, "/files")
	it, ok := m.selected()
	if !ok || it.Title != "CLAUDE.md" {
		t.Fatalf("expected the global CLAUDE.md selected, got %+v (ok=%v)", it, ok)
	}
	m.syncPreview()
	if got := ansi.Strip(m.viewport.View()); !strings.Contains(got, "global rules") {
		t.Errorf("the /files preview dropped the file's first heading:\n%q", got)
	}

	// A memory's first heading is its title, shown in the header above the
	// body, so there it still goes.
	mm := ready(t)
	mit, ok := mm.selected()
	if !ok || mit.Kind != "memory" {
		t.Fatalf("expected a memory selected, got %+v (ok=%v)", mit, ok)
	}
	mm.syncPreview()
	if got := ansi.Strip(mm.viewport.View()); strings.Contains(got, "# "+mit.Title) || strings.HasPrefix(strings.TrimSpace(got), mit.Title) {
		t.Errorf("the memory preview repeats its title as the first line:\n%q", got)
	}
}
