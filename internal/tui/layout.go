package tui

import (
	"charm.land/bubbles/v2/viewport"
	"charm.land/glamour/v2"
	glamouransi "charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
)

func (m *Model) resize(w, h int) {
	m.width, m.height = w, h

	// Split into list | divider(1) | preview so the three always sum to width
	// (no horizontal overflow even on narrow terminals).
	m.listW = w * 2 / 5
	if m.listW < 20 {
		m.listW = 20
	}
	if m.listW > w-2 { // keep previewW >= 1
		m.listW = w - 2
	}
	if m.listW < 1 {
		m.listW = 1
	}
	m.previewW = w - m.listW - 1
	if m.previewW < 1 {
		m.previewW = 1
	}

	// Chrome is headerRows (tabs, controls, rule) + footerRows (pad, status
	// bar, pad), and reservedRows leaves the terminal's final row unwritten —
	// see chromeRows for why that row must stay unwritten.
	m.panesH = h - chromeRows
	if m.panesH < 6 {
		m.panesH = 6
	}
	m.search.SetWidth(max(m.listW-4, 1))
	m.palette.SetWidth(palInputWidth(m.boxWidth()))
	m.input.SetWidth(m.previewW)
	m.previewCache = nil // width changed — rendered bodies must re-wrap

	vpH := m.panesH - 3 // preview header is 3 lines (title, meta, blank); syncPreview subtracts the sync strip band when shown
	if vpH < 1 {
		vpH = 1
	}
	// The viewport width must match the pane's content width (previewW minus
	// the symmetric pads); inflating it past that made the viewport's lines
	// wider than the pane, so previewPane's Width() re-wrapped every line and
	// multiplied the pane's height — enough to push the frame past the
	// terminal on narrow terminals.
	innerW := viewportWidth(m.previewW)
	if !m.ready {
		m.viewport = viewport.New(viewport.WithWidth(innerW), viewport.WithHeight(vpH))
		m.ready = true
	} else {
		m.viewport.SetWidth(innerW)
		m.viewport.SetHeight(vpH)
	}
	m.buildRenderer()
	m.ensureVisible()
	m.syncPreview()
}

// quoteIndent is the blockquote indent in cells, the same in every theme. It is
// 4, not 2, so a quote under a list item or right after a list sits deeper than
// the list text (which is offset 2 by its bullet) and never in the same column.
const quoteIndent = 4

// quoteMinWrap is the narrowest Glamour wrap (glamourW) at which a quote keeps its
// quoteIndent indent: the two document margins, the indent, and 2 cells of text.
// Measured on Glamour v2.1.0 with margin 2: a quote stays aligned at its indent from
// glamourW 9 up (1 cell of text); Glamour drops the indent itself at 6-8 and indents
// only the first line at 5. 10 is kept from Glamour 0.8, one cell above the measured
// 9, so a quote at 9 sits at the margin too (a pane 11 wide, which nobody reads in).
func quoteMinWrap(margin int) int { return 2*margin + quoteIndent + 2 }

// glamourStyle returns the renderer option for a theme's Glamour style.
// It looks the style up in Glamour's standard styles and overrides the
// blockquote (a quoteIndent indent, italic, no │ bar, and the theme's own Dim
// colour for the text) and one more thing: inline code spans are upright, in the
// whole document, because a quote's italic would otherwise cascade into them. Code
// spans outside a quote come out byte-identical to the stock style for the three
// theme styles, which TestGlamourStyleChangesOnlyBlockquote proves.
//
// Glamour 1.0 and v2.1.0 mis-wrap a quote whose indent token draws a bar (a word
// spills onto a bar-less line; measured 2026-12-06 on 1.0.0 and v2.1.0, and again on
// v2.1.0 after the move to v2). To reproduce: put a │ IndentToken back below and run
// TestBlockquoteHasNoBarAndKeepsIndentWhenWrapped. So no theme may use a bar, and
// applying this to every standard style means a new theme cannot get a bar back
// through its style name. A name Glamour does not know falls back to
// WithStandardStyle, with no override; the tests fail if a theme names one.
//
// glamourW is the word-wrap width the renderer will use (rendererOptions passes the
// same value to both). It is Glamour's own wrap (glamourWrap): the viewport width plus
// the document margin, so every width quoted below is 2 cells wider than the viewport
// it applies to (and 2 narrower than the preview pane, with the pads). Where it cannot
// hold the quote (glamourW below quoteMinWrap, 10) the indent is 0: the quote then
// sits at the document margin, aligned, which only matters in a viewport under 8
// cells wide (a pane under 12).
//
// Known limit on narrow terminals: the clamp is per document, so a nested quote
// is not clamped on its own. On Glamour v2.1.0 a nested quote sits at its parent's
// column from glamourW 10 to 12 (viewport 8-10, pane 12-14), and is aligned and
// quoteIndent deeper from glamourW 13 up (viewport 11, pane 15; measured). Where the
// text left beside the indents is narrower than a word, Glamour breaks the word.
// Raising the clamp to cover that would also flatten top-level quotes at those widths.
func glamourStyle(th Theme, glamourW int) glamour.TermRendererOption {
	std, ok := styles.DefaultStyles[th.Glamour]
	if !ok {
		return glamour.WithStandardStyle(th.Glamour)
	}
	// A shallow copy of Glamour's package-level config: only reassign pointer
	// fields on cfg, never write through them, or every renderer would change.
	cfg := *std
	margin := docMargin(th)
	indent := uint(quoteIndent)
	if glamourW < quoteMinWrap(margin) {
		indent = 0
	}
	italic := true
	dim := th.Dim
	cfg.BlockQuote.Indent = &indent
	cfg.BlockQuote.IndentToken = nil
	cfg.BlockQuote.Italic = &italic
	cfg.BlockQuote.Color = &dim
	// The quote's italic cascades into an inline code span; keep code upright (this
	// applies to every code span in the document, see the comment above).
	noItalic := false
	cfg.Code.Italic = &noItalic
	return glamour.WithStyles(cfg)
}

