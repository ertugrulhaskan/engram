# Contributing to engram

Thanks for your interest! engram is a small, focused Go project, so getting
productive should take only a few minutes.

Please read [SPEC.md](SPEC.md) first — it's the source of truth for the design
and the decisions behind it.

## Prerequisites

- [Go](https://go.dev/dl/) 1.26 or newer
- `git`

## Build, run, test

```sh
git clone <repo-url> engram && cd engram
go mod tidy        # fetch dependencies (first time only, needs network)

go run .           # run it
go build -o engram # build a binary
go test ./...      # run the tests
go vet ./...       # static checks
gofmt -l .         # list any unformatted files (should print nothing)
```

The TUI needs a real terminal — run it in your own terminal, not through a pipe.

## Website

The website at [engram.im](https://engram.im) lives in its own repository, not here, so
this repository holds only the terminal tool. Its terminal mockups reuse the colours in
`internal/tui/theme.go`, so if you change a theme colour, say so in your pull request.

## Project layout & the one hard rule

```
main.go                  # entry point: discover → launch TUI; init-team subcommand
internal/
    memory/              # discovery + parsing + file mutation; the instruction-file (/files) source
    plan/                # plan-mode plans (a second read-only source)
    config/              # settings under the XDG config dir (theme, editor, scanRoots, projectAliases, secret scan)
    team/                # the shared team store over git
    secrets/             # credential scanning for the promote guard
    source/              # the per-source capability model — no UI and no IO
    testenv/             # test-only: keeps a package's tests off your real engram config
    tui/                 # Bubble Tea UI
```

**The layering rule:** everything outside `internal/tui` contains *no UI code*,
and `internal/tui` contains *no file logic*. The UI consumes parsed
`memory.Memory` values and calls into `memory` / `team` for anything that touches
disk or git; it never reads or writes files directly. Keep it that way — it's
what keeps the project testable. `SPEC.md` §8 lists every file and its job.

**What a source lets the user do is declared, not re-derived.** Each data package
states its own `source.Caps{Edit, Create, Delete, Share}` next to the code that has
to honour it, and the TUI gates every action on it. The zero value grants nothing,
so a new source is read-only until a capability is granted deliberately —
forgetting to declare one fails as a missing feature, never as a silent write. The
same rule governs any enum a dialog reads: make the *least* claiming value the zero
value, so a field nobody set can't decide what the UI offers.

## Guidelines

- **Format and vet** before committing: `gofmt -w .` and `go vet ./...`.
- **Add tests** for logic in the non-UI packages (they're pure and easy to test).
  See `internal/memory/*_test.go` for the style.
- **A test never writes your real config.** The `main`, `tui`, `team` and `config`
  test packages start from `testenv.Run` in their `TestMain`, which points
  `XDG_CONFIG_HOME` at an empty read-only directory. A test that writes settings or
  needs a team store sets its own `t.Setenv("XDG_CONFIG_HOME", t.TempDir())` first;
  one that forgets fails at its own write. Do the same in a new test package that can
  reach `internal/config`.
- **Never modify a user's memory files** except in response to an explicit user
  action (edit / create / delete / promote / withdraw / resolve). This is a core
  principle — see SPEC §2.
- **Stay compatible with Claude Code.** Only ever *add* optional frontmatter
  keys engram understands; don't rewrite Claude's fields.
- Keep commit messages clear and in the present tense ("add type filter", not
  "added type filter").
- **Pin any new GitHub Action by commit SHA**, with the version as a trailing
  comment: `uses: actions/checkout@11d5960… # v4.4.0`. A tag is mutable, so `@v4`
  means trusting its owner never to move it, and the release workflow holds a token
  that can write the Homebrew tap. Dependabot updates the SHA and the comment
  together, so this costs nothing to maintain.
- **Give every workflow an explicit `permissions:` block.** `ci.yml` takes
  `contents: read`, `verify-tap-token.yml` takes `{}`, and only `release.yml` asks
  for `contents: write`. Stating it means a change to the repository-wide default
  cannot silently widen what a workflow can do.

## Proposing changes

1. Open an issue describing the change (especially for anything in Phase 4 scope,
   or the Phase 2 refinements still listed as open — check
   [ROADMAP.md](ROADMAP.md) first).
2. Fork, branch, and make your change with tests.
3. Ensure `go test ./...` and `go vet ./...` pass and the tree is `gofmt`-clean. CI also
   runs `govulncheck -scan module`, which fails on any advisory in the dependency tree
   even where engram never calls the affected code, and rebuilds on the Go version
   `go.mod` declares.
4. Open a pull request that explains the what and the why, and note anything you
   couldn't verify.

## Releasing

Releases are automated with [GoReleaser](https://goreleaser.com) — see
[`.goreleaser.yaml`](.goreleaser.yaml) and
[`.github/workflows/release.yml`](.github/workflows/release.yml).

To cut a release:

1. Update [`CHANGELOG.md`](CHANGELOG.md): move `[Unreleased]` items into a new
   dated version section and refresh the compare/tag links.
2. Bump the hardcoded version string in the README. It is the one `**Latest release:**`
   line (`grep -n 'Latest release' README.md`; missed once, at `v0.6.0`, until review
   caught it) — its roadmap lines name past versions on purpose and stay as they are.
   Nothing generates it, so it only stays honest by hand. (Match the whole `vX.Y.Z`
   shape, not a `v0.`-prefixed one — a `v0.` pattern silently finds nothing the day the
   project reaches 1.0.0 and reads as "nothing to bump".)

   **The README screenshot carries the version too** — its header renders
   `engram vX.Y.Z` — so recapture it in this same commit. The version always moves at
   this step, so this is not optional: `v0.5.1` shipped `v0.5.0`'s screenshot because
   nobody re-ran the capture, not because the stamp was wrong (it had been bumped
   correctly). Follow [`docs/demo/README.md`](docs/demo/README.md) with `VERSION` set to
   the tag you are about to cut, since it does not exist yet.
3. Tag and push **the specific tag** (never `git push --tags` — that would also push
   any un-pushed local tags and fire stray releases):
   ```sh
   git tag -a vX.Y.Z -m "engram vX.Y.Z"
   git push origin vX.Y.Z
   ```
4. **Approve the run.** The `release` job names the `release` GitHub Environment, so
   with "Required reviewers" set on it the tag publishes nothing until the run is
   approved in the Actions tab; the job cannot read `HOMEBREW_TAP_TOKEN` before that.
   The rule is a repo setting, not part of the workflow file, and it is a one-time
   setup: Settings > Environments > `release` (create it if it is not there) >
   Required reviewers. **Until that is set the line gates nothing**: GitHub creates a
   missing environment with no rules and the job runs straight away, as it did
   before.

   The line alone is a gate against a tag pushed by accident or too early, not
   against someone with write access: a tag runs the workflow file of the commit it
   points at, so a tag on a commit that has dropped the `environment:` line runs with
   no approval. That is why `HOMEBREW_TAP_TOKEN` is a secret of the `release`
   environment only, with no repository-level copy: a job that does not name the
   environment cannot read it. `verify-tap-token.yml` names the same environment, so
   both workflows wait for approval, and a manual token check needs one too.
5. The `release` workflow first verifies that `HOMEBREW_TAP_TOKEN` can actually
   write the Homebrew tap, and **stops before publishing anything** if it cannot.
   GoReleaser creates the GitHub Release first and pushes the cask last, so without
   that gate a bad token yields a live release with a stale cask needing manual
   repair — which is what happened at `v0.3.0`. A failure here means no release was
   published; fix the token and re-push the tag.

   You can run that same check on its own at any time, without cutting a release —
   the **verify tap token** workflow (`gh workflow run verify-tap-token.yml`; approve its
   run in the Actions tab, as for a release). A
   token's value can never be read back, so CI is the only place able to test the
   credential actually in use. Both workflows share
   `.github/scripts/verify-tap-token.sh`, so they cannot drift apart.

   The workflow then runs GoReleaser, which builds cross-platform binaries
   (macOS / Linux / Windows × amd64/arm64), creates the GitHub Release with
   archives + checksums, and pushes an updated cask (`Casks/engram.rb`) to the Homebrew
   tap.
6. Update the website after the tag: its version strings and its deploy are done in its
   own repository, and nothing here triggers them.

Validate config and do a full local dry-run (no publish) before tagging:

```sh
goreleaser check
goreleaser release --snapshot --clean --skip=publish   # builds into ./dist
.github/scripts/verify-snapshot.sh                     # the rendered cask hook + version stamp
```

`goreleaser check` should report the configuration as validated with no deprecations
(it exits 2 when it finds one). The cask's `install_steps` needs GoReleaser v2.19 or
later; the exact version is pinned once, in `.github/goreleaser-version`, and both
`release.yml` and CI read it from there. CI runs these same three commands on every
push to `main` and every pull request (the `snapshot` job in `ci.yml`), so a broken
config, a deprecated property, a cask hook that renders wrong, or a version stamp
without its `v` fails the PR instead of the release. What CI cannot check is whether
the rendered hook actually clears quarantine on a Mac; that stays the manual
`brew reinstall` check described beside the hook in `.goreleaser.yaml`, on the first
release after any change to it or to the pinned version. Bumping the pin is a
one-line edit to that file.

**Tap + token (already configured):** the `ertugrulhaskan/homebrew-tap` repo exists
and the engram repo's `release` environment carries a `HOMEBREW_TAP_TOKEN` secret with
write access to it (the built-in `GITHUB_TOKEN` can't push to a separate repository).
There is no repository-level copy, so a job that does not name the environment cannot
read it, and a run that does needs approval. That secret
should stay a **fine-grained PAT limited to the `homebrew-tap` repository** (contents:
read/write) rather than a broad account token. Fine-grained PATs expire, so if a release
builds cleanly but the Homebrew cask step fails with a `401`, an expired or rotated
token is the first thing to check.

## Code of conduct

This project follows the [Contributor Covenant](CODE_OF_CONDUCT.md). By
participating you agree to uphold it.
