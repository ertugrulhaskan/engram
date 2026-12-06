# engram — Roadmap

Several phases, each independently shippable. Earlier phases stay useful even if
later ones never land.

> **Phases are milestones, not release versions.** "Phase 1 / 1.5 / 2 / 3 / 4 / 5 / 6"
> name chunks of work; shipped releases follow [SemVer](https://semver.org), starting
> at `v0.1.0`. (Phase 1 and Phase 1.5 are released together as `v0.1.0`.)
>
> After Phase 4, a finishing pass (`v0.7.0`) closed out the current feature set; Phase 5
> and Phase 6 are the planned work. Items that can't be built today, or aren't worth
> building, are listed under [Not planned](#not-planned) with the reason.

---

## Phase 1 — Local browsing *(complete — shipped in `v0.1.0`)*

Goal: a genuinely useful read/edit TUI with zero setup and no sharing.

- [x] Discover memories across all `~/.claude/projects/*/memory/` folders
- [x] Parse both on-disk shapes (YAML frontmatter **and** plain markdown + `MEMORY.md` index)
- [x] Two-pane TUI: searchable list + rendered markdown preview (Glamour)
- [x] Filter / search (`/`)
- [x] Edit selected memory in `$EDITOR` (`e`) and reload
- [x] `new` (`n`) and `delete` (`d`) actions
- [x] Filter by type (`t`)
- [x] Group/visually separate by project (toggle by-project ⇄ by-type with `g`)
- [x] Sync `MEMORY.md` index on `new`/`delete`/`edit`; `R` reconciles a drifted index
- [x] Browse plan-mode plans too: multi-source switcher + command palette (`ctrl+p`),
      themed multi-pane UI with live theme switching, config persisted under XDG
- [x] Release tooling: GoReleaser (cross-platform binaries + Homebrew cask) + CI +
      tag-triggered release workflow — *runs at the Phase 3 release*. The cask step
      published automatically for `v0.2.0` and `v0.2.1`, returned 403 at `v0.3.0` after
      the tap token was replaced (that one cask was applied by hand), and has been
      automatic again ever since — `goreleaserbot` pushed the `v0.4.0` and `v0.5.0`
      casks. A pre-publish token check now fails the workflow before anything is
      published, so that failure can't recur silently
- [x] Design-system pass over the TUI *(shipped in `v0.3.0`)* — three themes
      (Midnight / Paperback / CRT) over one named token set, every cell painted so
      a light theme survives a dark terminal, a two-row header block, a contextual
      status bar, one shared dialog anatomy, and confirms before every team write

## Phase 1.5 — Assisted memory maintenance *(complete — core in `v0.1.0`; the multi-assistant seam shipped in `v0.5.0`)*

Goal: hand the fiddly memory/plan upkeep to an AI, instead of fixing it by hand.
Independently shippable and strictly pre-Phase 2 (no sharing, no servers).

- [x] `@Claude` from the command palette — launch an interactive Claude Code session
      seeded with the selected project's memory/plan health, to repair drift the `R`
      reconcile can't (malformed frontmatter, broken `[[links]]`, memories stranded by a
      renamed project folder) and to create/rewrite/merge memories and plans on request
- [x] `/files` source — browse the global + per-project `CLAUDE.md` and each project's
      `MEMORY.md` read-only; edits are reserved for `@Claude`
- [x] Other assistants behind the same `@<provider>` seam — `@Claude`, `@Gemini`,
      `@Codex` and `@Copilot` share one registry, and the palette lists whichever are
      installed. Every entry must launch *interactively* (each of these CLIs also has a
      one-shot prompt flag that would quietly turn the handoff into a single answer) and
      must pass the memory dir through — `--add-dir`, or `--include-directories` for
      Gemini — since a session that can't reach `~/.claude` can't do the repair it was
      opened for

## Phase 2 — Team sharing over git *(shipped in v0.2.0 — direction badges, conflict resolution, secret-scan, `>` palette)*

Goal: share the team-useful memories across people and projects, no servers.

- [x] `engram init-team <git-url>` — set up the managed clone of the team repo
- [x] Project identity via git remote URL — consumed by promote/pull. **Alias fallback
      for remote-less repos shipped 2026-08-29:** `>alias <name>` keys such a project
      under `projects/alias/<name>/`, consulted only while git reports there is no
      remote (not on any git failure), so a project that later gains one promotes under
      its remote key from then on — what was promoted under the alias stays in that
      bucket until promoted again. Coordinating the *same* alias across teammates, and
      migrating an alias bucket once a remote appears, stay open (SPEC §10)
- [x] `promote` → commit + push — single memory, or **mark several with `space`** and
      promote them as **one commit and one push**, each memory landing in its own
      project. Every marked memory is secret-scanned, and a flagged one is decided
      individually. **`a` marks every memory the filters left**, so cycling `t` to a
      type and pressing `a` promotes that entire type
- [x] `withdraw` → take a promoted memory back: remove its copy from the team store, reset the local scope to personal, commit + push *(the reverse of `promote`; teammates who already pulled keep their copy)*
- [x] `pull` → place project team memories into matching local projects + refresh `MEMORY.md`; **fast-forward** a clean incoming update, leave a local-ahead copy, flag a real divergence
- [x] Personal vs team scope, enforced (personal never auto-syncs; pull never overwrites a personal file)
- [x] **Sync anchor** (`syncedHash` in the `engram:` block) enabling direction-aware states: `[synced]` / `[behind]` / `[ahead]` / `[conflict]` / `[missing]` *(`[unknown]` for pre-anchor memories)*
- [x] Conflict resolution UX (`>resolve`) — git-style markers in `$EDITOR`, re-anchored on save,
      with an **inline diff of the two sides in the confirm** before the editor opens
      *(the diff shipped 2026-08-29; SPEC §8.4)*
- [x] Scope chip (`global` / `project`) on shared rows
- [x] Global vs project-scoped team memories *(promote writes `global/` or `projects/<key>/`)*
- [x] Secret-scan guard on `promote` — block credentials from reaching the shared store (configurable, redacted findings)
- [x] Secret-scan sees a whole value and an unnamed one — the scan runs over
      *logical* lines, so a credential split by a soft wrap or a YAML block scalar is
      caught, and an entropy layer reports a raw generated value sitting under a name
      that gives nothing away. Thresholds measured against a real corpus (zero false
      positives on 105 files), not chosen; hex-shaped secrets stay a known gap
- [x] Team actions under the `>` command palette (`ctrl+p` → `>`); friendly error when `git` is missing
- [x] Auto-pull for global-scoped memories *(shipped in `v0.4.0`)* —
      `>pull` reconciles an existing local copy of a global memory with the same
      direction-aware safety as a project memory (fast-forward / ahead / conflict).
      A global memory you hold nowhere is still never *placed*: it belongs to no
      project, so the store stays its home until you promote it into one

## Phase 3 — Release / go public *(shipped — repo public, tagged releases on GitHub and the Homebrew tap since `v0.2.0` (see [CHANGELOG.md](CHANGELOG.md)), [engram.im](https://engram.im) live)*

Goal: ship engram publicly — flip the repo public and make it installable.

- [x] Make the GitHub repo public
- [x] Push the release tag to trigger the GoReleaser publish workflow (`v0.2.0`,
      `v0.2.1`, then `v0.3.0`)
- [x] Publish the Homebrew tap (`ertugrulhaskan/tap/engram`) — *the published cask is
      current, and the push has been automatic since `v0.4.0`; only `v0.3.0` was bumped
      by hand (see the cask note under Phase 1)*
- [x] Migrate the cask off Homebrew's deprecated `postflight` stanza to
      `postflight_steps` — `.goreleaser.yaml` emits it through `install_steps`
      (GoReleaser v2.19+, goreleaser/goreleaser#6873). Verified on the `v0.5.2` release:
      the regenerated cask carries `postflight_steps` and no `postflight do`, and after
      `brew reinstall` the Caskroom binary has no `com.apple.quarantine` and runs. The
      tap no longer needs a hand-patch after each release
- [x] Rehearse the release in CI — the `snapshot` job in `ci.yml` runs `goreleaser check`,
      a snapshot build and `.github/scripts/verify-snapshot.sh` (the rendered cask hook and
      the `engram vX.Y.Z` stamp) on every push and PR, with the GoReleaser version pinned
      once in `.github/goreleaser-version` for both workflows. Before this, `release.yml`
      was the first thing to run GoReleaser, on a real tag
- [x] Deploy the landing page to [engram.im](https://engram.im) (Cloudflare Pages — live with SSL)
- [x] Harden the deployed site: security response headers (`www/_headers` — HSTS,
      `Permissions-Policy`, and a CSP with hashed inline scripts rather than
      `'unsafe-inline'`) and a real `404.html`, replacing the home-page-with-a-200 that
      Pages serves for unknown paths by default
- [x] Verify install paths end-to-end (`brew install ertugrulhaskan/tap/engram`, `go install …@latest`, release binaries)

## Phase 4 — Other assistants *(complete — local instruction files shipped in `v0.4.0`)*

Goal: one place for AI context beyond Claude Code, from the files other assistants keep
on disk. Their server-side memories were a second tier of this phase; no vendor offers a
way to read them, so that tier is under [Not planned](#not-planned).

- [x] Pluggable "source" abstraction (Claude Code is the first source) — *satisfied
      2026-09-02, by the shape that grew rather than the Go `interface` this item
      imagined*. Two halves: **capability**, as `source.Caps` declared by each data
      package and consumed through one TUI gate (`20e731a`), whose zero value grants
      nothing; and **discovery**, as data-driven tables plus a `Provider` dimension.
      The testable bar was "adding a new local-file source needs no `internal/tui`
      change", and it was measured rather than argued: a fake `windsurf` provider cost
      1 constant + 1 table row + 1 canary line, with zero TUI edits.

      **What stays unwritten, deliberately:** the load-path interface. The tables
      generalise "a file, or a directory of files, at a known path under a project or
      the home dir" and nothing else, and every vendor added so far is a provider
      *within* the files source, not a new collection alongside memories/plans/files.
      Writing the interface now would still be designing against one real and several
      hypothetical implementations. A vendor memory API (see [Not planned](#not-planned))
      would be the first thing that wouldn't fit, and would reopen the question
- [x] **`AGENTS.md`** (Codex / cross-tool standard) — read-only in `/files`, with an
      `agents` badge. Found for projects engram already knows about (those with a
      `~/.claude/projects/` folder); a repo never opened in Claude Code doesn't appear
- [x] **`GEMINI.md`** (Gemini CLI) and **`.github/copilot-instructions.md`** (GitHub
      Copilot) — read-only in `/files` with `gemini` / `copilot` badges, on the same
      `projectRuleFiles` table, so both inherit the discovery limit above. **This item
      covers each project's own file and nothing else** — the vendors' global equivalents
      sit outside the `~/.claude` tree the walk is anchored to and are their own item
      below, now also done
- [x] Cursor rules (`.cursor/rules/*.mdc`) — and Copilot's path-scoped
      `.github/instructions/*.instructions.md` *(shipped in `v0.4.0`)*.
      Both are directories of frontmatter-bearing files, covered by a second table
      (`projectRuleDirs`) beside `projectRuleFiles`: recursive within the rules dir
      (Cursor documents organizing rules in folders), suffix-strict (`.mdc` /
      `.instructions.md` — Cursor itself ignores a plain `.md` there), frontmatter split
      off the preview with the scoping surfaced as an "applies to …" line. A non-empty
      rules dir also qualifies a scan-root project. Deliberately out: monorepo-nested
      `.cursor/rules` in subdirectories (a repo-tree walk per 2s poll tick), the legacy
      `.cursorrules` (absent from current Cursor docs), and Cursor/Copilot user-level
      rules (app-internal storage, no file)
- [x] Lift the Claude-anchored discovery limit — a configured `scanRoots` list, so
      projects Claude Code has never opened can appear. Each root and its immediate
      children are checked; a directory qualifies only if it carries an instruction file.
      Depth is 1 on purpose: the reload poll re-runs the scan every 2s
- [x] The vendors' **global** instruction files — `~/.gemini/GEMINI.md` and
      `~/.codex/AGENTS.md`, read from a `globalRuleFiles` table and listed in the `global`
      scope beside `~/.claude/CLAUDE.md`. No configured-file notion was needed after all:
      both sit at fixed paths under the home dir, so the same table pattern that covers the
      per-project files covers these. They are read straight from the home dir, so they show
      up with no `~/.claude` and no scan roots. Copilot is absent because it has no home-dir
      instructions file (VS Code stores user-level instructions in profile settings), and
      Codex's `CODEX_HOME` / `AGENTS.override.md` precedence isn't honoured
- [x] Read-only at first; editing/sharing per source as feasible *(decided and enforced
      2026-08-29)* — memories: everything; plans: view + delete; files: read-only
      (repairs via the `@` assistant handoff). Capability is a `source.Caps` each data package declares
      (`memory.Caps`, `plan.Caps`, `memory.DocsCaps`), wired once in the TUI and asked
      through one gate; the zero value grants nothing, so a new source is read-only until
      granted, and the controls row is derived from the same struct so it can only
      advertise a key that runs. The test for granting edit to any source: engram can
      keep the promise "stay compatible with the tool that owns this file"

---

## Finishing pass *(shipped in `v0.7.0`)*

The last pass over what engram already does, before new phases start. Small UI changes
are in scope where a fix needs them.

- [x] Disconnect and re-point a team store — the missing inverse of `>init`, plus a
      visible "which store is connected". What happens to already-pulled team memories on
      disconnect is decided first, since that touches user files
- [x] Tighten the `@` handoff from `/files`: a deleted project, a capability line that
      offers work the session can't reach, one read-only hint for every row, and an
      editable check that compares path strings and is worked out in two places. Whether
      the launch directory itself should be narrower is decided, not assumed
- [x] Harden two team-store git calls: literal pathspecs for teammate file names, and
      the rollback after a rebase that drops our commit
- [x] Fix the palette placeholder being cut off on terminals narrower than 43 columns

**On hold:** the Charm v2 library upgrade (Bubble Tea, Bubbles, Lip Gloss, Glamour).
Glamour 1.0 and v2.1.0 mis-wrap a quote whose indent has a `│` bar (measured 2026-12-06;
to reproduce, put a `│` IndentToken back in `glamourStyle`, bump Glamour and run
`TestBlockquoteHasNoBarAndKeepsIndentWhenWrapped`), the bug that took Glamour back to
0.8 in `v0.6.1`. Quotes now draw with no bar in every theme (ENGR-60), so that no longer
blocks it. A different width does: Glamour 1.0 wraps a plain paragraph about 4 columns
narrower, and `TestPreviewLinesFitViewport` fails on it until the layout compensates
on purpose. A mixed build would still ship two Lip Gloss versions, so the
four libraries move together. The upgrade itself is then more than a version bump: Lip
Gloss v2 drops `ColorProfile()`, which the TUI's colour painting relies on, and Bubble
Tea v2 renames the key message type every test uses.

- Known limit, not a planned fix: on very narrow terminals a nested quote is not
  indented properly. Widths are the preview pane's, in cells (Glamour's wrap in
  parentheses; the pane is 6 wider, since ENGR-61 takes the 2-cell margin off and the
  pads add 4). In a pane 16-19 wide (wrap 10-13) the quote sits flat with its parent,
  in 20-23 (wrap 14-17) only its first line is deeper, and from 24 (wrap 18) it is
  aligned. The quote indent is clamped once per document
- Known limit, not a planned fix: text with no break points is still cut at the
  preview's edge: a long URL or link, CJK text without spaces, a long code line, a long
  inline code span. Glamour cannot break it
- Known limit, not a planned fix: a horizontal rule is clipped in a narrow preview.
  Widths are the preview pane's, in cells (the viewport in parentheses). Glamour 0.8
  draws the rule 10 cells wide, so it is cut in a pane under 14 wide (viewport under 10)
- Known limit, not a planned fix: a terminal that cannot show italic or colour shows a
  quote as just its 4-cell indent, since the bar is gone. `NO_COLOR` changes nothing
  here: the preview's escapes come from Glamour 0.8, which emits them regardless

---

## Phase 5 — Reach engram from inside other tools *(planned)*

Each item starts with a short design, then small tasks.

- [ ] A Claude Code plugin for the plugin marketplace. engram needs a real terminal, so
      a plugin can offer commands, not the TUI itself; what it surfaces is decided first
- [ ] An engram MCP server, so an agent can search memories directly (the reverse of the
      `@` handoff). Read-only vs write tools, how personal and team scope appear, and
      whether a write path needs the secret scan are decided first

---

## Phase 6 — Team stores at scale *(planned, after Phase 5)*

Both items change a core assumption, so each starts with a written design in SPEC before
any build, and the work is split into small tasks.

- [ ] Multiple team stores. engram assumes one store; a user's projects can belong to
      different teams. Promote, pull, withdraw, status and resolve each need to pick the
      right store, the sync anchor has to work per remote, and single-store users need a
      migration
- [ ] Monorepo sub-keys. A team bucket is keyed by the git remote, so every subproject of
      a monorepo shares one bucket. Per-subproject keys need a rule for what marks a
      subproject and a key that survives a folder move

---

## Not planned

Each with the reason, so it isn't re-raised without new facts.

- **Server-side memories** (Claude.ai, ChatGPT, the Gemini app, Copilot Memory). None of
  them offers a way to read memories from outside: re-checked 2026-11-08, Copilot Memory
  can only be viewed or deleted in the repository's settings
  ([GitHub Docs](https://docs.github.com/en/copilot/concepts/agents/copilot-memory)), and
  the others allow manual copy only. Revisit if a vendor ships a memory API.
- **A shared alias map in the team repo.** Teammates must pick the same `>alias` for a
  remoteless project to share a bucket. Team projects almost always have a remote, so the
  case is rare; agreeing on the name is the workaround.
- **Native Windows.** Decided 2026-09-06: the archives cross-compile and ship labelled
  untested, but nobody can verify a fix without a Windows machine. WSL works.

---

## Guiding constraints (all phases)

- Never modify a memory file unless the user explicitly edits/promotes it.
- Stay compatible with Claude Code's own reading of the files.
- No servers; sharing is plain git, host-agnostic.
- Single binary, small layered codebase.
