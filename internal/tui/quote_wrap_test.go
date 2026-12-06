package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/ertugrulhaskan/engram/internal/config"
)

// quoteDocMargin is the document margin, in cells, of a theme's Glamour style, read
// from the style config. It is the left margin a quote line sits at before its
// own indent. A style Glamour does not know fails the test: glamourStyle would
// give it no quote override.
func quoteDocMargin(t *testing.T, th Theme) int {
	t.Helper()
	if _, ok := styles.DefaultStyles[th.Glamour]; !ok {
		t.Fatalf("theme %s uses Glamour style %q, which is not a standard style, so glamourStyle gives it no quote override", th.Name, th.Glamour)
	}
	return docMargin(th)
}

// A wrapped blockquote must keep every line at the same indent, with no │ bar.
// Glamour 1.0 wraps quote text without counting the bar's own cells and then
// wraps again, so one word falls onto a bar-less line at about a third of all
// widths (29 such lines across wraps 30-88 for the first quote below; 0 on
// Glamour 0.8). v0.6.0 shipped that; v0.6.1 went back to 0.8. engram now draws
// quotes with no bar in every theme (a quoteIndent indent, italic), which Glamour
// 1.0 and later wrap correctly, so this test guards two things: no theme grows
// a bar back, and the indent stays equal on every line, which is what a
// spilled word would break. The rest of the suite passes on 1.0, so this test
// is what makes a bad bump fail CI.
//
// It drives the real buildRenderer in every theme, at every viewport width from the
// narrowest whose Glamour wrap (glamourW, the viewport minus the document margin) can
// hold the quote's longest word beside the indent, up to past where the reading column
// is capped (maxReadCols + margin), so Glamour wraps 87 and 88 are swept too. The quotes
// are plain prose on purpose: Glamour 0.8 itself mishandles links in a wrapped quote,
// so a link sample would fail on the version engram ships.
func TestBlockquoteHasNoBarAndKeepsIndentWhenWrapped(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	quotes := map[string]string{
		"one paragraph": "> Never push to main. Work on a branch and open a pull request so the " +
			"maintainer can review and merge it themselves, and never force-push over shared history.\n",
		"two paragraphs": "> First paragraph of a quote that is long enough to wrap more than once " +
			"at the narrower widths a preview pane gets.\n>\n> Second paragraph, also long " +
			"enough to wrap at least once at a narrow width like these.\n",
		"short words": "> quote aaaa bbbb cccc dddd eeee ffff gggg hhhh iiii jjjj kkkk llll mmmm " +
			"nnnn oooo pppp qqqq rrrr ssss tttt uuuu vvvv wwww xxxx\n",
	}

	base := New(sampleMemories(), nil, nil, config.Config{})
	for name, md := range quotes {
		longest := 0
		for _, w := range strings.Fields(strings.ReplaceAll(md, ">", " ")) {
			longest = max(longest, lipgloss.Width(w))
		}

		for ti, th := range themes {
			margin := quoteDocMargin(t, th)
			// Glamour's wrap must hold word + quote indent + both document margins, and
			// the viewport is the margin wider than Glamour's wrap (ENGR-61).
			minVW := longest + quoteIndent + 2*margin + margin
			for vw := minVW; vw <= maxReadCols+margin+4; vw++ {
				m := base
				m.themeIdx = ti
				m.previewW = vw + 2*previewPad
				m.renderer = nil
				m.buildRenderer()
				if m.renderer == nil {
					t.Fatalf("%s: no renderer at viewport %d", th.Name, vw)
				}
				out, err := m.renderer.Render(md)
				if err != nil {
					t.Fatalf("%s %s viewport %d: %v", name, th.Name, vw, err)
				}
				// Every quote line must start at exactly margin+quoteIndent and carry
				// no bar in any theme. A word spilled by the Glamour 1.0 bug starts
				// further left, so the indent check catches it. Glamour's wrap is at least
				// 13 here (the shortest longest word is 5 cells), 3 above
				// quoteMinWrap(margin) = 10, so the narrow-width clamp never applies
				// in this sweep; TestQuoteIndentClampedWhenNarrow covers it.
				indent := margin + quoteIndent
				seen := 0
				for _, ln := range strings.Split(ansi.Strip(out), "\n") {
					txt := strings.TrimSpace(ln)
					if txt == "" {
						continue
					}
					seen++
					in := len(ln) - len(strings.TrimLeft(ln, " "))
					if in != indent {
						t.Errorf("%s, %s viewport %d: quote line at indent %d, want %d: %q", name, th.Name, vw, in, indent, txt)
					}
					if !quoteLineHasNoBar(ln) {
						t.Errorf("%s, %s viewport %d: quote line starts with a bar: %q", name, th.Name, vw, ln)
					}
				}
				if seen == 0 {
					t.Errorf("%s, %s viewport %d: no quote lines", name, th.Name, vw)
				}
			}
		}
	}
}

