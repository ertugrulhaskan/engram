// Package testenv keeps a package's tests away from the developer's real engram
// config directory. It holds no UI and is imported only by _test.go files.
//
// config.Dir resolves $XDG_CONFIG_HOME/engram and falls back to ~/.config/engram,
// and both the settings file and the team store live under it. A test that
// reaches a writer without redirecting that variable therefore writes to the
// machine it runs on: one test called config.Save that way from v0.5.0 to
// v0.7.0, and every `go test ./...` replaced the developer's own settings with
// its fixture. Remembering a t.Setenv in each test is the rule that failed, so
// this makes forgetting it a test failure instead.
package testenv

import (
	"fmt"
	"os"
	"testing"
)

// Run is a package's TestMain body: os.Exit(testenv.Run(m)).
//
// It points XDG_CONFIG_HOME at an empty directory nothing may write to, for the
// whole package. A test that only reads the config sees "no config yet", the
// same on every machine. A test that writes must redirect to its own
// t.Setenv("XDG_CONFIG_HOME", t.TempDir()); one that does not gets a
// permission error at its own write, which names the test. The directory is
// also checked after the run, for the platforms and users (Windows, root)
// where read-only does not stop a write.
func Run(m *testing.M) int {
	dir, err := os.MkdirTemp("", "engram-test-config-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "testenv: cannot create the shared config directory:", err)
		return 1
	}
	defer func() {
		_ = os.Chmod(dir, 0o755)
		_ = os.RemoveAll(dir)
	}()
	if err := os.Chmod(dir, 0o555); err != nil {
		fmt.Fprintln(os.Stderr, "testenv: cannot make the shared config directory read-only:", err)
		return 1
	}
	if err := os.Setenv("XDG_CONFIG_HOME", dir); err != nil {
		fmt.Fprintln(os.Stderr, "testenv: cannot set XDG_CONFIG_HOME:", err)
		return 1
	}

	code := m.Run()

	if leaked := leftBehind(dir); len(leaked) > 0 {
		fmt.Fprintf(os.Stderr,
			"testenv: a test wrote %v into the shared config directory. Give that test its own\n"+
				"t.Setenv(\"XDG_CONFIG_HOME\", t.TempDir()) before it writes.\n", leaked)
		if code == 0 {
			code = 1
		}
	}
	return code
}

// leftBehind names what a run wrote into dir, which is meant to stay empty.
func leftBehind(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}
