package team

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/ertugrulhaskan/engram/internal/memory"
)

// TestStoreLastChange promotes a memory into a scratch store and asserts the
// reported time matches the promote commit — and that failures (unknown id,
// empty id) come back as errors, never as fabricated times.
func TestStoreLastChange(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	hermeticGitEnv(t, root)
	bare := filepath.Join(root, "remote.git")
	gitT(t, "", "init", "--bare", bare)
	if err := InitTeam("file://" + bare); err != nil {
		t.Fatalf("InitTeam: %v", err)
	}

	localMem := filepath.Join(root, "myproj", "memory")
	if err := os.MkdirAll(localMem, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(localMem, "note.md")
	raw := "---\nname: note\n---\n# note\n\nbody\n"
	if err := os.WriteFile(p, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	before := time.Now().Add(-time.Minute)
	if _, err := promote(p, "github.com/acme/app"); err != nil {
		t.Fatalf("Promote: %v", err)
	}

	stamped, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	meta, ok, err := memory.ReadEngram(string(stamped))
	if err != nil || !ok || meta.ID == "" {
		t.Fatalf("promoted file has no engram id (ok=%v err=%v)", ok, err)
	}

	got, err := StoreLastChange(meta.ID)
	if err != nil {
		t.Fatalf("StoreLastChange: %v", err)
	}
	if got.Before(before) || got.After(time.Now().Add(time.Minute)) {
		t.Errorf("store time %v not within the promote window", got)
	}

	if _, err := StoreLastChange("no-such-id"); err == nil {
		t.Error("unknown id: want error, got a time")
	}
	if _, err := StoreLastChange(""); err == nil {
		t.Error("empty id: want error, got a time")
	}
}

// One id can sit under global/ and projects/<key>/ at once, and the [behind]
// badge reads the store as moved when ANY copy moved (relationOf). The time has
// to follow the same rule: the last change to any copy. Taking the first copy
// the walk met stamped a project copy that changed today with the date of an
// untouched global one.
func TestStoreLastChangeFollowsTheNewestCopyOfAnID(t *testing.T) {
	_, _, writeMem := batchStore(t)
	mem := writeMem("note.md", "shared")

	older := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 2, 9, 12, 0, 0, 0, time.UTC)
	t.Setenv("GIT_COMMITTER_DATE", older.Format(time.RFC3339))
	if _, err := promote(mem, "global"); err != nil {
		t.Fatalf("promote to global: %v", err)
	}
	t.Setenv("GIT_COMMITTER_DATE", newer.Format(time.RFC3339))
	if _, err := promote(mem, "github.com/acme/app"); err != nil {
		t.Fatalf("promote to the project: %v", err)
	}

	raw, err := os.ReadFile(mem)
	if err != nil {
		t.Fatal(err)
	}
	meta, _, _ := memory.ReadEngram(string(raw))
	got, err := StoreLastChange(meta.ID)
	if err != nil {
		t.Fatalf("StoreLastChange: %v", err)
	}
	if !got.Equal(newer) {
		t.Errorf("store time = %v, want the newer copy's %v", got.UTC(), newer)
	}
}
