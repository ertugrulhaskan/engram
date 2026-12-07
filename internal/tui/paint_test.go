package tui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/ertugrulhaskan/engram/internal/config"
	"github.com/ertugrulhaskan/engram/internal/memory"
	"github.com/ertugrulhaskan/engram/internal/team"
)

// TestFullFramePainted guards the paint pass end to end: at a normal size,
// every line of the composed frame carries a background (no cell shows the
// terminal's own color through), no line leaves a background open past its
// end, and every line is exactly the terminal width — in all three themes,
// which is the point of painting (Paperback must hold on a dark terminal and
// vice versa).
func TestFullFramePainted(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	mems := sampleMemories()
	// Give the first (selected) memory a sync state so the preview's sync strip
	// band is part of the painted frame in every theme.
	mems[0].Shared = memory.EngramMeta{ID: "m-paint", Scope: "team", Project: "global"}
	base := New(mems, samplePlans(), sampleDocs(), config.Config{})
	base.syncStates = map[string]team.SyncState{mems[0].Path: team.StateIncoming}
	base.rebuildRows()

	const w, h = 100, 30
	for themeKey := '1'; themeKey <= '3'; themeKey++ {
		var cur tea.Model = base
		cur, _ = cur.Update(tea.WindowSizeMsg{Width: w, Height: h})
		cur, _ = cur.Update(textKey(string(rune(themeKey))))
		name := cur.(Model).theme().Name

		for i, line := range strings.Split(cur.(Model).View().Content, "\n") {
			if lw := ansi.StringWidth(line); lw != w {
				t.Errorf("%s: line %d is %d cells wide, want %d", name, i, lw, w)
			}
			seen, open := scanBackground(line)
			if !seen {
				t.Errorf("%s: line %d carries no background — the paint pass must fill every cell", name, i)
			}
			if open {
				t.Errorf("%s: line %d ends with an open background — would bleed into the next row", name, i)
			}
		}
	}
}

// TestPaintLine pins the paint primitive: exact width, background on the
// padding, re-assertion after resets, and a clean degrade with no colour.
func TestPaintLine(t *testing.T) {
	bg := "#282a36"
	seq := bgSeq(bg)
	if want := "\x1b[" + colorParams(bg, true) + "m"; seq != want {
		t.Fatalf("bgSeq(%q) = %q, want %q", bg, seq, want)
	}

	// Pad path: short content gets bg-painted padding and ends closed.
	got := paintLine("hi", 6, bg)
	if lw := ansi.StringWidth(got); lw != 6 {
		t.Errorf("pad: width = %d, want 6", lw)
	}
	if !strings.HasPrefix(got, seq) {
		t.Errorf("pad: line does not open with the background: %q", got)
	}
	if seen, open := scanBackground(got); !seen || open {
		t.Errorf("pad: seen=%v open=%v, want painted and closed", seen, open)
	}

	// Reset re-assertion: a mid-line reset must not punch a hole.
	styled := "\x1b[38;2;200;10;10mred\x1b[0mrest"
	got = paintLine(styled, 10, bg)
	if !strings.Contains(got, "\x1b[0m"+seq) {
		t.Errorf("reset not followed by a bg re-assert: %q", got)
	}

	// Truncate path: overlong content is cut to width and closed.
	got = paintLine(strings.Repeat("x", 12), 5, bg)
	if lw := ansi.StringWidth(got); lw != 5 {
		t.Errorf("truncate: width = %d, want 5", lw)
	}
	if !strings.HasSuffix(got, ansi.ResetStyle) {
		t.Errorf("truncate: line does not end with a reset: %q", got)
	}

	// No colour: byte-clean output, still exact width.
	got = paintLine("hi", 6, "")
	if got != "hi    " {
		t.Errorf("no colour: got %q, want %q", got, "hi    ")
	}
}

