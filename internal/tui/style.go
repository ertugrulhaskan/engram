package tui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ertugrulhaskan/engram/internal/memory"
)

func typeLabel(t memory.Type) string {
	switch t {
	case memory.TypeUser:
		return "user"
	case memory.TypeFeedback:
		return "feedback"
	case memory.TypeProject:
		return "project"
	case memory.TypeReference:
		return "reference"
	default:
		return "other"
	}
}

// typeName is the badge label for a type.
func typeName(t memory.Type) string {
	if t == memory.TypeUnknown || t == "" {
		return "other"
	}
	return string(t)
}

// --- text helpers ---

func fg(c string) lipgloss.Style  { return lipgloss.NewStyle().Foreground(lipgloss.Color(c)) }
func fgb(c string) lipgloss.Style { return fg(c).Bold(true) }

// onbg styles text with an explicit surface color, for chrome that sits on a
// painted background other than the bars' Bg2 (e.g. the source strip on Bg).
func onbg(c, bg string) lipgloss.Style { return fg(c).Background(lipgloss.Color(bg)) }

func humanizeSince(t time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 48*time.Hour:
		return "yesterday"
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	case d < 28*24*time.Hour:
		return fmt.Sprintf("%dw ago", int(d.Hours()/(24*7)))
	default:
		return t.Format("Jan 2, 2006")
	}
}

// stripFirstHeading removes a leading "# ..." line (and a following blank) so
// the preview's own title isn't duplicated by the rendered body.
func stripFirstHeading(body string) string {
	lines := strings.Split(body, "\n")
	for i, ln := range lines {
		s := strings.TrimSpace(ln)
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "# ") {
			rest := lines[i+1:]
			for len(rest) > 0 && strings.TrimSpace(rest[0]) == "" {
				rest = rest[1:]
			}
			return strings.Join(rest, "\n")
		}
		break
	}
	return body
}

func clampIdx(i, n int) int {
	if i < 0 {
		return 0
	}
	if i >= n {
		if n == 0 {
			return 0
		}
		return n - 1
	}
	return i
}

// isTerminalControl reports whether r is a character a terminal acts on rather
// than prints: the C0 range, DEL, and C1. Callers decide which of \n and \t to
// keep before consulting it.
func isTerminalControl(r rune) bool {
	return r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f)
}

// sanitizeLine drops the control characters from a one-line string, turning
// tabs and newlines into a space so the width math below stays honest. A
// newline becomes a space rather than vanishing because multi-line text does
// reach one-line sinks — a git error carrying the subprocess's CombinedOutput
// is the common case — and dropping it would run the last word of one line
// into the first word of the next.
//
// engram renders files it does not own. /files lists instruction files from any
// project under scanRoots — including repositories the user has only cloned —
// and a rule file's frontmatter reaches the list as a Detail line. Neither
// glamour nor lipgloss strips an escape sequence embedded in the text they are
// handed, so without this a `globs:` value carrying an OSC sequence would reach
// the terminal verbatim and rewrite the window title (or, where OSC 52 is
// permitted, the clipboard). Sanitizing here rather than at each call site is
// deliberate: every one-line sink funnels through one of three chokepoints —
// clip for metadata, wrapPlain for dialog bodies, flashStatus for the status
// bar — so the guard covers the whole class instead of a list of call sites.
// Styling is always applied *after* each of them, so no legitimate ANSI is
// ever passed in for this to eat.
//
// Bidi overrides (U+202A-U+202E) are deliberately left alone: they are valid in
// right-to-left text, and visual deception is a different problem from terminal
// control.
func sanitizeLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' {
			return ' '
		}
		if isTerminalControl(r) {
			return -1
		}
		return r
	}, s)
}

// sanitizeBody is sanitizeLine for multi-line markdown on its way *into* the
// renderer: newlines and tabs survive because markdown uses both structurally.
// It must run before glamour, never after — glamour's own output is ANSI by
// design. It is not the whole guard: glamour can still put a control character
// into its output (see sanitizeRendered, which runs on that side).
func sanitizeBody(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if isTerminalControl(r) {
			return -1
		}
		return r
	}, s)
}

