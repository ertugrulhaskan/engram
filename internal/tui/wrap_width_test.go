package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/ertugrulhaskan/engram/internal/config"
)

// TestParagraphWrapWidthIsPinned is the guard that makes a Glamour bump fail CI
// until the width is compensated for on purpose (ENGR-43). Glamour 1.0 wraps a
// plain paragraph about 4 columns narrower than 0.8 for the same wrap width (a
// measurement from 2026-12-06), and nothing else in the suite sees that: every
// other test passes on 1.0. So this test renders a long paragraph through the
// real buildRenderer at a few widths and pins the text width Glamour 0.8 gives,
// ANSI-stripped, in cells, minus the document margin.
//
// The pinned widths are what 0.8 renders today, not a formula: 0.8 fills a line
// to wrap-1 cells of text at 40 and 60 and to the full wrap at maxReadCols, which
// no layout rule of engram's predicts. The wrap itself comes from engram's layout
// (previewW - 2*previewPad, capped at maxReadCols), so the widths below are keyed
// by it. When ENGR-43 moves Glamour on, re-measure, make the layout compensate,
// and update this table deliberately.
//
// The table is Glamour 0.8.0's own fill, pinned on purpose as a trip-wire, so even a
// 0.8.x patch bump may need it re-measured: render the paragraph below at each wrap
// width and read the widest line (this test's failure message prints it).
//
// The pinned 0.8 values include Glamour's own overflow: it adds its 2-cell document
// margin on top of the wrap without counting it, so a full line can be wider than the
// viewport (ENGR-61). This test is to be replaced by a fit-the-viewport test in that fix.
func TestParagraphWrapWidthIsPinned(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	want := map[int]int{40: 39, 60: 59, maxReadCols: maxReadCols}
	// Words of varied length so a line can be filled to within a cell of the wrap.
	md := strings.Repeat("ab abc abcd a abcde ", 60) + "\n"
	base := New(sampleMemories(), nil, nil, config.Config{})
	for ti, th := range themes {
		margin := quoteDocMargin(t, th)
		for wrap, textW := range want {
			m := base
			m.themeIdx = ti
			m.previewW = wrap + 2*previewPad
			m.renderer = nil
			m.buildRenderer()
			if m.renderer == nil {
				t.Fatalf("%s: no renderer at wrap %d", th.Name, wrap)
			}
			out, err := m.renderer.Render(md)
			if err != nil {
				t.Fatal(err)
			}
			widest := 0
			for _, ln := range strings.Split(ansi.Strip(out), "\n") {
				if strings.TrimSpace(ln) != "" {
					widest = max(widest, lipgloss.Width(strings.TrimRight(ln, " ")))
				}
			}
			if got := widest - margin; got != textW {
				t.Errorf("%s at wrap %d: widest paragraph line is %d cells of text, want %d. A Glamour upgrade changes the wrap width: compensate in the layout on purpose (ENGR-43) and update this table", th.Name, wrap, got, textW)
			}
		}
	}
}
