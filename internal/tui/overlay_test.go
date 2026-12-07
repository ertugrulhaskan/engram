package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// styled returns a string with SGR escapes around `text`, padded with plain
// spaces to a known visible width — exercises cutLeft's CSI handling.
func styled(text string, width int) string {
	s := "\x1b[1;38;2;10;20;30;48;2;40;50;60m" + text + "\x1b[0m"
	if pad := width - len(text); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}

// cutLeft must drop exactly cutWidth visible cells regardless of embedded SGR
// sequences. Regression: the CSI introducer '[' was once treated as a terminator,
// so the numeric SGR parameters were counted as visible width.
func TestCutLeftWidth(t *testing.T) {
	line := styled("HELLO", 20) // 5 visible + 15 spaces = width 20
	for _, cut := range []int{0, 3, 5, 8, 20, 25} {
		want := 20 - cut
		if want < 0 {
			want = 0
		}
		if got := lipgloss.Width(cutLeft(line, cut)); got != want {
			t.Errorf("cutLeft(_, %d) width = %d, want %d", cut, got, want)
		}
	}
}

// Glamour v2 draws a Markdown link as an OSC 8 hyperlink (ESC ] 8 ; params ; URI,
// ended by BEL or ESC \). The preview strips them (sanitizeRendered), but if a frame
// holds one, a dialog's right edge can cut a line inside it. cutLeft must skip the whole sequence (it is not visible text: its ']' is not a
// CSI terminator, which counted the URI as cells and printed it in the frame), and
// re-open a link that is still open at the cut, as it re-emits the active SGR run, so
// the rest of the link text stays a link. A link closed before the cut is not
// re-opened.
func TestCutLeftKeepsHyperlinks(t *testing.T) {
	open := "\x1b]8;id=1;https://example.com/docs\x07"
	openST := "\x1b]8;id=1;https://example.com/docs\x1b\\"
	closeLink := "\x1b]8;;\x07"
	for _, o := range []string{open, openST} {
		line := "ab " + o + "\x1b[1mlink text\x1b[m" + closeLink + " tail" // 17 cells
		for cut := 0; cut <= 17; cut++ {
			got := cutLeft(line, cut)
			if w := ansi.StringWidth(got); w != 17-cut {
				t.Errorf("cutLeft(_, %d) width = %d, want %d: %q", cut, w, 17-cut, got)
			}
			if vis := ansi.Strip(got); strings.Contains(vis, "example.com") || strings.Contains(vis, "8;") {
				t.Errorf("cutLeft(_, %d) shows the hyperlink's own bytes: %q", cut, vis)
			}
			inLink := cut >= 3 && cut < 12 // the first kept cell is in "link text"
			if reopened := strings.HasPrefix(got, o); inLink != reopened {
				t.Errorf("cutLeft(_, %d) re-opened the link = %v, want %v: %q", cut, reopened, inLink, got)
			}
		}
	}
	// The left half of the splice (ansi.Truncate) closes a link it cuts through, so
	// the box never sits inside a link.
	line := "ab " + open + "link text" + closeLink + " tail"
	if left := ansi.Truncate(line, 6, ""); !strings.HasSuffix(left, closeLink) {
		t.Errorf("ansi.Truncate left the link open: %q", left)
	}
}

// The other string sequences (DCS, SOS, PM, APC; a Kitty image is an APC) are read
// like an OSC, but end at ESC \ only (a BEL inside one is part of it, as x/ansi reads
// it): their payload is never counted as cells or printed, before or after the cut.
// Before, any ESC other than ESC [ or ESC ] ended after one byte, and the payload
// counted as text.
func TestCutLeftSkipsStringSequences(t *testing.T) {
	for _, intro := range []string{"P", "X", "^", "_"} {
		for _, payload := range []string{"Gf=100,a=T;cGF5bG9hZA==", "Gf=100\x07a=T;cGF5bG9hZA=="} {
			seq := "\x1b" + intro + payload + "\x1b\\"
			line := "ab" + seq + "cd" + seq + "ef" // 6 cells
			for cut := 0; cut <= 6; cut++ {
				got := cutLeft(line, cut)
				if w := ansi.StringWidth(got); w != 6-cut {
					t.Errorf("ESC %s: cutLeft(_, %d) width = %d, want %d: %q", intro, cut, w, 6-cut, got)
				}
				if vis := ansi.Strip(got); strings.Contains(vis, "cGF5") || strings.Contains(vis, "Gf=") {
					t.Errorf("ESC %s: cutLeft(_, %d) shows the sequence's payload: %q", intro, cut, vis)
				}
			}
		}
	}
}

