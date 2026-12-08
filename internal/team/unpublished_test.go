package team

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A store whose first publish was refused holds the scaffold commit locally and
// a remote with no branch at all. Pull used to fail there with git's own "no
// such ref was fetched", and never published the scaffold, so the store stayed
// that way until a promote happened to push. Pull now treats an unpublished
// branch as nothing to fetch and publishes what the clone holds.
func TestPullPublishesAStoreWhoseFirstPushFailed(t *testing.T) {
	root, bare, _ := refusedFirstPush(t)

	// The plan is a preview: it must work, and must not reach the remote.
	if _, err := PullPlan(nil); err != nil {
		t.Fatalf("PullPlan on an unpublished store: %v", err)
	}
	if remoteHas(t, root, bare, "MEMORY.md") {
		t.Fatal("PullPlan published the scaffold; a plan must never push")
	}

	if _, err := Pull(nil); err != nil {
		t.Fatalf("Pull on an unpublished store: %v", err)
	}
	if !remoteHas(t, root, bare, "MEMORY.md") {
		t.Error("Pull left the scaffold unpublished")
	}
	// And the store is an ordinary one from here on.
	if _, err := Pull(nil); err != nil {
		t.Fatalf("second Pull: %v", err)
	}
}

// While the remote still refuses, a promote into that store must say the push
// was refused, with git's reason, not that the store has no upstream branch.
func TestPromoteIntoAnUnpublishedStoreNamesTheRefusal(t *testing.T) {
	root, _, refuse := refusedFirstPush(t)
	refuse(true)

	memDir := filepath.Join(root, "proj", "memory")
	if err := os.MkdirAll(memDir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(memDir, "note.md")
	orig := "---\nname: note\n---\nbody\n"
	if err := os.WriteFile(p, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Promote(p, "global")
	if err == nil {
		t.Fatal("a refused push must be an error")
	}
	if !strings.Contains(err.Error(), "didn't accept the push") {
		t.Errorf("error = %q, want the push refusal", err)
	}
	if got, _ := os.ReadFile(p); string(got) != orig {
		t.Errorf("the refused promote left the local file stamped:\n%s", got)
	}
}

// A pull that fails for any other reason still fails: an unreachable remote is
// not "nothing to fetch", or a stale store would read as up to date.
func TestPullStillFailsWhenAnUnpublishedStoreIsOffline(t *testing.T) {
	_, bare, _ := refusedFirstPush(t)
	defer offline(t, bare)()
	if _, err := Pull(nil); err == nil {
		t.Error("Pull with the remote gone must be an error")
	}
}

// refusedFirstPush stands up a store whose init-team push was refused by the
// remote, then lets the remote accept again. refuse switches the refusal.
func refusedFirstPush(t *testing.T) (root, bare string, refuse func(on bool)) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root = t.TempDir()
	hermeticGitEnv(t, root)
	cfg := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[user]\n\tname = Promoter\n\temail = promoter@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)

	bare = filepath.Join(root, "remote.git")
	gitT(t, "", "init", "--bare", bare)
	hook := filepath.Join(bare, "hooks", "pre-receive")
	refuse = func(on bool) {
		t.Helper()
		if !on {
			if err := os.Remove(hook); err != nil {
				t.Fatal(err)
			}
			return
		}
		if err := os.WriteFile(hook, []byte("#!/bin/sh\necho 'not today' >&2\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	refuse(true)
	if err := InitTeam("file://" + bare); err != nil {
		t.Fatalf("InitTeam: %v", err)
	}
	if remoteHas(t, root, bare, "MEMORY.md") {
		t.Fatal("setup: the hook did not refuse the first push")
	}
	refuse(false)
	return root, bare, refuse
}
