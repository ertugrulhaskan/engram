package team

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ertugrulhaskan/engram/internal/memory"
)

// PromoteItem is one memory in a batch promote: the local memory path, and the
// placement it is headed to ("global" or a normalized project key from
// ProjectKey). Each item carries its own placement, so a single batch can span
// several projects — which memory belongs where is the caller's call, not the
// store's.
type PromoteItem struct {
	Path      string
	Placement string
	// CloneDirs are the memory dirs of the other local clones of the project
	// Placement names (the same remote key, as a pull reads it). A file that one
	// of them holds under an old name does not make the promote a copy: a pull
	// keeps a clone in step by id, so a rename may move the store copy. Ignored for
	// "global", which has no clones; empty means every other project counts.
	CloneDirs []string
}

// PromoteBatch copies personal memories into the team store and marks them
// shared. Each item's memory is stamped with an `engram:` block (a fresh id if it
// lacks one, scope=team, the item's placement, and the promoter's git email); the
// same stamped content is written into the clone under global/ or
// projects/<key>/, then committed and pushed. A placement is "global" or a
// normalized project key from ProjectKey. Re-promoting unchanged content is a
// no-op. A single promote is a one-item batch.
//
// The batch is a single unit of history: every item is stamped and written, all
// of it is staged together, and one commit and one push cover the whole batch.
// Promoting N memories one at a time would produce N commits and N pushes for
// what the user performed as one act.
//
// Nothing is written until every item has been prepared, so a batch that cannot
// go through — an unsafe key, an unreadable memory, a filename that collides in
// the store or against another item — fails with every local file untouched
// rather than half-applied.
//
// All git runs through captured output (no terminal takeover) so PromoteBatch is
// safe to call from inside the TUI. pushed reports whether the commit reached the
// remote: a non-interactive push that fails (missing creds/remote) is non-fatal —
// the local commit is kept and pushed=false, leaving the caller to surface a retry
// hint.
func PromoteBatch(items []PromoteItem) (pushed bool, err error) {
	if len(items) == 0 {
		return false, fmt.Errorf("nothing to promote")
	}
	storeMu.Lock()
	defer storeMu.Unlock()
	dir, err := Dir()
	if err != nil {
		return false, err
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return false, fmt.Errorf("team store not initialized — run `engram init-team <git-url>` first")
	}

	// Bring the clone up to the remote first, so the overwrite guard below
	// judges the team's CURRENT copy, not the one the last pull saw. Offline,
	// this fails and promote goes on with what the clone has (the push then keeps
	// the commit for later); only a real divergence stops it.
	if err := syncStore(dir); errors.Is(err, ErrStoreDiverged) {
		return false, err
	}

	// One identity lookup for the whole batch: every copy is promoted by the same
	// person in the same act, and it saves a git shell-out per memory.
	owner, _ := runGitCapture(dir, "config", "user.email") // best-effort
	// One walk for the whole batch: every store copy's content by id, for the
	// overwrite guard, and its path, for the copy a rename leaves behind.
	store, storePaths := map[string][]string{}, map[string][]string{}
	walkStore(dir, func(path, raw, id string) {
		store[id] = append(store[id], raw)
		storePaths[id] = append(storePaths[id], path)
	})

	prepared := make([]preparedPromotion, 0, len(items))
	claimed := make(map[string]string, len(items)) // folded store path -> the memory taking it
	for _, it := range items {
		p, err := preparePromotion(dir, it, owner, store, storePaths)
		if err != nil {
			return false, err
		}
		// Two memories in one batch landing on the same store path would leave the
		// second silently overwriting the first. Against what is already on disk
		// that is the collision check in preparePromotion; within a batch neither
		// copy exists yet, so it has to be caught here.
		//
		// Compared case-folded, because on a case-insensitive filesystem (macOS,
		// Windows) "Notes.md" and "notes.md" ARE one file, and an exact compare
		// would wave the pair through and lose one of them. Folding on a
		// case-sensitive filesystem costs a refusal for a pair that differs only in
		// case, which is the right trade: such a pair cannot survive in a store any
		// teammate clones onto a case-insensitive disk.
		fold := strings.ToLower(p.rel)
		if first, dup := claimed[fold]; dup {
			return false, fmt.Errorf("%s and %s would both promote as %s — rename one first",
				filepath.Base(first), filepath.Base(p.memPath), p.rel)
		}
		claimed[fold] = p.memPath
		prepared = append(prepared, p)
	}

	// A failure before the commit restores every store path this call touched,
	// so nothing it staged waits for the next commit to sweep in and push.
	var touched []string
	fail := func(err error) (bool, error) {
		restorePaths(dir, touched)
		return false, restoreLocal(prepared, err) // and un-stamp the local files
	}
	for _, p := range prepared {
		// Stamp the local file first so its engram.id is pinned and reused on any
		// retry (keeping identity stable), then write the team copy.
		if err := os.WriteFile(p.memPath, []byte(p.stamped), p.mode); err != nil {
			return fail(fmt.Errorf("updating local memory: %v", err))
		}
		if err := os.MkdirAll(filepath.Dir(p.dest), 0o755); err != nil {
			return fail(err)
		}
		touched = append(touched, p.rel)
		if err := os.WriteFile(p.dest, []byte(p.stamped), 0o644); err != nil {
			return fail(fmt.Errorf("writing team copy: %v", err))
		}
		if _, err := runGitCapture(dir, "add", "--", p.rel); err != nil {
			return fail(fmt.Errorf("staging team copy: %v", err))
		}
		// A renamed memory moves in the store too, in this same commit.
		for _, staleRel := range renamedFrom(dir, p, owner, storePaths[p.id], store[p.id]) {
			// Only a file git tracks is the team's copy. One dropped into the
			// clone by hand is in no commit: removing it could not be undone,
			// and with nothing to stage the promote failed after it was gone.
			// A git that cannot answer is a failure, not "untracked": skipping
			// the cleanup quietly would leave the two copies this prevents.
			tracked, err := runGitCapture(dir, "ls-files", "--", staleRel)
			if err != nil {
				return fail(fmt.Errorf("checking the team copy under its old name: %v", err))
			}
			if tracked == "" {
				continue
			}
			touched = append(touched, staleRel)
			if err := os.Remove(filepath.Join(dir, staleRel)); err != nil {
				return fail(fmt.Errorf("removing the team copy under its old name: %v", err))
			}
			if _, err := runGitCapture(dir, "add", "-A", "--", staleRel); err != nil {
				return fail(fmt.Errorf("staging the rename: %v", err))
			}
		}
		// Re-promoting a previously-withdrawn id clears its tombstone, so a teammate's
		// pull won't delete the re-shared copy.
		if ledgerRel := removeWithdrawn(dir, p.id); ledgerRel != "" {
			touched = append(touched, ledgerRel)
			if _, err := runGitCapture(dir, "add", "--", ledgerRel); err != nil {
				return fail(fmt.Errorf("staging tombstone update: %v", err))
			}
		}
	}

	// Commit only when something changed; then always push, which flushes this
	// commit and any earlier commit a prior push left behind.
	committed, ours := false, ""
	if _, err := runGitCapture(dir, "diff", "--cached", "--quiet"); err != nil {
		// non-zero exit ⇒ staged changes present ⇒ commit them
		if _, err := runGitCapture(dir, "commit", "-m", promoteMessage(prepared)); err != nil {
			return fail(fmt.Errorf("committing team copy: %v", err))
		}
		committed = true
		ours, _ = commitIdentity(dir) // "": rollbackCommit reports instead of guessing
	}
	// A rejected push is rebased and retried once; an unreachable remote keeps the
	// commit locally (pushed=false) for the next push or pull to flush.
	pushed, err = pushStore(dir)
	if err != nil {
		// Refused or diverged: retrying won't help, so don't leave the memory
		// claiming to be shared. Undo this promote's own commit and restore each
		// local file as it was; anything else the clone holds is untouched.
		if rerr := rollbackCommit(dir, committed, ours); rerr != nil {
			// The clone still holds the commit, so keep the local stamps that
			// match it rather than make the two disagree; say what to fix.
			return false, fmt.Errorf("%v; %v", err, rerr)
		}
		return false, restoreLocal(prepared, err)
	}
	return pushed, nil
}

