package team

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These tests pin one memory id under two names in the SAME store folder. A
// renamed memory used to promote under its new name and leave the old-named
// copy behind, and from then on the store disagreed with itself about that id.

// Renaming a shared memory and promoting it again moves the store copy: the
// old-named file goes in the same commit. Left behind, it stayed at the content
// of the rename, so two edits later every promote was refused as "changed both
// here and in the team store", and a teammate's pull kept tracking the stale
// file and never saw the edits.
func TestRepromoteAfterRenameReplacesTheOldStoreCopy(t *testing.T) {
	root, bare, writeMem := batchStore(t)
	const key = "github.com/acme/app"
	oldRel := filepath.Join("projects", key, "old-name.md")
	newRel := filepath.Join("projects", key, "new-name.md")

	old := writeMem("old-name.md", "first")
	if _, err := promote(old, key); err != nil {
		t.Fatalf("first promote: %v", err)
	}
	renamed := filepath.Join(filepath.Dir(old), "new-name.md")
	if err := os.Rename(old, renamed); err != nil {
		t.Fatal(err)
	}
	if pushed, err := promote(renamed, key); err != nil || !pushed {
		t.Fatalf("promote after rename: pushed=%v err=%v", pushed, err)
	}
	if !remoteHas(t, root, bare, newRel) {
		t.Error("the renamed memory did not reach the remote")
	}
	if remoteHas(t, root, bare, oldRel) {
		t.Error("the old-named store copy was left behind")
	}

	// Two more edits: the second is the one a leftover copy used to refuse.
	for _, body := range []string{"second", "third"} {
		raw, err := os.ReadFile(renamed)
		if err != nil {
			t.Fatal(err)
		}
		edited := strings.TrimRight(string(raw), "\n") + "\n" + body + "\n"
		if err := os.WriteFile(renamed, []byte(edited), 0o644); err != nil {
			t.Fatal(err)
		}
		if pushed, err := promote(renamed, key); err != nil || !pushed {
			t.Fatalf("promote of edit %q: pushed=%v err=%v", body, pushed, err)
		}
	}
}

// The old-named copy is only removed for the same memory in the same folder. A
// copy of the id under another scope stays (that is the dual-scope case pull
// and the badges already handle), and so does a different memory.
func TestRepromoteAfterRenameLeavesOtherCopiesAlone(t *testing.T) {
	root, bare, writeMem := batchStore(t)
	const key = "github.com/acme/app"

	mem := writeMem("note.md", "shared")
	other := writeMem("other.md", "another memory")
	if _, err := PromoteBatch([]PromoteItem{{Path: mem, Placement: key}, {Path: other, Placement: key}}); err != nil {
		t.Fatalf("promote: %v", err)
	}
	if _, err := promote(mem, "global"); err != nil {
		t.Fatalf("promote to global: %v", err)
	}
	renamed := filepath.Join(filepath.Dir(mem), "renamed.md")
	if err := os.Rename(mem, renamed); err != nil {
		t.Fatal(err)
	}
	if _, err := promote(renamed, "global"); err != nil {
		t.Fatalf("promote after rename: %v", err)
	}

	for rel, want := range map[string]bool{
		filepath.Join("global", "renamed.md"):        true,
		filepath.Join("global", "note.md"):           false, // the same memory, same folder
		filepath.Join("projects", key, "note.md"):    true,  // the same memory, another scope
		filepath.Join("projects", key, "other.md"):   true,  // a different memory
		filepath.Join("projects", key, "renamed.md"): false,
	} {
		if got := remoteHas(t, root, bare, rel); got != want {
			t.Errorf("remote has %s = %v, want %v", rel, got, want)
		}
	}
}

// A promote that is refused after it removed the old-named copy puts that copy
// back, like everything else it staged.
func TestRefusedRepromoteAfterRenameRestoresTheOldStoreCopy(t *testing.T) {
	_, bare, writeMem := batchStore(t)
	const key = "github.com/acme/app"
	teamDir, _ := Dir()

	old := writeMem("old-name.md", "first")
	if _, err := promote(old, key); err != nil {
		t.Fatalf("first promote: %v", err)
	}
	renamed := filepath.Join(filepath.Dir(old), "new-name.md")
	if err := os.Rename(old, renamed); err != nil {
		t.Fatal(err)
	}
	hook := filepath.Join(bare, "hooks", "pre-receive")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	before := headSHA(t, teamDir)
	if _, err := promote(renamed, key); err == nil {
		t.Fatal("a refused push must be an error")
	}
	if got := headSHA(t, teamDir); got != before {
		t.Errorf("the refused promote left a commit: HEAD %s, was %s", got, before)
	}
	if _, err := os.Stat(filepath.Join(teamDir, "projects", key, "old-name.md")); err != nil {
		t.Errorf("the old-named store copy was not restored: %v", err)
	}
	if _, err := os.Stat(filepath.Join(teamDir, "projects", key, "new-name.md")); err == nil {
		t.Error("the new-named store copy outlived the refused promote")
	}
}

