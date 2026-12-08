package team

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ertugrulhaskan/engram/internal/memory"
)

// A shared memory of project A is copied into project B (`cp`, so the engram id
// comes along) and promoted from B to the same placement. A's local file still
// exists, so the store copy of it must survive: renamedFrom and copiedFrom only
// look for the old name beside the promoted file, in B's folder.
func TestPromoteOfACopyInAnotherProjectKeepsTheOriginalsStoreCopy(t *testing.T) {
	root, bare, writeMem := batchStore(t)

	a := writeMem("a.md", "shared from project A")
	if _, err := Promote(a, "global"); err != nil {
		t.Fatalf("promote from A: %v", err)
	}
	if !remoteHas(t, root, bare, filepath.Join("global", "a.md")) {
		t.Fatal("setup: global/a.md did not reach the remote")
	}

	// Project B gets a byte-for-byte copy of A's stamped file under another name.
	raw, err := os.ReadFile(a)
	if err != nil {
		t.Fatal(err)
	}
	memDirB := filepath.Join(root, "projB", "memory")
	if err := os.MkdirAll(memDirB, 0o755); err != nil {
		t.Fatal(err)
	}
	b := filepath.Join(memDirB, "b.md")
	if err := os.WriteFile(b, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := Promote(b, "global"); err != nil {
		t.Fatalf("promote from B: %v", err)
	}

	if _, err := os.Stat(a); err != nil {
		t.Fatalf("setup: A's local file is gone: %v", err)
	}
	if !remoteHas(t, root, bare, filepath.Join("global", "b.md")) {
		t.Error("global/b.md is missing from the remote")
	}
	if !remoteHas(t, root, bare, filepath.Join("global", "a.md")) {
		t.Error("global/a.md was removed from the remote although A still has a.md locally")
	}
}

// cloneRename shares old-name.md under placement from one project, drops a
// byte-identical copy of it in a second project folder (what a pull into a second
// clone of the repo writes) and renames the first project's file, then promotes
// the renamed file with cloneDirs as given. It returns the old id, the new file's
// id and what the remote holds afterwards.
func cloneRename(t *testing.T, placement string, listClone bool) (oldID, newID string, root, bare string) {
	t.Helper()
	root, bare, writeMem := batchStore(t)
	old := writeMem("old-name.md", "shared")
	if _, err := Promote(old, placement); err != nil {
		t.Fatalf("first promote: %v", err)
	}
	raw, err := os.ReadFile(old)
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := memory.ReadEngram(string(raw))
	oldID = m.ID

	cloneDir := filepath.Join(root, "clone2", "memory")
	if err := os.MkdirAll(cloneDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cloneDir, "old-name.md"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	renamed := filepath.Join(filepath.Dir(old), "new-name.md")
	if err := os.Rename(old, renamed); err != nil {
		t.Fatal(err)
	}
	item := PromoteItem{Path: renamed, Placement: placement}
	if listClone {
		item.CloneDirs = []string{cloneDir}
	}
	if _, err := PromoteBatch([]PromoteItem{item}); err != nil {
		t.Fatalf("promote after rename: %v", err)
	}
	raw, err = os.ReadFile(renamed)
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ = memory.ReadEngram(string(raw))
	return oldID, m.ID, root, bare
}

// A second clone of the same repo is not a copy: Pull keeps it in step by id, so
// the rename moves the store copy and the id stays.
func TestRenameWithASecondCloneMovesTheStoreCopy(t *testing.T) {
	const key = "github.com/acme/app"
	oldID, newID, root, bare := cloneRename(t, key, true)
	if newID != oldID {
		t.Errorf("id changed from %q to %q: the rename was read as a copy", oldID, newID)
	}
	if remoteHas(t, root, bare, filepath.Join("projects", key, "old-name.md")) {
		t.Error("the old-named store copy is still on the remote")
	}
	if !remoteHas(t, root, bare, filepath.Join("projects", key, "new-name.md")) {
		t.Error("the renamed memory did not reach the remote")
	}
}

// With no clone listed, another project holding the old name is a copy: the store
// copy stays and the renamed file gets an id of its own.
func TestRenameWithAnUnlistedHolderKeepsTheStoreCopy(t *testing.T) {
	const key = "github.com/acme/app"
	oldID, newID, root, bare := cloneRename(t, key, false)
	if newID == oldID {
		t.Error("the renamed file kept the id although another project holds the old name")
	}
	if !remoteHas(t, root, bare, filepath.Join("projects", key, "old-name.md")) {
		t.Error("the old-named store copy was removed although another project holds it")
	}
}

// "global" has no clones, so a populated list is not honoured there.
func TestGlobalPlacementIgnoresCloneDirs(t *testing.T) {
	oldID, newID, root, bare := cloneRename(t, "global", true)
	if newID == oldID {
		t.Error("the renamed file kept the id although another project holds the old name")
	}
	if !remoteHas(t, root, bare, filepath.Join("global", "old-name.md")) {
		t.Error("global/old-name.md was removed although another project holds it")
	}
}

// When the other projects cannot be checked (the promoted file is not in a
// <project>/memory/ folder), the answer is "unknown": the old store copy is kept,
// but the file is not called a copy, so a plain rename keeps its id.
func TestUnknownProjectsLayoutKeepsTheStoreCopyAndTheID(t *testing.T) {
	root, bare, writeMem := batchStore(t)
	old := writeMem("a.md", "shared")
	if _, err := Promote(old, "global"); err != nil {
		t.Fatalf("first promote: %v", err)
	}
	raw, err := os.ReadFile(old)
	if err != nil {
		t.Fatal(err)
	}
	before, _, _ := memory.ReadEngram(string(raw))

	odd := filepath.Join(root, "proj", "notes")
	if err := os.MkdirAll(odd, 0o755); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(odd, "b.md")
	if err := os.Rename(old, moved); err != nil {
		t.Fatal(err)
	}
	if _, err := Promote(moved, "global"); err != nil {
		t.Fatalf("promote after the move: %v", err)
	}
	raw, err = os.ReadFile(moved)
	if err != nil {
		t.Fatal(err)
	}
	after, _, _ := memory.ReadEngram(string(raw))
	if after.ID != before.ID {
		t.Errorf("id changed from %q to %q: an unknown layout was read as a copy", before.ID, after.ID)
	}
	if !remoteHas(t, root, bare, filepath.Join("global", "a.md")) {
		t.Error("global/a.md was removed although the other projects could not be checked")
	}
	if !remoteHas(t, root, bare, filepath.Join("global", "b.md")) {
		t.Error("global/b.md did not reach the remote")
	}
}
