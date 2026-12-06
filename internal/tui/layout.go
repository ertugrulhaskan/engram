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
	innerW := viewportWidth(m.previewW)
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

// quoteMinWrap is the narrowest Glamour wrap (glamourW) that holds a quote indented
// by quoteIndent: the two document margins, the indent, and 2 cells of text (measured
// on Glamour 0.8: quote lines stay aligned from 10 up with margin 2, and not reliably
// below).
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
// glamourW is the word-wrap width the renderer will use (rendererOptions passes the
// same value to both). It is Glamour's own wrap (glamourWrap): the viewport width minus
// the document margin, so every width quoted below is 2 cells narrower than the
// viewport it applies to (and 6 narrower than the preview pane, with the pads). Where
// it cannot hold the quote (glamourW below quoteMinWrap, 10) Glamour 0.8 drops the
// indent on the quote's first line only, leaving it ragged, so the indent is 0 there:
// the quote then sits at the document margin, aligned, which only matters in a
// viewport under 12 cells wide (a pane under 16).
//
// Known limit on narrow terminals: the clamp is per document, so a nested quote
// is not clamped on its own. On Glamour 0.8 a nested quote sits at its parent's
// column from glamourW 10 to 13 (viewport 12-15, pane 16-19), and its first line
// alone is at the deeper column (the rest at the parent's) from 14 to 17 (viewport
// 16-19, pane 20-23). It is aligned and quoteIndent deeper from glamourW 18 up
// (quoteMinWrap + 2*quoteIndent, measured; viewport 20, pane 24). Raising the clamp
// to cover that would also flatten top-level quotes at those widths.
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
func rendererOptions(th Theme, glamourW int) []glamour.TermRendererOption {
	return []glamour.TermRendererOption{glamourStyle(th, glamourW), glamour.WithWordWrap(glamourW)}
}

// viewportWidth is the width of the preview viewport for a pane previewW cells wide:
// symmetric pads (text never touches the pane's right edge), at least 1. It is not
// capped at maxReadCols; glamourWrap does that for the text.
func viewportWidth(previewW int) int {
	return max(previewW-2*previewPad, 1)
}

// docMargin is the document margin, in cells, of a theme's Glamour style. Glamour puts
// it on the left of every line and on the right, and 0.8 does not count it in
// WithWordWrap. A style Glamour does not know returns 0, with no error: glamourWrap
// then stops compensating and the last letters of a line are cut again. The tests are
// the guard (quoteDocMargin and TestPreviewLinesFitViewport fail on a theme whose style
// is unknown). A known style with no margin also returns 0, and that is correct:
// there is nothing to compensate for.
func docMargin(th Theme) int {
	std, ok := styles.DefaultStyles[th.Glamour]
	if !ok || std.Document.Margin == nil {
		return 0
	}
	return int(*std.Document.Margin)
}

// glamourWrap is the word-wrap width to give Glamour for a viewport viewportW cells
// wide (viewportWidth), so its lines fit the viewport and the reading column stays at
// most maxReadCols wide. Glamour 0.8 wraps the text to the width it is given and then
// adds the document margin on the left of every line without counting it, so a full
// line came out up to margin cells wider than the viewport and lost its last letters
// (ENGR-61). Taking the margin off the viewport counts it. The cap is applied after
// that: on a viewport of maxReadCols + margin or more Glamour wraps at maxReadCols and
// its lines are maxReadCols + margin wide, which the viewport holds, so wide terminals
// look as they did before. Glamour 1.0 counts the margin inside the wrap already (its
// lines are about 4 columns narrower), so on it this would be wrong twice over:
// TestPreviewLinesFitViewport fails there until ENGR-43 compensates on purpose.
func glamourWrap(th Theme, viewportW int) int {
	return min(max(viewportW-docMargin(th), 1), maxReadCols)
}

func (m *Model) buildRenderer() {
	if m.previewW <= 0 {
		return
	}
	th := m.theme()
	glamourW := glamourWrap(th, viewportWidth(m.previewW))
	r, err := glamour.NewTermRenderer(rendererOptions(th, glamourW)...)
	if err == nil {
		m.renderer = r
	}
}

func (m Model) listRows() int { return m.panesH - 1 } // last line is the status