// rendererOptions are the options buildRenderer passes to glamour.NewTermRenderer
// for a theme at a Glamour wrap width (glamourW). The style and the word wrap come
// from one value, so the quote clamp is always decided at the width Glamour wraps at.
//
// Images are set to text only on purpose, although it is Glamour v2.1.0's default:
// any other protocol makes Glamour open the image file a Markdown body names, and
// the body may come from a repository the user has only cloned. An image renders as
// its alt text and URL, as it did on Glamour 0.8, and remote images stay off
// (Glamour fetches them only with WithRemoteImages, which engram never passes).
func rendererOptions(th Theme, glamourW int) []glamour.TermRendererOption {
	return []glamour.TermRendererOption{
		glamourStyle(th, glamourW),
		glamour.WithWordWrap(glamourW),
		glamour.WithImageProtocol(glamouransi.ImageProtocolNone),
	}
}

// viewportWidth is the width of the preview viewport for a pane previewW cells wide:
// symmetric pads (text never touches the pane's right edge), at least 1. It is not
// capped at maxReadCols; glamourWrap does that for the text.
func viewportWidth(previewW int) int {
	return max(previewW-2*previewPad, 1)
}

// docMargin is the document margin, in cells, of a theme's Glamour style. Glamour puts
// it on the left of every line and reserves it on the right, and v2 counts both inside
// WithWordWrap. A style Glamour does not know returns 0, with no error: glamourWrap
// then stops compensating and every line comes out a margin short of the viewport. The
// tests are the guard (quoteDocMargin and TestPreviewLinesFitViewport fail on a theme
// whose style is unknown). A known style with no margin also returns 0, and that is
// correct: there is nothing to compensate for.
func docMargin(th Theme) int {
	std, ok := styles.DefaultStyles[th.Glamour]
	if !ok || std.Document.Margin == nil {
		return 0
	}
	return int(*std.Document.Margin)
}

// glamourWrap is the word-wrap width to give Glamour for a viewport viewportW cells
// wide (viewportWidth), so its lines fill the viewport and the reading column stays at
// most maxReadCols wide. Glamour v2 counts the document margin on both sides inside the
// wrap it is given: a line is the left margin plus at most wrap - 2*margin cells of
// text, so at most wrap - margin wide, and it pads nothing on the right (measured on
// v2.1.0, 2026-12-06). So the wrap is the viewport plus one margin: the left margin and
// the text fill the viewport, and the right margin Glamour reserves falls outside it,
// where nothing is drawn. The cap keeps the text column at maxReadCols, the left margin
// plus maxReadCols being what a wide terminal shows, as it did on Glamour 0.8.
//
// Glamour 0.8 instead put the left margin outside the wrap and counted no right one,
// so engram gave it the viewport minus the margin (ENGR-61); keeping that on v2 wraps
// every line 4 cells short. TestPreviewLinesFitViewport and
// TestReadingColumnUnchangedOnWidePane pin the result, not the formula.
func glamourWrap(th Theme, viewportW int) int {
	margin := docMargin(th)
	return min(max(viewportW, 1), maxReadCols+margin) + margin
}

// buildRenderer (re)builds the preview's Glamour renderer for the current theme and
// width. If Glamour refuses the options (today only a theme whose style name Glamour
// does not know), the renderer is dropped, not kept: the previous one was built for
// another width or theme, and keeping it would render the preview in the wrong
// shape or colours with no sign of why. With no renderer syncPreview shows the
// sanitized Markdown as plain text, which is visibly unrendered. The tests fail on a
// theme with an unknown style (TestThemeGlamourStylesAreStandard), so no shipped
// theme gets here.
func (m *Model) buildRenderer() {
	if m.previewW <= 0 {
		return
	}
	th := m.theme()
	glamourW := glamourWrap(th, viewportWidth(m.previewW))
	r, err := glamour.NewTermRenderer(rendererOptions(th, glamourW)...)
	if err != nil {
		r = nil
	}
	m.renderer = r
}

func (m Model) listRows() int { return m.panesH - 1 } // last line is the status