// preparedPromotion is one item resolved and stamped, ready to be written. The
// preparation pass does every check that can fail before the first byte is
// written, which is what lets a rejected batch leave nothing behind.
type preparedPromotion struct {
	orig    []byte      // the local memory's bytes before stamping, for a rollback
	mode    os.FileMode // its permissions, kept across the stamp and a rollback
	memPath string      // the local memory
	rel     string      // its path inside the store, relative to the clone root
	dest    string      // that same path, absolute
	id      string      // the memory's engram id (freshly minted when it had none)
	synced  string      // the anchor the local file carried before this promote, "" for none
	digest  string      // the digest of the content being promoted (the new anchor)
	stamped string      // the content both copies receive
	clones  []string    // PromoteItem.CloneDirs, already dropped for "global"
}

// preparePromotion resolves one item's destination and computes its stamped
// content. It writes nothing — every refusal here costs the caller no cleanup.
// store is every store copy's content by id, for the overwrite guard, and
// storePaths the path of each, in the same order, for copiedFrom.
func preparePromotion(dir string, it PromoteItem, owner string, store, storePaths map[string][]string) (preparedPromotion, error) {
	var p preparedPromotion

	rel, err := placementPath(it.Placement, filepath.Base(it.Path))
	if err != nil {
		return p, err
	}
	dest := filepath.Join(dir, rel)

	// Refuse to act on a destination that traverses a symlink in the store — a
	// teammate could commit one pointing outside the store (e.g. at ~/.ssh or a
	// shell rc), turning the read/write below into an arbitrary-file access.
	if containsSymlink(dir, dest) {
		return p, fmt.Errorf("refusing to promote through a symlink in the team store")
	}

	// Clones are honoured only for a project placement; "global" has none, so a
	// second copy there is a copy the user made and the store keeps its file.
	var clones []string
	if it.Placement != "global" {
		clones = it.CloneDirs
	}

	raw, err := os.ReadFile(it.Path)
	if err != nil {
		return p, err
	}
	existing, _, err := memory.ReadEngram(string(raw))
	if err != nil {
		return p, fmt.Errorf("reading engram frontmatter: %v", err)
	}
	id := existing.ID
	if id != "" && copiedFrom(it.Path, id, dest, storePaths[id], clones) {
		// A copy of a shared memory is a memory of its own: shared under the
		// copied id, the store held two files claiming one memory. Its sync
		// anchor was the original's, so it goes with the id.
		id, existing.SyncedHash = "", ""
	}
	if id == "" {
		if id, err = memory.NewID(); err != nil {
			return p, err
		}
	}

	// The sync anchor is the digest of the shared content being promoted; because
	// ContentDigest excludes the engram block, it is independent of the anchor we're
	// about to write (no circularity) and identical on the local and store copies.
	digest, err := memory.ContentDigest(string(raw))
	if err != nil {
		return p, fmt.Errorf("hashing memory content: %v", err)
	}

	// Refuse to clobber a *different* memory already at this path — a filename
	// collision, most likely in the flat global/ namespace. Checked before any
	// write so a refusal leaves the local file untouched.
	if cur, err := os.ReadFile(dest); err == nil {
		dm, ok, rerr := memory.ReadEngram(string(cur))
		if rerr != nil {
			// Unparseable frontmatter may still hide an id: never adopt it.
			return p, fmt.Errorf("can't read the team store's copy of %s (%v) — fix or remove it in the team store, or save yours under another name", rel, rerr)
		}
		if ok && dm.ID != "" && dm.ID != id {
			return p, fmt.Errorf("a different memory is already promoted as %s — rename this one first", rel)
		}
		// A store file with no id (committed with plain git) can't be told apart
		// by identity, so its content decides: the same shared content is this
		// memory being adopted; anything else may be someone's file, never
		// overwritten. That includes a local edit of a copy pull placed from it:
		// nothing records that the copy came from there.
		if !ok || dm.ID == "" {
			curDigest, err := memory.ContentDigest(string(cur))
			if err != nil {
				return p, fmt.Errorf("can't read the team store's copy of %s (%v) — fix or remove it in the team store, or save yours under another name", rel, err)
			}
			if curDigest != digest {
				return p, fmt.Errorf("%s in the team store was added or changed outside engram and has different content — save yours under another name", rel)
			}
		}
	}

	// Never revert a newer team version. A promote overwrites the store copy and
	// re-stamps the anchor to the local digest, so promoting a copy the team has
	// moved past silently replaced the teammate's edit and then hid the
	// divergence from the badges. relationOf is the same direction rule the
	// badges and pull use; only "synced" (a no-op) and "local ahead" may promote.
	if copies := store[id]; len(copies) > 0 {
		name := filepath.Base(it.Path)
		switch relationOf(digest, existing.SyncedHash, digestSet(copies)) {
		case StateIncoming:
			return p, fmt.Errorf("the team has a newer version of %s — pull it first", name)
		case StateDiverged:
			return p, fmt.Errorf("%s changed both here and in the team store — resolve it first", name)
		case StateDiffers:
			return p, fmt.Errorf("%s differs from the team copy and engram can't tell which side changed — resolve it first", name)
		}
	}

	stamped, err := memory.WriteEngram(string(raw), memory.EngramMeta{
		ID:         id,
		Scope:      "team",
		Project:    it.Placement,
		Owner:      owner,
		SyncedHash: digest,
	})
	if err != nil {
		return p, err
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(it.Path); err == nil {
		mode = fi.Mode().Perm()
	}
	return preparedPromotion{orig: raw, mode: mode, memPath: it.Path, rel: rel, dest: dest, id: id,
		synced: existing.SyncedHash, digest: digest, stamped: stamped, clones: clones}, nil
}

// renamedFrom lists the store copies of p's memory that sit in the folder p was
// just written to under another name: what a local rename leaves behind, as
// store-relative paths. copies is every store path carrying p's id and raws the
// content at each, both read before this batch wrote anything; owner is the
// promoter's git email.
//
// Left in place, the old-named copy stays at the content it had at the rename
// while the new one moves on. The store then holds two versions of one id, and
// relationOf reads that as the team having changed it: two edits later every
// promote of the memory is refused as diverged, and a teammate's pull keeps
// tracking the stale file.
//
// Only the same folder counts. A copy of the id under another scope (global/
// and projects/<key>/) is a second placement the user made, which pull and the
// badges already tell apart; removing that would be a withdrawal nobody asked
// for. The file just written is told apart with os.SameFile, not by name, so a
// rename that only changes case is one file where the filesystem says it is.
//
// And only a name that is gone locally counts. A rename leaves no file under
// the old name; `cp a.md b.md` leaves both, each carrying the one id. The store
// copy of a.md is then a memory the user still has and still sees as shared,
// not a leftover, and promoting b.md must not delete it.
//
// And only a copy this promote can account for (accountedFor). The overwrite
// guard does not cover it: relationOf answers "synced" as soon as the local
// content equals ANY store copy, so in a store that already holds both names it
// lets a promote through while the old-named copy carries a teammate's edit.
func renamedFrom(dir string, p preparedPromotion, owner string, copies, raws []string) []string {
	written, err := os.Stat(p.dest)
	if err != nil {
		return nil
	}
	local, err := os.Stat(p.memPath)
	if err != nil {
		return nil
	}
	var out []string
	for i, path := range copies {
		if filepath.Dir(path) != filepath.Dir(p.dest) {
			continue
		}
		if i >= len(raws) || !accountedFor(raws[i], p, owner) {
			continue
		}
		fi, err := os.Stat(path)
		if err != nil || os.SameFile(fi, written) {
			continue
		}
		// Still there under the old name, as a file of its own: a copy. (The
		// same file under another case is the renamed memory itself.)
		sibling := filepath.Join(filepath.Dir(p.memPath), filepath.Base(path))
		if sfi, err := os.Lstat(sibling); err == nil {
			if sfi.Mode()&os.ModeSymlink != 0 || !os.SameFile(sfi, local) {
				continue
			}
		}
		if held, known := heldElsewhere(p.memPath, filepath.Base(path), p.id, p.clones); held || !known {
			continue // another project still has that file (a copy, not a rename), or we can't tell: keep it
		}
		if rel, err := filepath.Rel(dir, path); err == nil {
			out = append(out, rel)
		}
	}
	return out
}

// copiedFrom reports whether the local memory at memPath is a copy of another
// shared one (`cp a.md b.md`, which carries a.md's engram id along) rather than
// that memory itself. It is when the store holds the id in dest's folder under
// another name and not under dest's, and that other name is still a memory of
// its own beside memPath, with the same id. The memory the store already knows
// by name keeps the id; the copy gets a new one.
//
// Kept as narrow as renamedFrom's own test for a copy, which it mirrors: an old
// name that is gone locally is a rename, and promoting it moves the store copy.
// A copy of the id under the other scope (global/ and projects/<key>/) is a
// second placement, not a duplicate. And where the store already holds the id
// under dest's name too, the file was shared under that id before this
// release; a new id would only be refused as a different memory at that path.
func copiedFrom(memPath, id, dest string, paths, clones []string) bool {
	local, err := os.Stat(memPath)
	if err != nil {
		return false
	}
	folder := filepath.Dir(dest)
	other := false
	for _, path := range paths {
		if filepath.Dir(path) != folder {
			continue
		}
		if strings.EqualFold(filepath.Base(path), filepath.Base(dest)) {
			return false
		}
		if held, _ := heldElsewhere(memPath, filepath.Base(path), id, clones); held {
			other = true
			continue
		}
		sibling := filepath.Join(filepath.Dir(memPath), filepath.Base(path))
		sfi, err := os.Lstat(sibling)
		if err != nil || sfi.Mode()&os.ModeSymlink != 0 || os.SameFile(sfi, local) {
			continue
		}
		raw, err := os.ReadFile(sibling)
		if err != nil {
			continue
		}
		if meta, ok, _ := memory.ReadEngram(string(raw)); ok && meta.ID == id {
			other = true
		}
	}
	return other
}

// heldElsewhere reports whether a memory of another project folder still has a
// file called name that carries id. A store folder (global/ and a shared
// projects/<key>/) takes promotes from every project, so "the old name is gone
// beside the promoted file" proves nothing while another project keeps it:
// `cp` of a shared memory into project B and a promote from there must not
// delete the original's team copy. The projects root is taken from memPath's
// place in it (root/<project>/memory/<file>), the layout Discover reads. known is
// false when that cannot be checked, and held is then false as well.
func heldElsewhere(memPath, name, id string, clones []string) (held, known bool) {
	// An unlistable projects root, or a layout that is not <project>/memory/<file>,
	// is "unknown": renamedFrom then keeps the store copy, and copiedFrom does not
	// call the file a copy, so a plain rename keeps its id. (Discover skips an
	// unreadable file or folder inside the root without an error, so that one is
	// not caught.)
	if filepath.Base(filepath.Dir(memPath)) != "memory" {
		return false, false
	}
	mems, err := memory.Discover(filepath.Dir(filepath.Dir(filepath.Dir(memPath))))
	if err != nil {
		return false, false
	}
	here := filepath.Dir(memPath)
	for _, m := range mems {
		dir := filepath.Dir(m.Path)
		if dir != here && !slices.Contains(clones, dir) &&
			strings.EqualFold(filepath.Base(m.Path), name) && m.Shared.ID == id {
			return true, true
		}
	}
	return false, true
}

// accountedFor reports whether removing a store copy of p's memory loses nothing
// somebody else wrote. It holds when the copy's content is content this memory
// had: what is being promoted, or what the local file was last synced to.
//
// It also holds for the leftover of an older rename, which is at neither: a
// copy that is still exactly what this same person's promote wrote. A promote
// stamps two things on every copy it writes, the promoter's email and the
// digest of the content, so that means the owner is the promoter and the
// stamped digest still matches the text. The owner alone is not enough. A
// teammate who edits the store with plain git changes the text and leaves the
// owner as it was, and their edit would read as the promoter's own.
func accountedFor(raw string, p preparedPromotion, owner string) bool {
	d, err := memory.ContentDigest(raw)
	if err != nil {
		return false
	}
	if d == p.digest || (p.synced != "" && d == p.synced) {
		return true
	}
	meta, ok, _ := memory.ReadEngram(raw)
	return ok && owner != "" && meta.Owner == owner && meta.SyncedHash == d
}

// promoteMessage names the commit. A single promote keeps its filename, which is
// what the store's history has carried since the first release; a batch counts
// instead, since a list of names would run well past a readable subject line.
func promoteMessage(ps []preparedPromotion) string {
	if len(ps) == 1 {
		return "Promote " + filepath.Base(ps[0].memPath)
	}
	return fmt.Sprintf("Promote %d memories", len(ps))
}

// placementPath maps a placement ("global" or a normalized project key) and a
// filename to a path inside the team store, guarding against traversal. It is
// a second line: NormalizeRemote refuses a ".." segment and NormalizeAlias a
// name ending in a dot, so no key they return carries one. The guard is for a
// placement built elsewhere — withdraw reads the key off a store file's own
// frontmatter — and it checks the raw segments before cleaning, because
// filepath.Clean collapses an interior ".." into a sibling bucket instead of
// leaving it to be refused.
func placementPath(placement, filename string) (string, error) {
	if placement == "global" {
		return filepath.Join("global", filename), nil
	}
	for _, seg := range strings.Split(filepath.ToSlash(placement), "/") {
		if seg == ".." {
			return "", fmt.Errorf("unsafe project key: %q", placement)
		}
	}
	clean := filepath.ToSlash(filepath.Clean(placement))
	if clean == "" || clean == "." || clean == ".." ||
		strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") {
		return "", fmt.Errorf("unsafe project key: %q", placement)
	}
	return filepath.Join("projects", clean, filename), nil
}

// restoreLocal undoes the stamps a refused promote wrote, but only on files
// still exactly as stamped: an edit made while the push ran (by the user or
// Claude Code) is kept, and named in the error, rather than reverted to the
// pre-promote bytes. Each file keeps its permissions.
func restoreLocal(prepared []preparedPromotion, cause error) error {
	var kept []string
	for _, p := range prepared {
		cur, err := os.ReadFile(p.memPath)
		if err != nil {
			continue
		}
		if string(cur) == string(p.orig) {
			continue // never stamped (the batch failed before reaching it)
		}
		if string(cur) != p.stamped {
			kept = append(kept, filepath.Base(p.memPath))
			continue
		}
		_ = os.WriteFile(p.memPath, p.orig, p.mode)
	}
	if len(kept) > 0 {
		return fmt.Errorf("%v (kept your edits to %s, which still carry the team stamp — promote again once the push can land)",
			cause, strings.Join(kept, ", "))
	}
	return cause
}
