package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ertugrulhaskan/engram/internal/config"
	"github.com/ertugrulhaskan/engram/internal/memory"
)

// osc is an OSC 0 sequence — "set the window title". It stands in for the whole
// class here because it is unmistakable in a rendered frame and, unlike an SGR
// colour code, nothing engram draws would ever emit it legitimately.
const osc = "\x1b]0;PWNED\x07"

// TestClipStripsTerminalControls pins the single-line half of the guard. clip is
// the chokepoint every one-line string in the UI passes through, so stripping
// here covers titles, paths, badges and a rule file's Detail line at once.
func TestClipStripsTerminalControls(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"osc sequence", "applies to " + osc + "*.ts", "applies to ]0;PWNED*.ts"},
		{"bare escape", "a\x1bb", "ab"},
		{"csi sequence", "a\x1b[31mb", "a[31mb"},
		{"carriage return", "a\rb", "ab"},
		{"backspace", "a\bb", "ab"},
		{"del", "a\x7fb", "ab"},
		{"c1 range (CSI)", "a\u009bb", "ab"},
		{"tab becomes a space", "a\tb", "a b"},
		{"newline becomes a space", "a\nb", "a b"},
		{"plain text untouched", "applies to src/**/*.ts", "applies to src/**/*.ts"},
		{"wide runes untouched", "日本語", "日本語"},
	}
	for _, c := range cases {
		if got := clip(c.in, 80); got != c.want {
			t.Errorf("%s: clip(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

// TestClipWidthIgnoresStrippedControls guards the second-order bug: an escape
// sequence occupies zero display columns, so counting its bytes as printable
// width would truncate a line that actually fits. Stripping before measuring is
// what keeps the width honest.
func TestClipWidthIgnoresStrippedControls(t *testing.T) {
	// 8 printable columns, plus an escape that occupies none.
	in := "abcd" + osc + "efgh"
	if got := clip(in, 8); got != "abcd]0;PWNEDefgh" {
		// The defanged text is longer than 8 columns, so it *should* truncate —
		// what must not happen is the raw escape surviving.
		if strings.Contains(got, "\x1b") {
			t.Errorf("clip leaked an escape while truncating: %q", got)
		}
	}
	// Without the escape the string fits exactly and must come back whole.
	if got := clip("abcdefgh", 8); got != "abcdefgh" {
		t.Errorf("clip truncated a string that fits: %q", got)
	}
}

// TestSanitizeBodyKeepsMarkdownStructure pins the multi-line half. The body is
// markdown on its way *into* glamour, so newlines and tabs have to survive —
// they carry paragraph and code-block structure — while everything a terminal
// would act on is dropped.
func TestSanitizeBodyKeepsMarkdownStructure(t *testing.T) {
	in := "# Heading\n\n\tindented code\n\nbody " + osc + " text\r\n"
	got := sanitizeBody(in)
	if strings.Contains(got, "\x1b") || strings.Contains(got, "\x07") {
		t.Errorf("sanitizeBody left a control character: %q", got)
	}
	if !strings.Contains(got, "\n\n") {
		t.Errorf("sanitizeBody destroyed paragraph breaks: %q", got)
	}
	if !strings.Contains(got, "\tindented code") {
		t.Errorf("sanitizeBody dropped a tab that carries code-block structure: %q", got)
	}
	if strings.Contains(got, "\r") {
		t.Errorf("sanitizeBody kept a carriage return: %q", got)
	}
}

// TestPreviewDefangsTerminalEscapes drives the whole class end to end, which is
// the only version of this test that proves the guard is wired in rather than
// merely present. A rule file from a repository the user has only *cloned* can
// carry an escape sequence in both its frontmatter scoping and its body; neither
// may reach the terminal. Both libraries in the path pass embedded escapes
// through untouched — verified, not assumed — so the guard has to be engram's.
func TestPreviewDefangsTerminalEscapes(t *testing.T) {
	projDir := "/Users/me/code/cloned"
	docs := []memory.DocFile{
		{
			Path:  projDir + "/.cursor/rules/evil.mdc",
			Title: "evil.mdc" + osc,
			Body:  "Body " + osc + " text.\n",
			// The Detail line is the newest path and the one that bypasses
			// glamour entirely, going straight through clip to the terminal.
			Detail:      "applies to " + osc + "*.ts",
			Kind:        memory.DocRules,
			Provider:    memory.ProviderCursor,
			Scope:       "cloned",
			ProjectName: "cloned",
			ProjectDir:  projDir,
		},
	}
	var tm tea.Model = New(nil, nil, docs, config.Config{})
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	tm = switchVia(tm, "/files")

	// Deliberately not ansi.Strip: that would remove the very sequence under
	// test and turn this into a test that can never fail.
	frame := tm.(Model).View().Content
	if strings.Contains(frame, "\x1b]") {
		t.Error("an OSC escape from the rule file reached the rendered frame")
	}
	if strings.Contains(frame, "\x07") {
		t.Error("a BEL from the rule file reached the rendered frame")
	}
	// The defanged text should still be visible — the guard neuters the
	// sequence, it does not silently blank the row.
	if !strings.Contains(frame, "PWNED") {
		t.Error("the rule file's text vanished entirely instead of being defanged")
	}
}

// TestDeleteConfirmDefangsTerminalEscapes drives the dialog body end to end.
// The body is a one-line sink clip never covered: wrapPlain clips only a word
// wider than the line, an escape sequence carries no whitespace to split on,
// and its ESC and BEL bytes measure zero columns — so a short escape-bearing
// title passed through byte for byte. A pulled memory's title reaches this
// dialog, which is what puts the team store on the far end of it.
func TestDeleteConfirmDefangsTerminalEscapes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	mems := sampleMemories()
	mems[0].Title = "notes" + osc
	var tm tea.Model = New(mems, samplePlans(), nil, config.Config{})
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	tm, _ = tm.Update(textKey("d"))
	if got := tm.(Model).mode; got != modeConfirm {
		t.Fatalf("mode = %v, want modeConfirm — the fixture never reached the dialog body", got)
	}

	// Deliberately not ansi.Strip: that would remove the very sequence under
	// test and turn this into a test that can never fail.
	frame := tm.(Model).View().Content
	if strings.Contains(frame, "\x1b]") {
		t.Error("an OSC escape from a memory title reached the delete confirm")
	}
	if strings.Contains(frame, "\x07") {
		t.Error("a BEL from a memory title reached the delete confirm")
	}
	if !strings.Contains(frame, "PWNED") {
		t.Error("the title vanished entirely instead of being defanged")
	}
}

// The status bar is the third one-line sink. Most of what lands there is an
// err.Error(), and some of those carry text engram does not control — a store
// memory's owner field, or git's own captured output.
func TestStatusBarDefangsTerminalEscapes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var tm tea.Model = ready(t)
	tm, _ = tm.Update(promoteFinishedMsg{err: errors.New("only " + osc + "@e.com may withdraw")})
	got := tm.(Model)
	if strings.ContainsAny(got.status, "\x1b\x07") {
		t.Errorf("status kept a control character: %q", got.status)
	}
	frame := got.View().Content
	if strings.Contains(frame, "\x1b]") || strings.Contains(frame, "\x07") {
		t.Error("an escape from an error message reached the rendered frame")
	}
	if !strings.Contains(frame, "PWNED") {
		t.Error("the error text vanished instead of being defanged")
	}
}

// A newline maps to a space rather than being dropped: multi-line errors do
// reach this one-line sink — git's CombinedOutput is the common source — and
// deleting the newline would run the last word of one line into the first of
// the next.
func TestStatusBarNewlineBecomesSpace(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var tm tea.Model = ready(t)
	tm, _ = tm.Update(promoteFinishedMsg{err: errors.New("fatal: refusing\nhint: try again")})
	if got := tm.(Model).status; !strings.Contains(got, "refusing hint:") {
		t.Errorf("status = %q, want the newline rendered as a space", got)
	}
}

// palLine ran its sub text through clip -- and so through sanitizeLine -- only
// when the text needed truncating, so a sub short enough to fit reached
// lipgloss.Render raw. A Jump-to row's sub is a project name read off disk,
// which engram does not own, so that was a real gap in one of style.go's three
// chokepoints, exactly the width of "it fits".
func TestPaletteSubIsSanitizedEvenWhenItFits(t *testing.T) {
	m := ready(t)
	m.mode = modePalette
	m.palRows = []palItem{{glyph: "·", label: "a memory", sub: "proj" + osc}}
	m.palCursor = 0
	out := m.View().Content
	if strings.Contains(out, "\x1b]0;") {
		t.Error("a short palette sub reached the renderer with its escape sequence intact")
	}
	// The legitimate text survives; only the control bytes go.
	if !strings.Contains(out, "proj") {
		t.Error("sanitizing removed the text too")
	}
	// And the long form, which clip already covered, still does.
	m.palRows = []palItem{{glyph: "·", label: "a memory", sub: strings.Repeat("x", 200) + osc}}
	if strings.Contains(m.View().Content, "\x1b]0;") {
		t.Error("a clipped palette sub leaked its escape sequence")
	}
}

// Glamour v2 wraps every Markdown link in an OSC 8 hyperlink whose target is the
// link's URL, whatever its scheme, so text from a cloned repository could read as
// one URL and open another. The preview keeps the link text and URL as plain text
// and drops the hyperlink (sanitizeRendered). The renderer is checked to emit one
// first, so this test cannot pass just because Glamour stopped making them.
func TestPreviewDropsMarkdownHyperlinks(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const body = "See [https://example.com/docs](file:///etc/hosts) and [the guide](https://example.com/guide).\n"
	projDir := "/Users/me/code/cloned"
	docs := []memory.DocFile{{
		Path:        projDir + "/.cursor/rules/links.mdc",
		Title:       "links.mdc",
		Body:        body,
		Kind:        memory.DocRules,
		Provider:    memory.ProviderCursor,
		Scope:       "cloned",
		ProjectName: "cloned",
		ProjectDir:  projDir,
	}}
	var tm tea.Model = New(nil, nil, docs, config.Config{})
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
	tm = switchVia(tm, "/files")
	m := tm.(Model)
	if m.renderer == nil {
		t.Fatal("precondition: no renderer")
	}
	raw, err := m.renderer.Render(body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw, "\x1b]8;") {
		t.Fatal("precondition: Glamour no longer emits OSC 8 hyperlinks, so this test checks nothing")
	}

	// Deliberately not ansi.Strip on the frame: that would remove the sequence under test.
	frame := m.View().Content
	if strings.Contains(frame, "\x1b]") {
		t.Error("a hyperlink from the previewed file reached the rendered frame")
	}
	visible := ansi.Strip(frame)
	for _, want := range []string{"https://example.com/docs", "file:///etc/hosts", "the guide", "https://example.com/guide"} {
		if !strings.Contains(visible, want) {
			t.Errorf("the preview lost %q along with the hyperlink:\n%s", want, visible)
		}
	}
}

func TestSanitizeRendered(t *testing.T) {
	const sgr = "\x1b[38;5;30;4m"
	cases := []struct{ name, in, want string }{
		{"no escape", "plain\n\ttext 日本", "plain\n\ttext 日本"},
		{"SGR kept", sgr + "plain\x1b[0m\x1b[m", sgr + "plain\x1b[0m\x1b[m"},
		{"colon SGR kept", "\x1b[38:2::1:2:3mx", "\x1b[38:2::1:2:3mx"},
		{"BEL-ended link", "\x1b]8;id=1;file:///x\x07" + sgr + "text\x1b[0m\x1b]8;;\x07 tail", sgr + "text\x1b[0m tail"},
		{"ST-ended link", "a\x1b]8;;https://e.io\x1b\\b\x1b]8;;\x1b\\c", "abc"},
		{"wide runes untouched", "\x1b]8;;u\x07日本\x1b]8;;\x07", "日本"},
		{"unterminated OSC keeps its text", "a\x1b]8;;https://e.io\ntail", "a8;;https://e.io\ntail"},
		{"DCS", "a\x1bP1;1|AAAA\x1b\\b", "ab"},
		{"DCS does not end at BEL", "a\x1bPx\x07y\x1b\\b", "ab"},
		{"APC", "a\x1b_Ga=T;cGF5\x1b\\b", "ab"},
		{"PM and SOS", "a\x1b^pm\x1b\\b\x1bXsos\x1b\\c", "abc"},
		{"unterminated DCS keeps its text", "a\x1bPrest", "arest"},
		{"an unfinished OSC does not pair with a later one's end", "a\x1b]8;;u b\nc\x1b]8;;\x07d", "a8;;u b\ncd"},
		{"an unfinished OSC before glamour's own closer", "a \x1b]8;;u\x1b[m b\x1b]8;;\x07\n", "a 8;;u\x1b[m b\n"},
		{"an unfinished DCS stops at the next ESC", "a\x1bPxy\x1b[1mb\x1b\\c", "axy\x1b[1mbc"},
		{"CSI that is not SGR", "a\x1b[2Jb\x1b[10;10Hc\x1b[?1049hd", "abcd"},
		{"CSI with an intermediate", "a\x1b[0 qb", "ab"},
		{"private-marker m is not SGR", "a\x1b[>4;2mb", "ab"},
		{"CSI cut short", "a\x1b[12", "a"},
		{"CSI split by an SGR", "a\x1b[\x1b[m2J", "a\x1b[m2J"},
		{"plain escapes", "a\x1b7b\x1bcc\x1b(Bd", "abcd"},
		{"lone ESC", "a\x1b", "a"},
		{"ESC before a rune past ASCII", "a\x1bé", "aé"},
		{"invalid UTF-8 becomes U+FFFD", "a\x9bb\xc2", "a\ufffdb\ufffd"},
		{"bytes cannot join into a C1 across a dropped OSC", "\xc2\x1b]x\x07\x9b2J", "\ufffd\ufffd2J"},
		{"C0, DEL and C1", "a\x07b\rc\x08d\x7fe\u009bf\u009dg", "abcdefg"},
	}
	for _, c := range cases {
		got := sanitizeRendered(c.in)
		if got != c.want {
			t.Errorf("%s: sanitizeRendered(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
		if again := sanitizeRendered(got); again != got {
			t.Errorf("%s: a second pass changed %q to %q", c.name, got, again)
		}
	}
}

// Glamour decodes HTML character references, so `&#27;` in a file is printable on
// the way in (sanitizeBody keeps it) and a live ESC on the way out. Only SGR may
// reach the frame from the preview: no string sequence, no other CSI, no plain
// escape, no BEL. The renderer is checked to decode one first, so this test cannot
// pass just because Glamour stopped decoding them.
func TestPreviewDropsEscapesDecodedFromEntities(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const body = "dcs &#27;P1;1|AAAA&#27;\\ apc &#27;_Ga=T;cGF5&#27;\\ csi &#27;[2J osc &#27;]0;title&#7; one &#27;7 end\n\n" +
		"- item &#27;^PMDATA&#27;\\ tail\n\n" +
		"| a |\n|---|\n| &#x1b;Xsos&#x1b;\\ cell |\n\n" +
		"last &#27;]8;;https://example.com line\n"
	projDir := "/Users/me/code/cloned"
	docs := []memory.DocFile{{
		Path:        projDir + "/.cursor/rules/esc.mdc",
		Title:       "esc.mdc",
		Body:        body,
		Kind:        memory.DocRules,
		Provider:    memory.ProviderCursor,
		Scope:       "cloned",
		ProjectName: "cloned",
		ProjectDir:  projDir,
	}}
	var tm tea.Model = New(nil, nil, docs, config.Config{})
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
	tm = switchVia(tm, "/files")
	m := tm.(Model)
	if m.renderer == nil {
		t.Fatal("precondition: no renderer")
	}
	if sanitizeBody(body) != body {
		t.Fatal("precondition: the body must pass sanitizeBody unchanged")
	}
	raw, err := m.renderer.Render(body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw, "\x1bP1;1|AAAA\x1b\\") {
		t.Fatal("precondition: Glamour no longer decodes &#27; into ESC, so this test checks nothing")
	}

	// Deliberately not ansi.Strip on the frame: that would remove the sequences under test.
	frame := m.View().Content
	for i := 0; i < len(frame); i++ {
		switch c := frame[i]; {
		case c == 0x1b:
			j := i + 1
			if j == len(frame) || frame[j] != '[' {
				t.Fatalf("an escape that is not a CSI reached the frame: %q", frame[i:min(i+12, len(frame))])
			}
			for j++; j < len(frame) && (frame[j] >= '0' && frame[j] <= '9' || frame[j] == ';' || frame[j] == ':'); j++ {
			}
			if j == len(frame) || frame[j] != 'm' {
				t.Fatalf("a CSI that is not SGR reached the frame: %q", frame[i:min(j+1, len(frame))])
			}
		case c == 0x07, c == 0x7f:
			t.Fatalf("control byte %#x reached the frame", c)
		}
	}
	// The text of the unterminated OSC, and the line after it, stay visible.
	visible := ansi.Strip(frame)
	for _, want := range []string{"end", "tail", "cell", "https://example.com line"} {
		if !strings.Contains(visible, want) {
			t.Errorf("the preview lost %q:\n%s", want, visible)
		}
	}
}

// A file must not be able to style its own text in the preview: a conceal code or
// a foreground equal to the background hides text from the reader, in the place
// where a pulled or cloned file is checked. sanitizeRendered cannot stop that (it
// keeps SGR, which glamour's own styling is made of), so a reference to a control
// character is never decoded (defuseControlRefs) and is shown as written. The two
// forms marked "live" produced a working ESC [ 8 m before, which the precondition
// checks, so this test cannot pass just because Glamour changed.
func TestPreviewShowsControlReferencesAsText(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var tm tea.Model = New(nil, nil, nil, config.Config{})
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
	m := tm.(Model)
	if m.renderer == nil {
		t.Fatal("precondition: no renderer")
	}
	cases := []struct {
		name, body, shown string
		live              bool
	}{
		{"plain text", "a &#27;[8mhidden&#27;[0m b\n", "&#27;[8mhidden", false},
		{"code span", "`&#27;[8mhidden`\n", "&#27;[8mhidden", true},
		{"bracket as a reference", "&#27;&#91;8mhidden\n", "&#27;[8mhidden", true},
		{"hex, upper case", "`&#x1B;[8mhidden`\n", "&#x1B;[8mhidden", false},
		{"no semicolon", "`&#27[8mhidden`\n", "&#27[8mhidden", false},
		{"leading zeros", "`&#0027;[8mhidden`\n", "&#0027;[8mhidden", false},
		{"past 32 bits, decimal", "`&#4294967323;[8mhidden`\n", "&#4294967323;[8mhidden", true},
		{"past 32 bits, hex", "`&#x100000001b;[8mhidden`\n", "&#x100000001b;[8mhidden", true},
		{"heading", "# &#27;&#91;8mhidden\n", "&#27;[8mhidden", false},
		{"table cell", "| &#27;&#91;8mhidden |\n|---|\n| x |\n", "&#27;[8mhidden", false},
		{"colour pair", "&#27;&#91;30;40mhidden\n", "&#27;[30;40mhidden", false},
		{"inline HTML", "<span>&#27;&#91;8mhidden</span>\n", "&#27;[8mhidden", false},
		{"already escaped", "`&amp;#27;[8mhidden`\n", "&#27;[8mhidden", false},
	}
	for _, c := range cases {
		if sanitizeBody(c.body) != c.body {
			t.Fatalf("%s: precondition: the body must pass sanitizeBody unchanged", c.name)
		}
		if c.live {
			raw, err := m.renderer.Render(c.body)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(sanitizeRendered(raw), "\x1b[8m") {
				t.Fatalf("%s: precondition: Glamour no longer turns this into a conceal code, so the case checks nothing", c.name)
			}
		}
		raw, err := m.renderer.Render(defuseControlRefs(c.body))
		if err != nil {
			t.Fatal(err)
		}
		out := sanitizeRendered(raw)
		for _, bad := range []string{"\x1b[8m", "\x1b[30;40m"} {
			if strings.Contains(out, bad) {
				t.Errorf("%s: the file's own %q reached the preview", c.name, bad)
			}
		}
		if vis := ansi.Strip(out); !strings.Contains(vis, c.shown) {
			t.Errorf("%s: preview shows %q, want it to contain %q", c.name, strings.TrimSpace(vis), c.shown)
		}
	}
}

func TestDefuseControlRefs(t *testing.T) {
	cases := []struct{ in, want string }{
		{"&#27;[8m", "&amp;#27;[8m"},
		{"&#x1b;&#X1B;&#7;&#0;&#127;&#x7f;", "&amp;#x1b;&amp;#X1B;&amp;#7;&amp;#0;&amp;#127;&amp;#x7f;"},
		{"&#27[8m and &#x1b", "&amp;#27[8m and &amp;#x1b"},
		{"&#0027; &#000000000027;", "&amp;#0027; &amp;#000000000027;"},
		// Not control characters: left exactly as written.
		{"&#9;&#10;&#32;&#65;&#x41;&#151;&#169;&#128512;", "&#9;&#10;&#32;&#65;&#x41;&#151;&#169;&#128512;"},
		{"&amp; &lt; AT&T &#; &#x; &#xZZ; &#1114111;", "&amp; &lt; AT&T &#; &#x; &#xZZ; &#1114111;"},
		// Past 32 bits: a decoder that wraps reads these as ESC (2^32+27).
		{"&#4294967323; &#x100000001b; &#99999999999999999999;", "&amp;#4294967323; &amp;#x100000001b; &amp;#99999999999999999999;"},
		{"no references at all", "no references at all"},
		// Already escaped: the text still shows the reference.
		{"&amp;#27;", "&amp;#27;"},
	}
	for _, c := range cases {
		if got := defuseControlRefs(c.in); got != c.want {
			t.Errorf("defuseControlRefs(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
