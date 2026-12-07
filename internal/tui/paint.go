package tui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// The paint layer: the redesign fills every cell with a theme surface color
// (list = Bg, preview/dialogs = BgPane, bars = Bg2) so all three themes —
// including the light Paperback — render identically regardless of the
// terminal's own colors. lipgloss styles close every span with a full SGR
// reset, which would punch holes back to the terminal background; paintLine
// re-asserts the surface color after each reset instead.

// bgSeq returns the raw SGR sequence that sets background color c (a theme hex
// colour) at full fidelity, or "" for no colour. Lip Gloss v2 styles render at
// full fidelity too; Bubble Tea v2 downsamples the whole frame to the terminal's
// colour profile when it draws it (and strips colour under NO_COLOR), so nothing
// here depends on the profile.
func bgSeq(c string) string {
	if c == "" {
		return ""
	}
	return ansi.Style{}.BackgroundColor(lipgloss.Color(c)).String()
}

// paintLine makes line exactly w display cells over background bg: opens the
// background up front, re-asserts it after every SGR reset, and pads the tail
// with bg-filled cells (a reset first, so a span left open by glamour can't
// tint the padding). Segments that set their own background (the selected
// row's Sel, sync pills, code chips) win as usual — their explicit bg comes
// after any reset. With no colour (bg "") it degrades to plain clamp-and-pad.
func paintLine(line string, w int, bg string) string {
	seq := bgSeq(bg)
	if seq == "" {
		if lw := ansi.StringWidth(line); lw > w {
			return ansi.Truncate(line, w, "")
		} else {
			return line + spaces(w-lw)
		}
	}
	line = strings.ReplaceAll(line, "\x1b[0m", "\x1b[0m"+seq)
	line = strings.ReplaceAll(line, "\x1b[m", "\x1b[m"+seq)
	line = seq + line
	if lw := ansi.StringWidth(line); lw > w {
		return ansi.Truncate(line, w, "") + ansi.ResetStyle
	} else {
		return line + ansi.ResetStyle + seq + spaces(w-lw) + ansi.ResetStyle
	}
}

// paintBlock paints every line of a multi-line block to exactly w cells over bg.
func paintBlock(block string, w int, bg string) string {
	lines := strings.Split(block, "\n")
	for i, ln := range lines {
		lines[i] = paintLine(ln, w, bg)
	}
	return strings.Join(lines, "\n")
}

// --- scrim ---