// controlRef matches a numeric character reference, decimal or hex. The ";" is
// optional because not every decoder asks for it.
var controlRef = regexp.MustCompile(`&#(?:[xX][0-9a-fA-F]+|[0-9]+);?`)

// defuseControlRefs rewrites every numeric character reference that names a
// control character (`&#27;`, `&#x1b;`, `&#7;`) so the Markdown renderer shows it
// as the text it is written as, and never decodes it into the character. It runs
// on the body after sanitizeBody and only on the way into glamour.
//
// Without it a file writes its own escape sequences in printable ASCII, which
// sanitizeBody keeps. sanitizeRendered drops all of them but SGR, and SGR is the
// one glamour's own styling is made of, so it cannot be told apart there: a file
// could conceal text (`&#27;&#91;8m`, or `&#27;[8m` in a code span) or colour it
// as the background, and the preview is where a reader checks what a file from a
// teammate or a cloned repository says. Shown as `&#27;[8m`, it is what the
// reader should see.
//
// The "&" becomes `&amp;`, which every decoder turns back into "&" exactly once.
// Where glamour decodes nothing (a fenced or indented code block, a link target)
// the rewrite is therefore visible as `&amp;#27;`. That is accepted: telling those
// places apart here would mean parsing Markdown the way glamour does, and getting
// a fence wrong would let the reference through.
// Tab and newline are left alone, as sanitizeBody leaves them; 0x80–0x9f are too,
// since decoders map those to printable Windows-1252 characters (`&#151;` is an
// em dash) and sanitizeRendered drops a real C1 anyway.
func defuseControlRefs(s string) string {
	if !strings.Contains(s, "&#") {
		return s
	}
	return controlRef.ReplaceAllStringFunc(s, func(ref string) string {
		digits, base := strings.TrimSuffix(ref[2:], ";"), 10
		if digits[0] == 'x' || digits[0] == 'X' {
			digits, base = digits[1:], 16
		}
		// A number past 32 bits names no character, but it is rewritten too: a
		// decoder that wraps on overflow (Go's html.UnescapeString, which glamour
		// uses for a code span) reads &#4294967323; (2^32+27) as ESC.
		n, err := strconv.ParseUint(digits, base, 32)
		if err == nil && (n == '\t' || n == '\n' || (n >= 0x20 && n != 0x7f)) {
			return ref // provably not a control character
		}
		return "&amp;" + ref[1:]
	})
}