// A plain escape is ESC, any intermediates (0x20–0x2f) and one final byte
// (0x30–0x7e), as x/ansi reads it. Nothing engram renders emits one, but a stray
// ESC must not make cutLeft disagree with ansi.StringWidth, which measures the
// splice's left half: a rune past ASCII after ESC still takes its cells, the
// intermediates and the final take none, and a second ESC starts over.
// Before, ESC swallowed whatever single rune came next.
func TestCutLeftPlainEscapes(t *testing.T) {
	for _, line := range []string{
		"ab\x1bécd",       // ESC, then a 1-cell rune past ASCII
		"ab\x1b世cd",       // ESC, then a 2-cell rune
		"ab\x1b(Bcd",      // ESC ( B: one intermediate, one final
		"ab\x1b cd",       // ESC SP c: the space is an intermediate, c the final
		"ab\x1b\x1b[1mcd", // ESC, then a whole CSI
		"ab\x1b7cd",       // ESC 7: a two-character escape
		"ab\x1b",          // ESC at the end of the line
		"ab\x1b[\x1b[mcd", // an ESC inside an unfinished CSI starts a new one
		"ab\x1b[1\x1b[2mcd",
		"ab\x1b(\x1b[1mcd", // and inside an unfinished plain escape
	} {
		full := ansi.StringWidth(line)
		for cut := 0; cut <= full; cut++ {
			got := cutLeft(line, cut)
			if w := ansi.StringWidth(got); w != full-cut {
				t.Errorf("cutLeft(%q, %d) width = %d, want %d: %q", line, cut, w, full-cut, got)
			}
		}
	}
	if got := cutLeft("ab\x1b\x1b[1mcd", 3); got != "\x1b[1md" {
		t.Errorf("cutLeft lost the SGR after a stray ESC: %q", got)
	}
	// An escape cut short is not printed: a terminal handed the bare ESC would take
	// the next rune as its final byte, and draw one cluster fewer than was counted.
	for in, want := range map[string]string{
		"abcd\x1bécd":      "bcdécd",
		"abcd\x1b(écd":     "bcdécd",
		"abcd\x1b\x1b7cd":  "bcd\x1b7cd",
		"abcd\x1b[\x1b7cd": "bcd\x1b7cd",
	} {
		if got := cutLeft(in, 1); got != want {
			t.Errorf("cutLeft(%q, 1) = %q, want %q", in, got, want)
		}
	}
}

// clusterParts reports whether out holds cluster whole, and whether it holds any
// rune of it outside a whole copy (half a cluster).
func clusterParts(out, cluster string) (whole, part bool) {
	whole = strings.Contains(out, cluster)
	rest := strings.ReplaceAll(out, cluster, "")
	for _, r := range cluster {
		if strings.ContainsRune(rest, r) {
			part = true
		}
	}
	return whole, part
}

// A ZWJ emoji sequence and an emoji with VS16 are one grapheme cluster of 2 cells
// to x/ansi, which measures the rest of the frame (ansi.Truncate, the splice's left
// half, and ansi.StringWidth), but their runes sum to more (6 for the family) or
// less (1 for the heart). cutLeft measures clusters the same way: cut on every
// column, the result is the line's width minus the cut, the cluster is kept whole
// when it is after the cut, dropped when before, and a cluster the cut goes through
// becomes one space for its kept cell, never part of its runes.
func TestCutLeftMeasuresGraphemeClusters(t *testing.T) {
	for _, c := range []struct{ name, cluster string }{
		{"ZWJ family", "\U0001F468\u200D\U0001F469\u200D\U0001F467"},
		{"VS16 heart", "\u2764\uFE0F"},
	} {
		if w := ansi.StringWidth(c.cluster); w != 2 {
			t.Fatalf("%s: x/ansi measures it %d cells, the test assumes 2", c.name, w)
		}
		for _, line := range []string{
			"ab" + c.cluster + "cd",                          // plain: cluster on cells 2-3
			"ab\x1b[1;38;2;1;2;3m" + c.cluster + "\x1b[0mcd", // styled around it
		} {
			for cut := 0; cut <= 6; cut++ {
				got := cutLeft(line, cut)
				if w := ansi.StringWidth(got); w != 6-cut {
					t.Errorf("%s: cutLeft(%q, %d) width = %d, want %d: %q", c.name, line, cut, w, 6-cut, got)
				}
				whole, part := clusterParts(got, c.cluster)
				if part {
					t.Errorf("%s: cutLeft(_, %d) printed part of the cluster: %q", c.name, cut, got)
				}
				switch {
				case cut <= 2 && !whole:
					t.Errorf("%s: cutLeft(_, %d) lost the cluster after the cut: %q", c.name, cut, got)
				case cut >= 3 && whole:
					t.Errorf("%s: cutLeft(_, %d) kept a cluster that starts before the cut: %q", c.name, cut, got)
				}
				if cut == 3 && !strings.HasPrefix(ansi.Strip(got), " cd") {
					t.Errorf("%s: cutLeft(_, 3) = %q, want the straddled cell as a space, then cd", c.name, ansi.Strip(got))
				}
			}
		}
	}
}

