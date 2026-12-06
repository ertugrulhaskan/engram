package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/ertugrulhaskan/engram/internal/config"
)

// fitSlack is how many cells a line may stop short of the width Glamour could fill
// although the next word fitted (see TestPreviewLinesFitViewport).
const fitSlack = 1

// TestPreviewLinesFitViewport guards ENGR-61 and replaces the old pin of Glamour's
// paragraph width. The preview viewport is viewportWidth cells wide and clips what is
// wider, so a line wider than that loses its last letters. Glamour 0.8 puts its
// document margin on every line without counting it in WithWordWrap, which made a
// full line up to 2 cells too wide; buildRenderer now gives it glamourWrap.
//
// It renders long paragraphs through the real buildRenderer at every pane width whose
// viewport is 12 cells or more (below that no line can be judged: the longest word plus
// margins does not fit) and past where the reading column is capped, in every theme,
// and checks two things on the ANSI-stripped output: no line (trailing spaces ignored,
// they clip harmlessly) is wider than the viewport, and no line is wrapped early: the
// first word of the next line must not have fitted on it within fitSlack cells of the
// width Glamour could fill, which is the viewport, or maxReadCols plus the margin where
// the reading column is capped. So a fix that just wraps too early does not pass. (A
// line can be short when its next word is long, so "full" is judged against that
// word, not against a fixed width.)
//
// A second document (a heading, a list with a task item and a nested list, a numbered
// item, a quote, prose with inline code and a link, a horizontal rule, a table and a
// fenced code block; no long unbreakable word) is held to the first rule only, no line
// wider than the viewport: those blocks indent their lines, so "stopped short" means
// nothing there. Both documents are only checked from a viewport of 12 up, because
// below that the longest word plus the margins does not fit; the rule is drawn 10 cells
// wide and would fit from 10, but the narrow-rule limit in ROADMAP.md is not pinned by
// a test.
//
// It also still trips on Glamour 1.0, which counts the margin inside the wrap
// already: its lines come out about 4 columns narrower than the viewport, so the
// fitSlack check fails there until the layout compensates on purpose (ENGR-43).
//
// fitSlack is 1: Glamour 0.8 passes at 0, and 1 leaves a cell for a patch release. It is
// not 3, although 3 would also trip on Glamour 1.0: measured with the mutation check,
// a layout that wraps 2 cells too early (4 short of the viewport, like 1.0) passes at
// 3 and fails at 1.
//
// A theme whose Glamour style Glamour does not know fails the test, as in the quote
// tests, because glamourWrap would not compensate for it.
func TestPreviewLinesFitViewport(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	// Words of varied length, so a line can be filled to within a cell of the wrap.
	md := strings.Repeat("ab abc abcd a abcde sierra yankee bravo ", 40) + "\n"
	blocks := "# A heading with a few short words in it\n\n" +
		"- [x] a task item with a good number of short words to wrap around\n" +
		"- first item with a good number of short words to wrap around\n" +
		"  - nested item with another good number of short words to wrap\n" +
		"- second item\n\n" +
		"1. numbered item with a good number of short words to wrap around\n\n" +
		"> a quote with a good number of short words that wraps across lines\n\n" +
		"Some prose with `code` and a [link](a.io) in it, long enough to wrap.\n\n" +
		"---\n\n" +
		"| name | value |\n|---|---|\n| alpha | one |\n| beta | two |\n\n" +
		"```\nx := 1\n```\n\nplain tail\n"
	base := New(sampleMemories(), nil, nil, config.Config{})
	for ti, th := range themes {
		quoteDocMargin(t, th) // fails on a theme with an unknown Glamour style
		margin := docMargin(th)
		for pw := 1; pw <= maxReadCols+margin+2*previewPad+10; pw++ {
			innerW := viewportWidth(pw)
			fill := min(innerW, maxReadCols+margin) // the width Glamour could fill
			if innerW < 12 {                        // narrower than the longest word plus margins, no line can be judged
				continue
			}
			m := base
			m.themeIdx = ti
			m.previewW = pw
			m.renderer = nil
			m.buildRenderer()
			if m.renderer == nil {
				t.Fatalf("%s: no renderer at previewW %d", th.Name, pw)
			}
			out, err := m.renderer.Render(md)
			if err != nil {
				t.Fatal(err)
			}
			var lines []string
			for _, ln := range strings.Split(ansi.Strip(out), "\n") {
				if strings.TrimSpace(ln) != "" {
					lines = append(lines, strings.TrimRight(ln, " "))
				}
			}
			if len(lines) < 3 {
				t.Fatalf("%s previewW %d: only %d lines", th.Name, pw, len(lines))
			}
			// The last line is the paragraph's tail and may be short.
			for i, ln := range lines[:len(lines)-1] {
				w := lipgloss.Width(ln)
				if w > innerW {
					t.Errorf("%s viewport %d: line %d is %d cells, wider than the viewport: %q", th.Name, innerW, i, w, ln)
				}
				next := lipgloss.Width(strings.Fields(lines[i+1])[0])
				if w+1+next <= fill-fitSlack {
					t.Errorf("%s viewport %d: line %d is %d cells but the next word (%d) would have fitted, more than %d cells short of the width Glamour could fill (%d): %q", th.Name, innerW, i, w, next, fitSlack, fill, ln)
				}
			}
			out, err = m.renderer.Render(blocks)
			if err != nil {
				t.Fatal(err)
			}
			for i, ln := range strings.Split(ansi.Strip(out), "\n") {
				if w := lipgloss.Width(strings.TrimRight(ln, " ")); w > innerW {
					t.Errorf("%s viewport %d: block line %d is %d cells, wider than the viewport: %q", th.Name, innerW, i, w, ln)
				}
			}
		}
	}
}

// On a pane wide enough that the viewport holds the capped reading column plus
// Glamour's margin, the text must wrap exactly as it did before ENGR-61: the widest
// paragraph line is maxReadCols plus the document margin, give or take fitSlack. Always
// subtracting the margin (so the column shrinks to 86 on wide terminals) fails this.
func TestReadingColumnUnchangedOnWidePane(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	md := strings.Repeat("ab abc abcd a abcde sierra yankee bravo ", 60) + "\n"
	base := New(sampleMemories(), nil, nil, config.Config{})
	for ti, th := range themes {
		margin := quoteDocMargin(t, th)
		m := base
		m.themeIdx = ti
		m.previewW = maxReadCols + margin + 2*previewPad + 10
		m.renderer = nil
		m.buildRenderer()
		if m.renderer == nil {
			t.Fatalf("%s: no renderer", th.Name)
		}
		out, err := m.renderer.Render(md)
		if err != nil {
			t.Fatal(err)
		}
		widest := 0
		for _, ln := range strings.Split(ansi.Strip(out), "\n") {
			widest = max(widest, lipgloss.Width(strings.TrimRight(ln, " ")))
		}
		// At most the capped column, and no more than fitSlack short of it: the sample
		// need not fill the last cell, but a column shrunk by the margin (86) fails.
		if want := maxReadCols + margin; widest > want || widest < want-fitSlack {
			t.Errorf("%s: widest paragraph line is %d cells on a wide pane, want %d to %d (the reading column is maxReadCols plus the margin)", th.Name, widest, want-fitSlack, want)
		}
	}
}