// Only the blockquote may differ from the stock Glamour style in layout and text: render a sample
// with headings, lists, code, a link and a quote through the real renderer and
// through WithStandardStyle, strip ANSI, and require every non-quote line to
// match. The quote's own lines may differ (that is the change) but must
// still hold its text.
func TestGlamourStyleChangesOnlyBlockquote(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const sample = "# Title\n\nIntro with **bold**, *italic*, `code` and a [link](https://example.com/x).\n\n" +
		"## Section\n\n- one\n- two\n  - nested\n\n1. first\n2. second\n\n" +
		"```go\nfmt.Println(\"hi\")\n```\n\n---\n\n" +
		"> A short quote.\n\nAfter the quote.\n\n### End\n\nLast paragraph.\n"
	for _, th := range themes {
		name := th.Glamour
		old, err := glamour.NewTermRenderer(glamour.WithStandardStyle(name), glamour.WithWordWrap(60), quoteTrueColor)
		if err != nil {
			t.Fatal(err)
		}
		cur, err := glamour.NewTermRenderer(append(rendererOptions(th, 60), quoteTrueColor)...)
		if err != nil {
			t.Fatal(err)
		}
		a, err := old.Render(sample)
		if err != nil {
			t.Fatal(err)
		}
		b, err := cur.Render(sample)
		if err != nil {
			t.Fatal(err)
		}
		al := strings.Split(a, "\n")
		bl := strings.Split(b, "\n")
		if len(al) != len(bl) {
			t.Fatalf("%s: %d lines became %d", name, len(al), len(bl))
		}
		quoteSeen := false // the quote line must be found, or nothing was compared
		for i := range al {
			txt := ansi.Strip(bl[i])
			if !strings.Contains(txt, "A short quote.") {
				// Raw, not stripped: colour or italic leaking out of the quote
				// would not show in the text.
				if al[i] != bl[i] {
					t.Errorf("%s line %d changed: %q -> %q", name, i, al[i], bl[i])
				}
				continue
			}
			quoteSeen = true
			// The renderer styles word by word, so the checks read the whole line.
			if !strings.Contains(bl[i], termenv.TrueColor.Color(th.Dim).Sequence(false)) {
				t.Errorf("%s: quote line lacks the theme Dim colour %s: %q", name, th.Dim, bl[i])
			}
			if !hasSGRParam(bl[i], 3) {
				t.Errorf("%s: quote line is not italic: %q", name, bl[i])
			}
			body := -1
			for _, ln := range bl[i+1:] {
				if s := ansi.Strip(ln); strings.TrimSpace(s) != "" {
					body = quoteLead(s)
					break
				}
			}
			if body < 0 {
				t.Fatalf("%s: no body line after the quote", name)
			}
			if got, want := quoteLead(txt), body+quoteIndent; got != want {
				t.Errorf("%s: quote indent %d, want %d (body %d + quote indent): %q", name, got, want, body, txt)
			}
			if strings.Contains(txt, "│") {
				t.Errorf("%s: quote line has a bar: %q", name, txt)
			}
		}
		if !quoteSeen {
			t.Errorf("%s: quote line not found", name)
		}
	}
}

