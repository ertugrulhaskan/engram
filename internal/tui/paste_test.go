package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Bubble Tea v2 delivers a bracketed paste as a tea.PasteMsg, not as a key press,
// so the text inputs only see it if Update routes it to them (dispatchPaste). Paste
// into each of the three inputs, through the same keys a user presses to open them,
// and check the text lands in the input that has focus and nowhere else.
func TestPasteReachesTheFocusedInput(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	paste := tea.PasteMsg{Content: "roadmap"}

	cases := []struct {
		name  string
		open  tea.Msg
		mode  mode
		value func(Model) string
	}{
		{"filter", textKey("/"), modeFilter, func(m Model) string { return m.search.Value() }},
		{"palette", tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl}, modePalette, func(m Model) string { return m.palette.Value() }},
		{"new memory", textKey("n"), modeNew, func(m Model) string { return m.input.Value() }},
	}
	for _, c := range cases {
		var tm tea.Model = ready(t)
		tm, _ = tm.Update(c.open)
		if got := tm.(Model).mode; got != c.mode {
			t.Fatalf("%s: opening key left mode %v, want %v", c.name, got, c.mode)
		}
		tm, _ = tm.Update(paste)
		m := tm.(Model)
		if got := c.value(m); got != paste.Content {
			t.Errorf("%s: input holds %q after the paste, want %q", c.name, got, paste.Content)
		}
		for _, other := range cases {
			if other.name != c.name && other.value(m) != "" {
				t.Errorf("%s: the paste also reached the %s input (%q)", c.name, other.name, other.value(m))
			}
		}
	}

	// The filter re-filters on a paste as it does on typing: the one sample memory
	// whose title holds "roadmap" is the only row left.
	var tm tea.Model = ready(t)
	tm, _ = tm.Update(textKey("/"))
	tm, _ = tm.Update(paste)
	if got := tm.(Model).shownCount(); got != 1 {
		t.Errorf("filter pasted %q shows %d memories, want 1", paste.Content, got)
	}

	// Outside an input a paste does nothing, as a v1 paste matched no key binding.
	before := ready(t)
	after, _ := before.Update(paste)
	if am := after.(Model); am.mode != before.mode || am.search.Value() != "" || am.cursor != before.cursor {
		t.Errorf("a paste in normal mode changed the model (mode %v, filter %q, cursor %d)", am.mode, am.search.Value(), am.cursor)
	}
}
