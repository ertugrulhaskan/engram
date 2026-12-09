package main

import (
	"os"
	"testing"

	"github.com/ertugrulhaskan/engram/internal/testenv"
)

// TestMain keeps every test in this package off the developer's real config
// directory (see testenv.Run): main reaches the config and the team store, so
// a test of it could write there.
func TestMain(m *testing.M) {
	os.Exit(testenv.Run(m))
}

// Only a clean release tag is a version worth showing. Since Go 1.24 a plain
// `go build` in a git checkout stamps a pseudo-version built from the last tag
// (v0.7.1-0.2026…-<hash>, with +dirty when the tree has changes), which passed
// the old "not v0.0.0-" test and showed in the header as if it were a release.
func TestShownVersion(t *testing.T) {
	for stamped, want := range map[string]string{
		"":                                     "dev",
		"(devel)":                              "dev",
		"v0.0.0-20261208070925-05816d2f68c1":   "dev",
		"v0.7.1-0.20261208070925-05816d2f68c1": "dev",
		"v0.7.1-0.20261208070925-05816d2f68c1+dirty": "dev",
		"v0.8.0-rc.1.0.20261208070925-05816d2f68c1":  "dev",
		"v0.8.0+dirty": "dev",
		"v0.8.0":       "v0.8.0",
		"v1.2.3":       "v1.2.3",
		"v0.8.0-rc.1":  "v0.8.0-rc.1",
	} {
		if got := shownVersion(stamped); got != want {
			t.Errorf("shownVersion(%q) = %q, want %q", stamped, got, want)
		}
	}
}

// A command takes exactly the arguments it documents. Extra ones used to be
// dropped without a word: `engram init-team <a> <b>` set up <a> and said so.
func TestCheckArgs(t *testing.T) {
	for _, ok := range [][]string{
		{"version"}, {"--version"}, {"-v"},
		{"help"}, {"--help"}, {"-h"},
		{"init-team", "git@example.com:acme/team.git"},
	} {
		if msg := checkArgs(ok); msg != "" {
			t.Errorf("checkArgs(%v) = %q, want it accepted", ok, msg)
		}
	}
	for _, bad := range [][]string{
		{"version", "extra"},
		{"--help", "foo"},
		{"init-team"},
		{"init-team", "git@example.com:acme/a.git", "git@example.com:acme/b.git"},
		{"--verison"},
		{"promote"},
	} {
		if msg := checkArgs(bad); msg == "" {
			t.Errorf("checkArgs(%v) accepted a command line it should refuse", bad)
		}
	}
}
