package tui

import (
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/styles"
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
	m.search.Width = m.listW - 4
	if m.search.Width < 1 {
		m.search.Width = 1
	}
	m.palette.Width = palInputWidth(m.boxWidth())
	m.input.Width = m.previewW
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
	innerW := m.previewW - 2*previewPad
	if innerW < 1 {
		innerW = 1
	}
	if !m.ready {
		m.viewport = viewport.New(innerW, vpH)
		m.ready = true
	} else {
		m.viewport.Width = innerW
		m.viewport.Height = vpH
	}
	m.buildRenderer()
	m.ensureVisible()
	m.syncPreview()
}

// quoteIndent is the blockquote indent in cells, the same in every theme. It is
// 4, not 2, so a quote under a list item or right after a list sits deeper than
// the list text (which is offset 2 by its bullet) and never in the same column.
const quoteIndent = 4

// quoteMinWrap is the narrowest wrap that holds a quote indented by quoteIndent:
// the two document margins, the indent, and 2 cells of text (measured on Glamour
// 0.8: quote lines stay aligned from 10 up with margin 2, and not reliably below).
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
// spills onto a bar-less line; measured 2026-12-06 on 1.0.0 and v2.1.0). To
// reproduce: put a │ IndentToken back below, bump Glamour to the version under
// test, and run TestBlockquoteHasNoBarAndKeepsIndentWhenWrapped. So no theme may
// use a bar if engram is to move off Glamour 0.8, and applying this to every
// standard style means a new theme cannot get a bar back through its style name. A
// name Glamour does not know falls back to WithStandardStyle, with no override; the
// tests fail if a theme names one.
//
// wrap is the word-wrap width the renderer will use (rendererOptions passes the
// same value to both). Where it cannot hold the quote (below quoteMinWrap)
// Glamour 0.8 drops the indent on the quote's first line only, leaving it ragged,
// so the indent is 0 there: the quote then sits at the document margin, aligned,
// which only matters in a preview about 10 cells wide.
//
// Known limit on narrow terminals: the clamp is per document, so a nested quote
// is not clamped on its own. On Glamour 0.8 a nested quote sits at its parent's
// column from wrap 10 to 13, and its first line alone is at the deeper column
// (the rest at the parent's) from 14 to 17. It is aligned and quoteIndent deeper
// from wrap 18 up (quoteMinWrap + 2*quoteIndent, measured). Raising the clamp to
// cover that would also flatten top-level quotes at those widths.
func glamourStyle(th Theme, wrap int) glamour.TermRendererOption {
	std, ok := styles.DefaultStyles[th.Glamour]
	if !ok {
		return glamour.WithStandardStyle(th.Glamour)
	}
	// A shallow copy of Glamour's package-level config: only reassign pointer
	// fields on cfg, never write through them, or every renderer would change.
	cfg := *std
	margin := 0
	if cfg.Document.Margin != nil {
		margin = int(*cfg.Document.Margin)
	}
	indent := uint(quoteIndent)
	if wrap < quoteMinWrap(margin) {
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
// for a theme at a wrap width. The style and the word wrap come from one value, so
// the quote clamp is always decided at the width Glamour wraps at.
func rendererOptions(th Theme, wrap int) []glamour.TermRendererOption {
	return []glamour.TermRendererOption{glamourStyle(th, wrap), glamour.WithWordWrap(wrap)}
}

// previewWrap is the word-wrap width for a preview pane previewW cells wide:
// symmetric margins (text never touches the pane's right edge), capped at
// maxReadCols, and at least 1.
func previewWrap(previewW int) int {
	return min(max(previewW-2*previewPad, 1), maxReadCols)
}

func (m *Model) buildRenderer() {
	if m.previewW <= 0 {
		return
	}
	wrap := previewWrap(m.previewW)
	r, err := glamour.NewTermRenderer(rendererOptions(m.theme(), wrap)...)
	if err == nil {
		m.renderer = r
	}
}

func (m Model) listRows() int { return m.panesH - 1 } // last line is the status