// A store that already holds one id under two names in one project folder (made
// before promote cleaned up after a rename, or by hand) is one memory. Pull
// places it once, and the plan says what the apply does.
func TestPullPlacesOneFileForAnIDStoredTwiceInOneFolder(t *testing.T) {
	root, bare, _ := batchStore(t)
	const key = "github.com/acme/app"
	mate := mateClone(t, root, bare)
	const id = "0190a5f0-0000-7000-8000-00000000d001"
	matePush(t, mate, filepath.Join("projects", key, "a-old.md"), teamMem("note", id, "one"))
	matePush(t, mate, filepath.Join("projects", key, "b-new.md"), teamMem("note", id, "two"))

	memDir := filepath.Join(root, "fresh", "memory")
	targets := []ProjectTarget{{Key: key, MemoryDir: memDir}}

	plan, err := PullPlan(targets)
	if err != nil {
		t.Fatalf("PullPlan: %v", err)
	}
	got, err := PullApply(targets)
	if err != nil {
		t.Fatalf("PullApply: %v", err)
	}
	if plan != got {
		t.Errorf("plan %+v, apply %+v: they must agree", plan, got)
	}
	if got.Placed != 1 {
		t.Errorf("Placed = %d, want 1", got.Placed)
	}
	if ids := indexByID(memDir); len(ids) != 1 {
		t.Errorf("local ids = %v, want one", ids)
	}
	entries, _ := os.ReadDir(memDir)
	var mds []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".md") && e.Name() != "MEMORY.md" {
			mds = append(mds, e.Name())
		}
	}
	if len(mds) != 1 {
		t.Errorf("local files = %v, want one memory", mds)
	}

	// A second pull is quiet: nothing new to place, nothing in conflict.
	again, err := pull(targets)
	if err != nil {
		t.Fatalf("second Pull: %v", err)
	}
	if again.Placed != 0 || again.Conflicts != 0 {
		t.Errorf("second pull = %+v, want nothing placed and no conflict", again)
	}
}

