package tui

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// placeOverlay composites fg on top of bg starting at cell (x, y), preserving
// the ANSI styling of the surrounding background. Each overlaid row is rebuilt
// as [bg left of the box] + [box line] + [bg right of the box]; the right cut
// re-emits the background's active SGR so its colors survive the splice. This is
// what lets the command palette float over the panes like a VS Code dialog
// instead of replacing them.
func placeOverlay(x, y int, fg, bg string) string {
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	fgLines := strings.Split(fg, "\n")
	bgLines := strings.Split(bg, "\n")

	var b strings.Builder
	for i, bgLine := range bgLines {
		if i > 0 {
			b.WriteByte('\n')
		}
		if i < y || i >= y+len(fgLines) {
			b.WriteString(bgLine)
			continue
		}
		fgLine := fgLines[i-y]
		fgW := ansi.StringWidth(fgLine)

		left := ansi.Truncate(bgLine, x, "")
		if lw := ansi.StringWidth(left); lw < x {
			left += strings.Repeat(" ", x-lw)
		}
		b.WriteString(left)
		b.WriteString(fgLine)
		b.WriteString(cutLeft(bgLine, x+fgW))
	}
	return b.String()
}

// cutLeft drops the first cutWidth display cells from s, keeping the remainder's
// ANSI styling intact by re-emitting the SGR run active at the cut point. Text is
// measured a grapheme cluster at a time, with x/ansi's grapheme width, the ruler
// ansi.Truncate (the left half of the splice) and ansi.StringWidth use (a byte that
// is not valid UTF-8 counts 0 cells, as ansi.StringWidth counts it), so a ZWJ
// emoji sequence or an emoji with VS16 counts as the 2 cells the rest of the frame
// gives it, not the sum of its runes. A cluster straddling the boundary is
// replaced by spaces for its kept cells, never printed in part, so columns stay
// aligned.
//
// Escape sequences are read as x/ansi reads them, so they count no cells. A CSI
// (ESC [ … final byte) is styling: an SGR before the cut joins the active run, a
// reset clears it. A plain escape is ESC, any intermediates (0x20–0x2f) and one
// final byte (0x30–0x7e). An ESC inside an unfinished CSI or plain escape starts a
// new sequence, and one cut short by anything else is dropped without being
// printed, the rune that cut it short read again as text. An OSC (ESC ] … ended
// by BEL or ESC \) is a string, whose ']' and text are not a CSI's and must not be
// counted as cells. Glamour v2 writes one around each Markdown link (OSC 8, a
// terminal hyperlink); the preview strips those today (sanitizeRendered), so this
// is the guard for a frame that holds one anyway, never counting its URI as cells
// or printing it. The last OSC 8 before the cut is re-emitted with the SGR run,
// so link text that continues past the cut stays a link; a link closed before the
// cut re-emits only its close, which does nothing. Other OSCs before the cut are
// dropped, like the cells they sit among. The other string sequences (DCS ESC P,
// SOS ESC X, PM ESC ^, APC ESC _, such as a Kitty image) are read the same way,
// ended by ESC \ only, as x/ansi reads them, and never counted as cells; nothing
// engram draws emits one today.
func cutLeft(s string, cutWidth int) string {
	if cutWidth <= 0 {
		return s
	}
	const (
		text   = iota
		esc    // after ESC
		csi    // inside ESC [ …
		osc    // inside ESC ] … (or another string sequence, ESC P, X, ^ or _)
		oscEsc // ESC inside an OSC: ESC \ ends it
	)
	var (
		pos    int
		state  = text
		seq    strings.Builder // escape sequence currently being read
		active strings.Builder // SGR runs active since the last reset
		link   string          // the last OSC 8 hyperlink sequence before the cut
		out    strings.Builder
		open   bool // started emitting kept content?
		// belEnds: the string sequence being read is an OSC, which BEL ends too.
		belEnds bool
	)
	endSeq := func(isOSC bool) {
		state = text
		e := seq.String()
		switch {
		case open:
			out.WriteString(e)
		case isOSC:
			if strings.HasPrefix(e, "\x1b]8;") {
				link = e
			}
		case e == "\x1b[0m" || e == "\x1b[m":
			active.Reset()
		case strings.HasPrefix(e, "\x1b["):
			active.WriteString(e)
		}
	}
	for i := 0; i < len(s); {
		if state == text && s[i] != 0x1b {
			cluster, w := ansi.FirstGraphemeCluster(s[i:], ansi.GraphemeWidth)
			if r, size := utf8.DecodeRuneInString(s[i:]); r == utf8.RuneError && size == 1 {
				// A byte that is not UTF-8: ansi.StringWidth counts it as no cells.
				cluster, w = s[i:i+1], 0
			}
			i += len(cluster)
			if pos+w <= cutWidth { // fully before the cut: drop
				pos += w
				continue
			}
			if !open {
				out.WriteString(link)
				out.WriteString(active.String())
				open = true
			}
			if pos < cutWidth { // a wide cluster straddles the boundary
				out.WriteString(strings.Repeat(" ", pos+w-cutWidth))
			} else {
				out.WriteString(cluster)
			}
			pos += w
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		switch state {
		case esc:
			// Nothing engram renders emits a plain escape (ESC, any 0x20–0x2f
			// intermediates, one final byte in 0x30–0x7e), but it is read the way
			// ansi.StringWidth reads it, so both halves of a splice agree on width.
			first := seq.Len() == 1 // r comes straight after the ESC
			switch {
			case first && r == '[':
				seq.WriteRune(r)
				state = csi
			case first && (r == ']' || r == 'P' || r == 'X' || r == '^' || r == '_'):
				// OSC, and DCS, SOS, PM, APC, read the same way
				seq.WriteRune(r)
				state = osc
				belEnds = r == ']' // only an OSC may end at BEL; the others need ESC \
			case r >= 0x20 && r <= 0x2f: // an intermediate byte: the final is still to come
				seq.WriteRune(r)
			case r >= 0x30 && r <= 0x7e: // the final byte
				seq.WriteRune(r)
				endSeq(false)
			case r == 0x1b: // a new ESC drops the unfinished escape and starts over
				seq.Reset()
				seq.WriteRune(r)
			default:
				// Anything else is not part of the escape (a control byte, or a
				// rune past ASCII, which takes cells): drop the unfinished escape
				// and read the rune again as text. The escape's bytes are not
				// written out: a terminal handed a bare ESC would take the next
				// rune as its final byte and draw one cluster fewer than counted.
				state = text
				i -= size
			}
			continue
		case csi:
			if r == 0x1b { // a new ESC drops the unfinished CSI and starts over
				state = esc
				seq.Reset()
				seq.WriteRune(r)
				continue
			}
			seq.WriteRune(r)
			// A CSI sequence ends at the first byte in 0x40–0x7e AFTER the '['
			// introducer. '[' itself (0x5b) is in that range but must NOT be
			// treated as the terminator, or the SGR parameters get counted as
			// visible width and the splice width math breaks.
			if r >= 0x40 && r <= 0x7e {
				endSeq(false)
			}
			continue
		case osc, oscEsc:
			seq.WriteRune(r)
			switch {
			case (r == 0x07 && belEnds) || (state == oscEsc && r == '\\'):
				endSeq(true)
			case r == 0x1b:
				state = oscEsc
			default:
				state = osc
			}
			continue
		}
		// state is text and r is ESC: the start of an escape sequence.
		state = esc
		seq.Reset()
		seq.WriteRune(r)
	}
	return out.String()
}
