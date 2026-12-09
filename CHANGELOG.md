# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

> Releases are versioned with SemVer (`v0.1.0`, …). The "Phase 1 / 1.5 / 2"
> labels in [ROADMAP.md](ROADMAP.md) are development milestones, not versions.

## [Unreleased]

## [0.8.1] - 2026-12-08

### Fixed
- **A team memory added with plain git no longer shows as a conflict on every pull.** When
  your local copy still matches the store file, pull counts it as up to date. Once someone
  promotes that file with engram, pull links your copy to it (adding only the engram
  block), so it syncs like any shared memory from then on. If either side has changed it,
  it is still a conflict and is left alone.
- **Promote no longer overwrites a store file added with plain git.** If a file with no
  engram id already sits at the destination with different content, promote refuses and
  asks you to save yours under another name. This also applies to your own edit of a copy
  pulled from such a file. Promoting the same content still adopts the file.
- **Promote and `>alias` no longer freeze the screen while git looks up the project's
  remote.** The lookup runs in the background with a "checking…" line; on a slow network
  drive or a stuck git lock, the rest of engram keeps responding.
- **Two projects with the same folder name are no longer merged into one group.**
  `~/work/app` and `~/personal/app` each get their own group, labelled `work/app` and
  `personal/app`, and memories with the same name and title keep a stable order.
- **A remote URL with an IPv6 address** (`ssh://git@[::1]:2222/acme/app`) is now keyed by
  its address, not cut at the first colon, so two such servers no longer share a project.
  Brackets around anything other than an IPv6 address are refused as an unrecognized URL.
- **An empty `MEMORY.md` gets its `# Memory index` header** when engram adds the first
  entry, instead of a blank first line.

## [0.8.0] - 2026-12-08

### Changed
- **The website moved to its own repository.** The address stays engram.im; this repository
  now holds only the terminal tool, so the site's files, its CI check and `BRAND.md` are
  gone from it.
- **Blockquotes in the preview share one shape in every theme:** no `│` bar, a four-space
  indent, italic, dim text. A quote in a list now sits deeper than the list text. In
  Paperback and CRT, emphasis inside a quote no longer stands out (bold still does), and a
  heading and link text in a quote are italic too (inline code stays upright). Midnight's
  quotes change from yellow to its dim colour; its emphasis, code, links and list text
  inside a quote keep their colours. Quote text starts 2 columns further right than
  before. Other Markdown keeps its look.
- **The TUI runs on the Charm v2 libraries:** Bubble Tea v2.2.0, Bubbles v2.2.2, Lip
  Gloss v2.1.1 and Glamour v2.1.0 (all were v0.x/v1 before). Plain paragraphs and the
  list, header and status rows lay out the same at every width and in every theme; the
  preview's wrap was re-measured for Glamour v2 so lines still fill it. Bubble Tea now
  fits every colour, the preview's included, to what the terminal reports it can show.
  What changes in the preview:
  - Quotes and nested list items fill the reading column; Glamour 0.8 wrapped them a
    few columns early.
  - Text with no break points wraps onto the next line instead of being cut at the
    preview's edge: a long URL, CJK text without spaces, a long inline code span. In a
    narrow preview a URL can break at any character.
  - A bare URL, and a long link inside a quote, is printed once (Glamour 0.8 printed
    it twice).
  - Tables pad each cell by one column, and long cell text wraps onto more rows
    instead of being cut; a header that does not fit ends in `…`.
  - In Paperback and CRT, code blocks use Glamour's light and dark syntax colours
    (Glamour 0.8 used the dark set for both). Midnight's preview colours are unchanged.
  - In Paperback and CRT, the padding around inline code is a no-break space: it looks
    the same, but copied text holds U+00A0 there.
  - On a narrow terminal a nested quote is indented under its parent from a preview
    pane 15 cells wide (was 24), and a word longer than the space beside a quote's
    indent is broken.

  With `NO_COLOR` set, the preview now loses its colour too, as the rest of the screen
  already did (Glamour 0.8 coloured it regardless). Bold and italic now stay everywhere,
  where the list and header lost them before, so the selected row's title is bold. The
  binary grows by about 60% (from 16 MB to 26 MB for a plain `go build` on an Apple
  silicon Mac), because Glamour v2 brings image support (and with it Go's
  `net/http`). engram sets images to text only, so the preview never
  opens an image file or makes a network request, and it takes off the clickable
  hyperlinks Glamour v2 puts on links, whose targets come from the Markdown: a link
  shows its text and URL as before, and nothing in the preview is clickable.
- **The demo data and screenshot are new.** The README screenshot and the demo data it is
  taken from show a different set of invented projects.
- **The tap-token check names the `release` environment**, like the release job, so both
  wait for approval; the token is now a secret of that environment only.
- **A build that is not a release shows `engram dev`.** A plain `go build` showed the
  version Go makes up from the last commit (`v0.7.1-0.20261208070925-05816d2f68c1`, with
  `+dirty` on an edited tree), which read like a release in the header and in
  `engram version`. A release binary and `go install …@vX.Y.Z` show their tag as before.
- **`engram` refuses an argument it would have ignored.** `engram version extra` and
  `engram init-team <url> extra` now say what is wrong and exit with status 2. `engram
  help` lists the short forms (`--version`, `-v`, `--help`, `-h`).
- **engram starts when one source cannot be read.** A `~/.claude/plans` that is a file,
  or unreadable, used to stop engram with an error, memories included. It now starts with
  what it could load and warns about the rest on its first screen as well as on stderr,
  where the full-screen view used to wipe the warning at once. The same goes for a
  config it cannot read; the warning stays until the first key. In a session, a reload
  that cannot read the plans keeps the ones on screen and says so, once per failure,
  so the results of later actions are not covered by it.
- **The config file is written for a person to read.** It ends with a newline, and `&`,
  `<` and `>` in a value are written as themselves (they were `\u0026`, `\u003c`,
  `\u003e`). A relative `$XDG_CONFIG_HOME` is now ignored, as the XDG specification
  says, and engram uses `~/.config`: taken as it was, the config and the team store moved
  with the directory engram was started from.
- **The `?` overlay names every team verb.** The `>` row was cut off after "withdraw"
  at the dialog's full width, so `init` and `alias` never showed, and `disconnect` was
  not listed. The `@` row was cut off too. Both rows are reworded to fit.
- **The `?` overlay scrolls on a short terminal.** It was 28 rows whatever the terminal,
  so under 30 rows its bottom border and last keys were cut off and could not be
  reached. The key list now scrolls between a fixed title and about line with `↑` `↓`
  (or `j` `k`, `pgup` `pgdn`, `home` `end`), and the title row shows which way there is
  more. The scrolled list never starts on the blank line between two groups; at its end
  that line goes below the last key. Where the whole list fits nothing changes: any key
  closes it.

### Fixed
- **Wrapped text in the preview no longer loses its last letters.** Glamour 0.8 added its
  2-cell document margin without counting it in the word wrap, so a full line could be up
  to 2 cells wider than the preview and lose its end ("sierra" showed as "sierr" in a
  preview pane 44 cells wide, "bravo" as "bra" in one 92 wide). Lines now wrap 2 cells
  earlier where they were cut. In a pane 94 or more cells wide, where the preview already
  held a full line, nothing changes. Text with no break points now wraps as well, with
  the move to Glamour v2 (see Changed).
- **A dialog no longer shifts a row by a cell when its edge falls on an emoji.** An emoji
  built from several code points (a family joined with zero-width joiners, a heart with
  the emoji variation selector) is one 2-cell character on screen, but the part of a
  row to the right of a dialog was measured one code point at a time, so the row came
  out a cell too wide or too narrow and the pane border moved. It is now measured the
  way the rest of the screen is, and an emoji the edge cuts through shows as a space.
- **The dimmed page behind a dialog now dims the preview in Paperback and CRT too.** On a
  truecolor terminal the page behind a dialog fades toward the background, but colours
  set by palette number, which is how those two themes and every theme's code blocks
  colour the preview, kept full strength. They now fade like the rest. A colour set to
  palette number 0 is no longer mistaken for a reset, which tinted it with the default
  text colour. Colours 0-15 come from your terminal's own palette, so they stay as they
  are; no theme uses them.
- **A renamed memory moves in the team store when it is promoted again.** The copy under
  the old name used to stay behind at its old content. Two edits later every promote of
  the memory was refused as "changed both here and in the team store", and a teammate's
  pull kept the old file. The old-named copy is now removed in the same commit. A memory
  copied to a second file (`cp a.md b.md`, which copies its id) is not a rename, so the
  store copy of the first is left alone, and the copy is promoted under an id of its
  own, so the store keeps one file per memory. A store that already holds one id under
  two names in one folder gives a pull one local file, not two, and a write of that file
  that fails no longer places the other one instead; there, a promote removes
  the old-named copy only when it holds content this memory had, or is still exactly
  what your own earlier promote wrote, so someone else's edit to it is never deleted.
  The name in the store follows whoever promoted last: a teammate who kept the old
  file name moves the store copy back to it when they promote, with no edit lost.
- **Pull works on a team store whose first push was refused.** The clone held the
  scaffold commit and the remote had no branch, and pull failed with git's "no such ref
  was fetched". Pull now publishes what the clone holds. While the remote still refuses,
  a promote says the push was refused, with git's reason.
- **A failed `init-team` into an empty team directory that already existed can be
  retried.** It left the half-built clone there, and every retry was refused as
  "already initialized".
- **A repository path with an `@` in it gets a project key.** An SSH remote such as
  `git@github.com:acme/app@2.git` was not recognized, so its memories could only be
  promoted to `global/` or under an alias. The key is `github.com/acme/app@2`, as it
  already was for the `https://` form.
- **The "store changed" time of a memory shared at two scopes is the newest copy's.** It
  was the time of whichever copy was found first.
- **`MEMORY.md` edits are narrower.**
  - A bullet for something that is not a memory (a URL, a note in a subfolder) which
    mentions a memory in its text is no longer taken for that memory's bullet. Editing
    the memory overwrote that line, and deleting it removed the line.
  - A description that spans lines makes one bullet, not a bullet and a stray line.
  - `R` (rebuild the index) no longer fails on a `.md` entry it cannot read, such as a
    dangling symlink. It used to stop there with the other files not indexed.
  - The index is not rewritten when nothing in it changes, so its modified time stays,
    and deleting a memory that had no bullet does not fail on a read-only index.
  - An `R` that fails checks the index again at once, as a finished one does, so the
    banner does not go on counting lines it already fixed; one that stopped partway
    says how many lines it added and removed.
- **A new memory is never created as `memory.md`.** A title that came out as that name
  (the word "memory", or a title with no ASCII letter or digit) made a file that is
  `MEMORY.md` itself on a case-insensitive disk. A title with nothing usable now gives
  `untitled.md`.
- **`/files` lists rule files in a rule directory that is a symlink**, and its preview
  keeps the file's own first heading. A `CLAUDE.md` that opens with "# Acme Billing
  Service" showed that name nowhere.
- **The conflict editor refuses a memory it cannot split safely**, and says whether it
  is your copy or the team's. With a `---` line inside a multi-line frontmatter value,
  the text it offered had the rest of that value as body, and saving the resolution
  wrote that back.
- **A symlinked plan is dated by the file it points to**, so an edit through the link
  moves it in the newest-first list. A plan with no heading and no usable name is titled
  by its file name, not left as a blank row.
- **A title with an emoji keeps its row inside its column.** Some fixed-width parts of
  the screen (rows, dialogs, the palette, the help overlay) measured text one code point
  at a time, so `⚠️` counted as one cell and showed as two, and the last cell of the row
  was cut. They now measure the way the frame is painted.
- **Under the `warn` policy the promote result still says what the scan found.** The
  "possible secret" message showed only while the push ran, and the result that replaced
  it read as a clean promote.
- **A result that arrives while another view is open no longer takes the screen.** A
  secret scan that finished while you were typing a new memory's title replaced that
  dialog with the secret dialog, and your next keys answered the wrong question. The
  promote is now held and the status line says to press `P` again. A pull check that
  finished behind another view was dropped without a word; it now says to press `p`
  again. The palette and the filter show their own hints where the status line goes, so
  a message that arrives while one of them is open waits and shows for its two seconds
  when that view closes.
- **A dialog stays whole on a terminal under 13 rows.** Dialogs were centered on the
  frame before it was trimmed to the screen, so their last rows fell in the part that
  was cut.
- **`g` and `t` keep the selected memory.** They kept the row number, which after
  regrouping is a different memory, so the preview and the next `e`, `d` or `space`
  moved to one you had not picked.
- **The new-memory input stays inside its dialog when the terminal is resized.**
- **A reload that fails is tried once more, then reported once per change on disk**,
  not every two seconds.
- **Running the tests no longer writes your real config.** `go test ./...` replaced
  `~/.config/engram/config.json` with a test's alias. The test packages that touch the
  config now point it at an empty read-only directory first (`internal/testenv`).
- **Promoting a copy of a shared memory from another project no longer deletes the
  original's team copy.** After `cp a.md b.md` into a second project, promoting `b.md`
  to the same place (`global` or the same project key) looked for `a.md` only beside
  `b.md`, found nothing, took it for a rename and removed `global/a.md` from the team
  store while the first project still had `a.md`. A shared file another project still
  holds is now left alone, and the copy is shared under an id of its own. Another clone
  of the same repository is not a copy: renaming a project memory still moves its team
  copy, and the other clone follows on its next pull. A global memory held in two
  projects is always treated as a copy, so renaming one leaves the old team file.
- **A batch promote cancelled during its secret scan no longer goes ahead.** Pressing
  `esc` (which clears the marks), a reload that leaves no marked memory, or starting a
  promote from another row, while the scan of a batch still ran, left that scan running.
  When it finished, a clean result promoted the memories you had just cancelled, and a
  flagged one opened the warning for them. A result for a batch that is no longer the
  current one is now dropped.
- **A bullet with a tag before its link is read as a memory bullet again.** An index
  line like `- [WIP] [Title](a.md)` was no longer matched to `a.md`, so the index
  showed drift, a reconcile added a second bullet and deleting the memory left the old
  line behind. Links inside a hook (`- [RFC](https://…) — related: [A](a.md)`) are still
  not mistaken for the bullet's own.