// A rename leaves no file under the old name. A copy does: `cp a.md b.md`
// carries the engram id along, so both local files claim one id. Promoting the
// copy must not take that for a rename and delete the original's store copy,
// which its local file still says is shared.
func TestPromotingACopyKeepsTheOriginalsStoreCopy(t *testing.T) {
	const key = "github.com/acme/app"
	origRel := filepath.Join("projects", key, "original.md")
	copyRel := filepath.Join("projects", key, "copy.md")

	duplicate := func(t *testing.T, orig string) string {
		t.Helper()
		raw, err := os.ReadFile(orig)
		if err != nil {
			t.Fatal(err)
		}
		dup := filepath.Join(filepath.Dir(orig), "copy.md")
		if err := os.WriteFile(dup, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		return dup
	}

	t.Run("one at a time", func(t *testing.T) {
		root, bare, writeMem := batchStore(t)
		orig := writeMem("original.md", "shared")
		if _, err := promote(orig, key); err != nil {
			t.Fatalf("first promote: %v", err)
		}
		if _, err := promote(duplicate(t, orig), key); err != nil {
			t.Fatalf("promote of the copy: %v", err)
		}
		if !remoteHas(t, root, bare, copyRel) {
			t.Error("the copy did not reach the remote")
		}
		if !remoteHas(t, root, bare, origRel) {
			t.Error("promoting a copy deleted the original's store copy")
		}
	})

	t.Run("both in one batch", func(t *testing.T) {
		root, bare, writeMem := batchStore(t)
		orig := writeMem("original.md", "shared")
		if _, err := promote(orig, key); err != nil {
			t.Fatalf("first promote: %v", err)
		}
		dup := duplicate(t, orig)
		if _, err := PromoteBatch([]PromoteItem{{Path: orig, Placement: key}, {Path: dup, Placement: key}}); err != nil {
			t.Fatalf("batch promote: %v", err)
		}
		if !remoteHas(t, root, bare, copyRel) || !remoteHas(t, root, bare, origRel) {
			t.Errorf("after the batch the remote has original=%v copy=%v, want both",
				remoteHas(t, root, bare, origRel), remoteHas(t, root, bare, copyRel))
		}
	})
}

// A store can already hold one id under two names in one folder: a rename
// promoted by a release that left the old copy behind. Someone may have changed
// that old-named copy since. The cleanup removes an old-named file only when
// nothing a teammate wrote is lost: the file holds content this memory had (what
// is being promoted, or what it was last synced to), or it is still exactly what
// this same person's promote wrote.
func TestRepromoteRemovesOnlyAnOldNamedCopyItCanAccountFor(t *testing.T) {
	const key = "github.com/acme/app"
	oldRel := filepath.Join("projects", key, "old-name.md")
	newRel := filepath.Join("projects", key, "new-name.md")

	// setup promotes a memory, then renames it, edits it and promotes it again:
	// the store holds new-name.md only. It returns both store texts: oldRaw is
	// what the first promote wrote as old-name.md (a true leftover, at content
	// the memory no longer has), newRaw what the store holds now.
	setup := func(t *testing.T) (root, bare, renamed, oldRaw, newRaw string) {
		t.Helper()
		root, bare, writeMem := batchStore(t)
		store, err := Dir()
		if err != nil {
			t.Fatal(err)
		}
		read := func(rel string) string {
			t.Helper()
			raw, err := os.ReadFile(filepath.Join(store, rel))
			if err != nil {
				t.Fatal(err)
			}
			return string(raw)
		}
		old := writeMem("old-name.md", "first")
		if _, err := promote(old, key); err != nil {
			t.Fatalf("first promote: %v", err)
		}
		oldRaw = read(oldRel)
		renamed = filepath.Join(filepath.Dir(old), "new-name.md")
		if err := os.Rename(old, renamed); err != nil {
			t.Fatal(err)
		}
		appendLine(t, renamed, "second")
		if _, err := promote(renamed, key); err != nil {
			t.Fatalf("promote after rename: %v", err)
		}
		if remoteHas(t, root, bare, oldRel) || !remoteHas(t, root, bare, newRel) {
			t.Fatal("setup: the store should hold new-name.md only")
		}
		newRaw = read(newRel)
		for _, raw := range []string{oldRaw, newRaw} {
			if !strings.Contains(raw, "owner: promoter@example.com") {
				t.Fatalf("setup: a store copy records no owner:\n%s", raw)
			}
		}
		return root, bare, renamed, oldRaw, newRaw
	}
	edited := func(raw string) string { return strings.TrimRight(raw, "\n") + "\nanother version\n" }
	asMate := func(raw string) string {
		return strings.Replace(raw, "owner: promoter@example.com", "owner: mate@example.com", 1)
	}

	t.Run("a teammate's edit of the old name stays", func(t *testing.T) {
		root, bare, renamed, oldRaw, _ := setup(t)
		matePush(t, mateClone(t, root, bare), oldRel, asMate(edited(oldRaw)))

		// The local memory equals the new-named copy, so this promote goes through.
		if _, err := promote(renamed, key); err != nil {
			t.Fatalf("promote: %v", err)
		}
		if !remoteHas(t, root, bare, oldRel) {
			t.Error("promote deleted a copy a teammate had changed")
		}
	})

	// A teammate who edits the store with plain git changes the text and nothing
	// else: the copy still names whoever promoted it last. The name alone must
	// not read as "mine to remove".
	t.Run("an edit made with plain git stays, though the copy still names me", func(t *testing.T) {
		root, bare, renamed, oldRaw, _ := setup(t)
		matePush(t, mateClone(t, root, bare), oldRel, edited(oldRaw))

		if _, err := promote(renamed, key); err != nil {
			t.Fatalf("promote: %v", err)
		}
		if !remoteHas(t, root, bare, oldRel) {
			t.Error("promote deleted a copy someone had edited by hand")
		}
	})

	t.Run("a copy at this memory's content goes, whoever promoted it", func(t *testing.T) {
		root, bare, renamed, _, newRaw := setup(t)
		matePush(t, mateClone(t, root, bare), oldRel, asMate(newRaw))

		if _, err := promote(renamed, key); err != nil {
			t.Fatalf("promote: %v", err)
		}
		if remoteHas(t, root, bare, oldRel) {
			t.Error("an old-named copy with the same content was left behind")
		}
	})

	// The same, when the content is what is being promoted now and not what
	// the memory was last synced to: a teammate promoted the identical edit
	// under the old name.
	t.Run("a copy at the content being promoted goes", func(t *testing.T) {
		root, bare, renamed, _, newRaw := setup(t)
		matePush(t, mateClone(t, root, bare), oldRel, asMate(edited(newRaw)))
		appendLine(t, renamed, "another version")

		if _, err := promote(renamed, key); err != nil {
			t.Fatalf("promote: %v", err)
		}
		if remoteHas(t, root, bare, oldRel) {
			t.Error("an old-named copy with the content being promoted was left behind")
		}
	})

	t.Run("my own leftover goes", func(t *testing.T) {
		root, bare, renamed, oldRaw, _ := setup(t)
		// Content this memory no longer has, exactly as my first promote wrote it.
		matePush(t, mateClone(t, root, bare), oldRel, oldRaw)

		if _, err := promote(renamed, key); err != nil {
			t.Fatalf("promote: %v", err)
		}
		if remoteHas(t, root, bare, oldRel) {
			t.Error("my own old-named copy was left behind")
		}
		if !remoteHas(t, root, bare, newRel) {
			t.Error("the memory itself is gone from the store")
		}
	})

	t.Run("the same leftover promoted by a teammate stays", func(t *testing.T) {
		root, bare, renamed, oldRaw, _ := setup(t)
		matePush(t, mateClone(t, root, bare), oldRel, asMate(oldRaw))

		if _, err := promote(renamed, key); err != nil {
			t.Fatalf("promote: %v", err)
		}
		if !remoteHas(t, root, bare, oldRel) {
			t.Error("promote deleted an old-named copy a teammate promoted")
		}
	})
}

// The cleanup only removes what git can give back. A file somebody dropped into
// the clone by hand is in no commit: deleting it could not be undone, and there
// is nothing to stage, which used to fail the promote after the file was gone.
func TestRepromoteAfterRenameLeavesAnUntrackedFileAlone(t *testing.T) {
	_, _, writeMem := batchStore(t)
	const key = "github.com/acme/app"
	store, err := Dir()
	if err != nil {
		t.Fatal(err)
	}

	old := writeMem("old-name.md", "first")
	if _, err := promote(old, key); err != nil {
		t.Fatalf("first promote: %v", err)
	}
	renamed := filepath.Join(filepath.Dir(old), "new-name.md")
	if err := os.Rename(old, renamed); err != nil {
		t.Fatal(err)
	}
	if _, err := promote(renamed, key); err != nil {
		t.Fatalf("promote after rename: %v", err)
	}
	// The same memory again under its old name, never committed.
	raw, err := os.ReadFile(filepath.Join(store, "projects", key, "new-name.md"))
	if err != nil {
		t.Fatal(err)
	}
	stray := filepath.Join(store, "projects", key, "old-name.md")
	if err := os.WriteFile(stray, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	appendLine(t, renamed, "second")
	if _, err := promote(renamed, key); err != nil {
		t.Fatalf("promote beside an untracked file: %v", err)
	}
	if _, err := os.Stat(stray); err != nil {
		t.Errorf("promote deleted a file git does not track: %v", err)
	}
}

// Pull matches by id, so a teammate keeps their own file name for a memory
// someone else renamed. When that teammate promotes an edit, the store copy
// moves back to their name. The name in the store follows whoever promoted
// last; what must hold is that the store keeps ONE copy and no edit is lost on
// either side.
func TestTeammatePromoteAfterARenameKeepsOneStoreCopy(t *testing.T) {
	root, bare, writeMem := batchStore(t)
	const key = "github.com/acme/app"
	oldRel := filepath.Join("projects", key, "old-name.md")
	newRel := filepath.Join("projects", key, "new-name.md")
	store, err := Dir()
	if err != nil {
		t.Fatal(err)
	}

	// The teammate's machine: they pulled the memory while it was old-name.md.
	old := writeMem("old-name.md", "first")
	if _, err := promote(old, key); err != nil {
		t.Fatalf("first promote: %v", err)
	}
	pulled, err := os.ReadFile(filepath.Join(store, oldRel))
	if err != nil {
		t.Fatal(err)
	}
	// Their own projects folder, not a second project of mine: a project beside
	// mine holding old-name.md would be a copy of it, not another machine.
	mateDir := filepath.Join(root, "mate-machine", "mate-proj", "memory")
	if err := os.MkdirAll(mateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mateFile := filepath.Join(mateDir, "old-name.md")
	if err := os.WriteFile(mateFile, pulled, 0o644); err != nil {
		t.Fatal(err)
	}

	// I rename it, edit it and promote.
	mine := filepath.Join(filepath.Dir(old), "new-name.md")
	if err := os.Rename(old, mine); err != nil {
		t.Fatal(err)
	}
	appendLine(t, mine, "my edit")
	if _, err := promote(mine, key); err != nil {
		t.Fatalf("promote after rename: %v", err)
	}

	// The teammate pulls (their file keeps its name), edits and promotes.
	mateTargets := []ProjectTarget{{Key: key, MemoryDir: mateDir}}
	if res, err := pull(mateTargets); err != nil || res.Updated != 1 || res.Placed != 0 {
		t.Fatalf("teammate pull = %+v, err %v; want one update and nothing placed", res, err)
	}
	mateCfg := filepath.Join(root, "mate-gitconfig")
	if err := os.WriteFile(mateCfg, []byte("[user]\n\tname = Mate\n\temail = mate@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", mateCfg)
	appendLine(t, mateFile, "their edit")
	if _, err := promote(mateFile, key); err != nil {
		t.Fatalf("teammate promote: %v", err)
	}
	if !remoteHas(t, root, bare, oldRel) || remoteHas(t, root, bare, newRel) {
		t.Errorf("remote has old-name=%v new-name=%v, want one copy under the name promoted last",
			remoteHas(t, root, bare, oldRel), remoteHas(t, root, bare, newRel))
	}

	// My pull brings their edit into my file, under my name for it.
	myTargets := []ProjectTarget{{Key: key, MemoryDir: filepath.Dir(mine)}}
	if res, err := pull(myTargets); err != nil || res.Updated != 1 || res.Placed != 0 {
		t.Fatalf("my pull = %+v, err %v; want one update and nothing placed", res, err)
	}
	got, err := os.ReadFile(mine)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"my edit", "their edit"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("my copy lost %q:\n%s", want, got)
		}
	}
}

// appendLine adds one line to the end of a memory file.
func appendLine(t *testing.T, path, line string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.TrimRight(string(raw), "\n")+"\n"+line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The copy is a memory of its own: promoting it gives it a new id, here and in
// the store, and the original keeps the id the store already knows it by. Under
// the copied id the store held two files claiming one memory.
func TestPromotingACopyGivesItItsOwnID(t *testing.T) {
	const key = "github.com/acme/app"
	for _, batch := range []bool{false, true} {
		t.Run(map[bool]string{false: "one at a time", true: "both in one batch, copy first"}[batch], func(t *testing.T) {
			root, bare, writeMem := batchStore(t)
			orig := writeMem("original.md", "shared")
			if _, err := promote(orig, key); err != nil {
				t.Fatalf("first promote: %v", err)
			}
			id := idOf(t, orig)
			raw, err := os.ReadFile(orig)
			if err != nil {
				t.Fatal(err)
			}
			dup := filepath.Join(filepath.Dir(orig), "copy.md")
			if err := os.WriteFile(dup, raw, 0o644); err != nil {
				t.Fatal(err)
			}
			if batch {
				_, err = PromoteBatch([]PromoteItem{{Path: dup, Placement: key}, {Path: orig, Placement: key}})
			} else {
				_, err = promote(dup, key)
			}
			if err != nil {
				t.Fatalf("promote of the copy: %v", err)
			}
			store, err := Dir()
			if err != nil {
				t.Fatal(err)
			}
			origStore := filepath.Join(store, "projects", key, "original.md")
			copyStore := filepath.Join(store, "projects", key, "copy.md")
			if got := idOf(t, orig); got != id {
				t.Errorf("the original's id changed: %q, want %q", got, id)
			}
			if got := idOf(t, origStore); got != id {
				t.Errorf("the original's store copy has id %q, want %q", got, id)
			}
			newID := idOf(t, dup)
			if newID == "" || newID == id {
				t.Fatalf("the copy kept id %q, want a new one", newID)
			}
			if got := idOf(t, copyStore); got != newID {
				t.Errorf("the copy's store file has id %q, want its own %q", got, newID)
			}
			if !remoteHas(t, root, bare, filepath.Join("projects", key, "copy.md")) ||
				!remoteHas(t, root, bare, filepath.Join("projects", key, "original.md")) {
				t.Error("the remote does not hold both memories")
			}
			// Promoted again, each keeps the id it has now.
			if _, err := promote(dup, key); err != nil {
				t.Fatalf("second promote of the copy: %v", err)
			}
			if got := idOf(t, dup); got != newID {
				t.Errorf("a second promote changed the copy's id again: %q, want %q", got, newID)
			}
		})
	}
}

// A store from before this release can already hold the copied id under both
// names: the copy was shared under it. Its promote keeps that id, which the
// store copy under its own name carries, and is not refused as a different
// memory at that path.
func TestPromotingACopyAlreadySharedUnderTheIDKeepsIt(t *testing.T) {
	const key = "github.com/acme/app"
	_, _, writeMem := batchStore(t)
	orig := writeMem("original.md", "shared")
	if _, err := promote(orig, key); err != nil {
		t.Fatalf("first promote: %v", err)
	}
	id := idOf(t, orig)
	store, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(store, "projects", key, "original.md"))
	if err != nil {
		t.Fatal(err)
	}
	// What the old release left: copy.md in the store under the same id.
	copyRel := filepath.Join("projects", key, "copy.md")
	if err := os.WriteFile(filepath.Join(store, copyRel), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	gitT(t, store, "add", "--", copyRel)
	gitT(t, store, "commit", "-q", "-m", "Promote copy.md")
	dup := filepath.Join(filepath.Dir(orig), "copy.md")
	if err := os.WriteFile(dup, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := promote(dup, key); err != nil {
		t.Fatalf("promote of the copy shared before: %v", err)
	}
	if got := idOf(t, dup); got != id {
		t.Errorf("the copy's id = %q, want the id it was shared under %q", got, id)
	}
}

// A new memory under the old name is not the original: a.md shared, renamed to
// b.md, and a fresh a.md written beside it. b.md is the renamed memory and
// keeps its id; only a file still carrying the id makes b.md a copy.
func TestRenamedMemoryBesideANewOneOfTheOldNameKeepsItsID(t *testing.T) {
	const key = "github.com/acme/app"
	_, _, writeMem := batchStore(t)
	a := writeMem("a.md", "shared")
	if _, err := promote(a, key); err != nil {
		t.Fatalf("first promote: %v", err)
	}
	id := idOf(t, a)
	b := filepath.Join(filepath.Dir(a), "b.md")
	if err := os.Rename(a, b); err != nil {
		t.Fatal(err)
	}
	writeMem("a.md", "something else")
	if _, err := promote(b, key); err != nil {
		t.Fatalf("promote after the rename: %v", err)
	}
	if got := idOf(t, b); got != id {
		t.Errorf("the renamed memory's id = %q, want %q", got, id)
	}
}

// When writing the copy the plan chose fails, the apply places nothing for
// that id: not the other copy, a file the confirmed plan never listed. A
// dangling symlink at the first copy's name makes only that write fail.
func TestPullDoesNotPlaceTheOtherCopyWhenTheFirstWriteFails(t *testing.T) {
	root, bare, _ := batchStore(t)
	const key = "github.com/acme/app"
	mate := mateClone(t, root, bare)
	const id = "0190a5f0-0000-7000-8000-00000000d002"
	matePush(t, mate, filepath.Join("projects", key, "a-old.md"), teamMem("note", id, "one"))
	matePush(t, mate, filepath.Join("projects", key, "b-new.md"), teamMem("note", id, "two"))

	memDir := filepath.Join(root, "fresh", "memory")
	if err := os.MkdirAll(memDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "missing", "a-old.md"), filepath.Join(memDir, "a-old.md")); err != nil {
		t.Fatal(err)
	}
	targets := []ProjectTarget{{Key: key, MemoryDir: memDir}}
	// The plan is what fetches the teammate's copies; the apply works on them.
	plan, err := PullPlan(targets)
	if err != nil {
		t.Fatalf("PullPlan: %v", err)
	}
	if plan.Placed != 1 {
		t.Fatalf("plan = %+v, want one copy to place: the test checks nothing", plan)
	}
	got, err := PullApply(targets)
	if err != nil {
		t.Fatalf("PullApply: %v", err)
	}
	if _, err := os.Stat(filepath.Join(memDir, "b-new.md")); err == nil {
		t.Error("the apply placed b-new.md, the copy the plan skipped")
	}
	if got.Placed != 0 {
		t.Errorf("apply = %+v, want nothing placed when the write failed", got)
	}
}