// A byte that is not valid UTF-8 counts no cells, as ansi.StringWidth counts it,
// so the cut stays on the same ruler as the rest of the frame.
func TestCutLeftInvalidUTF8(t *testing.T) {
	line := "ab\xffcd"
	full := ansi.StringWidth(line)
	for cut := 0; cut <= full; cut++ {
		if w := ansi.StringWidth(cutLeft(line, cut)); w != full-cut {
			t.Errorf("cutLeft(%q, %d) width = %d, want %d", line, cut, w, full-cut)
		}
	}
}

// The same clusters under a dialog: every composited row stays exactly the
// background's width whichever column the box's right edge falls on, and no
// row holds half a cluster.
func TestPlaceOverlayKeepsWidthOverGraphemeClusters(t *testing.T) {
	for _, cluster := range []string{"\U0001F468\u200D\U0001F469\u200D\U0001F467", "\u2764\uFE0F"} {
		bg := "\x1b[38;2;9;9;9m" + strings.Repeat("x", 8) + cluster + strings.Repeat("y", 10) + "\x1b[0m" // 20 cells
		for x := 0; x <= 12; x++ {
			row := placeOverlay(x, 0, "BOX", bg)
			if w := ansi.StringWidth(row); w != 20 {
				t.Errorf("box at %d: row width = %d, want 20: %q", x, w, row)
			}
			if _, part := clusterParts(row, cluster); part {
				t.Errorf("box at %d: row holds part of %q: %q", x, cluster, row)
			}
		}
	}
}

// placeOverlay must keep every composited row exactly the background width, even
// when the background lines are heavily styled.
func TestPlaceOverlayUniformWidth(t *testing.T) {
	bg := strings.Join([]string{styled("alpha", 30), styled("beta", 30), styled("gamma", 30)}, "\n")
	fg := "BOXXX\nBOXXX"
	out := placeOverlay(10, 0, fg, bg)
	for i, ln := range strings.Split(out, "\n") {
		if w := lipgloss.Width(ln); w != 30 {
			t.Errorf("overlaid line %d width = %d, want 30", i, w)
		}
	}
}

// widthInvariant fails if any rendered line is wider than w.
func widthInvariant(t *testing.T, out string, w int) {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		if got := lipgloss.Width(line); got > w {
			t.Errorf("line wider than %d (=%d): %q", w, got, line)
		}
	}
}

// The palette floats over the panes: the box is drawn while a known list item is
// still visible behind it, and nothing overflows the terminal width.
func TestPaletteFloatsOverPanes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var m tea.Model = ready(t)
	m, _ = m.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	out := m.(Model).View().Content

	// Stripped: the frame always carries colour under Lip Gloss v2, and the
	// input's cursor cell styles the placeholder's first letter on its own.
	if !strings.Contains(ansi.Strip(out), "type to jump or run") {
		t.Error("palette search header not rendered")
	}
	if !strings.Contains(out, palSecJump) {
		t.Error("palette section headers not rendered")
	}
	// The box is top-anchored and centered, so it covers the right of the early
	// list rows; their left edge must still show through (proving a float, not a
	// pane replacement, which would drop the list entirely). The "webapp" group
	// header sits left of the box and survives.
	if !strings.Contains(out, "webapp") {
		t.Error("list content not visible behind the floating palette")
	}
	widthInvariant(t, out, 100)
}

// The delete confirm floats the same way: the highlighted target row shows over
// the still-visible list/preview, and nothing overflows the width.
func TestConfirmFloatsOverPanes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var m tea.Model = ready(t)
	m, _ = m.Update(textKey("d"))
	if m.(Model).mode != modeConfirm {
		t.Fatalf("d did not open the confirm dialog (mode=%v)", m.(Model).mode)
	}
	out := m.(Model).View().Content
	if !strings.Contains(out, "delete this memory?") {
		t.Error("delete dialog header not rendered")
	}
	if !strings.Contains(out, "webapp") {
		t.Error("list content not visible behind the floating confirm dialog")
	}
	widthInvariant(t, out, 100)
}
