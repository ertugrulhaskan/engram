package tui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// colorParams is the SGR parameter run (no ESC [ or m) that sets hex as the
// foreground, or the background when bg is true, the way Lip Gloss v2 and Glamour
// v2 write it: through x/ansi, at full fidelity, whatever the terminal is. Bubble
// Tea downsamples later, at output. Lip Gloss v1 went through termenv, whose float
// round trip could be one off on a channel; v2 writes the hex's own bytes.
func colorParams(hex string, bg bool) string {
	st := ansi.Style{}.ForegroundColor(lipgloss.Color(hex))
	if bg {
		st = ansi.Style{}.BackgroundColor(lipgloss.Color(hex))
	}
	return strings.TrimSuffix(strings.TrimPrefix(st.String(), "\x1b["), "m")
}

// eachSGRParam calls fn, in order, for every SGR parameter that is a whole
// parameter of its own: a colour's components (38;2;r;g;b, 38;5;n, and the 38/48/58
// itself) are skipped, and a colon run (38:2::r:g:b, or 4:3 for a curly underline)
// counts as part of its first parameter and is skipped too.
func eachSGRParam(params ansi.Params, fn func(v int)) {
	skip := 0      // components of a semicolon-form colour still to pass over
	mode := false  // the next param is the colour mode (2 = RGB, 5 = indexed)
	inSub := false // inside a colon-separated run, which belongs to one parameter
	params.ForEach(0, func(_, v int, hasMore bool) {
		switch {
		case inSub:
			inSub = hasMore
		case hasMore:
			inSub = true
		case mode:
			mode = false
			if v == 2 {
				skip = 3
			} else {
				skip = 1
			}
		case skip > 0:
			skip--
		case v == 38 || v == 48 || v == 58:
			mode = true
		default:
			fn(v)
		}
	})
}

// sgrHas reports whether the SGR parameters carry param as a whole parameter (so
// 3 is italic, but not the 3 in a colour's 38;2;92;87;3). See eachSGRParam.
func sgrHas(params ansi.Params, param int) bool {
	found := false
	eachSGRParam(params, func(v int) { found = found || v == param })
	return found
}

// hasSGRParam reports whether any SGR sequence in s carries param (see sgrHas),
// read with x/ansi's parser.
func hasSGRParam(s string, param int) bool {
	found := false
	p := ansi.NewParser()
	p.SetHandler(ansi.Handler{HandleCsi: func(cmd ansi.Cmd, params ansi.Params) {
		if cmd.Final() == 'm' && cmd.Prefix() == 0 && cmd.Intermediate() == 0 && sgrHas(params, param) {
			found = true
		}
	}})
	p.Parse([]byte(s))
	return found
}

// italicText returns the visible, non-space text of s that is drawn while italic
// (SGR 3) is on. Glamour pads quote lines with italic spaces, which are
// invisible, so only the non-space text says whether a span really reads italic.
func italicText(s string) string {
	var out strings.Builder
	italic := false
	p := ansi.NewParser()
	p.SetHandler(ansi.Handler{
		Print: func(r rune) {
			if italic && r != ' ' {
				out.WriteRune(r)
			}
		},
		HandleCsi: func(cmd ansi.Cmd, params ansi.Params) {
			if cmd.Final() != 'm' || cmd.Prefix() != 0 || cmd.Intermediate() != 0 {
				return
			}
			if len(params) == 0 {
				italic = false // a bare ESC[m is a reset
				return
			}
			// Walk the parameters in order, so ESC[0;3m turns italic on and
			// ESC[3;23m leaves it off.
			eachSGRParam(params, func(v int) {
				switch v {
				case 0, 23:
					italic = false
				case 3:
					italic = true
				}
			})
		},
	})
	p.Parse([]byte(s))
	return out.String()
}

// hasSGRParam must see a real italic and ignore a 3 inside a colour, in both
// the semicolon and colon forms.
func TestHasSGRParam(t *testing.T) {
	for _, c := range []struct {
		in   string
		want bool
	}{
		{"\x1b[3m", true},
		{"\x1b[38;5;234;3m", true},
		{"\x1b[38;2;92;87;3m", false},
		{"\x1b[38:2::92:87:3m", false},
		{"\x1b[38:2::92:87:3;3m", true},
		{"\x1b[38;5;3m", false},
		{"\x1b[1;3m", true},
		{"\x1b[23m", false},
		{"\x1b[4:3m", false},
		{"\x1b[4:3;3m", true},
		{"plain", false},
	} {
		if got := hasSGRParam(c.in, 3); got != c.want {
			t.Errorf("hasSGRParam(%q, 3) = %v, want %v", c.in, got, c.want)
		}
	}
}

// italicText must follow the SGR parameters in order.
func TestItalicText(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"\x1b[3mab\x1b[0m", "ab"},
		{"\x1b[0;3mab\x1b[0m", "ab"},
		{"\x1b[3;23mab\x1b[0m", ""},
		{"\x1b[3m\x1b[23mab", ""},
		{"\x1b[38;2;92;87;3mab", ""},
		{"\x1b[3m \x1b[0m", ""},
		{"\x1b[3mab\x1b[mcd", "ab"},
	} {
		if got := italicText(c.in); got != c.want {
			t.Errorf("italicText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
