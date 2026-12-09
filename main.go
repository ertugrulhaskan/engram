// Command engram is a terminal UI for browsing your Claude Code memories.
package main

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"runtime/debug"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/ertugrulhaskan/engram/internal/config"
	"github.com/ertugrulhaskan/engram/internal/memory"
	"github.com/ertugrulhaskan/engram/internal/plan"
	"github.com/ertugrulhaskan/engram/internal/team"
	"github.com/ertugrulhaskan/engram/internal/tui"
)

// version is the release version, injected by GoReleaser via
// -ldflags "-X main.version=...". It's empty for any non-release build.
var version = ""

// appVersion resolves the version string for `engram --version`. A release
// binary has version set. For `go install module@vX.Y.Z` the version is empty
// but the build info carries the real tag, so we surface that. Anything else
// is "dev" (see shownVersion).
func appVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		return shownVersion(info.Main.Version)
	}
	return "dev"
}

// pseudoVersion matches the tail Go gives a version it derived from a commit
// instead of a tag: a 14-digit UTC timestamp and a 12-character hash.
var pseudoVersion = regexp.MustCompile(`[.-]\d{14}-[0-9a-f]{12}$`)

// shownVersion maps the module version Go stamped into the binary to what
// engram shows. Only a clean tag is shown as it is. A plain `go build` or
// `go run` stamps "(devel)", or a pseudo-version: v0.0.0-<time>-<hash> with no
// tag to build on, and since Go 1.24 v0.7.1-0.<time>-<hash> off the last tag,
// with "+dirty" when the tree has uncommitted changes. None of those is a
// release, and the long form reads like one in the header, so they are "dev".
func shownVersion(stamped string) string {
	v, dirty := strings.CutSuffix(stamped, "+dirty")
	if v == "" || v == "(devel)" || dirty || pseudoVersion.MatchString(v) {
		return "dev"
	}
	return v
}

const usage = `engram — TUI for browsing your Claude Code memories.

Usage:
  engram                       launch the TUI (no args)
  engram init-team <git-url>   clone & scaffold the shared team store
  engram version               print the version (also --version, -v)
  engram help                  print this help (also --help, -h)`

// checkArgs returns what is wrong with a command line (the arguments after the
// program name), or "" when it is one main can run. A command takes exactly
// the arguments it documents: an extra one is a mistake to report, not to drop.
func checkArgs(args []string) string {
	switch args[0] {
	case "version", "--version", "-v", "help", "--help", "-h":
		if len(args) > 1 {
			return "unexpected argument: " + args[1] + " (see `engram help`)"
		}
	case "init-team":
		if len(args) != 2 {
			return "usage: engram init-team <git-url>"
		}
	default:
		return "unknown argument: " + args[0] + " (see `engram help`)"
	}
	return ""
}

func main() {
	if len(os.Args) > 1 {
		if msg := checkArgs(os.Args[1:]); msg != "" {
			fmt.Fprintln(os.Stderr, "engram: "+msg)
			os.Exit(2)
		}
		switch os.Args[1] {
		case "version", "--version", "-v":
			fmt.Println("engram " + appVersion())
		case "help", "--help", "-h":
			fmt.Println(usage)
		case "init-team":
			if err := team.InitTeam(os.Args[2]); err != nil {
				fmt.Fprintln(os.Stderr, "engram: "+err.Error())
				os.Exit(1)
			}
			dir, err := team.Dir()
			if err != nil {
				fmt.Fprintln(os.Stderr, "engram: "+err.Error())
				os.Exit(1)
			}
			fmt.Println("engram: team store ready at " + dir)
		}
		return
	}

	// Read, not Load: Load answers a broken config with defaults, which would
	// start the session with an empty projectAliases and promote an aliased
	// project's memories into global/ — a placement decision taken off a file
	// engram couldn't read. Every write path added alongside aliases refuses
	// that same file, so startup refuses it too. The error names the path and
	// the JSON fault, which is what fixing it needs.
	cfg, err := config.Read()
	if errors.Is(err, config.ErrUnparseable) {
		// Only a parse fault is fatal, and only because it is the one the user
		// can fix from the message: the error names the file and the JSON
		// fault. Any other read failure (a permission-denied config left
		// root-owned by one `sudo engram`, say) starts with defaults instead —
		// refusing to launch there would take away the TUI that repairs it and
		// leave no way in.
		fmt.Fprintln(os.Stderr, "engram: "+err.Error())
		os.Exit(1)
	}
	// What could not be read goes to stderr and, since the alt screen wipes
	// that as the TUI starts, to the TUI's first frame as well.
	var warnings []string
	if err != nil {
		fmt.Fprintln(os.Stderr, "engram: couldn't read the config, continuing with defaults: "+err.Error())
		warnings = append(warnings, "config not read, using defaults: "+err.Error())
	}

	// A source that fails to load does not stop the others from showing: a
	// ~/.claude/plans that is unreadable, or is a file, used to lock the user out
	// of their memories too. Same reasoning as the config above. Nothing reloads
	// until a file changes, so the TUI is told here (WithStartupWarning).
	failed := false
	couldnt := func(what string, err error) {
		failed = true
		fmt.Fprintln(os.Stderr, "engram: couldn't load "+what+", continuing without: "+err.Error())
		warnings = append(warnings, what+" not loaded: "+err.Error())
	}
	mems, err := memory.Discover("")
	if err != nil {
		couldnt("memories", err)
	}
	plans, err := plan.Discover("")
	if err != nil {
		couldnt("plans", err)
	}
	docs, err := memory.DiscoverDocs("", cfg.ScanRoots)
	if err != nil {
		couldnt("instruction files", err)
	}
	if len(mems) == 0 && len(plans) == 0 && len(docs) == 0 {
		if failed {
			os.Exit(1) // nothing to show, and the reason is already on stderr
		}
		fmt.Println("No Claude memories, plans, or docs found under ~/.claude/")
		return
	}

	p := tea.NewProgram(tui.New(mems, plans, docs, cfg).WithVersion(appVersion()).
		WithStartupWarning(strings.Join(warnings, " · ")))
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "engram: "+err.Error())
		os.Exit(1)
	}
}