// A quote that holds emphasis, bold, code, a link, a list and a nested quote
// keeps its shape in every theme: no bar on any line, the same indent on every
// outer-quote line, the nested quote one quoteIndent deeper, and the theme's Dim
// colour on the quote text. The link is short on purpose: Glamour 0.8 mishandles
// a link in a wrapped quote (see the wrap test above), and emphasis, code and
// link keep their own colours, and list text the style's list colour, so only the
// paragraph and nested quote are checked for Dim.
func TestRichBlockquoteShape(t *testing.T) {
	const md = "> Mix *em*, **bold**, `code` and a [link](https://a.io).\n>\n" +
		"> - item one\n> - item two\n>\n> > inner quote text\n"
	for _, th := range themes {
		r, err := glamour.NewTermRenderer(append(rendererOptions(th, 60), quoteTrueColor)...)
		if err != nil {
			t.Fatal(err)
		}
		out, err := r.Render(md)
		if err != nil {
			t.Fatal(err)
		}
		dim := termenv.TrueColor.Color(th.Dim).Sequence(false)
		outer, inner := -1, -1
		seen := map[string]bool{}
		for _, raw := range strings.Split(out, "\n") {
			txt := ansi.Strip(raw)
			if strings.TrimSpace(txt) == "" {
				continue
			}
			if strings.Contains(txt, "│") {
				t.Errorf("%s: quote line has a bar: %q", th.Name, txt)
			}
			word := ""
			for _, w := range []string{"Mix", "item one", "item two", "inner"} {
				if strings.Contains(txt, w) {
					word = w
				}
			}
			if word == "" {
				t.Errorf("%s: unexpected line %q", th.Name, txt)
				continue
			}
			seen[word] = true
			if word == "inner" {
				inner = quoteLead(txt)
			} else if outer < 0 {
				outer = quoteLead(txt)
			} else if quoteLead(txt) != outer {
				t.Errorf("%s: outer quote line at indent %d, want %d: %q", th.Name, quoteLead(txt), outer, txt)
			}
			// List text takes the style's own list colour (Midnight's differs from Dim).
			if word != "item one" && word != "item two" && !strings.Contains(raw, dim) {
				t.Errorf("%s: quote line lacks the theme Dim colour %s: %q", th.Name, th.Dim, raw)
			}
		}
		if len(seen) != 4 {
			t.Errorf("%s: found %v, want the paragraph, both items and the inner quote", th.Name, seen)
		}
		if outer != quoteDocMargin(t, th)+quoteIndent {
			t.Errorf("%s: outer quote indent %d, want %d", th.Name, outer, quoteDocMargin(t, th)+quoteIndent)
		}
		if inner != outer+quoteIndent {
			t.Errorf("%s: nested quote indent %d, want %d (outer + quote indent)", th.Name, inner, outer+quoteIndent)
		}
	}
}

// quoteTrueColor makes a test renderer emit truecolor escapes, so the colour checks
// can see them. Glamour reads this option, not lipgloss's global profile.
var quoteTrueColor = glamour.WithColorProfile(termenv.TrueColor)

// quoteLineHasNoBar reports whether a quote line starts with no bar: after its
// leading spaces the first rune is not │ or ┃. A continuation line starting with a
// digit, bracket, dash, quote mark or "|" passes.
func quoteLineHasNoBar(line string) bool {
	trimmed := strings.TrimLeft(line, " ")
	return !strings.HasPrefix(trimmed, "│") && !strings.HasPrefix(trimmed, "┃")
}

// quoteLead counts a line's leading spaces.
func quoteLead(s string) int { return len(s) - len(strings.TrimLeft(s, " ")) }

// Every theme's Glamour style must be a standard style: glamourStyle looks the
// name up in styles.DefaultStyles, and a name it does not find gets no quote
// override (so it could draw a bar).
func TestThemeGlamourStylesAreStandard(t *testing.T) {
	for _, th := range themes {
		if _, ok := styles.DefaultStyles[th.Glamour]; !ok {
			t.Errorf("theme %s uses Glamour style %q, which is not in styles.DefaultStyles, so glamourStyle would give it no quote override", th.Name, th.Glamour)
		}
	}
}