### Security
- **A previewed file can no longer send escape sequences other than text styling to the
  terminal.** The
  preview already stripped control characters from a file before rendering it, but the
  Markdown renderer decodes HTML character references afterwards, so a file could write
  `&#27;` and get a live ESC back: enough to build a DCS, an APC (a Kitty image) or a
  cursor move in a memory pulled from a team store or an instruction file in a cloned
  repository. A code span, or a bracket written as `&#91;`, even let it build a conceal
  or colour code that hid text from the preview. A reference to a control character is
  now shown as the text it is written as (`&#27;`) and never decoded, and engram also
  filters what the renderer returns, keeping text and styling codes (SGR) and dropping
  every other escape sequence and control character. In a fenced code block or a link
  target, where nothing is decoded, such a reference now shows as `&amp;#27;`. This is not new
  with the Charm v2 move: the same file got through on Glamour 0.8 as well. The bytes
  were confirmed to reach the terminal; what a given terminal does with them was not
  tested.
- **The secret scan catches six more credential shapes** that had no secret-named key
  for it to go by, so a memory holding one was promoted with no prompt: an
  `Authorization: Basic …` header (when the base64 decodes to a `user:password`), an
  `Authorization: Bearer …` or `Token …` header (12 characters or more),
  `curl -u user:password`, a Slack app-level token (`xapp-…`), a Discord bot token, and
  a GitLab runner token (`glrt-…`). A `pw:` key now counts as a password key too.
  Headers and commands that hold no credential stay clean (`Bearer $TOKEN`,
  `Bearer <token>`, `Bearer $(vault-read-token)`, `curl -u user:password`, the
  `dXNlcjpwYXNzd29yZA==` documentation example). A password written in a plain
  sentence is still not caught.
