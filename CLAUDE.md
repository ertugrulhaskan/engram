# engram — working rules

engram is a single-binary Go TUI for browsing Claude Code memories and sharing them with
a team over plain git. Design source of truth: [SPEC.md](SPEC.md). Phases:
[ROADMAP.md](ROADMAP.md). Build/test rules: [CONTRIBUTING.md](CONTRIBUTING.md). Read
SPEC.md before changing behavior.

## Before you commit — review gate

Run these and **share findings + highlight the important points after each step** (don't
fold them into one silent summary). Steps 1, 2 and 4 come before you commit; step 3 runs
on the local commit, before you push:

1. **Check library APIs and layering.** Verify Bubble Tea / lipgloss / glamour and any
   other library APIs against current docs with `context7` — don't trust memory — and
   check the change against the `internal/*` layering rules below.
   **The repo ships no MCP config** — there's no `.mcp.json`, because a project-scoped one
   can only pass the context7 key as `${CONTEXT7_API_KEY}`, and Claude Code expands that
   from its own environment at launch: an editor started without the variable set hands
   the server the literal placeholder, which it rejects as an invalid key. Register the
   server yourself instead, with your own key:
   `claude mcp add context7 -s user -e CONTEXT7_API_KEY=… -- npx -y @upstash/context7-mcp@latest`.
2. **Review the working diff with `/code-review high`.** The skill is agent-runnable:
   invoke the real skill yourself — it has caught defects a careful manual pass missed.
   Name the level every time, because a bare `/code-review` reuses whichever level was
   typed last. `/code-review max` is the exception — it is the costliest level and starts
   many reviewer subagents, so ask the maintainer rather than running it.
3. **`/security-review`** reads only committed changes, so commit locally first, then run
   it on that commit. Fix what it finds as a further local commit, reviewed the same way,
   and push only after that. Also agent-runnable: run the real skill, never a folded-in
   inline assessment.
4. **Sync the docs** — see "Keep the docs in sync" below (CHANGELOG, ROADMAP, SPEC,
   README, this file, memories, plans).

If either review skill refuses or is unavailable, fall back to a manual pass and **say so
explicitly**, never wording it as though the skill ran.

This is in addition to the formatting/vet/test gate in "Code rules". **That half is the
only machine-enforced part:** on every push to `main` and every PR,
`.github/workflows/ci.yml` runs `gofmt -l .`, `go vet ./...`, `go test ./...` and
`govulncheck -scan module` in its `build` job, builds and tests again on the Go version
`go.mod` declares in its `floor` job (pinned with `GOTOOLCHAIN=local`, or it would
silently upgrade past the floor it is checking), in its `snapshot` job rehearses the
release with the GoReleaser version `.github/goreleaser-version` pins (`goreleaser check`,
a snapshot build, then `.github/scripts/verify-snapshot.sh` over the rendered cask hook
and the `engram vX.Y.Z` version stamp). Steps 1–4 have no enforcement at all —
`.git/hooks/` holds only the stock samples — so the discipline lives here.

## Keep the docs in sync — before you commit

When a change alters behavior, structure, or status, update the affected docs in
the *same* change. Before committing, ask: "did this make any of these wrong?"

- **CHANGELOG.md** — record every user-facing change (Keep a Changelog format).
- **ROADMAP.md** — tick/move an item when its capability lands or its status changes.
- **SPEC.md** — update the data model (§6), module layout (§8), or design sections
  when types, packages, or behavior change.
- **README.md** — keep the keybinding table, install steps, and feature list matching
  the actual TUI. **`docs/tui.png` drifts silently** — nothing in CI looks at it, so a UI
  change or a version bump needs a recapture (`docs/demo/README.md`), not a text edit.
- **Memories** (the project's `~/.claude/.../memory/` files) — when a project decision
  changes, update the relevant memory and its `MEMORY.md` line.

This list exists because docs drift silently otherwise.

## Code rules (detail in CONTRIBUTING.md)

- **Layering:** every package outside `internal/tui` contains no UI — `memory`, `plan`,
  `config`, `team`, `secrets`, `source`, `testenv`; `internal/tui` contains no file/IO
  logic. Don't cross the line.
- **A test package that can reach the config starts from `testenv.Run`** in its
  `TestMain` (`main`, `tui`, `team` and `config` do). It points `XDG_CONFIG_HOME` at
  an empty read-only directory, so a test that writes settings must set its own
  `t.Setenv("XDG_CONFIG_HOME", t.TempDir())` first. Without it, `go test ./...` once
  replaced the developer's real `~/.config/engram/config.json` with a fixture.
- **Never modify a user's memory files** except on an explicit user action
  (edit/create/delete/promote/withdraw). Only ever *add* frontmatter keys engram owns;
  never rewrite Claude's fields.
- Run `gofmt -w .` before committing, and keep `go vet ./...` / `go test ./...` green.
  CI (`.github/workflows/ci.yml`) enforces all three, but only *after* the push — running
  them locally is what saves a red build.
- Commit messages: conventional prefixes, present tense ("add x", not "added x").

## Release / publishing

The repo is public: a tagged release ships binaries and the Homebrew tap. The website
(engram.im) lives in its own repository, not here. **Don't run the publish steps unprompted.**
Pushing a `v*` tag fires the GoReleaser workflow and cuts a public release, so do it only
when the maintainer explicitly asks, and push the *specific* tag, never `git push --tags`.
The `release` job and `verify-tap-token.yml` both name the `release` GitHub
Environment, which has the maintainer as required reviewer, so both workflows wait
for approval.
Mechanics: SPEC §9 and the "Releasing" section of CONTRIBUTING.md.