// sanitizeRendered is the guard on glamour's *output*: it keeps the text, newlines,
// tabs and SGR styling (ESC [ … m, the only escape glamour emits on purpose) and
// drops every other escape sequence and control character.
//
// Two things reach glamour's output that sanitizeBody cannot stop on the way in:
//
//   - Glamour v2 wraps each Markdown link's text and URL in an OSC 8 hyperlink, and
//     the target comes from the Markdown, which may be a file from a repository the
//     user has only cloned: `[https://example.com](file:///…)` would make text that
//     reads as one URL open another, of any scheme, in a terminal that follows OSC 8
//     links. engram keeps what it showed on Glamour 0.8 instead: the link text and
//     its URL as plain styled text, nothing clickable.
//   - Glamour decodes HTML character references, so `&#27;` in the Markdown, which
//     is printable ASCII and passes sanitizeBody, becomes a live ESC in the output.
//     A file could build any sequence that way: a DCS, an APC (a Kitty image), a
//     cursor move.
//
// A string sequence (OSC ESC ], DCS ESC P, SOS ESC X, PM ESC ^, APC ESC _) goes with
// its payload, up to ESC \ or, for an OSC, BEL. One that never ends, or that runs
// into another ESC first (which is where a terminal gives up on it too), loses only
// its two-byte introducer: the rest is then plain text, and stays visible. Without
// that rule a file could hide text: glamour closes any open hyperlink at the end of
// each line, and an unfinished OSC would pair with that closer and take everything
// between them.
//
// It is the second guard for that case, not the first: defuseControlRefs stops a
// file's `&#27;` becoming an ESC at all, and has to, because an SGR is kept here
// whoever wrote it. This one holds for whatever else puts a control character
// into glamour's output.
//
// A byte that is not valid UTF-8 comes out as U+FFFD, as sanitizeBody's strings.Map
// writes it. Kept raw, two such bytes could meet across a dropped sequence and form
// a C1 control (0xC2, a dropped OSC, 0x9B).
func sanitizeRendered(s string) string {
	if utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool { return r != '\n' && r != '\t' && isTerminalControl(r) }) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] != 0x1b {
			r, size := utf8.DecodeRuneInString(s[i:])
			if r == '\n' || r == '\t' || !isTerminalControl(r) {
				b.WriteRune(r) // not s[i:i+size]: an invalid byte becomes U+FFFD
			}
			i += size
			continue
		}
		i++ // the ESC itself is never kept on its own
		if i == len(s) {
			break
		}
		switch c := s[i]; {
		case c == '[':
			// A CSI: parameter bytes 0x30–0x3f, intermediates 0x20–0x2f, one final
			// byte 0x40–0x7e. Kept only as a plain SGR: digits, ';' and ':' then 'm'.
			j, sgr := i+1, true
			for j < len(s) && s[j] >= 0x20 && s[j] <= 0x3f {
				if !(s[j] >= '0' && s[j] <= '9') && s[j] != ';' && s[j] != ':' {
					sgr = false
				}
				j++
			}
			if j < len(s) && s[j] >= 0x40 && s[j] <= 0x7e {
				if sgr && s[j] == 'm' {
					b.WriteString(s[i-1 : j+1])
				}
				j++
			}
			i = j
		case c == ']' || c == 'P' || c == 'X' || c == '^' || c == '_':
			i++
			for j := i; j < len(s); j++ {
				if s[j] == 0x07 && c == ']' {
					i = j + 1
					break
				}
				if s[j] == 0x1b {
					if j+1 < len(s) && s[j+1] == '\\' {
						i = j + 2
					}
					break // any other ESC starts a new sequence: this one never ended
				}
			}
		default:
			// A plain escape: intermediates 0x20–0x2f, then one final byte 0x30–0x7e.
			j := i
			for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
				j++
			}
			if j < len(s) && s[j] >= 0x30 && s[j] <= 0x7e {
				j++
			}
			i = j
		}
	}
	return b.String()
}

// clip truncates s to at most w display columns, appending an ellipsis when it
// had to cut. Control characters are stripped first — see sanitizeLine — which
// also keeps the width measurement honest, since an escape sequence would
// otherwise be counted as printable columns it never occupies.
//
// Width here, and in every helper that pads or wraps, is ansi.StringWidth: the
// grapheme-cluster ruler the painter (paintLine, overlay) and lipgloss use. A
// per-rune measure disagrees with it on an emoji written with a variation
// selector (⚠️ is one cell to it and two on screen), and a row padded by one
// ruler and painted by the other came out a cell wide, with the last cell of
// its right-hand column cut off.
func clip(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = sanitizeLine(s)
	if ansi.StringWidth(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

// padRight clips s to w display columns then right-pads to exactly w.
func padRight(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = clip(s, w)
	return s + spaces(w-ansi.StringWidth(s))
}

// padLeft clips s to w display columns then left-pads to exactly w.
func padLeft(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = clip(s, w)
	return spaces(w-ansi.StringWidth(s)) + s
}

// padTo right-pads a possibly-styled string to width w (display columns).
func padTo(s string, w int) string {
	gap := w - lipgloss.Width(s)
	if gap < 0 {
		return s
	}
	return s + spaces(gap)
}

func spaces(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat(" ", n)
}