// quoteCol is the rune column where want starts in the ANSI-stripped line, or -1.
func quoteCol(line, want string) int {
	i := strings.Index(ansi.Strip(line), want)
	if i < 0 {
		return -1
	}
	return len([]rune(ansi.Strip(line)[:i]))
}

// A quote under a list item, a top-level quote right after a list, and long
// quotes that wrap over several lines. The quote text must sit deeper than the
// list text (by quoteIndent minus the list text's own offset from its bullet),
// every quote line must share one indent with no bar, and the lines outside the
// quotes must match the stock renderer raw.
func TestQuoteInAndAfterList(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const md = "Body text.\n\n- list item text\n\n" +
		"  > inlist quote that is long enough to wrap onto several lines at this narrow width\n\n" +
		"- second item\n\n" +
		"> toplevel quote that is also long enough to wrap onto several lines at this width\n\n" +
		"After text.\n"
	labels := []string{"Body text.", "list item text", "second item", "After text."}
	for _, th := range themes {
		margin := quoteDocMargin(t, th)
		old, err := glamour.NewTermRenderer(glamour.WithStandardStyle(th.Glamour), glamour.WithWordWrap(40), quoteTrueColor)
		if err != nil {
			t.Fatal(err)
		}
		cur, err := glamour.NewTermRenderer(append(rendererOptions(th, 40), quoteTrueColor)...)
		if err != nil {
			t.Fatal(err)
		}
		a, err := old.Render(md)
		if err != nil {
			t.Fatal(err)
		}
		b, err := cur.Render(md)
		if err != nil {
			t.Fatal(err)
		}
		isLabel := func(l string) bool {
			for _, w := range labels {
				if strings.Contains(ansi.Strip(l), w) {
					return true
				}
			}
			return false
		}
		var keepOld, keepNew []string // lines outside the quotes, raw
		for _, l := range strings.Split(a, "\n") {
			if isLabel(l) {
				keepOld = append(keepOld, l)
			}
		}
		listText, bullet := -1, -1
		var inList, top []string // stripped quote lines
		section := ""
		for _, l := range strings.Split(b, "\n") {
			txt := ansi.Strip(l)
			if strings.TrimSpace(txt) == "" {
				continue
			}
			if strings.Contains(txt, "│") {
				t.Errorf("%s: quote line has a bar: %q", th.Name, txt)
			}
			if isLabel(l) {
				keepNew = append(keepNew, l)
				switch {
				case strings.Contains(txt, "list item text"):
					listText, bullet = quoteCol(l, "list item text"), quoteCol(l, "•")
					section = "inlist"
				case strings.Contains(txt, "second item"):
					section = "top"
				default:
					section = ""
				}
				continue
			}
			switch section {
			case "inlist":
				inList = append(inList, txt)
			case "top":
				top = append(top, txt)
			}
		}
		if strings.Join(keepOld, "\n") != strings.Join(keepNew, "\n") {
			t.Errorf("%s: lines outside the quotes differ from the stock renderer:\n%q\n%q", th.Name, keepOld, keepNew)
		}
		if len(inList) < 2 || len(top) < 2 {
			t.Fatalf("%s: quotes did not wrap over several lines: %d and %d lines", th.Name, len(inList), len(top))
		}
		// The quote in the list item: deeper than the list text by quoteIndent
		// minus the list text's offset from its bullet.
		wantDeeper := quoteIndent - (listText - bullet)
		for _, txt := range append(append([]string{}, inList...), top...) {
			if !quoteLineHasNoBar(txt) {
				t.Errorf("%s: quote line starts with a bar: %q", th.Name, txt)
			}
		}
		for _, txt := range inList {
			if got := quoteLead(txt) - listText; got != wantDeeper || wantDeeper <= 0 {
				t.Errorf("%s: list quote %d columns deeper than the list text, want %d (> 0): %q", th.Name, got, wantDeeper, txt)
			}
		}
		for _, txt := range top {
			if quoteLead(txt) != margin+quoteIndent {
				t.Errorf("%s: top-level quote at column %d, want %d: %q", th.Name, quoteLead(txt), margin+quoteIndent, txt)
			}
		}
	}
}

