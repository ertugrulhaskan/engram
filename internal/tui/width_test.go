package tui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

// Every fixed-width helper has to measure the way the frame is painted, in
// grapheme clusters. An emoji written with a variation selector (⚠️ is U+26A0
// U+FE0F) is two cells on screen and one to a per-rune measure, so a title that
// held one came out a cell too wide: the row overran its column, and the
// painter cut the last cell of whatever sat at the right edge.
func TestFixedWidthHelpersMeasureGraphemes(t *testing.T) {
	samples := []string{
		"⚠️ warn about the deploy",
		"❤️",
		"✔️ done ✔️ done ✔️ done",
		"plain ascii title",
		"日本語のタイトル",
		"👨‍👩‍👧 family plan",
		"é combining accent",
	}
	for _, s := range samples {
		for _, w := range []int{1, 2, 3, 5, 8, 13, 40} {
			if got := lipgloss.Width(padRight(s, w)); got != w {
				t.Errorf("padRight(%q, %d) is %d cells wide", s, w, got)
			}
			if got := lipgloss.Width(padLeft(s, w)); got != w {
				t.Errorf("padLeft(%q, %d) is %d cells wide", s, w, got)
			}
			if got := lipgloss.Width(clip(s, w)); got > w {
				t.Errorf("clip(%q, %d) is %d cells wide", s, w, got)
			}
			for _, ln := range wrapPlain(s, w) {
				if got := lipgloss.Width(ln); got > w && strings.Contains(ln, " ") {
					t.Errorf("wrapPlain(%q, %d) made a %d-cell line %q", s, w, got, ln)
				}
			}
		}
	}
	// A string that fits is returned whole, and one that does not ends in "…".
	if got := clip("⚠️ ok", 5); got != "⚠️ ok" {
		t.Errorf("clip cut a string that fits: %q", got)
	}
	if got := clip("⚠️ warning", 6); !strings.HasSuffix(got, "…") || lipgloss.Width(got) > 6 {
		t.Errorf("clip(…, 6) = %q", got)
	}
}
