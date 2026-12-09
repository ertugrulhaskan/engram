package team

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ertugrulhaskan/engram/internal/memory"
)

func TestWithdraw(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	hermeticGitEnv(t, root)
	cfg := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[user]\n\tname = W\n\temail = w@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)

	bare := filepath.Join(root, "remote.git")
	gitT(t, "", "init", "--bare", bare)
	if err := InitTeam("file://" + bare); err != nil {
		t.Fatalf("InitTeam: %v", err)
	}

	memDir := filepath.Join(root, "proj", "memory")
	if err := os.MkdirAll(memDir, 0o755); err != nil {
		t.Fatal(err)
	}
	memPath := filepath.Join(memDir, "note.md")
	if err := os.WriteFile(memPath, []byte("---\nname: note\n---\n# Note\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Promote first, so there's a shared copy to withdraw.
	if _, err := promote(memPath, "github.com/acme/app"); err != nil {
		t.Fatalf("Promote: %v", err)
	}
	teamDir, _ := Dir()
	storeCopy := filepath.Join(teamDir, "projects", "github.com/acme/app", "note.md")
	if _, err := os.Stat(storeCopy); err != nil {
		t.Fatalf("precondition: store copy should exist: %v", err)
	}

	pushed, err := Withdraw(memPath)
	if err != nil {
		t.Fatalf("Withdraw: %v", err)
	}
	if !pushed {
		t.Error("expected the withdrawal to push to the bare remote")
	}

	// The store copy is gone locally...
	if _, err := os.Stat(storeCopy); !os.IsNotExist(err) {
		t.Errorf("store copy should be removed, stat err=%v", err)
	}
	// ...and on the remote.
	verify := filepath.Join(root, "verify")
	gitT(t, "", "clone", "file://"+bare, verify)
	if _, err := os.Stat(filepath.Join(verify, "projects", "github.com/acme/app", "note.md")); !os.IsNotExist(err) {
		t.Errorf("withdrawal not pushed; remote still has the copy (err=%v)", err)
	}

	// The local file is now personal, id preserved, Claude's key intact.
	raw, _ := os.ReadFile(memPath)
	meta, ok, _ := memory.ReadEngram(string(raw))
	if !ok || meta.Scope != "personal" || meta.ID == "" {
		t.Errorf("local engram after withdraw = %+v (ok=%v)", meta, ok)
	}

	// The id is now tombstoned in the withdrawn ledger.
	if !readWithdrawn(teamDir)[meta.ID] {
		t.Error("withdrawn id should be recorded in the ledger")
	}

	// Withdrawing a memory that isn't team-scoped is refused (it's now personal).
	if _, err := Withdraw(memPath); err == nil {
		t.Error("expected an error withdrawing a memory that isn't team-scoped")
	}
}

func TestLedger(t *testing.T) {
	dir := t.TempDir()
	if readWithdrawn(dir)["A"] {
		t.Error("empty ledger should have nothing")
	}
	if addWithdrawn(dir, "A", "a.md") == "" || !readWithdrawn(dir)["A"] {
		t.Fatal("add should record the id")
	}
	if addWithdrawn(dir, "A", "a.md") != "" {
		t.Error("re-adding an existing id should be a no-op")
	}
	addWithdrawn(dir, "B", "b.md")
	if removeWithdrawn(dir, "A") == "" || readWithdrawn(dir)["A"] {
		t.Error("remove should drop A")
	}
	if !readWithdrawn(dir)["B"] {
		t.Error("remove A must not drop B")
	}

	// A ledger left without a trailing newline (an external edit or a merged git
	// conflict) must not fuse the next entry onto the last line and drop it.
	nl := t.TempDir()
	if err := os.WriteFile(filepath.Join(nl, withdrawnLedger), []byte("X\tx.md"), 0o644); err != nil { // no trailing \n
		t.Fatal(err)
	}
	addWithdrawn(nl, "Y", "y.md")
	if w := readWithdrawn(nl); !w["X"] || !w["Y"] {
		t.Errorf("newline-less ledger fused entries: X=%v Y=%v", w["X"], w["Y"])
	}
}

// The id and the slug come from a file a teammate may have written, and git allows
// a newline in a file name. Neither may add a ledger line of its own: each extra
// line would be a tombstone for an id the withdrawer never chose.
func TestLedgerKeepsOneLinePerEntry(t *testing.T) {
	dir := t.TempDir()
	if addWithdrawn(dir, "A", "a.md\nVICTIM\tx.md\r\nOTHER\u2028Z") == "" {
		t.Fatal("a slug with line breaks should still record its id")
	}
	if w := readWithdrawn(dir); len(w) != 1 || !w["A"] {
		t.Errorf("ledger entries = %v, want only A", w)
	}
	data, _ := os.ReadFile(filepath.Join(dir, withdrawnLedger))
	if n := strings.Count(string(data), "\n"); n != 1 {
		t.Errorf("ledger has %d line breaks, want 1: %q", n, data)
	}
	for _, id := range []string{"", "B\nVICTIM", "B VICTIM", "B\tVICTIM", "#B", "B\u2028C"} {
		if addWithdrawn(dir, id, "b.md") != "" {
			t.Errorf("id %q was written to the ledger", id)
		}
	}
	if w := readWithdrawn(dir); len(w) != 1 {
		t.Errorf("ledger entries after refused ids = %v, want only A", w)
	}
}

// TestLedgerToleratesDuplicateEntries covers the one way the ledger grows that
// addWithdrawn cannot prevent: it is a file in a git repo, so two clones can
// withdraw the same id independently and a hand-resolved merge can keep both
// lines. Reading must collapse them, and removing must drop every copy — a
// survivor would resurrect the memory on the next pull.
//
// This is also why append-only is safe to leave alone (SPEC §7): duplicates are
// inert, not corrupting.
func TestLedgerToleratesDuplicateEntries(t *testing.T) {
	dir := t.TempDir()
	merged := "DUP\tdup.md\nOTHER\tother.md\nDUP\tdup-renamed.md\n"
	if err := os.WriteFile(filepath.Join(dir, withdrawnLedger), []byte(merged), 0o644); err != nil {
		t.Fatal(err)
	}

	if w := readWithdrawn(dir); !w["DUP"] || !w["OTHER"] {
		t.Fatalf("duplicated ledger did not read back: %+v", w)
	}
	if addWithdrawn(dir, "DUP", "dup.md") != "" {
		t.Error("an id already present twice should still be a no-op to add")
	}
	if removeWithdrawn(dir, "DUP") == "" {
		t.Fatal("remove should report the ledger changed")
	}
	if w := readWithdrawn(dir); w["DUP"] {
		t.Error("a duplicate entry survived remove — the memory would resurrect on pull")
	} else if !w["OTHER"] {
		t.Error("remove took an unrelated id with it")
	}
}

func TestWithdrawOwnerGuard(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	hermeticGitEnv(t, root)
	cfg := filepath.Join(root, "gitconfig")
	setEmail := func(e string) {
		if err := os.WriteFile(cfg, []byte("[user]\n\tname = U\n\temail = "+e+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	setEmail("alice@example.com")
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)

	bare := filepath.Join(root, "remote.git")
	gitT(t, "", "init", "--bare", bare)
	if err := InitTeam("file://" + bare); err != nil {
		t.Fatalf("InitTeam: %v", err)
	}
	memDir := filepath.Join(root, "proj", "memory")
	if err := os.MkdirAll(memDir, 0o755); err != nil {
		t.Fatal(err)
	}
	memPath := filepath.Join(memDir, "note.md")
	if err := os.WriteFile(memPath, []byte("---\nname: note\n---\n# Note\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := promote(memPath, "global"); err != nil { // owner = alice
		t.Fatalf("Promote: %v", err)
	}

	setEmail("bob@example.com") // a different user
	if _, err := Withdraw(memPath); err == nil {
		t.Error("a non-owner must be blocked from withdrawing")
	}
	setEmail("alice@example.com") // the owner
	if _, err := Withdraw(memPath); err != nil {
		t.Errorf("the owner should be allowed to withdraw: %v", err)
	}
}

func TestPullPropagatesWithdrawal(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	hermeticGitEnv(t, root)
	cfg := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[user]\n\tname = P\n\temail = p@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	bare := filepath.Join(root, "remote.git")
	gitT(t, "", "init", "--bare", bare)
	if err := InitTeam("file://" + bare); err != nil {
		t.Fatalf("InitTeam: %v", err)
	}
	teamDir, _ := Dir()

	// A teammate's local project: a pulled team memory (WD-1), a personal memory
	// that happens to share a withdrawn id (WD-2), and a team memory that was
	// re-promoted so its copy is back in the store (WD-3).
	memDir := filepath.Join(root, "proj", "memory")
	key := "github.com/acme/app"
	write := func(name, body string) {
		if err := os.MkdirAll(memDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(memDir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mem := func(id, scope string) string {
		return "---\nname: m\nengram:\n    id: " + id + "\n    scope: " + scope + "\n    project: " + key + "\n---\n# M\n\nbody\n"
	}
	// anchored builds a properly-synced copy: its syncedHash matches its own content,
	// so withdrawal propagation can prove it's unedited (and, for the owner, demote it).
	anchored := func(id, scope, owner string) string {
		base := mem(id, scope)
		h, _ := memory.ContentDigest(base)
		s, _ := memory.WriteEngram(base, memory.EngramMeta{ID: id, Scope: scope, Project: key, Owner: owner, SyncedHash: h})
		return s
	}
	write("shared.md", anchored("WD-1", "team", "mate@example.com")) // a synced teammate copy → removed on withdrawal
	// An anchored copy with no owner recorded: ownership cannot be disproven, so
	// it is demoted and KEPT rather than deleted. Removing on an unverifiable
	// owner would fail toward data loss.
	write("unowned.md", anchored("WD-7", "team", ""))
	write("mine.md", mem("WD-2", "personal"))
	write("kept.md", mem("WD-3", "team"))
	write("global.md", mem("WD-4", "team"))                      // pulled from this project, but also shared globally
	write("legacy.md", mem("WD-5", "team"))                      // anchor-less: can't prove it's unedited → kept, not deleted
	write("owned.md", anchored("WD-6", "team", "p@example.com")) // the puller's OWN copy → demoted, not deleted

	// All four ids are tombstoned, but WD-3 is still in the store under this project
	// (re-promoted) and WD-4 is still in the store under global/ (a cross-scope copy).
	addWithdrawn(teamDir, "WD-1", "shared.md")
	addWithdrawn(teamDir, "WD-2", "mine.md")
	addWithdrawn(teamDir, "WD-3", "kept.md")
	addWithdrawn(teamDir, "WD-4", "global.md")
	addWithdrawn(teamDir, "WD-5", "legacy.md")
	addWithdrawn(teamDir, "WD-6", "owned.md")
	addWithdrawn(teamDir, "WD-7", "unowned.md")
	writeStoreFile := func(rel, body string) {
		p := filepath.Join(teamDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeStoreFile("projects/"+key+"/kept.md", mem("WD-3", "team"))
	writeStoreFile("global/global.md", mem("WD-4", "team"))

	res, err := pull([]ProjectTarget{{Key: key, MemoryDir: memDir}})
	if err != nil {
		t.Fatalf("Pull: %v", err)
	}
	if res.Removed != 1 {
		t.Errorf("Removed = %d, want 1 (only the withdrawn team copy)", res.Removed)
	}
	if _, err := os.Stat(filepath.Join(memDir, "shared.md")); !os.IsNotExist(err) {
		t.Error("withdrawn team memory should be removed")
	}
	if _, err := os.Stat(filepath.Join(memDir, "mine.md")); err != nil {
		t.Error("a personal memory must never be removed")
	}
	if _, err := os.Stat(filepath.Join(memDir, "kept.md")); err != nil {
		t.Error("a re-promoted memory (still in the store) must not be removed")
	}
	if _, err := os.Stat(filepath.Join(memDir, "global.md")); err != nil {
		t.Error("a memory still shared in the store under another scope must not be removed")
	}
	if _, err := os.Stat(filepath.Join(memDir, "legacy.md")); err != nil {
		t.Error("an anchor-less withdrawn copy must be kept (can't prove it's unedited), not deleted")
	}
	if oraw, err := os.ReadFile(filepath.Join(memDir, "owned.md")); err != nil {
		t.Error("the owner's own withdrawn copy must be demoted, not deleted")
	} else if om, _, _ := memory.ReadEngram(string(oraw)); om.Scope != "personal" {
		t.Errorf("the owner's own withdrawn copy should be demoted to personal, got scope=%q", om.Scope)
	}
	// An anchored copy with no recorded owner: removal would need proof it is
	// someone else's, and there is none. Keep it, demoted — a stale scope:team
	// stamp is recoverable, a deleted file is not.
	if uraw, err := os.ReadFile(filepath.Join(memDir, "unowned.md")); err != nil {
		t.Error("a withdrawn copy with no recorded owner must be demoted, not deleted")
	} else if um, _, _ := memory.ReadEngram(string(uraw)); um.Scope != "personal" {
		t.Errorf("an unowned withdrawn copy should be demoted to personal, got scope=%q", um.Scope)
	}
	if res.Demoted != 2 {
		t.Errorf("Demoted = %d, want 2 (the owner's copy and the unowned one)", res.Demoted)
	}
}

// A team-scoped memory whose frontmatter is ambiguous to the line-based split (a
// bare "---" inside a block scalar after the engram block): ReadEngram still sees it
// as shared, but WriteEngram refuses to rewrite it. Withdraw must refuse up front and
// leave the store copy intact, rather than remove it and then fail the local reset —
// which would leave the memory stuck as `! missing`.
func TestWithdrawRefusesUnsafeFrontmatterKeepsStore(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	hermeticGitEnv(t, root)
	cfg := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[user]\n\tname = W\n\temail = w@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	bare := filepath.Join(root, "remote.git")
	gitT(t, "", "init", "--bare", bare)
	if err := InitTeam("file://" + bare); err != nil {
		t.Fatalf("InitTeam: %v", err)
	}
	teamDir, _ := Dir()

	key := "github.com/acme/app"
	unsafe := "---\nname: m\nengram:\n  id: WD-X\n  scope: team\n  project: " + key +
		"\ndescription: |-\n  a\n  ---\n  b\n---\n# M\n\nbody\n"

	// Preconditions: it reads as team-scoped, but WriteEngram refuses it.
	if m, ok, _ := memory.ReadEngram(unsafe); !ok || m.Scope != "team" || m.ID != "WD-X" {
		t.Fatalf("precondition: want team-scoped WD-X, got %+v ok=%v", m, ok)
	}
	if _, err := memory.WriteEngram(unsafe, memory.EngramMeta{ID: "WD-X", Scope: "personal"}); err == nil {
		t.Fatal("precondition: WriteEngram should refuse the ambiguous frontmatter")
	}

	memDir := filepath.Join(root, "proj", "memory")
	if err := os.MkdirAll(memDir, 0o755); err != nil {
		t.Fatal(err)
	}
	memPath := filepath.Join(memDir, "note.md")
	if err := os.WriteFile(memPath, []byte(unsafe), 0o644); err != nil {
		t.Fatal(err)
	}
	storePath := filepath.Join(teamDir, "projects", key, "note.md")
	if err := os.MkdirAll(filepath.Dir(storePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(storePath, []byte(unsafe), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := Withdraw(memPath); err == nil {
		t.Error("expected Withdraw to refuse a memory it can't reset to personal")
	}
	if _, err := os.Stat(storePath); err != nil {
		t.Errorf("store copy must be left intact when withdraw refuses (no ! missing half-state), stat err=%v", err)
	}
	if lr, _ := os.ReadFile(memPath); string(lr) != unsafe {
		t.Error("local file should be untouched when withdraw refuses")
	}
}

// TestCheckOwnerNamesTheUnverifiableCause covers ENGR-33: the owner guardrail
// fails open, so the confirm dialog has to be able to say the check was skipped
// and which side was missing. Both causes are asserted separately because they
// have the same outcome but different fixes.
func TestCheckOwnerNamesTheUnverifiableCause(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	hermeticGitEnv(t, root)
	cfg := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[user]\n\tname = U\n\temail = alice@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)

	bare := filepath.Join(root, "remote.git")
	gitT(t, "", "init", "--bare", bare)
	if err := InitTeam("file://" + bare); err != nil {
		t.Fatalf("InitTeam: %v", err)
	}
	memDir := filepath.Join(root, "proj", "memory")
	if err := os.MkdirAll(memDir, 0o755); err != nil {
		t.Fatal(err)
	}
	memPath := filepath.Join(memDir, "note.md")
	if err := os.WriteFile(memPath, []byte("---\nname: note\n---\n# Note\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := promote(memPath, "global"); err != nil { // owner = alice
		t.Fatalf("Promote: %v", err)
	}

	// Both sides known and matching — nothing to disclose.
	own, err := CheckOwner(memPath)
	if err != nil {
		t.Fatalf("CheckOwner: %v", err)
	}
	if !own.Verifiable() || !own.Mine() {
		t.Errorf("the promoter should verify as owner: %+v", own)
	}

	// Cause 1: the memory records no owner. Same file, owner stripped.
	noOwner := filepath.Join(memDir, "unowned.md")
	stamped, err := memory.WriteEngram("---\nname: unowned\n---\n# U\n\nbody\n",
		memory.EngramMeta{ID: "u1", Scope: "team", Project: "global"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(noOwner, []byte(stamped), 0o644); err != nil {
		t.Fatal(err)
	}
	if own, err := CheckOwner(noOwner); err != nil {
		t.Fatalf("CheckOwner: %v", err)
	} else if own.Verifiable() || own.Owner != "" || own.Me == "" {
		t.Errorf("a memory with no recorded owner must be unverifiable with Me known: %+v", own)
	}

	// Cause 2: this machine has no git email. The memory's owner is still recorded,
	// so the missing side is the local one — the distinction the dialog reports.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	own, err = CheckOwner(memPath)
	if err != nil {
		t.Fatalf("CheckOwner: %v", err)
	}
	if own.Verifiable() || own.Owner == "" || own.Me != "" {
		t.Errorf("an unset git email must be unverifiable with Owner known: %+v", own)
	}

	// The guard fails open, deliberately: withdrawing your own memory must not be
	// refused because git is misconfigured. This is the behavior the dialog warns
	// about rather than blocks, so it is pinned here.
	if _, err := Withdraw(memPath); err != nil {
		t.Errorf("withdraw must fail open when ownership can't be checked: %v", err)
	}
}