// TestDimFrame pins the scrim: truecolor fg/bg params blend toward the theme
// surface by scrimAmount, bare resets gain the blended default foreground,
// and on a terminal that is not truecolor (or before Bubble Tea has said which
// it is) the frame passes through untouched.
func TestDimFrame(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := New(nil, nil, nil, config.Config{Theme: "midnight"})
	if in := "\x1b[38;2;255;255;255mtext\x1b[0m"; m.dimFrame(in) != in {
		t.Errorf("frame rewritten before any ColorProfileMsg: %q", m.dimFrame(in))
	}
	um, _ := m.Update(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	m = um.(Model)
	th := m.theme()
	baseR, baseG, baseB, _ := hexRGB(th.Bg)
	mix := func(a, b int) int { return int(float64(a)*(1-scrimAmount) + float64(b)*scrimAmount + 0.5) }

	in := "\x1b[38;2;255;255;255mtext\x1b[0mplain"
	got := m.dimFrame(in)
	wantFg := fmt.Sprintf("38;2;%d;%d;%d", mix(255, baseR), mix(255, baseG), mix(255, baseB))
	if !strings.Contains(got, wantFg) {
		t.Errorf("fg not blended toward Bg: got %q, want params %q", got, wantFg)
	}
	// The bare reset keeps resetting, then re-colors default text dimmed.
	if !strings.Contains(got, "\x1b[0;38;2;") {
		t.Errorf("reset did not gain a blended default fg: %q", got)
	}

	// Backgrounds blend too (toward the same surface).
	in = "\x1b[48;2;68;71;90m sel \x1b[0m"
	got = m.dimFrame(in)
	wantBg := fmt.Sprintf("48;2;%d;%d;%d", mix(68, baseR), mix(71, baseG), mix(90, baseB))
	if !strings.Contains(got, wantBg) {
		t.Errorf("bg not blended toward Bg: got %q, want params %q", got, wantBg)
	}

	// Non-truecolor: untouched.
	for _, p := range []colorprofile.Profile{colorprofile.ANSI256, colorprofile.ANSI, colorprofile.ASCII} {
		um, _ := m.Update(tea.ColorProfileMsg{Profile: p})
		if got := um.(Model).dimFrame(in); got != in {
			t.Errorf("%s frame was rewritten: %q", p, got)
		}
	}
}

// The palette formula behind the 256-colour scrim matches x/ansi's xterm table for
// every index from 16 up, and declines 0-15, the terminal's own palette.
func TestXterm256RGB(t *testing.T) {
	for n := 0; n <= 255; n++ {
		r, g, b, ok := xterm256RGB(n)
		if n < 16 {
			if ok {
				t.Errorf("index %d: got an RGB for a terminal-palette colour", n)
			}
			continue
		}
		wr, wg, wb, _ := ansi.IndexedColor(n).RGBA()
		if !ok || r != int(wr>>8) || g != int(wg>>8) || b != int(wb>>8) {
			t.Errorf("index %d: got %d,%d,%d (ok %v), want %d,%d,%d", n, r, g, b, ok, wr>>8, wg>>8, wb>>8)
		}
	}
}

// Glamour's styles colour the preview with 256-colour runs. On a truecolor
// terminal the scrim blends those too (from index 16 up), reads each colour run
// as one parameter so a 0 inside it is not a reset, and leaves indices 0-15 (the
// terminal's own palette, RGB unknown) as they are.
func TestDimFrame256Colour(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	um, _ := New(nil, nil, nil, config.Config{Theme: "paperback"}).Update(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	m := um.(Model)
	baseR, baseG, baseB, _ := hexRGB(m.theme().Bg)
	mix := func(a, b int) int { return int(float64(a)*(1-scrimAmount) + float64(b)*scrimAmount + 0.5) }
	// blended is the SGR parameter run a 256-colour index should become, from
	// x/ansi's own xterm table rather than the code under test.
	blended := func(kind string, n int) string {
		r, g, b, _ := ansi.IndexedColor(n).RGBA()
		return fmt.Sprintf("%s;2;%d;%d;%d", kind, mix(int(r>>8), baseR), mix(int(g>>8), baseG), mix(int(b>>8), baseB))
	}

	// A 256-colour fg and bg are blended and written back as truecolor.
	for _, c := range []struct {
		kind string
		n    int
	}{{"38", 117}, {"38", 234}, {"48", 254}, {"48", 63}} {
		in := fmt.Sprintf("\x1b[%s;5;%dmx", c.kind, c.n)
		if got, want := m.dimFrame(in), "\x1b["+blended(c.kind, c.n)+"mx"; got != want {
			t.Errorf("%s;5;%d: got %q, want %q", c.kind, c.n, got, want)
		}
	}
	// Combined with other parameters in one sequence.
	if got, want := m.dimFrame("\x1b[1;38;5;117;48;5;254mx"), "\x1b[1;"+blended("38", 117)+";"+blended("48", 254)+"mx"; got != want {
		t.Errorf("combined run: got %q, want %q", got, want)
	}

	// Index 0 (and any colour run holding a 0) is a colour, not a reset: no
	// blended default foreground is appended after it.
	for _, in := range []string{"\x1b[38;5;0mx", "\x1b[48;5;0mx", "\x1b[58;5;0mx", "\x1b[58;2;0;0;0mx", "\x1b[38;0;31mx", "\x1b[1;48;5mx"} {
		if got := m.dimFrame(in); got != in {
			t.Errorf("%q: got %q, want it unchanged (0 read as a reset?)", in, got)
		}
	}
	// A real reset still gains the blended default fg, and the 0 index after it does not.
	if got := m.dimFrame("\x1b[0;38;5;0mx"); strings.Count(got, ";38;2;") != 1 || !strings.HasSuffix(got, ";38;5;0mx") {
		t.Errorf("reset then index 0: got %q, want one blended default fg after the reset and 38;5;0 kept", got)
	}

	// Indices 0-15 are the terminal's palette: passed through undimmed.
	for n := 0; n < 16; n++ {
		for _, kind := range []string{"38", "48"} {
			in := fmt.Sprintf("\x1b[%s;5;%dmx", kind, n)
			if got := m.dimFrame(in); got != in {
				t.Errorf("%q: got %q, want it unchanged", in, got)
			}
		}
	}

	// Not truecolor: the frame passes through untouched, 256-colour runs included.
	in := "\x1b[38;5;117;48;5;254mx\x1b[0m"
	for _, p := range []colorprofile.Profile{colorprofile.ANSI256, colorprofile.ANSI, colorprofile.ASCII, colorprofile.NoTTY} {
		um, _ := m.Update(tea.ColorProfileMsg{Profile: p})
		if got := um.(Model).dimFrame(in); got != in {
			t.Errorf("%s: frame rewritten: %q", p, got)
		}
	}
}

// The scrim leaves indices 0-15 undimmed, because they are the terminal's own
// palette. That is only invisible while no theme colours the preview with one, so
// render every Markdown element and code in several languages with each shipped
// theme's real renderer and fail on a 0-15 index or a basic colour code (30-37,
// 40-47, 90-97, 100-107). A Glamour or Chroma bump that starts emitting one fails
// here, and dimFrame's handling of them is then a decision to make.
func TestGlamourStylesUseNoTerminalPaletteColours(t *testing.T) {
	md := "# H1\n## H2\n### H3\n#### H4\n##### H5\n###### H6\n\n" +
		"Text **bold** *em* ~~strike~~ `code` [link](https://e.io) <https://auto.io> ![img](x.png)\n\n" +
		"> quote *em* **b** `c` [l](https://x.io)\n>\n> > nested\n\n" +
		"- item\n  - nested\n- [x] task\n- [ ] open\n\n1. one\n2. two\n\n---\n\n" +
		"| a | b |\n|---|---|\n| 1 | 2 |\n\n" +
		"```go\npackage main\n\nimport \"fmt\"\n\n// comment\nfunc main() {\n\tx := 42 + 3.5\n\tfmt.Println(\"str\", x, true, nil)\n}\n```\n\n" +
		"```python\n@dec\nclass A(B):\n    def f(self, a=1):\n        return a * 2  # c\n```\n\n" +
		"```json\n{\"k\": [1, true, null, \"s\"]}\n```\n\n" +
		"```sh\nexport X=1 && echo \"$X\" | grep -v y > /dev/null\n```\n\n" +
		"```diff\n- old\n+ new\n```\n\n" +
		"```\nplain block\n```\n"
	sgr := regexp.MustCompile(`\x1b\[([0-9;]*)m`)
	for _, th := range themes {
		r, err := glamour.NewTermRenderer(rendererOptions(th, 80)...)
		if err != nil {
			t.Fatal(err)
		}
		out, err := r.Render(md)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range sgr.FindAllStringSubmatch(out, -1) {
			ps := strings.Split(m[1], ";")
			for i := 0; i < len(ps); i++ {
				p := ps[i]
				if p == "38" || p == "48" || p == "58" {
					if i+2 < len(ps) && ps[i+1] == "5" {
						if n, _ := strconv.Atoi(ps[i+2]); n < 16 {
							t.Errorf("%s: emits terminal-palette colour %s;5;%d", th.Name, p, n)
						}
						i += 2
					} else if i+4 < len(ps) && ps[i+1] == "2" {
						i += 4
					}
					continue
				}
				if n, err := strconv.Atoi(p); err == nil && (n >= 30 && n <= 37 || n >= 40 && n <= 47 || n >= 90 && n <= 97 || n >= 100 && n <= 107) {
					t.Errorf("%s: emits basic colour code %d", th.Name, n)
				}
			}
		}
	}
}
