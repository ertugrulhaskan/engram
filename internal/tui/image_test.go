package tui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/glamour/v2"
	"github.com/charmbracelet/x/ansi"
)

// The preview never draws an image: rendererOptions sets Glamour's image protocol
// to text only, so an image in a Markdown body (which may come from a repository
// the user has only cloned) renders as its alt text and path, and Glamour never
// opens the file. A real PNG on disk is the fixture, so a protocol that loads
// images would draw it and fail here (no Kitty APC, no Sixel DCS in the output).
func TestPreviewRendersImagesAsText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pixel.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	md := "Before ![a pixel](" + path + ") after.\n"
	for _, th := range themes {
		r, err := glamour.NewTermRenderer(rendererOptions(th, 80)...)
		if err != nil {
			t.Fatal(err)
		}
		out, err := r.Render(md)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "\x1b_G") || strings.Contains(out, "\x1bP") {
			t.Errorf("%s: the preview drew the image (a Kitty or Sixel sequence is in the output) instead of naming it", th.Name)
		}
		if !strings.Contains(ansi.Strip(out), "a pixel") {
			t.Errorf("%s: the image's alt text is missing: %q", th.Name, ansi.Strip(out))
		}
	}
}