- **The secret scan reads further into a line.** It now finds:
  - a secret-named key inside another value, where the key in front used to take the
    whole rest as its own value: `Note: password=…`, `Run: API_TOKEN=… ./start.sh`, a
    URL's `?password=…`, JSON after a key;
  - a quoted value that holds another quote character, a backtick or `*`, read up to
    its closing quote, and an unquoted one that holds `*`. Both stopped at the first
    of these, and the piece before it was judged too short or too plain. A space still
    ends a value, quoted or not, so a quoted passphrase of several words is judged on
    its first, as before;
  - a value in a Markdown code span (``Password: `…` ``), which was never read at all.
    The bare word `pass` is left out, because in notes it is mostly prose ("second
    pass: `>pull`");
  - a value written after a Unicode space, as pasted text often has it, quoted or not;
  - an `Authorization` header, a `curl -u` credential or a card number written with a
    no-break space (U+00A0), which now counts as a plain space for every rule. A word
    after one is no longer a finding (`password:` and a no-break space before
    `required`), as it never was after a plain space;
  - OpenAI project, service-account and admin keys (`sk-proj-…`, `sk-svcacct-…`,
    `sk-admin-…`), whose body holds `-` and `_`;
  - temporary AWS access key ids (`ASIA…`).

  A card number (the `secrets+pii` scope) must now pass the Luhn check, which about nine
  in ten millisecond timestamps and order ids fail, so they rarely block a promote now.
  A card is still found when a date or a count is written right before it. A long
  wrapped blob (20,000 lines of base64) is scanned in about a second; it took over
  twenty and froze the promote (measured on an Apple silicon Mac).
- **A pulled file cannot add lines to the withdraw ledger.** git allows a newline in a
  file name, and withdrawing a memory wrote its name into `.engram-withdrawn`, where
  each extra line is a tombstone for another id. Control characters in the name are now
  written as spaces, and a memory whose engram id cannot sit on one ledger line is
  refused before anything is removed or synced. This needed write access to the team
  store, which already allows editing the ledger directly.
- **The release job names a GitHub Environment** (`release`), so a `v*` tag can be made
  to wait for approval before the job starts or reads the Homebrew tap token. It gates
  nothing until "Required reviewers" is set on that environment in the repo's settings,
  and it stops an early or accidental tag, not someone with write access, until the
  token is also stored as a secret of that environment (CONTRIBUTING, "Releasing").
- **CI and the release workflow now build with Go 1.27.4** (was 1.27.3), clearing
  GO-2026-6859 in the standard library's `net/http`, which `govulncheck -scan module` was
  failing the `build` job on. `go.mod` still declares the `go 1.26.0` floor. engram runs no
  HTTP server and its own code imports no `net/http`, so the v0.7.0 binaries are not
  expected to be affected; the next tagged release ships with Go 1.27.4.

## [0.7.0] - 2026-11-08

### Added
- **CI rehearses the release on every push and pull request.** A new `snapshot` job in
  `ci.yml` runs `goreleaser check` (a deprecated property now fails the build, since the
  command exits 2 on one), builds a full snapshot release that publishes nothing, and
  then checks what it produced with `.github/scripts/verify-snapshot.sh`: the Homebrew
  cask must carry a `postflight_steps` block that hands `{{staged_path}}/engram` to
  `xattr`, with neither the deprecated `postflight do` stanza nor the raw GoReleaser
  `StagedPath` spelling, and the built binary must print `engram vX.Y.Z` matching the
  cask's `version` line. Until now `release.yml` was the first thing to run GoReleaser,
  on a real tag, after the GitHub Release already existed, and a hook that rendered
  wrong would install cleanly and leave the binary quarantined on other people's Macs.
  The GoReleaser version is now pinned once, in `.github/goreleaser-version`, and read by
  both workflows, so the rehearsal always runs the version that will publish. The job
  needs no secret.
- **`>disconnect` disconnects the team store, so you can switch teams.** After a
  confirm that names the store and counts your shared memories, it keeps each of them on
  your machine as a personal memory (body and id unchanged, so promoting it again
  re-shares it) and removes engram's local copy of the store. Nothing is deleted from
  your memories or from the remote. It refuses while that copy holds changes the remote
  hasn't received, and names the folder to push them from, and while a promote, withdraw
  or pull is still running. To re-point to another store, run
  `>disconnect`, then `>init <new-url>`. The palette's `init` row now names the store
  you're connected to.

### Changed
- **The roadmap is reshaped around what can actually be built.** Phase 4 is complete:
  the local instruction files of Codex, the Gemini CLI, Copilot and Cursor shipped in
  `v0.4.0`. Its second tier, reading server-side memories from Claude.ai, ChatGPT, the
  Gemini app or Copilot Memory, is now listed as not planned, because none of those
  products offers a way to read them; the site's roadmap card, its FAQ answer and
  `llms.txt` no longer promise an export/import path. ROADMAP.md gains a "Next release"
  section (disconnecting a team store, `@` handoff fixes, team-store git hardening, the
  palette placeholder on narrow terminals),
  Phase 5 (a Claude Code plugin and an MCP server), Phase 6 (multiple team stores and
  monorepo sub-keys) and a "Not planned" section with the reason for each item. The Charm
  v2 upgrade is on hold until Glamour v2 keeps the blockquote bar on wrapped lines.
- **The landing page builds with Tailwind 4.3.4.** A patch release with no intended visual
  change: the `group-open:` selectors behind the FAQ cards' rotating `+` and open padding
  are written in a new form, and on all six cards the computed styles match the 4.3.3 build
  open and closed. Newer Safari also stops getting the `@property` fallback block it no
  longer needs. `package.json` now asks for `^4.3.4` for both Tailwind packages instead of
  leaving `tailwindcss` at `^4.3.3`.

### Fixed
- **The palette placeholder is no longer cut off on narrow terminals.** Below 43 columns
  every dialog sits at its 30-cell minimum width, which left the palette input one cell
  short of `type to jump or run…`, so it read `type to jump or ru…`. The input now shows
  the shorter `jump or run…` wherever the full text would be cut, chosen by measuring both
  strings against the input's real width rather than at a fixed column. The width sweep
  test now requires a whole placeholder at every terminal width from 20 to 140 columns.
- **The `@` assistant handoff only promises what the session can reach.** Opened from
  `/files` or anywhere else, the seed prompt now offers memory work only when there is a
  memory directory and plans only when `~/.claude/plans` is inside the session, instead of
  always offering both. A rule file that is a symlink pointing out of the project is no
  longer promised as editable, because the check now resolves symlinks rather than
  comparing path strings, and the prompt and the command line read the folders the
  session may write from one place. A `/files` launch no longer carries the
  relocate-memories note, which pulled the assistant away from the file it was opened
  for. A project deleted after engram found it now gets a status line ("no longer
  exists") instead of a session opened on files that are gone. In `/files`, a row an
  assistant can't write either, such as `~/.gemini/GEMINI.md`, now says so instead of
  suggesting `@` will edit it. Both read-only hints use a colon now, not a dash.
- **Undoing a refused promote or withdraw no longer rewinds the wrong commit.** When a
  push is rejected, engram rebases onto the remote and retries; if the retry is refused it
  undoes its own commit. If the rebase had dropped that commit because a teammate already
  pushed the same change, the undo rewound whatever commit sat on top instead, such as an
  earlier promote an offline push had left for later, so that promote's commit vanished
  while its memory still read as shared. The undo now checks that HEAD is still its own
  commit (by author, date and message, which a rebase keeps) and otherwise leaves the
  clone alone; if it can't tell, it says so and leaves the reset to you.

### Security
- **A team-store file name with `*`, `?` or `[` is now one path, not a wildcard.** git
  reads those characters in a pathspec as a pattern even after `--`, so a teammate who
  committed a file named like `*.md` could make engram's own git calls reach its
  neighbours: withdrawing that file staged any uncommitted edit to a neighbouring store
  file into the commit it pushed to the team, and the cleanup after a failed promote or
  withdraw could unstage or revert a neighbour. The git calls that stage, restore or look
  up store files now run with `GIT_LITERAL_PATHSPECS=1`. Nothing could reach outside the
  store.

## [0.6.1] - 2026-11-07

### Fixed
- **Wrapped blockquotes keep their `│` bar again.** v0.6.0's Glamour 1.0 wraps quote text
  without counting the bar's own two cells and then wraps it a second time, so a single
  word drops onto a line with no bar — in the Paperback and CRT themes, at about a third of
  all widths (29 such lines across wraps 30–88 for one ordinary one-paragraph quote, against
  0 on Glamour 0.8). Plain paragraphs and the Midnight theme were unaffected. Glamour goes
  back to **0.8.0**; Bubbles, Bubble Tea and Lip Gloss stay on the 1.0 line, so the palette
  placeholder fix and the viewport changes from v0.6.0 are kept. Going back also restores
  v0.5.2's wrapping width (about four columns wider than v0.6.0) and brings back one old
  Glamour 0.8 quirk: a long URL inside a blockquote is printed twice. That is rarer and
  less visible than the missing bars. A new test renders three plain-prose quotes through
  engram's own renderer, in every theme, at each wrap width from the narrowest that fits
  the longest word beside the bar up to the 88-column reading cap, and fails if a line
  loses its bar or its indent. On Glamour 1.0 it fails in Paperback and CRT, so the next
  1.0 bump fails CI instead of passing it. The Charm v2 upgrade, which must clear
  this test, is still planned separately.
- **Release binaries now report their version with the `v`** — `engram v0.6.1`, not
  `engram 0.6.1` — in `engram --version` and in the TUI header. GoReleaser stamped the bare
  number, so a Homebrew or archive install showed a different string from a `go install`
  build (which reads `v0.6.1` from the module), the README screenshot and the landing
  page. The Homebrew cask and archive names are unchanged.

### Fixed — team sharing
- **A withdrawal whose push fails no longer leaves the memory shared for good.** Withdraw
  reset the local copy to personal even when the push failed, after which its own guard
  refused a retry ("this memory isn't shared"), and nothing else re-pushed the removal — so
  the team could keep reading a memory its owner had taken back. The local copy now stays
  team-scoped until the removal reaches the remote — offline, withdraw undoes itself
  completely and the toast says the team can still read it — and running withdraw again
  redoes it.
- **Withdraw removes every copy from the store.** One memory can sit at two store paths
  (after renaming it and promoting again, or promoting it under another placement).
  Withdraw removed only the copy under the current placement and reported success; the
  other stayed readable, and teammates' pulls kept their copies. It now removes every
  store file with that memory's id.
- **One rejected push no longer jams the team store.** If a teammate pushed first, the
  promote's or withdraw's push was rejected, the toast blamed credentials, and every later
  pull failed because the store had diverged — fixable only with git by hand. engram now
  rebases its commit onto the remote and retries once, as SPEC always described; pull
  rebases too, and a confirmed pull sends out a commit an offline push left behind (the
  pull preview never pushes). A real conflict (two people changing the same memory at
  once) aborts cleanly and names the store folder to resolve in. Two people withdrawing
  at the same time, or one re-sharing a memory while another withdraws, no longer
  conflict over the tombstone list — it is merged by memory, keeping what either side
  added and dropping what either side removed.
- **Promote no longer reverts a teammate's newer version.** Promoting a copy the team had
  moved past overwrote the teammate's edit and re-stamped the sync anchor, which hid the
  loss from the badges. Promote now checks the team's current copy first (when the remote
  is reachable) and refuses with "pull it first" (behind) or "resolve it first"
  (conflict, unknown).
- **A failed promote or withdraw leaves nothing half-done.** One that failed partway —
  a commit hook, a file it couldn't write — left its changes staged in the team store,
  where the next promote or withdraw committed and pushed them along with its own. It
  now puts everything it touched back, including the local memory.
- **A push the server refuses says why.** A branch protection rule or server hook that
  rejects the push used to read as "check your git remote/creds" or "couldn't reach the
  git remote"; the message now carries the server's own reason, and the promote or
  withdraw is undone locally, so nothing is left claiming to be shared (or withdrawn)
  when the team never got the change.

### Fixed — secret scan before promote
- **Passwords with symbols, and short ones, are now caught.** The name rule accepted only
  a base64-shaped value of 12 or more characters, so `DB_PASSWORD=P@ssw0rd!2024xyz`,
  `PASSWORD=Summer2024!` or `password: "P@ssw0rd123"` scanned clean and promote pushed
  them. A second rule now reads a value up to the next space or quote and reports one that
  mixes letters with digits or symbols, and the key list counts `credential`, `DB_PASS`
  and `pwd` (but not `bypass` or `passport`). A Markdown bold key (`**Password:** …`),
  the way memories often write a credential, counts too.
- **More token formats are recognised:** GitLab (`glpat-`), Shopify (`shpat_` and
  siblings), DigitalOcean (`dop_v1_`), Mailgun (`key-`), Twilio API keys (`SK…`), Hugging
  Face (`hf_`) and npm (`npm_`). A bare 32- or 64-character hex value still gets no rule
  of its own: it can't be told from a git SHA or a file hash.
- **Fewer false alarms on memories that talk about secrets.** A value that points at a
  secret instead of holding one (`${DB_PASSWORD}`, `process.env.TOKEN`,
  `config.apiKey`, `DB_PASSWORD_FROM_VAULT`) or is a placeholder (`xxxxxxxx`,
  `<your-token>`) no longer triggers the guard. Measured on 422 real memory, plan and
  instruction files, the change adds no new findings and drops none of the old ones.

### Fixed — memory files and settings
- **MEMORY.md lines are read correctly when a hook contains a link.** A line like
  `- [A](a.md) — see also [B](b.md)` was read as pointing at `b.md`, so refreshing B's
  line overwrote A's. Filenames with parentheses (`notes (1).md`) no longer pile up
  duplicate lines, `./a.md` and `a.md#section` count as the file they name, and a file
  whose name contains `#` or `%` keeps a single line.
- **Pull no longer deletes MEMORY.md lines that aren't memories.** The index tidy-up that
  runs after every pull treated a link to a website or to a file in a subfolder as a
  missing memory and removed it. Those lines are now left alone.
- **MEMORY.md is written safely.** engram replaces it in one step (a temp file, then a
  rename) instead of truncating it first, so a crash or a full disk can't leave Claude an
  empty index. A symlinked MEMORY.md stays a symlink, a hard-linked one is updated in
  place, and one you made read-only is still left alone.
- **Edits through symlinks show up.** A memory or plan file that is a symlink (into a
  dotfiles repo, say) is now watched by its target, so editing it reloads the view; before,
  only a restart did. A project folder that is itself a symlink is found too.
- **Projects with spaces or accents in their path are recognised.** Claude Code turns every
  character that isn't a plain letter or digit into `-` (checked against its own code);
  engram only reversed `.` and `_`, so a project under `My Projects/` or `café/` got a
  made-up path, the wrong name, and no instruction files.
- **New memories are never written outside the memory folder.** Creating one whose name
  matched a broken symlink wrote the file wherever the link pointed. It now picks the next
  free name.
- **Settings engram doesn't know are kept.** A key from a newer engram, or one added by
  hand to `config.json`, was dropped the next time a theme key was pressed. Now it stays.

### Fixed — the TUI
- **`>init <git-url>` takes a long URL.** The palette held 64 characters, so a long https
  or GitLab-subgroup URL was cut short without a word and init-team ran on the cut URL.
- **`n` no longer creates a memory in a random project.** With nothing selected (a filter
  that matches nothing), the new memory went into whichever project came first. It now
  asks you to select a memory in the project you mean. `R` had the same fallback and no
  longer guesses either.
- **Palette jumps work under a type filter.** Jumping to a memory the `t` filter hid did
  nothing at all; the filter is now reset so the jump lands.
- **The list no longer hides rows above empty space** after the window grows or a filter
  shortens the list.
- **Deleting a memory keeps your place.** The cursor moves to the memory just above it
  instead of jumping to the top of the list.
- **The preview keeps its scroll position** across the background reload (every couple of
  seconds while files change), a theme switch and a resize. It goes back to the top only
  when you select a different memory.
- **Two small hardening fixes:** the index-drift banner sanitizes the project name like
  every other line on screen, and the team store's tombstone file is never followed
  through a symlink.

## [0.6.0] - 2026-11-07

### Changed
- **The TUI now runs on Bubbles 1.0 and Glamour 1.0** (from 0.20 and 0.8), with Bubble Tea
  1.3.10, Lip Gloss 1.1 and their transitive dependencies. The visible difference is in the
  preview pane: Glamour 1.0 wraps prose about four columns earlier, so long paragraphs and
  list items can take an extra line. This upgrade was turned down once (it was closed in
  favour of waiting for Charm v2); a side-by-side render of the same long paragraphs,
  lists, links and blockquotes through both versions, in all three themes at 36, 56 and 88
  columns, found the earlier objections smaller than they looked. Both versions sometimes
  leave a wrapped word of a blockquote without its `│` bar, an open upstream Glamour
  issue, on different lines. The Charm v2 upgrade is still planned separately.
  **Correction (v0.6.1): the blockquote claim above is wrong.** Those samples mixed links
  and bold text into the quotes, which trip Glamour 0.8 too. On an ordinary prose quote,
  0.8 keeps the bar at every width tested (30–88) and 1.0 loses it at about a third of
  them — the original objection was right. v0.6.1 returns Glamour to 0.8.
- **CI uses `actions/setup-node` 7.1.0 and `goreleaser-action` 7.3.0** (from 7.0.0 and
  7.2.3). GoReleaser itself stays pinned at `v2.19.0`.

### Fixed
- **A long link inside a blockquote is no longer printed twice.** Glamour 0.8 repeated a
  wrapped URL in a quote; 1.0 renders it once. (Undone in v0.6.1, which returns to
  Glamour 0.8.)
- **The palette's placeholder is no longer cut short on 76- and 77-column terminals.** The
  header hint appeared from a fixed box width, which left the input 18–19 cells, and
  Bubbles 1.0 truncates a placeholder wider than its field, so it read
  "type to jump or r…". The hint now appears only when the input keeps room for the whole
  placeholder, a threshold derived from the two strings rather than a fixed number, and a
  test sweeps every terminal width from 20 to 140 columns (corrected in v0.6.1; this
  first read "43 to 140", from before review widened the sweep). Under 43 columns the
  placeholder still loses its last character, because every dialog shares a 30-cell
  minimum width.

### Documentation
- **"Releasing" drops its Homebrew cask step.** v0.5.2 was the first release whose cask
  GoReleaser generated with `postflight_steps` itself, and it held up: the tap's
  regenerated `Casks/engram.rb` carries the block and no `postflight do`, and after
  `brew reinstall` the installed binary has no quarantine flag and runs. The one-time
  verification step that replaced the old per-release hand-patch is therefore gone, and
  the ROADMAP's last open Phase 3 item is ticked. How to re-verify after a change to the
  hook stays in the comment beside it in `.goreleaser.yaml`.

## [0.5.2] - 2026-10-30

### Changed
- **The minimum Go version is now 1.26** (was 1.23); CI and the release workflow build with
  1.27.3. The floor is not a preference — `golang.org/x/net` `v0.62.0`, the first release
  carrying all the fixes below, declares `go 1.26.0`, as does every release from
  `v0.60.0` — and 1.25 has left Go's support window anyway, since only the two newest
  releases get security fixes. A current
  `go install` downloads the newer toolchain by itself, but distro-packaged Go commonly
  sets `GOTOOLCHAIN=local`, where it does not, so README, CONTRIBUTING and SPEC now say
  1.26.
- **CI scans for vulnerabilities, and builds on the floor as well as the ceiling.**
  `govulncheck -scan module` runs in the `build` job, so an advisory anywhere in the
  dependency tree fails the build the day it lands rather than waiting to be found by hand
  — which is how eleven accumulated. Module scanning rather than the default symbol scan
  is the whole point: all eleven were imported but never called, and the default mode
  lists those as informational and still exits 0. The trade is a red build for an advisory
  engram may never reach. A separate `floor` job rebuilds and retests on the Go version
  `go.mod` declares, with `GOTOOLCHAIN=local` so it cannot quietly download a newer
  toolchain and pass anyway; what it catches is a dependency raising its own Go floor,
  which is exactly what moved it from 1.23 above. It is a separate job rather than a
  matrix leg because a matrix renames the check to `build (1.26)` while branch protection
  requires one named exactly `build`. CI and the release workflow now pin the same Go
  patch version, so the toolchain that builds published binaries is the one CI exercises.
- **The Homebrew cask is generated with `postflight_steps`, not the deprecated
  `postflight`.** Homebrew 6.0 deprecated the old stanza, and every release regenerated
  it, so `brew` printed "Calling `postflight` is deprecated!" until the tap was
  hand-patched again, which happened after each release. GoReleaser v2.19 can emit the
  replacement, and `.goreleaser.yaml` now uses it through `install_steps`; a snapshot
  cask matches the tap's hand-patch line for line apart from the version and checksums.
  The hook itself is unchanged: it clears macOS's quarantine flag from the unsigned
  binary, without which macOS refuses to run it. The first release built this way is
  verified with a `brew reinstall` before the old re-apply step is retired.
- **The landing page builds with Tailwind 4.3.3, which changes its default sans font
  list.** Tailwind replaced `system-ui` and `ui-sans-serif` with explicit platform fonts
  (`-apple-system`, `BlinkMacSystemFont`, `Segoe UI`, `Roboto`, `Helvetica Neue`,
  `Noto Sans`, `Arial`) so CJK text respects the page's `lang` on Windows. On macOS the
  page is pixel-identical (full-page screenshots at two widths, light and dark); on
  Linux and Android, body text can move from the desktop's own font to Roboto, Noto Sans
  or Arial. Headings and the terminal mockups use the monospace stack, which did not
  change. The build also writes the neutral greys as `oklch(L 0 none)` rather than
  `oklch(L 0 0)`, the same colour in newer syntax, and stops Firefox drawing its focus
  ring on iframes, which the site has none of.

### Fixed
- **A plan's preview meta no longer doubles its directory.** It read
  `plan/plans/prompt-cache-rollout.md` and now reads `plans/prompt-cache-rollout.md`. The
  location line is built as `context/parent-dir/file`, with the parent dropped when it
  repeats the context — the same guard that stops a project's own rules file reading
  `acme/acme/CLAUDE.md`. Plans set that context to the singular `plan` against a `plans/`
  directory, so the guard missed by one character. A plan carries no type badge, so this
  word is the only type label the line shows. The value is now taken from the plan's own
  parent directory rather than written out, so it cannot drift from where
  `plan.Discover` actually reads: renaming that directory would have reintroduced the
  doubling in a new spelling. Nothing else depended on the value — the drift banner and
  the reconcile dialog are gated to the memories source, and the list filter is a
  substring match, so searching `plan` still finds plans.
- **An assistant opened from `/files` is now allowed to edit the file it was opened
  for.** `/files` is read-only, and pressing `e` or `d` there says to edit with an
  assistant instead, but the seed prompt that assistant received said to work only on
  memory files and plans: the opposite of what the hint sent you there to do. From
  `/files` the scope now includes the file you had selected and the prompt names it. A
  non-Claude assistant is no longer told "these are Claude Code's files, not your own
  `GEMINI.md`" there, since `/files` lists that very `GEMINI.md`; the note now names
  Claude Code's own files instead. engram adds no folder to reach the global
  `~/.gemini/GEMINI.md` or `~/.codex/AGENTS.md`, because theirs hold each CLI's own
  settings, approval and sandbox rules included: for those the prompt says the CLI may
  ask permission or refuse, rather than promising an edit. Launches from
  memories and plans are unchanged.
- **An assistant opened on a never-opened project's file no longer gets another
  project's memories.** In `/files`, a rule file such as `AGENTS.md` in a project Claude
  Code has never opened has no memory directory. The handoff filled the gap with the
  first project in the memory list, so the session was granted that unrelated
  project's memory directory and shown its index drift as if it were this one's. It now
  launches in the project with no memory directory.

### Security
- **`golang.org/x/net` moved to `v0.58.0` and `x/sys` to `v0.47.0`**, clearing eleven
  advisories accumulated since the last sweep. **None of them was exploitable through
  engram, and this entry should not be read as an incident:** `govulncheck` reports zero
  *called* symbols both before and after. Seven sit in `x/net/html`'s tree-construction
  parser, which engram never enters — markdown rendering goes `internal/tui` → glamour →
  bluemonday, whose only entry point into that package is `html.NewTokenizer`. The
  remaining four are module-level. This is defence in depth and alert hygiene. Two details
  worth stating rather than filing under "transitive": `GO-2026-5024` is an integer
  overflow in `x/sys/windows`, and the project publishes Windows archives; and the bump
  goes past the `v0.55.0` the alert named because `GO-2026-5942` is only fixed in
  `v0.56.0`. `x/sync`, `x/term` and `x/text` moved as transitive requirements. Rendering is
  unaffected — recapturing the README screenshot against the new build produces a
  byte-identical PNG.
- **`golang.org/x/net` moved on to `v0.62.0` and binaries build with Go 1.27.3**, clearing
  sixteen more advisories published after that sweep, in the standard library (fixed from
  Go 1.27.2) and in `x/net` (the newest two fixed only in `v0.62.0`), several in both.
  The new `vulnerability scan` step caught them the day they landed, by failing the build.
  As before, **none is reachable from engram**: `govulncheck`'s symbol scan of the
  previous tree on Go 1.27.1 reports zero called, with three in packages engram imports
  and thirteen in modules it requires. `x/sync`, `x/sys`, `x/term` and `x/text` moved as
  transitive requirements.

### Documentation
- **The README screenshot is a fresh capture, over simpler demo data.** The old one was
  stamped `v0.5.0` and showed six of its nine memory titles truncated with an ellipsis,
  `plans 0` and `files 3` — an app that looked half-empty and a version behind. The
  fictional fixtures in `docs/demo/setup.sh` are rewritten so the memories fit the panes
  (no truncated title, no wrapped preview line) and now stage plans and instruction files
  too, so every header counter shows real content. They stay entirely made up: an imaginary
  AI product, its eval harness, and the memories a team would keep about routing, retrieval
  and evals. `docs/demo/README.md` records the traps that cost a capture each, alongside
  the ones already known: `Down` steps over memory rows only, and a project's memories sort
  by type and then title, so `MEMORY.md` never sets the order. The capture command now
  takes its version stamp from the latest release tag (or an explicit `VERSION`) instead
  of a hardcoded string, and recapturing is a named part of step 2 of "Releasing" —
  `v0.5.1` shipped `v0.5.0`'s screenshot because no step called for the recapture, not
  because the stamp was stale. Nothing in CI checks the image, so the checklist is what
  holds.
- **README explains the macOS quarantine prompt on downloaded binaries.** The release
  archives are unsigned and unnotarized, so a browser-downloaded one is quarantined and
  Gatekeeper blocks the binary after extraction: Finder says Apple could not verify it is
  free of malware, and a terminal usually reports a misleading "no such file or directory".
  The install section now names the symptom and gives the one command that clears it.
  Nothing changed about the binaries; the gap was that the README pointed people at the
  download without mentioning any of this. `brew install` and `go install` were never
  affected.
- **The contributor review gate needs only `context7`.** Step 1 in `CLAUDE.md` no longer
  asks for the `sequential-thinking` MCP server: current Claude models reason without a
  separate thinking tool, and the general correctness pass it carried duplicated
  `/code-review`. Step 1 is now the context7 API check and the layering check. The gate also
  pins a `/code-review` level, since a bare run reuses whichever level was typed last, and
  names `max` as the level to ask about first. It corrects the reason the repo ships no
  `.mcp.json`: Claude Code does expand `${CONTEXT7_API_KEY}` there, but from its own
  environment, so an editor launched without the variable passes the literal placeholder.

## [0.5.1] - 2026-09-06

### Added
- **A real not-found page.** An unknown URL on engram.im used to answer with the full home
  page and a `200`, so a mistyped or stale link looked like the front door and a crawler
  could index it as a duplicate of `/`. `www/404.html` now answers with a short page and a
  genuine `404`. It carries `noindex` and stays out of the sitemap on purpose.

### Changed
- **The site's silent couplings are checked automatically.** `.github/scripts/verify-site.py`
  runs in CI and can be run by hand. It verifies that every inline script is covered by a
  CSP hash, that every page is registered as a Tailwind `@source`, and that the `FAQPage`
  schema still matches the visible FAQ cards word for word. All three were previously
  documented rules with nothing enforcing them, and all three fail only in production or
  only in a crawler, which is to say nowhere anyone looks.
- **The resolve confirm stops holding both memory bodies.** Opening a conflict kept
  each side's full text on the model for as long as the dialog was open, from a time
  when a resize re-diffed them. It hasn't re-diffed since the alignment was cached, so
  the copies were being carried for nothing: a 4,000-line memory meant two of those in
  memory until the dialog closed. Only the collapsed diff is kept now. No visible
  change to what the dialog shows.
- **Native Windows is out of scope, not pending.** It had been carried as an open
  question since 2026-07-06. Windows binaries still ship and are still labelled
  untested, and nothing about what you install changes; what changes is the honesty of
  the plan. Verifying a Windows fix needs a real Windows machine to test on, and without
  one a fix would only turn a known gap into an unknown one. Use WSL, which is a Linux
  environment and works today. See SPEC §10 for the two specific Unix assumptions.

### Fixed
- **Homebrew stops warning on every `brew` command.** Homebrew 6.0 deprecated the
  `postflight` cask stanza GoReleaser generates, so any `brew` command touching
  `ertugrulhaskan/tap/engram` printed *"Calling `postflight` is deprecated! Use
  `postflight_steps` instead"* and told users to report it to the tap. The published
  cask now uses `postflight_steps`.

  This is a hand-patch on the tap rather than a change to engram itself: GoReleaser
  cannot emit the new stanza yet (goreleaser/goreleaser#6870, PR #6873 open), so every
  release regenerates that file and reverts the patch until it can — see step 6 of
  "Releasing" in [CONTRIBUTING.md](CONTRIBUTING.md). The stanza clears the macOS
  quarantine flag and is load-bearing, not cosmetic: without it Gatekeeper refuses to
  exec the binary at all, so the swap is verified against a real `brew reinstall`
  rather than assumed.

### Security
- **The site sends security response headers.** New `www/_headers`, read by Cloudflare Pages
  at deploy time: HSTS (one year, `includeSubDomains`, no `preload`), `X-Frame-Options: DENY`,
  a `Permissions-Policy` that denies every browser feature the site does not use, and a
  Content-Security-Policy. Previously the only headers sent were `X-Content-Type-Options` and
  `Referrer-Policy`, both from Cloudflare's own defaults.

  The CSP carries no `'unsafe-inline'`: the two inline theme guards are allowed by SHA-256
  hash, and the only external origins permitted are Cloudflare's analytics beacon and, once a
  visitor accepts cookies, Google Analytics. Verified in a browser against the real header
  file rather than assumed — the pages load with no violations, and accepting cookies still
  loads and reports to GA.

  **This ships on a deploy, not on a push.** Until `npx wrangler pages deploy` runs, production
  keeps the old two headers.
- **Dependencies are watched again.** A new `.github/dependabot.yml` opens grouped monthly
  version-update pull requests for Go modules, GitHub Actions and the Tailwind build. The
  trigger was two reachable advisories in `goldmark` and `x/net` that sat unnoticed until
  they were found by hand. Note this file covers *version* updates only: Dependabot
  security alerts are a repository setting, not a file, and are noted as such in the config.
- **The build workflows are pinned and least-privileged.** Every GitHub Action is now
  referenced by commit SHA rather than a mutable tag, and `ci.yml` declares
  `permissions: contents: read` instead of inheriting the repository default. This matters
  because `release.yml` carries a token that can write the Homebrew tap, so an action tag
  moved under us reaches the publishing path. `release.yml` is never exercised by CI, since
  it runs only on a `v*` tag, so a bump touching it first executes during a real release;
  the config says so at the point of decision rather than silencing those updates, because
  a Dependabot `ignore` rule would suppress security pull requests along with them.

## [0.5.0] - 2026-09-05

### Added
- **`@Gemini`, `@Codex` and `@Copilot` join `@Claude`.** The assistant handoff is
  a registry now, not a single provider. The palette's `@` section lists whichever
  of the four CLIs you have on `PATH` — all of them optional, and with none
  installed it lists all four rather than nothing, so `@` is never an empty
  section that explains nothing; picking one then says where to get it. Each one
  launches an **interactive** session seeded with the selected project's
  memory/plan health, exactly as `@Claude` always has. When the session exits,
  the status line names the assistant that ran.

  Every provider passes the memory directory through to its CLI — `--add-dir` for
  Claude, Codex and Copilot, `--include-directories` for Gemini. engram launches in
  the project directory while the memories live under `~/.claude` outside it, so a
  provider that dropped it would open a session pointed at files it wasn't allowed
  to touch.

  Where an assistant reads instructions of its own — `GEMINI.md`, `AGENTS.md`,
  `.github/copilot-instructions.md` — the seed prompt names that file and says the
  memories are Claude Code's, so the session treats them as data to maintain rather
  than mistaking them for its own rules.
- **`>resolve` shows an inline diff before `$EDITOR` opens.** The confirm used
  to print the first conflict hunk verbatim — the raw `<<<<<<<` / `=======` /
  `>>>>>>>` block — which showed the two versions stacked but left you to spot
  the difference. It now diffs them line by line: `−` for your lines, `+` for
  the store's, in the same two colors the row badges already use for *ahead*
  and *behind*, with two lines of context and longer unchanged runs collapsed
  to a count (`⋮ 6 unchanged lines`). When only the sync anchor differs and the
  shared content matches, it says exactly that rather than showing an empty
  box. A long conflict is capped, and the row that stands for the rest says
  "more lines", never "unchanged" — what it hides includes changes. The resolve
  mechanics underneath are unchanged.

  It's a unified diff, not two columns: a dialog is capped at 68 cells, so
  side-by-side would leave ~32 per side and shred ordinary prose.
- **`>alias <name>` keys a project that has no git remote.** Project identity
  comes from the git remote, so a remoteless project could only ever promote
  *globally* — its memories landed in the flat `global/` namespace, losing their
  project and competing for filenames there. `>alias acme-app` on a memory in
  such a project gives it a key of its own: promote offers *this project* again,
  keyed by `alias/acme-app`, and pull places the team's copies back into it.
  The name is lowercased and must be one safe path component (letters, digits,
  `.`, `_`, `-`, and none of the names Windows reserves); it is stored in the
  config as `projectAliases` (memory dir → alias) and survives `/settings`
  edits. The remote always wins: the alias is consulted only while git reports
  there is no origin — not when git fails for some other reason, which would
  let a stale alias override a real remote on a hiccup — so a project that
  later gains a remote promotes under its remote key from then on; what was
  already promoted under the alias stays in that bucket (pull reports it
  skipped) until promoted again. A project whose folder has since vanished
  keeps its alias. Bare `>alias` reports the current key; `>alias -` clears it.
  The command refuses, saying why, on a project that has a remote (naming the
  key), on one git can't answer for, on your home folder's memory project, on a
  name another project already holds (two projects on one alias would pull
  into each other — a name held by a project that is gone is freed via
  `/settings`, never taken over), and on a config file that doesn't parse
  (writing over it would replace your settings with defaults — theme changes
  and `/settings` edits now refuse the same way, and say so, instead of silently
  resetting the file). Two teammates still have to pick the *same* alias to
  meet — coordinating that is the open follow-up.

  One narrow refusal is worth knowing about: a project whose git remote host is
  literally `alias` — an `ssh_config` `Host alias` — can't be keyed, because
  `alias:acme` normalizes to exactly the key an alias named `acme` would claim,
  and two unrelated projects sharing one bucket would pull into each other. Such
  a project promotes globally, and the message says so and names the fix (rename
  the ssh alias) rather than reporting it as a git problem — git answered fine. If v0.4.0 already
  promoted such a project, its store copies stay under the old key and `>pull`
  reports them skipped, the same migration note as a project that gains a remote.

  Clearing works even where setting is refused: `>alias -` removes an entry for
  *any* project, including your home folder or a machine with no git installed.
  A guard on setting a value shouldn't trap the value already there.
- **"git not found" is now actually shown.** Every team verb checked for git
  first, but the message landed on a discarded copy of the model, so a machine
  without git saw the palette close silently.
- **A hand-edited config can't wipe your settings any more.** Every write to
  `config.json` goes through one path that refuses a file that doesn't parse
  (and says so) instead of replacing it with defaults; the `/settings` reload
  applies your edit without saving the file back, and names any
  `projectAliases` entry it had to ignore.

### Changed
- **A `config.json` that doesn't parse now stops startup** instead of being
  silently replaced by defaults. Defaults are the wrong answer once the file
  carries `projectAliases`: engram would start with none of them, and a promote
  on an aliased project would publish into `global/` — a placement decision made
  off a file engram couldn't read. The message names the file and the JSON fault
  so it can be fixed in any editor, and it matches what every write path already
  did with the same file. An empty file is the one exception: it carries no
  setting to protect, and it is what the old truncating write left behind on a
  crash or a full disk, so it reads as absent and the upgraded binary starts.
- **`@` opens the assistant list instead of launching Claude Code.** With four
  providers there is no single right answer for a bare keypress, and picking
  silently would start a session you never chose — so `@` now opens the palette
  scoped to `@`, with the cursor after it so typing narrows (`@co` → Codex and
  Copilot). The `/files` read-only hint drops its stale "ctrl+p, then @" detour
  and just says to press `@`.

### Fixed
- `esc` on the plans or files source no longer clears — and announces clearing —
  memory marks that aren't drawn there. Marks belong to the memories list; they
  wait for you to come back, where the mark column shows them again — and a
  batch promote still confirms its count before anything moves.
- **Saving the config can no longer produce a file engram refuses to start
  from.** The write truncated the file before writing the new contents, and
  engram writes it on every `1`/`2`/`3` theme keypress and every `>alias` — a
  crash, a `kill`, or a full disk in between left a half-written `config.json`,
  which the change above then treats as a fatal startup error, with the repair
  it points at (`/settings`) inside the TUI that no longer opens. The new
  contents now go to a temp file beside it and are renamed over, so a reader
  sees the whole old file or the whole new one. A file you made read-only is
  still refused, as the old write refused it: a rename needs only the directory,
  so the write asks the file for access first. Your file's permissions are
  carried across the rename, so a `chmod 600` on `config.json` sticks — and a
  `config.json` your dotfiles manager symlinks into a repo is still written
  *through* the link, rather than being replaced by a regular file.
- **A project key no longer depends on how a teammate's filesystem spells it.**
  A remote whose path ends in a dot or a space (`github.com/acme/app.`) keyed a
  different store bucket from the same remote without it — until a teammate
  checked the store out on Windows, where NTFS strips both and merges the two
  directories, mixing up two unrelated projects' memories. Both are now trimmed
  from the host and from every path segment. A `.` segment is dropped and a `..`
  segment is refused rather than collapsed: `acme/../app` used to reach the store
  as `acme/app`, another repository's bucket. A segment that is only dots or
  spaces is refused too, since NTFS would strip it to nothing. If you have such a remote and had
  already promoted under it, those memories stay in the old bucket (`>pull`
  reports them skipped) until you promote them again — the same migration note
  that applies to a project which gains a remote after being keyed by `>alias`.
- **Settings changed outside this engram session are picked up within two
  seconds** instead of at the next restart. The poll re-read `scanRoots` and
  nothing else, so a second window — or a hand edit — left this one deciding
  off values it could no longer see: `projectAliases`, which decides *where* a
  promote places a memory (so it would land in `global/` while the scope dialog
  said the project had no key), and `secretScanAction`, which decides whether
  credentials are caught before a push. The theme is deliberately excluded: it
  changes only when you press `1`–`3` or edit `/settings`.
- `>alias` on a project whose configured alias engram had to ignore — malformed,
  or claimed by two memory dirs — now says so, instead of reporting the project
  as one that was never aliased.
- Palette rows no longer pass a description straight to the renderer when it is
  short enough not to need truncating. Control characters were stripped on the
  clipping path only, so a project name read off disk could carry a terminal
  escape sequence into the frame as long as it fit.
- **The `>alias` palette row shows the key it would actually store.** It echoed
  what you typed, so `>alias Acme` advertised a key the store never uses (it
  files the project under `acme`) and `>alias My App` advertised an action the
  command then refuses outright. It now shows the normalized name, or the
  refusal — the same rule the rest of the UI follows: never offer an action
  that can't run.
- **The promote dialog stops offering `>alias` on the one project that refuses
  it** by reading a single value instead of a state plus a flag. Your home
  folder's memory project reaches git exactly like any project with no remote,
  so `team.ClassifyRemote` now reports it as its own state rather than leaving
  the dialog to ask separately — which also means the check runs once per
  promote instead of three times.
- The resolve confirm's inline diff no longer replaces a **single** skipped
  line with "⋮ 1 unchanged line". The elision took the same screen row and
  showed less; with two lines of context, two changes five lines apart hit this
  every time.
- Leaving the resolve confirm now drops what it was holding — both memory
  bodies, the rendered diff and the paths — on the accept path as well as the
  cancel path. Resolving one long memory kept both copies on the model for the
  rest of the session, and a later failure to open a conflict would have shown
  the previous memory's diff.
- **The landing page's footer passes Lighthouse's dark-mode contrast and tap-target
  audits.** The tagline and the licence line rendered neutral-500 on the dark
  background (4.17:1, below the 4.5:1 floor); both now switch to neutral-400 in
  dark mode, the same token the header links already use. The six footer links
  were 16px-tall targets and gained 4px of vertical padding, clearing the 24px
  minimum. The privacy page also links home as `/` instead of `index.html`, which
  Cloudflare Pages answers with a 308 redirect.
- **The privacy policy discloses the page-view count Cloudflare adds at the edge.**
  Cloudflare Web Analytics is a toggle on the Pages project, not in the repo, and its
  beacon loads on every page ahead of the cookie banner; the policy named only Google
  Analytics and server logs. It now lists what the beacon records, on Cloudflare's own
  description (no cookies, no fingerprinting), and the basis for running it without
  consent. The policy's date and the sitemap's `lastmod` move together.

### Security
- Two indirect dependencies moved past published advisories that `govulncheck`
  reports as reachable from the preview renderer: `github.com/yuin/goldmark`
  v1.7.4 → v1.7.17 ([GO-2026-5320](https://pkg.go.dev/vuln/GO-2026-5320)) and
  `golang.org/x/net` v0.27.0 → v0.38.0 ([GO-2025-3595](https://pkg.go.dev/vuln/GO-2025-3595)),
  with `x/sync`, `x/sys`, `x/term` and `x/text` following. Both are XSS-class
  advisories in the Markdown stack's HTML handling; engram renders to a terminal,
  not a browser, so the practical exposure was slight. The scan now reports no
  reachable advisory.

## [0.4.0] - 2026-08-24

Phase 4 tier 1: engram stops being Claude-only. The local instruction files the
other assistants read — `AGENTS.md`, `GEMINI.md`, GitHub Copilot's instructions
and Cursor rules — are now browsable read-only in `/files`, per project and, where
a vendor has one, from your home folder. A `scanRoots` setting lifts the limit that
a project had to have been opened in Claude Code before engram could see it. On the
team side, `>pull` learned to reconcile global-scoped memories with the same
direction-aware safety it already gave project ones, and `promote` learned to act on
a set: `space` marks memories, `a` marks everything the filters left, and the whole
batch lands as one commit — each memory in it scanned by a secret scan that now
reads logical lines and weighs entropy, so a credential split by a soft wrap, or one
sitting under a name that gives nothing away, no longer slips through.

### Added
- **Promote a whole type at once.** `a` marks every memory in the list. Because
  `t` already narrows the list to one type, cycling to `feedback` and pressing `a`
  marks exactly the feedback memories — the type filter *is* the selection, so
  there is no second "promote a type" path to keep in step with the batch one.
  Everything downstream is the batch promote that already existed: one commit,
  one push, every memory secret-scanned.

  It scales `space` up rather than sitting beside it. Pressing `a` on a list whose
  memories are all marked unmarks exactly those, so the key is never dead; on a
  partly-marked list it completes the set instead, which is what keeps it from
  discarding marks made by hand.

  "The list" means everything the filters left, not the rows that fit on screen —
  fifty matches are fifty marks even where twenty are visible. The filters are the
  selection; where the fold falls is not.

  **Marks outside the filters are never touched.** That is what lets a batch span
  two types — mark one, switch the filter, mark another — and it is also the risk,
  so the status line names what it acted on (`marked 3 feedback memories`) and
  appends the running total whenever any mark sits outside that list
  (`· 4 marked in all`). A batch wider than what you are looking at can't be a
  surprise at the promote confirm.

  The type is named only when the type filter *alone* built the list. Add a search
  on top and the line keeps its "in the list" hedge — `marked 1 feedback memory`
  would otherwise claim a whole type when two of its three memories are not
  marked. The name it uses is the one on the row badges, so a `other`-badged
  memory never reports as `unknown`.

- **Promote several memories at once, as one commit.** `space` marks a memory (and
  moves down, so marking a run costs one keystroke each); `esc` clears the marks.
  With marks set, `promote` acts on the marked set instead of the cursor row, and
  the whole set is written, committed and pushed **once** — promoting five memories
  used to mean five commits and five pushes for what you did as a single act.

  The scope modal offers **their own projects** — each memory lands in its own
  project key, so a batch can span several — or `global` for all of them. It states
  the real spread before you choose (how many distinct keys, and how many have no
  git remote and will therefore go global). A mark hidden by a search filter still
  promotes: dropping it would quietly promote less than you marked.

  **Every memory in the batch is secret-scanned**, not just the first, and a flagged
  one is decided on its own terms: `y` includes it, `n` skips it (leaving that one
  personal), `esc` abandons the batch. Skipping works under `block-strict` too, since
  it overrides nothing — it promotes less. Whatever survives still lands as one
  commit, and the result line reports both what was skipped and what was included
  past a finding, rather than reading as a clean sweep.

  Nothing is written until the whole batch has been prepared, so a batch that can't
  go through — an unsafe project key, an unreadable memory, or two memories that
  would claim the same path in the store — leaves every local file untouched instead
  of half-applying. That last case is new to batching: on disk neither copy exists
  yet, so the existing collision check couldn't have seen it. Paths are compared
  case-folded, because `Notes.md` and `notes.md` are one file on macOS and Windows
  and an exact compare would have lost one of the two.

  The mark column appears only while something is marked, so every single-memory
  view keeps exactly the layout it had before.

- **The promote secret scan now catches a secret that doesn't look like one.** The
  scan read a value two ways — is it a known key format, and is it sitting under a
  secret-ish name — which left one gap wide open: a raw generated value under a name
  that gives nothing away (`deploy: Xk9mPq2…`). Neither question can reach it, and
  that is exactly the shape a hand-written memory tends to carry.

  A third layer now judges the value on its own: a run of 28 or more credential
  characters scoring at least 4.4 bits of Shannon entropy is reported as
  `high-entropy-string`, redacted like every other finding. It speaks only when the
  other two layers are silent, so a recognized key is never listed twice.

  The thresholds were measured against a real corpus rather than picked, and the
  measurement is what shaped the design. Entropy alone turned out to be unusable: a
  filesystem path is a single unbroken run — `/` and `-` are both base64 characters —
  and a long one scores 4.45–4.62, above any bar a 28-character key must also clear.
  Ten of ten findings on a 105-file corpus were paths. Raising the threshold would
  have traded those for missed keys, so the fix is structural instead: a run made of
  five or more separator-joined words is text, not a token, and is vetoed regardless
  of how it scores. That takes the same corpus to **zero** findings while costing, at
  worst, one real key in 12,000 — measured over 200,000 synthetic values per format,
  not assumed. `internal/secrets.TestEntropyCorpus` re-runs the whole measurement
  against any tree of memories via `ENGRAM_CORPUS_ROOT`.

  Deliberately still missed: hex-encoded secrets, which are indistinguishable from
  the SHAs and UUIDs that fill real memories, and anything under 28 characters. The
  scan stays a guard with an informed override, not a guarantee.

- **Cursor rules and Copilot's path-scoped instructions are now in `/files`.** Every
  `.mdc` file under a project's `.cursor/rules/` (badged `cursor`) and every
  `.instructions.md` under `.github/instructions/` (badged `copilot`) lists read-only
  beside the project's other instruction files — folders inside the rules dir included,
  since Cursor documents organizing rules that way. This closes tier 1's last local
  format: the first sources that are *directories* of files rather than one file at a
  fixed path.

  These files carry frontmatter, and the preview treats it the way it deserves: the
  markdown body renders clean, and the one fact the frontmatter exists to state — which
  files the rules bind to — shows as a line under the title: `applies to src/**/*.ts`
  (from `globs` / `applyTo`), or `always applied`. A directory carrying only Cursor
  rules also counts as a project under `scanRoots` now.

  Deliberate boundaries, so nothing surprises later: only the documented extensions
  count (Cursor itself ignores a plain `.md` in its rules folder, so engram does too);
  nested `.cursor/rules` folders deeper inside a repo are not found (that would walk
  the whole repo tree on every 2s reload poll); the legacy `.cursorrules` file is
  skipped (current Cursor docs document `.mdc` rules and `AGENTS.md`, which engram
  already reads); and Cursor/Copilot *user-level* rules live in app settings, not
  files, so there is nothing to read.
- **The vendors' global instruction files are now in `/files`.** `~/.gemini/GEMINI.md`
  (Gemini CLI) and `~/.codex/AGENTS.md` (Codex) are listed in the `global` scope beside
  `~/.claude/CLAUDE.md`, with the same `gemini` / `agents` badges their per-project
  counterparts carry. This is the half of vendor-file support that was missing: engram
  showed a project's `GEMINI.md` but not the global one that applies to *every* project.

  Unlike per-project discovery, these are read straight from your home folder — so they
  appear with no `~/.claude` tree and no `scanRoots` configured. They belong to no project,
  so `@Claude` on one opens in `~/.claude` — the same place it already opened for the global
  `CLAUDE.md` — rather than in an unrelated repo.

  Two deliberate gaps: **Copilot** has no home-folder instructions file (VS Code keeps
  user-level instructions in profile settings), and Codex's `CODEX_HOME` relocation and
  `AGENTS.override.md` precedence are not honoured — engram reads the default
  `~/.codex/AGENTS.md` only.
- **Projects Claude Code has never opened can now appear, via configured scan roots.**
  A new `scanRoots` list in the config (`~/.config/engram/config.json`) names extra
  directories to look for projects in. Each root **and its immediate children** are
  checked, and a directory counts as a project only when it carries an instruction file
  (`CLAUDE.md`, `AGENTS.md`, `GEMINI.md` or `.github/copilot-instructions.md`). A leading
  `~` is expanded; a root must be absolute once expanded, and symlinked
  directories are not followed.

  ```json
  { "scanRoots": ["~/Documents/workspace", "~/work"] }
  ```

  This lifts the limit every tier-1 source inherited: engram previously reached a project
  only by decoding a folder key under `~/.claude/projects/`, so a repo you had never opened
  in Claude Code was invisible no matter which assistant's files it held.

  **Depth is deliberately 1.** The fingerprint that drives the reload poll re-runs this
  every 2 seconds, so a recursive walk would re-read a whole workspace tree tens of times a
  minute. One `ReadDir` per root plus a few stats stays negligible. Dotted directories are
  skipped, a project Claude already knows about is never listed twice (Claude's copy wins,
  since it is the one with a memory folder), and scan roots are **additive** — they still
  work when `~/.claude` is missing entirely. Scanned projects contribute instruction files
  only; they have no memory folder, so no `MEMORY.md` row.

  The config is re-read each poll tick on purpose, so adding a root takes effect live
  rather than at the next restart.

- **`GEMINI.md` and `.github/copilot-instructions.md` now show in the `/files` source** —
  Phase 4 tier 1 continues. Each project's Gemini CLI context file and repo-wide GitHub
  Copilot instructions are listed read-only alongside its `CLAUDE.md` and `AGENTS.md`,
  badged `gemini` and `copilot`, sorted `CLAUDE.md` → `AGENTS.md` → `GEMINI.md` →
  `copilot-instructions.md` → `MEMORY.md` within a project. External edits trigger the
  same poll reload as the other docs.

  The four vendor badges deliberately share one colour: the colour says "someone else's
  rules", the label says whose, so a new vendor costs a word rather than another hue in a
  small palette.

  **Two scope limits, stated plainly.** These inherit the `AGENTS.md` limit — engram finds
  them only for projects it already knows about, ones with a folder under
  `~/.claude/projects/`. And it reads each project's *own* file only: a vendor's global
  equivalent (`~/.gemini/GEMINI.md`) sits outside the `~/.claude` tree the walk is anchored
  to. The path-scoped rule *directories* — Copilot's `.github/instructions/*.instructions.md`
  and Cursor's `.cursor/rules/*.mdc` — are still out, because a directory of
  frontmatter-bearing files needs more than the flat `DocFile` shape.

  Internally the per-project instruction files moved to one `projectRuleFiles` table that
  discovery, the change fingerprint and the sort rank all read, so adding a vendor is one
  row instead of four edits that can drift apart.

- **`AGENTS.md` now shows in the `/files` source** — the first step of Phase 4 tier 1
  (other assistants). Each project's `AGENTS.md` is listed read-only next to its
  `CLAUDE.md`, carrying an `agents` badge so the two don't both read `rules`, and sorted
  `CLAUDE.md` → `AGENTS.md` → `MEMORY.md` within a project. `AGENTS.md` is the cross-tool
  instruction standard read by Codex, Cursor and Copilot (and by Claude Code itself).
  External edits trigger the same poll reload as the other docs.

  **Scope limit, stated plainly:** engram finds `AGENTS.md` only for projects it already
  knows about — ones with a folder under `~/.claude/projects/`. A repo you have never
  opened in Claude Code will not appear, because the walk starts from that folder. Lifting
  that needs a configured set of scanned roots, which is tracked separately.

  The site says so too: the roadmap card "Other assistants" moves from `next` to `started`,
  the FAQ answer changes from "Not yet" to "Partly" and names the scope limit outright, and
  `llms.txt` matches. The `FAQPage` schema was updated in lockstep with the visible card and
  re-checked word-for-word.

### Fixed
- **The batch scope dialog no longer promotes a set you did not choose.** A
  background reload drops marks whose memory left the list. Doing that while the
  scope dialog was open emptied the batch without closing the dialog, so `enter`
  stopped reading as a batch and fell through to the single-memory path — which
  promoted an unset path and failed with `open :`. A partial prune was the worse
  half: the dialog stayed open and would have promoted the remainder. Any change
  to the marked set now cancels the dialog and says so, rather than quietly
  deciding about a different set than the one on screen.
- **`promote 1 memories` reads as `promote 1 memory`.** Marking a single memory
  and pressing `P` is ordinary, and the header is the first thing that batch
  shows. The mechanics line four rows below it in the same dialog was already
  plural-aware.
- **Marking a whole type no longer stalls the UI.** Resolving each marked
  memory's project key shells out to git, and the batch did it once per mark on
  the event loop — `t` then `a` on a large type meant one process per memory.
  Keys resolve once per project directory now, which is the count that actually
  varies.

- **Pull no longer reverts a memory you re-promoted to a different scope.** A
  memory promoted to a project and later promoted globally leaves its original
  `projects/<key>/` copy behind in the store — the same id under two scopes. The
  projects walk matched that abandoned copy by id and fast-forwarded the local
  file onto it, undoing the newer content and resetting `engram.project` back to
  the project key. Two ordinary actions, silent loss, and the `>pull` confirm
  reported it as an ordinary update.

  Where an id has more than one store copy, pull now reconciles only against the
  copy the local file actually tracks: the one whose `engram.project` matches, or
  failing that the first the store index found. That is the rule `storeCopyRaw`
  already used to decide the `[behind]` badge, so the badge and the action it
  offers now resolve to the same copy — previously the badge could describe one
  copy while pull wrote another.

  The guard engages only on that genuine ambiguity. A memory with a single store
  copy is reconciled exactly as before, including one whose recorded scope the
  store no longer carries — skipping those would strand them as permanently
  `[behind]` behind a dead `p` key.

  Reachable since `v0.3.0`, which walked `projects/` only and applied no scope
  check at all.
- **The type chip names a type the way the rows do.** Cycling `t` to the memories
  with no frontmatter type left the chip reading `type: unknown` while every row it
  had just filtered badged `other` — the chip rendered the raw enum value where the
  badges, the by-type group headers, and the mark status line all go through the
  shared label. The chip now uses that same label, so the control and the list it
  shapes name one thing once. The other four types were never affected: their enum
  value and their label are the same string.

- **The promote secret scan now catches a credential split across lines.** The
  scanner read one physical line at a time, so a token broken by a soft wrap, a
  YAML block scalar, or a backslash continuation matched no rule — no rule ever saw
  the whole value. That was structural, not a missing pattern: no additional regex
  could have closed it.

  The same rules now also run over *logical* lines, with the breaks that merely wrap
  a value removed. A break counts as a wrap only when runs of credential characters
  meet across it and at least one carries a digit or runs long — enough to reassemble
  `AKIA1234` + `5678ABCDEFGH`, not enough to fuse two ordinary sentences. A match
  spanning a wrap reports the line the value starts on, and findings stay redacted.
  Line endings are normalised before any of this, so a CRLF memory reassembles
  exactly like an LF one — left alone, the carriage return sits between the two
  runs and no wrap is ever detected, which would have disabled the pass entirely
  for a whole class of file.

  Existing behavior is untouched by construction: with nothing wrapped, the second
  pass sees exactly what the first did and every finding it produces is a duplicate
  that is dropped.
- **Withdraw now says when it could not verify ownership.** Withdraw is owner-only —
  engram compares the memory's recorded `owner` against your git email — but the check
  is skipped whenever either side is unknown, and it used to be skipped *silently*. A
  machine with no `user.email` configured could withdraw any memory, a teammate's
  included, with nothing on screen saying the guard had not run.

  The behavior is unchanged and deliberate: the guard still **fails open**, because
  refusing to withdraw your own memory because git is misconfigured would be the worse
  failure, and every team write already stops at a confirm. What changed is that the
  confirm now discloses it, and names *which* side is missing — the memory records no
  owner, or this machine has no git email — since one is the memory's history and the
  other is a single config line away. A verified owner, and a known mismatch (which
  withdraw refuses outright, as before), both render exactly as they did.

- **ROADMAP.md no longer misstates what shipped.** An audit of all 41 checkboxes
  against the code, git, the published cask and the live site found the code claims
  accurate but the file wrong in three places. Phase 3 stopped at `v0.2.1` and never
  learned about `v0.3.0` — while Phase 1 already said "shipped in `v0.3.0`", so the
  file contradicted itself. The release-tooling item claimed GoReleaser publishes the
  Homebrew cask with no caveat; that step worked for `v0.2.0` and `v0.2.1` but has
  returned 403 since `v0.3.0`, whose cask was applied by hand — both it and the tap
  item now say so. And the `GEMINI.md` item was ticked while the text two
  entries below said that item was not complete; the per-project scope it actually
  covers is now stated, and the global-file item no longer contradicts it.

  The `v0.3.0` docs sync updated `www/`, the derived files and README but not ROADMAP,
  which is how this survived.
- **The preview meta no longer repeats the project name.** A file sitting in a project's
  root has a parent directory whose name *is* the project, so the generic
  "project/parent/file" location line rendered `acme-site/acme-site/AGENTS.md`. It has read
  that way for every project's own `CLAUDE.md` since the `/files` source shipped; listing
  whole projects from a scan root is what finally made it obvious. Nested files keep their
  parent (`acme/.github/copilot-instructions.md`, `acme/memory/thing.md`).

### Changed
- **Pull no longer deletes a withdrawn memory it cannot prove is someone else's.**
  Withdrawal propagation is the one case where `>pull` deletes a local file. It
  kept the owner's own copy on another machine — demoting it to personal rather
  than removing it — but decided that by requiring a positive match between the
  memory's recorded `owner` and your git email. Every other case fell through to
  the delete: a copy with no `owner` stamped, a machine with no `user.email`
  configured, or an address that had simply changed since the memory was promoted.

  Those are all states in which ownership is *unknown*, not states in which the
  memory is provably a teammate's — and the guard was resolving unknown toward
  deletion. It now demotes instead, and removal is reserved for an owner that is
  recorded, comparable and different. That matches `withdraw`'s own owner check,
  which has always failed open on the same reasoning ("this check catches
  accidents, not attacks"). A stale `scope: team` stamp on a kept file surfaces as
  `! missing` and is recoverable; a deleted file is not.

  Unchanged: a personal memory is still never removed, an unshared local edit is
  still never discarded, and a teammate's genuinely-owned withdrawn copy is still
  removed.
- **`>pull` now reconciles global-scoped memories too.** It previously walked the
  store's `projects/` folder only, so a global memory whose team copy had advanced
  showed `[behind]` but could only be taken through `>resolve` — a workaround, not a
  path. Pull now gives an existing local copy of a global memory the same
  direction-aware treatment as a project memory: fast-forward a clean incoming
  update, leave a local-ahead copy alone, flag a real divergence, never overwrite.
  The status bar and sync strip advertise `p pull` for a behind global memory
  accordingly, instead of steering into the resolve editor.

  One thing pull still never does: *place* a global memory you hold nowhere. It
  belongs to no project, so there is no folder to put it in — the store is its home
  until you promote it into a project yourself. Such memories are not counted as
  skipped; they are simply not local business yet.
- **The `/files` labels no longer name only `CLAUDE.md`.** The command palette entry read
  "CLAUDE.md & MEMORY.md — read-only" and the `@Claude` seed prompt said the user was
  browsing their "CLAUDE.md / MEMORY.md files" — both were already wrong once `AGENTS.md`
  landed and would have been wronger with four instruction files. They now read
  "instruction files & MEMORY.md — read-only" and "instruction and index files".
- **The hero pill above the headline now carries the release**, not a second copy of
  the pitch: `v0.4.0 out now · free and open source`, linking to the latest GitHub
  release. It previously read "your team's AI memory, in one place", which said the
  same thing as the headline directly under it and the subhead under that. The
  version is hardcoded like the ones in the terminal mockups, so cutting a release
  bumps all of them together.
- **The site moves from Netlify to Cloudflare Pages** (project `engram-im`) — same
  static `www/` upload, no build step, deployed with
  `npx wrangler pages deploy www --project-name=engram-im`. The DNS zone moved to
  Cloudflare too (Namecheap stays the registrar only): Pages can't verify an apex
  pointed by an ALIAS record, because that flattens to A records and verification
  wants a literal CNAME. Pages serves pages extensionless and 308-redirects
  `/privacy.html` → `/privacy`, so the footer link, `<link rel="canonical">`,
  `og:url`, `sitemap.xml` and `llms.txt` now all use `/privacy` — otherwise the
  canonical would point at a redirect. `netlify.toml` is removed.
- **The privacy policy names the right host.** It still credited Netlify with the
  site's server logs and linked Netlify's privacy policy; both now say Cloudflare.
  The hosting move updated this file's canonical and `og:url` but missed the two
  host references in the body.

### Security
- **Instruction files can no longer smuggle terminal escape sequences into your
  terminal.** engram renders files it does not own, and this release widened that
  considerably: `/files` now lists instruction files from any project under
  `scanRoots`, including repositories you have only cloned. Neither glamour nor
  lipgloss strips an escape sequence embedded in text it is handed, so a
  `.cursor/rules/*.mdc` whose `globs:` value carried an OSC sequence would have
  reached the terminal verbatim — rewriting the window title, or writing the
  clipboard where OSC 52 is permitted.

  Control characters are now stripped at every chokepoint a rendered string passes
  through: `clip` for one-line metadata (titles, paths, badges and the new
  "applies to …" line), dialog bodies, the status bar, and the markdown body on its
  way *into* the renderer — never on the way out, since glamour's own output is ANSI
  by design. Dialog bodies and the status bar are covered in their own right rather
  than through `clip`, which only ever sees a string long enough to truncate: a
  short escape-bearing title reaches a delete or withdraw confirm whole.

  The guard is not only about scanned files. A team memory's frontmatter comes from
  the shared store, and a git failure carries the subprocess's captured output, so
  both reach the UI as text nobody local wrote — which is why the status bar, where
  most errors land, is one of the chokepoints.

  Newlines and tabs survive in a body because markdown uses both structurally; in a
  one-line sink a newline becomes a space, so a multi-line git error does not run
  its lines together. Stripping before measuring also corrects a width miscount,
  since an escape sequence occupies no display columns but its bytes were being
  counted as if they did.

### Removed
- **The project `.mcp.json` is gone.** It registered the `context7` and
  `sequential-thinking` servers at project scope, passing the context7 key as
  `${CONTEXT7_API_KEY}` — but Claude Code doesn't expand `${VAR}` in that file, so the
  server received the literal placeholder and rejected it as an invalid key. The config
  was version-controlled but non-functional for everyone. Contributors now register both
  servers themselves at user or local scope, with their own key; CLAUDE.md's review gate
  carries the commands. No secret was ever committed — the file held only the placeholder.

### Known issues
- **Email to `@engram.im` is silently dropped.** The domain's five `eforward*` MX
  records survive the nameserver move, but Namecheap's forwarding needs Namecheap's
  nameservers, so mail is accepted and discarded rather than bounced. No published
  address depends on it — `SECURITY.md`, `CODE_OF_CONDUCT.md` and the privacy page
  all use a direct address. Fix is to drop the MX records, or drop them and enable
  Cloudflare Email Routing.

## [0.3.0] - 2026-08-06

A design pass over the whole TUI — three themes on one token set, a two-row
header, a contextual status bar, one dialog anatomy — plus a confirm in front of
every team write, and a landing page and README screenshot brought up to match.

### Added
- **A sync strip in the preview** — a shared memory's preview now carries a band
  under the title: the state in a plain sentence ("The team copy moved ahead.
  Yours is untouched."), the offered action as a chip (`[p pull]`), and a
  direction gauge — `you ▬▬▬ ← ▬▬▬ team`, the side that moved filled in the
  state's color (conflict fills both) — with an honest timestamp. `edited` /
  `diverged` come from the local file; **`store advanced 2h ago` is read from
  the team store's git history** (fetched lazily for the selected row) and is
  simply omitted when git can't answer — never guessed. `missing` and `unknown`
  state their facts (`not in store`, `no anchor`) instead of claiming a time.
- **A pull shows its full accounting before anything moves** — `p` (or `>pull`)
  now fetches the store, runs the pull as a dry run (`team.PullPlan` — the
  identical walk with writes off), and opens a confirm listing exactly what
  will happen: what fast-forwards, what arrives new, what has local edits
  (left alone), what diverged (flagged, not overwritten), what you withdrew
  elsewhere (kept and marked personal), and what has no local project to land
  in. `y` applies that same walk with no second fetch, so the confirmed
  accounting is the applied accounting — every write the apply makes is a line
  in the dialog. A pull with nothing to write skips the dialog and says why.
- **A resolve shows the first conflict hunk before `$EDITOR` opens** — the
  git-style markers render in the confirm, so the decision is made before the
  handoff; cancelling removes the merge temp file and touches nothing.
- **Reconcile (`R`) confirms first, naming the actual files** — which files
  have no index line, which index lines point at no file, and what will be
  written; the toast then reports what happened (`2 index lines written to
  app/MEMORY.md`). A clean index answers `index already in sync` instead of
  silently rebuilding.
- **Landing-page search and AI-answer surface** (`www/`) — the site now ships
  `robots.txt` (nothing disallowed; AI answer agents such as `OAI-SearchBot`,
  `Claude-SearchBot` and `PerplexityBot` named explicitly, since they are separate
  user-agents from the training crawlers), `sitemap.xml`, and `llms.txt`. `index.html`
  gained `SoftwareApplication` and `FAQPage` structured data plus a visible **FAQ
  section** answering the six questions people actually ask — where Claude Code stores
  memories, how team sharing works, whether anything leaves the machine, how it differs
  from sharing `CLAUDE.md`, cost, and other assistants. The page title and
  description now lead with "Claude Code memory" rather than burying it, and
  `privacy.html` gained the Open Graph and Twitter card tags it was missing.
- **Landing-page CSS no longer scans the whole repo** (`www/css/input.css`) — Tailwind is
  now imported with `source(none)` and three explicit `@source` entries (the two pages
  plus `www/js/main.js`, which toggles class names as string literals). Previously the
  `@source` lines *added to* automatic detection rather than replacing it, so every Go
  file and Markdown doc was scanned and ordinary English words were harvested as class
  candidates — the shipped stylesheet carried junk utilities (`.grow`, `.table`,
  `.static`, `.visible`, `.h-1`, …). Removes 12 unused rules; no class used by the pages
  or by `main.js` changed.
- **README screenshot** (`docs/tui.png`) — a real capture of the TUI over staged,
  fictional demo data (an imaginary AI app). Regenerable after UI changes via the
  vhs tape and fixtures in `docs/demo/`; recaptured against the redesign, so the
  README shows the two-row header, the bare badges, and the padded status bar.

### Changed
- **Landing-page headings balance their lines, and body copy avoids widows** —
  the hero headline used to split `Your AI's memory, in` / `one terminal.`,
  filling the first line and orphaning the preposition away from "one terminal";
  it now reads as two even lines. `text-wrap: balance` on headings and
  `text-wrap: pretty` on prose are set once in `www/css/input.css` — inside
  `@layer base`, so a per-element Tailwind utility can still override them, and
  scoped past `.term` so the terminal mockups keep wrapping by character like the
  real TUI. Display headings also drop their trailing full stop, which the card
  headings already did.
- **The landing page no longer claims Claude syncs auto memory through Anthropic
  servers** — official Claude Code documentation says auto memory is
  machine-local. The comparison and FAQ now accurately distinguish
  repo-committed `CLAUDE.md` instructions from auto-learned memories and explain
  the gap engram fills with the user's own git remote.
- **Every dialog shares one anatomy with semantic colors** — an opaque panel
  framed in the dialog's meaning (delete/secret/resolve in danger,
  promote/withdraw/reconcile in warn, pull in info, new/palette/help in
  accent), an icon+title header, body copy with the lead line bright, and the
  actions bottom-right on a darker footer band. Copy follows the design spec:
  delete names the file and the MEMORY.md consequence, promote names both
  scopes and the `engram:` stamp, withdraw spells out the three consequences
  and the reassurance ("Promoting again puts it back"), and the secret dialog
  shows `line · rule` with the redacted match and an honest caveat — the
  spec's "override is recorded" claim is deliberately dropped, since engram
  keeps no audit log. Toasts name what happened (`memory deleted — MEMORY.md
  updated`, `promoted to the team store · pushed`, `withdrawn · tombstone
  pushed`, `merge written back — re-anchored as synced`).
- **Index drift warns from a banner above the list, not the title bar** — when
  the selected project's `MEMORY.md` is out of step with its files, a warning
  band takes the first list row: `△ app: 2 files have no line in MEMORY.md ·
  1 line has no file  [R reconcile]` — named project, both drift directions
  with real counts, one action. On narrower panes it sheds in a fixed order
  (project name first, then the chip — `R` stays offered in the status bar,
  whose hint now also reads `reconcile` instead of `fix index`) so the cause
  stays legible instead of drowning in an ellipsis. `esc` dismisses it for the
  session, per project, when no filter is active (a committed filter clears
  first); it never appears in the plans or files sources. The title bar's
  `⚠ index out of sync` pill is retired.
- **The palette is one sectioned list — no prefix required** — opening it
  (`ctrl+p` or `ctrl+k`) now shows everything at once: every memory and plan
  under **Jump to** (first result preselected), then **Sources**, **Team**, and
  **Assistant**, and typing filters all of it together — fuzzy over titles *and
  project names* for jumps, name prefixes for commands. The three-row prefix
  guide is retired; `/` `>` `@` survive as accelerators that scope the search
  (`>init <git-url>` works as before). Rows are single lines with the
  description right-aligned, and the `memory` command is now `memories` (the
  old spelling still resolves).
- **The status bar is contextual, with direct team keys** — `P` promote, `p`
  pull, and `r` resolve now work straight from the list (the `>` palette verbs
  remain), and the status bar leads with the one key that fits the selected
  row's sync state, in that state's color: a `[behind]` project row offers
  `p pull`, a `[behind]` global row offers `r resolve` (pull skips globals, so
  `p` would be dead there), and a personal row offers no team key at all. Keys
  render as keycaps, the `g` hint names the grouping you would switch *to*, and
  navigation hints moved to the `?` help. `@` now actually opens the selected
  project in Claude Code (it was advertised in the files view but unbound), and
  `ctrl+k` opens the palette alongside `ctrl+p` (inside the palette `ctrl+k`
  still moves up).
- **Sync states read as outlined word pills with the spec's vocabulary** — the
  list's filled sync pill becomes a bracketed word in the state's color
  (`[behind]`, bold on the selected row), and two states are renamed for
  clarity: **incoming → behind** and **differs → unknown** (display only; the
  `engram:` frontmatter and the Go API are unchanged). The preview's scope
  reads as a matching bracketed pill (`[global]`).
- **The preview header and list badges follow the prototype** — the title
  renders first with the meta line under it: the type badge as a bare colored
  word (list rows too — brackets dropped), a compact path
  (`app/memory/build-cache.md`), and the scope pill. The sync state word left
  the meta — the sync strip right below already states it in a sentence — and
  the `edited …` stamp stays only on personal rows, whose header has no strip
  to carry a timestamp.
- **A persistent source tab strip replaces the top-bar counts** — the chrome is
  now a two-row header block on the darker bar surface: first the source tabs,
  every source with its live count and the active tab as a filled block, with
  the brand and version tucked into the right corner; under it a controls row
  with the list-shaping chips — `type: all` `group: project`, labels dim,
  values bright, accent when a non-default shaping is active — and the palette
  hint (`^K jump or run anything`) always in its right corner. The `/ search`
  affordance renders as a keycap ("press `/` to search") and shows the
  committed query (`/ “q”`) while a search narrows the list; the filter input
  replaces the chips while typing. A rule row closes the header and doubles as
  the focus signal — the focused pane's side draws in accent. `shift+tab`
  cycles sources from either pane; the palette's `/memories` `/plans` `/files`
  commands still work. The status bar sits in a padded band and carries the
  theme switcher in its right corner (`theme Midnight · 1–3 switch · ? help`).
  Per-source cursor position, the type filter, and the group mode all persist
  across switches; a search still clears.
- **The TUI paints every cell with theme backgrounds** (`internal/tui/paint.go`) —
  list, preview, bars, rules, and dialogs each carry their theme surface color, so
  all three themes render identically regardless of the terminal's own palette
  (the prerequisite for the light Paperback theme being usable in a dark terminal
  and vice versa). Dialogs are now opaque panels over a **scrim**: while a dialog
  floats, the page behind it blends toward the surface color (truecolor terminals;
  elsewhere the opaque panel alone provides the separation). Dialog corners render
  near-square against the fill — a terminal cell can't clip a rounded corner over
  a background.
- **Three themes replace the previous five** (`internal/tui/theme.go`) — **Midnight**
  (Dracula-derived, the default), **Paperback** (light), and **CRT** (green phosphor),
  switched with `1`–`3`. Every color in the UI now flows through one named token set
  per theme (surfaces, text, and semantic `ok`/`info`/`warn`/`danger` colors); the
  previously fixed cross-theme sync-pill, scope-chip, and status colors are per-theme
  tokens, which is what makes a light theme possible at all. `config.json` now stores
  a stable lowercase key (`"midnight"` · `"paperback"` · `"crt"`); configs written by
  older versions still resolve (the five retired theme names map to Midnight), and
  older binaries reading the new keys fall back to their default theme rather than
  erroring.
- **Landing-page copy rewritten in a plainer voice** (`www/index.html`, `www/privacy.html`,
  `www/llms.txt`): every em dash is gone from user-visible site copy, and the sentences it
  was holding together are now periods, colons, or the `·` separator the page already uses.
  Two overclaims went with it, "your team in one keystroke" (promoting, pushing, and a
  teammate pulling is not one keystroke) and "the answer for repos that can't leave your
  own walls"; the `● differs` badge no longer explains itself as "no anchor to name a
  direction". The one remaining em dash is inside the palette mockup, where the string is
  copied verbatim from `internal/tui/palette.go` and must stay character-for-character
  identical to what the TUI renders.
- **The FAQ is now an accordion, one answer open at a time** (`www/index.html`,
  `www/js/main.js`, `www/css/input.css`): the six cards became native `<details>`/`<summary>`
  rows, so every answer is still readable with JavaScript off and stays in the DOM for the
  `FAQPage` schema; `main.js` only adds the "opening one closes the others" behavior. The
  first row is open by default. `summary::-webkit-details-marker` is hidden for Safari,
  which `list-none` alone does not cover.
- **The FAQ is reachable from the nav** (`www/index.html`) — the new section was linked
  only from the footer, so it was missing from the header nav and the mobile drawer, and
  the scroll-spy (which pins the *last* nav id active once the page bottom is reached)
  left "roadmap" highlighted while the reader was in the FAQ. The header nav tightens to
  `gap-4` until `lg` so five items still fit on one line at the `md` breakpoint.
- **Landing-page terminal mockups render the real TUI design** (`www/`): the
  browse / promote / pull demo, sync guide, and command palette mirror the
  current two-row source/control header, title-first preview, bare type labels,
  outlined sync states, preview sync strip, shared dialog anatomy, padded
  contextual footer, three-theme switcher, and sectioned prefix-optional
  palette. The `.term` tokens come directly from `internal/tui/theme.go`
  (Paperback in site light mode, Midnight in dark mode). Inactive stacked demo
  panels and the closed mobile drawer are inert and hidden from assistive
  technology. Small secondary text uses the stronger `Dim` token, and Paperback's
  OK/Warn-derived labels use web-only darker foregrounds, so 12–14px terminal text
  clears AA contrast without changing the app's source tokens; selected accent
  text gets the same web-only treatment in both themes. The browse and palette
  footers now match the TUI wording exactly.
- **The landing page degrades cleanly without JavaScript** — controls that cannot
  act (theme, demo/install tabs, copy buttons, and the mobile drawer trigger) are
  hidden, a direct mobile navigation row replaces the drawer, the browse demo
  remains visible, and the native FAQ accordion still works.
- **The landing page distinguishes "no engram service" from "no server"** —
  team sharing still uses the user's chosen git host. Promote copy now states
  that engram performs the commit and push rather than implying a separate
  manual push.
- **Phase 4 roadmap reframed in two honest tiers** (ROADMAP, SPEC §10, README, and
  the engram.im roadmap card): local instruction-file sources first (`AGENTS.md`,
  `GEMINI.md`, `.github/copilot-instructions.md`, Cursor rules — files on disk, no
  API needed), then server-side memories (Claude.ai / ChatGPT / Gemini app) via
  export/import, since none of them exposes a memory API today. The site's
  comparison table now says "Gemini app" to distinguish it from the Gemini CLI,
  whose `GEMINI.md` memory lives locally.
- **README no longer implies engram runs natively on Windows** — Windows binaries
  still ship with releases but are marked untested (two known Unix assumptions:
  project-path decoding resolves from `/`, and the editor fallback is `vi`); WSL
  is the supported route on Windows. Tracked in SPEC §10.
- **README restructured for readability** — status/website-build blockquotes replaced
  with a one-line status (build details now pointed at CONTRIBUTING.md), team sharing
  broken out per command, badge/palette explanations deduplicated into single homes,
  and previously undocumented surface documented: `engram version` / `help` CLI
  commands, the `theme` / `editor` config keys, the palette's bare-text fuzzy jump,
  and auto-reload on disk changes.

### Removed
- **`OPEN_QUESTIONS.md`** — a Phase 2 design scratchpad that nothing linked to and that
  the shipped implementation had overtaken (it still described retired badge names,
  multi-select promote as shipping first, and conflict resolution as opening two files).
  The questions still genuinely open, including monorepo sub-keys and alias coordination
  for remote-less projects, now live in SPEC §10 alongside the rest.

### Fixed
- **A pull whose only work is demoting your own withdrawn memory now runs.**
  When you withdraw a memory on one machine, your other checkouts still say
  `scope: team`; a pull resets them to personal, keeping the file. That demote
  was counted as no work at all, so a pull with nothing else pending reported
  "nothing to pull" and never applied it — the copy stayed `scope: team`
  indefinitely. It is now counted in the plan, named in the confirm dialog
  ("1 you withdrew elsewhere — kept here, marked personal"), and reported in
  the toast. It was also the one write the apply made without listing it in
  the accounting the user confirmed.
- **The pull confirm names skipped memories too** — team memories whose project
  has no local match were only mentioned when there was nothing else to do, so
  a pull with other work silently omitted them from its "full accounting".
- **`R` no longer claims a clean index when the check itself failed** — if the
  drift check couldn't read the memory dir, the empty result was reported as
  `index already in sync — nothing to write`, a statement about a check that
  never completed. It now says `could not check the index: …` instead.
- **The drift warning no longer disappears after visiting plans or files** —
  leaving the memories source cleared the drift flag but kept its cache key, so
  returning to the same project skipped the recompute and the warning stayed
  off until a reload. Present since the drift check shipped.
- **A theme switch now updates the preview pane on the first keypress** — the
  preview cache was refilled with the old theme's glamour rendering before the
  new renderer was built, so the right pane only caught up on a second press of
  `1`–`3`. Present since themes shipped, not introduced by the redesign.
- **Switching themes no longer wipes unrelated settings from `config.json`** — the
  save now round-trips the file, so `secretScanAction`/`secretScanScope` survive a
  `1`–`3` keypress. Previously every theme switch rewrote the file with only `theme`
  and `editor`.
- **A hand-edited config with an unknown theme keeps the current theme** on settings
  reload instead of resetting (the unknown value is also left in the file untouched).

## [0.2.1] - 2026-07-04

### Fixed
- **Withdraw no longer leaves a memory stuck as `! missing`.** `>withdraw` now
  verifies it can reset the local memory back to personal **before** removing the
  shared copy from the store. Previously, if that local rewrite failed — e.g. a memory
  whose frontmatter can't be safely edited — the store copy was already removed and
  pushed while the local copy stayed team-scoped, leaving it flagged `! missing`.
  Withdraw now refuses up front and leaves the memory fully shared and untouched.

## [0.2.0] - 2026-07-04

**Phase 2 — team sharing over git.** Share memories across a team through a plain
git repository you host — no server, no third party. Promote a memory to a shared
store, pull teammates' memories into their matching local projects, and resolve
conflicts in your editor — with direction-aware sync badges and a secret-scan guard
on the way out. Every team action lives under the `>` command palette (`ctrl+p`,
then `>`). See [ROADMAP.md](ROADMAP.md) and [SPEC.md](SPEC.md) §7.

### Added
- **`engram init-team <git-url>`** — one-time setup subcommand that clones the
  shared team repo to `~/.config/engram/team/` and, when the repo is empty,
  scaffolds `global/`, `projects/`, and `MEMORY.md`, then commits and pushes.
  A failed push is non-fatal (the local commit is kept, with a retry hint), and
  git's own output — auth prompts, progress, errors — is shown directly. Also
  available from inside the TUI as **`>init <git-url>`**.
- **Promote to team (`>promote`)** — promote the selected memory to the shared
  store: a scope dialog picks **this project** or **global**, then engram stamps the
  memory with an `engram:` frontmatter block (a durable id, scope, project, owner —
  preserving Claude's own keys), writes the copy under `global/` or
  `projects/<key>/`, and commits + pushes. A filename collision with a *different*
  memory is refused rather than overwritten.
- **Pull from team (`>pull`)** — fetch the team store and copy project-scoped team
  memories into their matching local projects (matched by git remote), refreshing
  each `MEMORY.md`. A clean incoming update **fast-forwards** automatically; a copy
  you edited is left alone; a genuine divergence stays a conflict to resolve. Pull
  never overwrites a differing local file, no-ops identical ones, and skips projects
  with no local match. Global-scoped team memories stay in the store (browse /
  promote-on-demand). The summary reports new / updated / ahead / withdrawn counts.
- **Withdraw from team (`>withdraw`)** — the reverse of promote: after a confirm, remove the
  selected memory's shared copy from the team store, reset it to personal (keeping
  its id), and commit + push. **Only the owner can withdraw** (an advisory
  guardrail). The removal is recorded in a `.engram-withdrawn` tombstone, so on a
  teammate's next **pull** their local team copy is removed too — a withdrawal
  *propagates*. Re-promoting clears the tombstone; personal files are never removed.
- **Sync-status badges** — team-scoped memories carry a compact glyph in the list
  showing their state against the team store, recomputed on launch and every reload.
  Backed by a **sync anchor** (a `syncedHash` recorded in the `engram:` block on
  every promote/pull — a digest of the shared content), engram names a *direction*
  when it can: `✓` synced, `↓` incoming (the store advanced, your copy is untouched —
  safe to take), `↑` ahead (you have unshared edits, the store is unchanged — promote
  to share), `↕` conflict (both moved), `!` missing (promoted, no copy in the store).
  Without an anchor (memories shared before the anchor existed) it falls back to a
  direction-less `●` differs — never a wrong direction claim. Personal memories carry
  no badge and the column disappears with no team store, so the feature stays
  invisible until you use team sharing. The preview spells the state out
  (`team global · incoming`).
- **Scope chip** — a color-coded `global` (teal) / `project` (azure) chip next to the
  sync pill shows which bucket a shared memory lives in. It's tied to the sync pill (never an orphan)
  and only appears for team-scoped memories once a store is set up.
- **Conflict resolution (`>resolve`)** — on a `↕ conflict` (or `● differs`, or an incoming
  global) memory, `>resolve` opens a git-style merge of both versions' shared content
  (`<<<<<<< yours … ======= … >>>>>>> team`) in `$EDITOR`; on save engram writes the
  resolved content back, re-anchored to the store version so taking theirs reads as
  synced and keeping a merge reads as ahead. Saving with markers still present, or
  emptying the file, aborts and leaves the memory untouched.
- **Secret-scan guard on promote** — before a memory is pushed to the shared store,
  engram scans it for credentials (AWS / GitHub / Anthropic / OpenAI / Stripe /
  Google / Slack keys, private-key blocks, JWTs, `scheme://user:pass@` URLs, and
  secret-named env vars regardless of framework prefix — `REACT_APP_`, `VITE_`,
  `NEXT_PUBLIC_`, `NUXT_`, …). By default a match blocks the promote with a modal listing the
  **redacted** findings and an informed override. Configurable via
  `secretScanAction` (`block` (default) / `block-strict` / `warn` / `off`) and
  `secretScanScope` (`secrets` (default) / `secrets+pii`). The curated set catches
  the common formats, not everything — a guard paired with the override, not a
  guarantee — and the raw secret is never displayed or logged.
- **`>` command palette for team actions** — promote / pull / withdraw / resolve, plus
  **`>init <git-url>`** to set up the store from inside the TUI, live under `ctrl+p` →
  `>` (a third prefix beside `/` sources and `@Claude`). Each acts on the selected
  memory, with the not-initialized guard centralized behind one message that points at
  `>init`. Team sharing shells out to `git` for everything; if it isn't on `PATH`,
  every `>` verb says so with an install link instead of a raw `executable file not
  found` error. (Local browsing needs no git.)
- Internal: `internal/team` (git-backed store: init / promote / pull / withdraw /
  resolve, plus read-only `SyncStates` and `ProjectKey`), `internal/secrets` (curated
  credential scanner), and a lossless `engram:` frontmatter round-trip in
  `internal/memory` (`ReadEngram`/`WriteEngram`, preserving Claude's own keys).

### Changed
- **Landing page (`www/`) rebuilt** with Tailwind CSS (stock theme only) compiled to a
  committed `www/css/styles.css` via `npm run build:css`. Consolidated to a shorter layout
  with an interactive terminal demo whose `browse` / `promote` / `pull` view tabs live in
  the terminal's title bar and auto-advance (keyboard-accessible), a dedicated
  command-palette section, light / dark / system themes, and accessibility passes
  (ARIA tabs, focus-visible rings, `prefers-reduced-motion`). Build tooling
  (`package.json`, `www/css/input.css`) added; `node_modules/` is gitignored.
- **Landing-page assets split into subfolders** — `www/css/` (Tailwind input + built
  output) and `www/js/main.js` (page behavior as a plain classic deferred script, no
  modules or dependencies). Only a tiny pre-paint theme guard stays inline in `<head>`;
  the copy buttons are wired via `addEventListener` instead of inline `onclick`.

### Fixed
- **List "ghost" cells eliminated.** Navigating the list left gray residual cells
  (col-0 blocks and full-width bands on spacer rows) that only a terminal resize
  cleared. Root cause: a glamour inline-code chip at the end of a wrapped preview
  line left its background open, so `clampFrame`'s padding — and the first cells of
  the next row — inherited it. `clampFrame` now closes every emitted line with a
  reset. Also bound the frame to the terminal (cap the preview pane to the panes
  height, stop inflating the viewport width past the pane, and clamp the frame to
  `height-1` lines) so a long preview or a short terminal can't over-scroll the
  alt-screen and desync Bubble Tea's renderer.
- **Selected row** keeps its highlight and now also shows an accent chevron + bold
  accent title; the unused `SelFg` theme field was removed.

### Security
- **Promote and pull refuse to act through a symlink in the team store.** A teammate
  with push access could commit a symlink pointing outside the store (at a shell rc,
  `~/.ssh`, …); promote would have written *through* it (an arbitrary-file overwrite)
  and pull would have read *through* it. Both now reject any store path that traverses
  a symlink, `init-team` clones with `core.symlinks=false` (persisted for later pulls),
  and submodule recursion is disabled.
- **`init-team` blocks git's `ext::` transport.** A pasted `ext::<cmd>` URL could run an
  arbitrary command at clone time; the clone and pull now set `protocol.ext.allow=never`
  regardless of the user's git config.
- **Withdrawal never deletes an edited memory.** Withdraw-propagation on pull now keeps
  a local team copy whose content no longer matches its sync anchor, so a withdrawal
  can't silently discard unshared local edits (the copy shows `! missing` instead).
- **The secret scan now catches PGP private-key blocks** (`-----BEGIN PGP PRIVATE KEY
  BLOCK-----`), which previously slipped through the promote guard.

### Known gaps
- **Global-scoped memories don't auto-pull yet** — `>pull` walks `projects/` only;
  an updated global memory is taken via `>resolve` (shown as `↓ incoming`).
- **Promote is single-select**; multi-select promote is pending.
- **No alias fallback** for projects without a git remote (they can't yet be keyed).
- Memories shared before the sync anchor existed show the direction-less `●` differs
  until their next promote/pull re-anchors them.

## [0.1.2] - 2026-06-25

A keybinding help overlay and a refreshed dialog style.

### Added
- **`?` — keybinding help overlay.** A floating cheat-sheet listing every key,
  grouped for readability, with an about footer (`version · engram.im · MIT`).
  Any key closes it; `?` is also shown in the bottom hint bar.

### Changed
- Restyle the floating dialogs (command palette, help, new-memory, delete
  confirm) as a flat rounded outline — smooth corners on the terminal
  background instead of a filled panel — with the selected/target row bleeding
  edge-to-edge to the border. The command-palette input now fills the dialog
  width.

### Fixed
- Dialog inputs no longer overflow the frame border: the command-palette and
  new-memory fields each reserved one cell too few for the text cursor.

## [0.1.1] - 2026-06-25

Memory-list polish.

### Changed
- Bold the selected row's title so the highlighted row stands out clearly, even
  on themes whose selection background sits close to the base background.
- Size the type-badge column to the widest badge currently listed (still capped
  at `[reference]`) instead of a fixed width, so short badges like `[user]` no
  longer leave a wide gap before the title in type-filtered and `/files` views.

## [0.1.0] - 2026-06-24

First release. Local memory **and** plan browsing (Phase 1), plus assisted
memory maintenance — `@Claude` and a read-only `/files` source (Phase 1.5).

### Added
- Discover memories across all `~/.claude/projects/*/memory/` folders.
- Parse both on-disk memory shapes: YAML frontmatter, and plain markdown whose
  metadata comes from the project's `MEMORY.md` index.
- Two-pane TUI: searchable memory list + markdown preview rendered with Glamour.
- Filter / search memories with `/`.
- Edit the selected memory in `$EDITOR` (`e`), with reload on return.
- Create a new memory (`n`) from a title prompt, seeded with a frontmatter
  template, then open it in `$EDITOR`.
- Delete the selected memory (`d`) with a `y`/`n` confirmation.
- Cycle a type filter (`t`): all → user → feedback → project → reference →
  unknown.
- Group the memory list by project, with a colored header per group showing the
  project name and memory count `(N)`.
- Show a type badge on each memory (`[user]`, `[feedback]`, `[project]`,
  `[reference]`, `[other]`) so its kind is visible at a glance.
- Color-code type badges (user=blue, feedback=orange, project=green,
  reference=purple, other=gray) and add typography: colored group headers,
  indented rows, a `❯` cursor on the selected row, and dimmed descriptions.
- Toggle grouping between by-project and by-type with `g`.
- Keep the project's `MEMORY.md` index in sync: `new`/`delete`/`edit` upsert and
  remove the corresponding index bullets, and `R` reconciles a folder's index
  against its files (drops dangling bullets, adds missing ones).
- Discover and browse plan-mode plans alongside memories — a multi-source
  browser with a command palette (`ctrl+p`) and floating dialogs.
- Group the plans list by recency (Today / This week / Older) with the same
  colored headers, counts, and row layout as the memory list.
- Live theme switching (`1`–`5`) with a themed multi-pane layout.
- Persist the chosen theme and `$EDITOR` under the XDG config dir
  (`~/.config/engram/`).
- Auto-reload the browser when the memory files change on disk, detected via a
  lightweight filesystem signature.
- `engram --version` / `--help` report the build version and usage.
- **`/files` source** — a third, read-only browser (palette: `/files`) for the
  files Claude *manages* rather than the ones you hand-write: the global
  `~/.claude/CLAUDE.md`, each project's `CLAUDE.md` (when its directory resolves
  on disk), and each project's `MEMORY.md` index. They're view-only — `e`/`d`
  surface a hint to edit via `@Claude` instead — and changes made externally (or
  by `@Claude`) are picked up by the poll.
- **`@Claude`** in the command palette — type `@` in the palette (`ctrl+p`) to
  launch an interactive [Claude Code](https://claude.com/claude-code) session,
  seeded with the selected project's memory/plan health (index drift, locations,
  and — when a project folder was renamed — the orphaned-memory situation). It
  repairs what the `R` reconcile can't (malformed frontmatter, broken
  `[[links]]`, stranded memories) and can create, rewrite, merge, or reorganize
  memories/plans on request. engram suspends during the session (the same handoff
  as `$EDITOR`) and reloads on exit. Requires the `claude` CLI on `PATH`; when
  it's missing the action shows a one-line hint instead of failing.
- **Command palette guide rows** — the palette (`ctrl+p`) opens to two guide
  rows, **`/`** (commands) and **`@`** (assistant), each with a short
  description, instead of immediately listing every command. Typing `/` reveals
  `/memory`, `/plans`, `/files`, `/settings`; typing `@` reveals `@Claude`.
  Selecting a guide row seeds its prefix, so it doubles as a shortcut.
- **Severity-colored footer messages** — transient footer messages are
  color-coded: warnings and deletions render as white on red, cancellations as
  dark brown on emerald.
- Landing page for **engram.im** (`www/index.html`) — at the time, a single self-contained
  HTML page in the Classic Dark theme (later rebuilt with a Tailwind build step + light/dark/
  system themes; see [0.2.0]).
  Served via Netlify from `www/` (see SPEC §9).
- Project `.mcp.json` registering the `context7` and `sequential-thinking` MCP
  servers so Claude Code (not just VSCode) can use them; the context7 key is read
  from the `${CONTEXT7_API_KEY}` environment variable, so no secret is committed.

### Changed
- The "index out of sync" warning names its cause — how many files were added
  without a `MEMORY.md` index line, and/or how many index entries point to a
  deleted/renamed file — instead of just flagging that drift exists.
- Internal: split the ~1.9k-line `internal/tui/tui.go` into focused same-package
  files (`model`, `update`, `view`, `items`, `palette`, `render`, `style`,
  `editor`, `status`, `layout`, `navigation`, `reload`); no behavior change.

### Fixed
- Project group names that contain dots (e.g. `engram.im`, `acme.dev`, or a
  domain-style folder like `app.engram.im`) now display in full. Claude flattens
  `/`, `.`, and `-` all to `-` when encoding a project folder, so decoding rebuilt
  `engram.im` as `engram/im` — showing the group as just `im`. Decoding now
  reconstructs the real path by matching folder names on disk, recovering dotted
  and multi-separator names. Affects both the memory and `/files` sources.

### Known gaps
- Team sharing over git (promote / pull, sync-status badges) is the next phase.

[Unreleased]: https://github.com/ertugrulhaskan/engram/compare/v0.8.1...HEAD
[0.8.1]: https://github.com/ertugrulhaskan/engram/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/ertugrulhaskan/engram/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/ertugrulhaskan/engram/compare/v0.6.1...v0.7.0
[0.6.1]: https://github.com/ertugrulhaskan/engram/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/ertugrulhaskan/engram/compare/v0.5.2...v0.6.0
[0.5.2]: https://github.com/ertugrulhaskan/engram/compare/v0.5.1...v0.5.2
[0.5.1]: https://github.com/ertugrulhaskan/engram/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/ertugrulhaskan/engram/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/ertugrulhaskan/engram/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/ertugrulhaskan/engram/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/ertugrulhaskan/engram/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/ertugrulhaskan/engram/compare/v0.1.2...v0.2.0
[0.1.2]: https://github.com/ertugrulhaskan/engram/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/ertugrulhaskan/engram/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/ertugrulhaskan/engram/releases/tag/v0.1.0