// quoteLineWith returns the first raw line of out whose stripped text contains want.
func quoteLineWith(out, want string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(ansi.Strip(l), want) {
			return l
		}
	}
	return ""
}

// A fenced code block and a heading inside a quote, in every theme.
//
// Code: the quote's italic must not reach the code text. On Glamour 0.8 the code
// tokens carry their own Chroma colours and no italic (the quote only pads the
// line with italic spaces, which are invisible), so the test asserts that no
// visible code text is italic and that the code's styled run is exactly what the
// stock renderer draws. A style change that made code read italic would fail it.
//
// Heading: it keeps its own heading style (bold, its colour) and takes the
// quote's italic and indent, as Midnight's stock style already did. It sits
// quoteIndent further right than the same heading outside a quote, with no bar.
func TestQuoteHoldsCodeAndHeading(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const quoted = "> # Heading in quote\n>\n> ```go\n> fmt.Println(1)\n> ```\n"
	const plain = "# Heading in quote\n"
	for _, th := range themes {
		render := func(opts []glamour.TermRendererOption, md string) string {
			r, err := glamour.NewTermRenderer(append(opts, quoteTrueColor)...)
			if err != nil {
				t.Fatal(err)
			}
			out, err := r.Render(md)
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		stock := render([]glamour.TermRendererOption{glamour.WithStandardStyle(th.Glamour), glamour.WithWordWrap(60)}, quoted)
		cur := render(rendererOptions(th, 60), quoted)
		curPlain := render(rendererOptions(th, 60), plain)

		code, stockCode := quoteLineWith(cur, "Println"), quoteLineWith(stock, "Println")
		if code == "" || stockCode == "" {
			t.Fatalf("%s: code line not found", th.Name)
		}
		if got := italicText(code); got != "" {
			t.Errorf("%s: code text is italic: %q", th.Name, got)
		}
		// The styled run from the code's first token to its last, in the stock line.
		fmtAt := strings.Index(stockCode, "fmt")
		if fmtAt < 0 {
			t.Fatalf("%s: no %q in the stock code line %q", th.Name, "fmt", stockCode)
		}
		start := strings.LastIndex(stockCode[:fmtAt], "\x1b[")
		endAt := strings.Index(stockCode, ")")
		if start < 0 || endAt < 0 {
			t.Fatalf("%s: the stock code line has no styled run to compare (escape at %d, %q at %d): %q", th.Name, start, ")", endAt, stockCode)
		}
		if run := stockCode[start : endAt+1]; !strings.Contains(code, run) {
			t.Errorf("%s: code styling differs from the stock renderer: want %q in %q", th.Name, run, code)
		}

		head, headPlain := quoteLineWith(cur, "Heading"), quoteLineWith(curPlain, "Heading")
		if head == "" || headPlain == "" {
			t.Fatalf("%s: heading line not found", th.Name)
		}
		if got, want := quoteCol(head, "Heading"), quoteCol(headPlain, "Heading")+quoteIndent; got != want {
			t.Errorf("%s: heading in a quote at column %d, want %d (outside a quote + quote indent)", th.Name, got, want)
		}
		if strings.Contains(ansi.Strip(head), "│") {
			t.Errorf("%s: heading in a quote has a bar: %q", th.Name, ansi.Strip(head))
		}
		if !hasSGRParam(head, 1) || !strings.Contains(italicText(head), "Heading") {
			t.Errorf("%s: heading in a quote should be bold and italic: %q", th.Name, head)
		}
	}
}

func TestQuoteLineHasNoBar(t *testing.T) {
	for _, c := range []struct {
		in   string
		want bool
	}{
		{"    plain words", true},
		{"    42 is the answer", true},
		{"    (bracket", true},
		{"    - dash", true},
		{`    "quoted`, true},
		{"  │ barred", false},
		{"  ┃ heavy", false},
		{"  | ascii", true},
		{"│ at column 0", false},
	} {
		if got := quoteLineHasNoBar(c.in); got != c.want {
			t.Errorf("quoteLineHasNoBar(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

// Below quoteMinWrap Glamour 0.8 drops a quote's indent on its first line only,
// leaving the quote ragged, so glamourStyle clamps the indent to 0 there. Drive
// the real buildRenderer over every preview width from the narrowest it can get
// (previewW 1) to well above the clamp, in every theme: every line of a quote
// must share one indent, with no bar, and from the clamp upward the indent must
// be the full margin+quoteIndent.
func TestQuoteIndentClampedWhenNarrow(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	quotes := []string{
		"> ab cd ef ik lm no pq rs tu vw xy zz\n",
		"> aaaa bbbb cccc dddd eeee ffff kkkk mmmm\n",
		"> quote with words\n>\n> second paragraph here ok yes\n",
	}
	nested := "> ab cd ef ik lm no pq rs\n>\n> > ab cd ef ik lm no pq rs\n"
	base := New(sampleMemories(), nil, nil, config.Config{})
	for ti, th := range themes {
		margin := quoteDocMargin(t, th)
		// Measured on Glamour 0.8: a nested quote is aligned and quoteIndent deeper
		// than its parent from this glamourW up (see glamourStyle's known limit).
		nestedMin := quoteMinWrap(margin) + 2*quoteIndent
		for pw := 1; pw <= nestedMin+margin+2*previewPad+6; pw++ {
			m := base
			m.themeIdx = ti
			m.previewW = pw
			m.renderer = nil
			m.buildRenderer()
			if m.renderer == nil {
				t.Fatalf("%s: no renderer at previewW %d", th.Name, pw)
			}
			glamourW := glamourWrap(th, viewportWidth(pw)) // the width Glamour wraps at, which the clamp is decided on
			eff := 0                                       // the indent glamourStyle applies at this width
			if glamourW >= quoteMinWrap(margin) {
				eff = quoteIndent
			}
			for _, md := range quotes {
				// A word wider than the line overflows it whatever the indent
				// (the glamourW sweep above starts where the longest word fits), so
				// only check a quote whose longest word fits.
				longest := 0
				for _, w := range strings.Fields(strings.ReplaceAll(md, ">", " ")) {
					longest = max(longest, lipgloss.Width(w))
				}
				if longest > glamourW-2*margin-eff {
					continue
				}
				out, err := m.renderer.Render(md)
				if err != nil {
					t.Fatal(err)
				}
				indent := -1
				for _, ln := range strings.Split(ansi.Strip(out), "\n") {
					if strings.TrimSpace(ln) == "" {
						continue
					}
					in := quoteLead(ln)
					if indent < 0 {
						indent = in
					}
					if in != indent {
						t.Errorf("%s previewW %d (glamourW %d): ragged quote, line at %d want %d: %q", th.Name, pw, glamourW, in, indent, ln)
					}
					if !quoteLineHasNoBar(ln) {
						t.Errorf("%s previewW %d: quote line has a bar: %q", th.Name, pw, ln)
					}
				}
				if glamourW >= quoteMinWrap(margin) && indent != margin+quoteIndent {
					t.Errorf("%s previewW %d (glamourW %d): indent %d, want %d", th.Name, pw, glamourW, indent, margin+quoteIndent)
				}
			}
			// A nested quote: the outer quote's lines stay aligned with no bar at
			// every width; the inner quote is quoteIndent deeper from nestedMin up.
			if glamourW >= quoteMinWrap(margin) {
				out, err := m.renderer.Render(nested)
				if err != nil {
					t.Fatal(err)
				}
				var outer, inner []string
				sec := &outer
				for _, ln := range strings.Split(ansi.Strip(out), "\n") {
					if strings.TrimSpace(ln) == "" {
						if len(outer) > 0 {
							sec = &inner
						}
						continue
					}
					if !quoteLineHasNoBar(ln) {
						t.Errorf("%s previewW %d: nested case has a bar: %q", th.Name, pw, ln)
					}
					*sec = append(*sec, ln)
				}
				for _, ln := range outer {
					if quoteLead(ln) != margin+quoteIndent {
						t.Errorf("%s previewW %d (glamourW %d): outer line at %d, want %d: %q", th.Name, pw, glamourW, quoteLead(ln), margin+quoteIndent, ln)
					}
				}
				if glamourW >= nestedMin {
					for _, ln := range inner {
						if quoteLead(ln) != margin+2*quoteIndent {
							t.Errorf("%s previewW %d (glamourW %d): inner line at %d, want %d (outer + quoteIndent): %q", th.Name, pw, glamourW, quoteLead(ln), margin+2*quoteIndent, ln)
						}
					}
				}
			}
		}
	}
}

// The emphasis trade-off, pinned: glamour cannot scope emphasis styling to quotes,
// and the quote's italic and dim colour cascade into it. So in Paperback and CRT an
// emphasised word is drawn exactly like the quote text around it (italic, Dim) and
// no longer stands out; in Midnight it keeps dracula's own emphasis colour (read
// from Glamour's config) and is still italic.
func TestEmphasisInQuoteTradeOff(t *testing.T) {
	const md = "> use *this* word\n"
	for _, th := range themes {
		r, err := glamour.NewTermRenderer(append(rendererOptions(th, 60), quoteTrueColor)...)
		if err != nil {
			t.Fatal(err)
		}
		out, err := r.Render(md)
		if err != nil {
			t.Fatal(err)
		}
		line := quoteLineWith(out, "this")
		if line == "" {
			t.Fatalf("%s: quote line not found in %q", th.Name, out)
		}
		// The SGR sequence that styles "this": the last escape before the word.
		at := strings.Index(line, "this")
		if at < 0 {
			t.Fatalf("%s: no %q in the quote line %q", th.Name, "this", line)
		}
		esc := strings.LastIndex(line[:at], "\x1b[")
		if esc < 0 {
			t.Fatalf("%s: no escape before %q in %q", th.Name, "this", line)
		}
		seq := line[esc:at]
		if !hasSGRParam(seq, 3) || !strings.Contains(italicText(line), "this") {
			t.Errorf("%s: emphasised word is not italic: %q", th.Name, seq)
		}
		dim := termenv.TrueColor.Color(th.Dim).Sequence(false)
		if th.Glamour == "dracula" {
			emph := styles.DraculaStyleConfig.Emph.Color
			if emph == nil {
				t.Fatal("Glamour's dracula style has no emphasis colour")
			}
			if want := termenv.TrueColor.Color(*emph).Sequence(false); !strings.Contains(seq, want) {
				t.Errorf("%s: emphasis should keep dracula's colour %s: %q", th.Name, *emph, seq)
			}
			if strings.Contains(seq, dim) {
				t.Errorf("%s: emphasis should not be the Dim colour: %q", th.Name, seq)
			}
		} else if !strings.Contains(seq, dim) {
			t.Errorf("%s: emphasis should carry the quote's Dim colour %s: %q", th.Name, th.Dim, seq)
		}
	}
}

// Inline code and a link inside a quote: on Glamour 0.8 the quote's italic cascades
// into the plain words and the link (text and URL), but glamourStyle resets it for an
// inline code span, so the code stays upright. Pinned as it is today, in every theme.
func TestInlineCodeAndLinkInQuote(t *testing.T) {
	const md = "> run `go test ./...` first, see [docs](https://example.com/d)\n"
	for _, th := range themes {
		r, err := glamour.NewTermRenderer(append(rendererOptions(th, 80), quoteTrueColor)...)
		if err != nil {
			t.Fatal(err)
		}
		out, err := r.Render(md)
		if err != nil {
			t.Fatal(err)
		}
		line := quoteLineWith(out, "run")
		if line == "" {
			t.Fatalf("%s: quote line not found in %q", th.Name, out)
		}
		it := italicText(line) // visible non-space text drawn while italic
		for _, want := range []string{"run", "first,", "docs", "https://example.com/d"} {
			if !strings.Contains(it, want) {
				t.Errorf("%s: %q is not italic in a quote (italic text: %q)", th.Name, want, it)
			}
		}
		for _, code := range []string{"go", "test", "./..."} {
			if strings.Contains(it, code) {
				t.Errorf("%s: inline code %q is italic in a quote (italic text: %q)", th.Name, code, it)
			}
		}
	}
}