// sgrSeq matches one SGR escape sequence.
var sgrSeq = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func hexRGB(c string) (r, g, b int, ok bool) {
	if len(c) != 7 || c[0] != '#' {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(c[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return int(v >> 16), int(v >> 8 & 0xff), int(v & 0xff), true
}

// scrimAmount is how far the backdrop's colors slide toward the surface color
// while a dialog floats — the terminal approximation of the prototype's
// alpha scrim. Hues stay recognizable, contrast recedes.
const scrimAmount = 0.55

// xterm256RGB is the RGB of a 256-colour palette index from 16 up: the standard
// xterm 6x6x6 cube (16-231) and grey ramp (232-255), which every terminal draws
// the same. Indices 0-15 are the user's own terminal palette, whose RGB engram
// cannot know, so ok is false for them.
func xterm256RGB(n int) (r, g, b int, ok bool) {
	switch {
	case n >= 16 && n <= 231:
		level := func(v int) int {
			if v == 0 {
				return 0
			}
			return 55 + 40*v
		}
		n -= 16
		return level(n / 36), level(n / 6 % 6), level(n % 6), true
	case n >= 232 && n <= 255:
		g := 8 + 10*(n-232)
		return g, g, g, true
	}
	return 0, 0, 0, false
}

// dimFrame is the scrim: the foreground and background colour runs in the
// already-painted frame are blended toward the theme surface, so the page
// visibly recedes behind a floating dialog while keeping its hues. Bare
// resets get the blended default foreground appended, so unstyled text (most
// glamour body copy) dims too. Only a truecolor terminal gets the scrim — on
// downsampled or stripped profiles the frame passes through, and the opaque
// dialog panel alone separates overlay from page. The frame is not downsampled
// before this (Bubble Tea v2 does that at output); the profile is the
// terminal's, which Bubble Tea v2 reports in a ColorProfileMsg (colorProfile).
//
// engram's own colours are truecolor runs (38;2;r;g;b, 48;2;r;g;b). Glamour's
// styles also emit 256-colour runs (38;5;n, 48;5;n): all of Paperback's and CRT's
// preview colours, and every theme's code blocks. From index 16 up those are
// blended like truecolor, through xterm256RGB, and written back as truecolor.
// Indices 0-15 are the terminal's own palette, of unknown RGB, so they pass
// through undimmed (no shipped theme's Glamour style emits one;
// TestGlamourStylesUseNoTerminalPaletteColours checks). Every colour run is read
// as one parameter, whatever its values, so a 0 inside one (38;5;0, 48;2;0;0;0)
// is never mistaken for a reset; an underline colour (58;…) is kept as it is, and
// so is a malformed run with the rest of its sequence. Not dimmed: the basic
// colours (30-37, 40-47, 90-97, 100-107), 39 and 49, and the colon forms
// (38:5:n), none of which engram or Glamour emit.
func (m Model) dimFrame(frame string) string {
	if m.colorProfile != colorprofile.TrueColor {
		return frame
	}
	t := m.theme()
	baseR, baseG, baseB, ok := hexRGB(t.Bg)
	if !ok {
		return frame
	}
	mix := func(a, b int) int { return int(float64(a)*(1-scrimAmount) + float64(b)*scrimAmount + 0.5) }
	blendParams := func(kind string, r, g, b int) string {
		return fmt.Sprintf("%s;2;%d;%d;%d", kind, mix(r, baseR), mix(g, baseG), mix(b, baseB))
	}
	defFgR, defFgG, defFgB, _ := hexRGB(t.Fg)
	defFg := blendParams("38", defFgR, defFgG, defFgB)

	return sgrSeq.ReplaceAllStringFunc(frame, func(seq string) string {
		ps := strings.Split(strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b["), "m"), ";")
		out := make([]string, 0, len(ps)+1)
		for i := 0; i < len(ps); i++ {
			p := ps[i]
			if p == "38" || p == "48" || p == "58" {
				switch {
				// A truecolor run: 38;2;r;g;b or 48;2;r;g;b → blend toward Bg.
				case i+4 < len(ps) && ps[i+1] == "2":
					if p == "58" {
						out = append(out, ps[i:i+5]...)
					} else {
						r, _ := strconv.Atoi(ps[i+2])
						g, _ := strconv.Atoi(ps[i+3])
						b, _ := strconv.Atoi(ps[i+4])
						out = append(out, blendParams(p, r, g, b))
					}
					i += 4
					continue
				// A 256-colour run: 38;5;n or 48;5;n → blend from index 16 up.
				case i+2 < len(ps) && ps[i+1] == "5":
					n, err := strconv.Atoi(ps[i+2])
					if r, g, b, ok := xterm256RGB(n); ok && err == nil && p != "58" {
						out = append(out, blendParams(p, r, g, b))
					} else {
						out = append(out, ps[i:i+3]...)
					}
					i += 2
					continue
				// Any other or cut-short colour run: keep it and the rest of the
				// sequence as they are, so none of its values is read as a reset.
				default:
					out = append(out, ps[i:]...)
					return "\x1b[" + strings.Join(out, ";") + "m"
				}
			}
			out = append(out, p)
			// A reset restores the terminal default fg; follow it with the blended
			// default so unstyled backdrop text dims like everything else.
			if p == "0" || p == "" {
				out = append(out, defFg)
			}
		}
		return "\x1b[" + strings.Join(out, ";") + "m"
	})
}
