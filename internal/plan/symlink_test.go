package plan

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The poll must notice an edit made through a symlinked plan file. Signature
// used the link's own mtime and size, so such an edit never reloaded.
func TestSignatureSeesEditThroughSymlinkedPlan(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	target := filepath.Join(outside, "p.md")
	if err := os.WriteFile(target, []byte("# Plan\nv1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "p.md")); err != nil {
		t.Fatal(err)
	}
	before, err := Signature(dir)
	if err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(2 * time.Second)
	if err := os.WriteFile(target, []byte("# Plan\nv2, longer\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(target, later, later)
	if after, _ := Signature(dir); after == before {
		t.Error("Signature did not change after an edit through the symlink")
	}
}

// Discover must date a symlinked plan by its target, as Signature does. It
// took the time from the directory entry, which is the link's own, so an edit
// through the link reloaded the list (Signature saw it) but left the plan with
// its old age and its old place in the newest-first order.
func TestDiscoverDatesASymlinkedPlanByItsTarget(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	target := filepath.Join(outside, "linked.md")
	if err := os.WriteFile(target, []byte("# Linked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "linked.md")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	plain := filepath.Join(dir, "plain.md")
	if err := os.WriteFile(plain, []byte("# Plain\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The link itself is the newest thing here; the file behind it the oldest.
	old := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	mid := time.Now().Add(-24 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(target, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(plain, mid, mid); err != nil {
		t.Fatal(err)
	}

	plans, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 2 || plans[0].Title != "Plain" || plans[1].Title != "Linked" {
		t.Fatalf("order = %v, want Plain (newer) then Linked", titles(plans))
	}
	if !plans[1].Modified.Equal(old) {
		t.Errorf("linked plan dated %v, want its target's %v", plans[1].Modified, old)
	}

	// An edit through the link moves it to the top.
	now := time.Now().Truncate(time.Second)
	if err := os.Chtimes(target, now, now); err != nil {
		t.Fatal(err)
	}
	plans, err = Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	if plans[0].Title != "Linked" {
		t.Errorf("after the edit, order = %v, want Linked first", titles(plans))
	}
}

// A plan with no heading whose name is only separators still gets a title:
// its file name. An empty one made a blank row in the list.
func TestTitleFallsBackToTheFileName(t *testing.T) {
	for name, want := range map[string]string{
		"_.md":             "_.md",
		"--.md":            "--.md",
		".md":              ".md",
		"misty-gem.md":     "Misty Gem",
		"already_fine.md":  "Already Fine",
		"école-notes.md":   "École Notes",
		"single.md":        "Single",
		"-leading-dash.md": "Leading Dash",
	} {
		if got := titleOf("no heading here\n", name); got != want {
			t.Errorf("titleOf(%q) = %q, want %q", name, got, want)
		}
	}
}
