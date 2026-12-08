#!/bin/bash
# Stage a fictional demo home for the README screenshot.
# Every name here is invented (an imaginary agent platform: runner, console, docs search).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
SRC="$ROOT/src"
DEMOHOME="$ROOT/home"
CLAUDEHOME="$DEMOHOME/.claude"
PROJECTS="$CLAUDEHOME/projects"
PLANS="$CLAUDEHOME/plans"

rm -rf "$SRC" "$DEMOHOME"
mkdir -p "$SRC" "$PROJECTS" "$PLANS" "$DEMOHOME/.config"

# Claude Code encodes a project path by flattening / . _ (and -) to "-".
encode() { printf '%s' "$1" | tr '/._' '---'; }

make_project() { # $1 = project dir name under $SRC
  local real="$SRC/$1"
  mkdir -p "$real"
  local enc; enc="$(encode "$real")"
  local mem="$PROJECTS/$enc/memory"
  mkdir -p "$mem"
  printf '%s' "$mem"
}

# --- the global rules file (files source, "global" scope) -------------------
cat > "$CLAUDEHOME/CLAUDE.md" <<'EOF'
# User-wide rules

- Ask before touching anything outside the repo I named.
- Small, reviewable steps. Verify one before starting the next.
- Never paste real user data into a prompt, an eval, or a test.
EOF

# --- agent-core ------------------------------------------------------------
M="$(make_project agent-core)"

cat > "$SRC/agent-core/CLAUDE.md" <<'EOF'
# agent-core

The agent runner: the loop, its tools, subagents and hooks.

- Every tool an agent can call is listed in `tools/registry.ts`.
- Hooks live in `.claude/hooks/` and are tested like code.
- `pnpm test` must be green before a hook or prompt changes.
EOF

cat > "$M/hooks-block-main-push.md" <<'EOF'
---
name: hooks-block-main-push
description: A hook refuses pushes to main; the remote has the real lock
metadata:
  type: project
---

# Hooks block pushes to main

A `PreToolUse` hook reads each Bash command before it runs
and refuses a `git push` to `main`. Work goes on a branch.

- The hook is `.claude/hooks/guard-push.sh`, tested in CI
- It reads command text: it stops mistakes, not intent
- Branch protection on the remote is the real lock
EOF

cat > "$M/subagents-read-only.md" <<'EOF'
---
name: subagents-read-only
description: Review and research subagents get read-only tools
metadata:
  type: project
---

# Subagents get read-only tools

Research and review subagents get Read, Grep and Glob only.
Only the main agent can edit files or run commands.

- A reviewer that can't edit can't "fix" what it should report
- Tool lists live in each agent's frontmatter, never in code
EOF

cat > "$M/ask-before-outward.md" <<'EOF'
---
name: ask-before-outward
description: Pause and ask before anything that leaves the machine
metadata:
  type: feedback
---

# Ask before any outward action

**Why:** a pushed tag, a sent email or a posted comment can't
be taken back, and an agent can misread a ticket.

**How to apply:** pause and ask before anything that leaves
the machine: pushes, PR comments, emails, deploys.
EOF

cat > "$M/MEMORY.md" <<'EOF'
# agent-core — project memory

- [Hooks block pushes to main](hooks-block-main-push.md) — a hook, plus branch protection
- [Subagents get read-only tools](subagents-read-only.md) — reviewers report, never fix
- [Ask before any outward action](ask-before-outward.md) — nothing leaves unasked
EOF

# --- console-ui ------------------------------------------------------------
M="$(make_project console-ui)"

cat > "$SRC/console-ui/CLAUDE.md" <<'EOF'
# console-ui

The web console: runs, agent steps and approvals in one view.

- Nuxt 4 with Nuxt UI. No second component kit.
- pnpm workspaces, `strict: true`, no `any` escapes.
- Run `pnpm test` before every push.
EOF

cat > "$M/nuxt-ui-only.md" <<'EOF'
---
name: nuxt-ui-only
description: One component kit and one theme; a second kit was dropped
metadata:
  type: project
---

# Nuxt 4 + Nuxt UI, no extra kit

The console is Nuxt 4 with Nuxt UI and its theme. A second
kit was tried for data tables and dropped: the two themes
drifted apart within a week.

- Tables use `UTable`; a chart library is the one extra
EOF

cat > "$M/user-prefs.md" <<'EOF'
---
name: user-prefs
description: pnpm workspaces, strict TypeScript, small reviewed PRs
metadata:
  type: user
---

# Prefers pnpm + strict TS

The monorepo uses pnpm workspaces. `strict: true` everywhere,
no `any` escapes. Prefers small, reviewable PRs.
EOF

cat > "$M/design-tokens.md" <<'EOF'
---
name: design-tokens
description: Where colours and spacing live, and how to regenerate them
metadata:
  type: reference
---

# Design tokens in tokens.json

- Colours, spacing and radii: `app/assets/tokens.json`
- Generated CSS: `app/assets/tokens.css` (don't edit it)
- Regenerate with `pnpm tokens` after any change
EOF

cat > "$M/MEMORY.md" <<'EOF'
# console-ui — project memory

- [Nuxt 4 + Nuxt UI, no extra kit](nuxt-ui-only.md) — one kit, one theme
- [Prefers pnpm + strict TS](user-prefs.md) — workspace and review habits
- [Design tokens in tokens.json](design-tokens.md) — where colours and spacing live
EOF

# --- docs-rag --------------------------------------------------------------
M="$(make_project docs-rag)"

cat > "$SRC/docs-rag/CLAUDE.md" <<'EOF'
# docs-rag

Answers questions over the product docs: chunking, embeddings,
retrieval and the answer prompt.

- The embedding model is pinned. A change means a full re-embed.
- Score every change against `evals/golden` before it merges.
- Never edit a golden answer to make a run pass.
EOF

cat > "$M/embedding-chunking-defaults.md" <<'EOF'
---
name: embedding-chunking-defaults
description: The chunk, embedding and retrieval settings that moved recall
metadata:
  type: project
---

# Embedding + chunking defaults

Recall@5 was flat until the chunks got smaller.

## What works

- **Chunks:** 400 tokens, 50-token overlap
- **Embeddings:** a small local model, pinned by version
- **Retrieval:** top-8 by cosine, reranked to top-3

## Why

Big chunks mixed two topics per vector.

Reranking moved recall@5 (+9 pts), not a bigger `top_k`.

Related: [[pin-embedding-model]], so scores stay comparable.
EOF

cat > "$M/pin-embedding-model.md" <<'EOF'
---
name: pin-embedding-model
description: Pin the exact embedding model version; a change means a re-embed
metadata:
  type: feedback
---

# Pin the embedding model version

**Why:** a new embedding model moves every vector, so old and
new chunks stop matching and recall drops with no error.

**How to apply:** pin the model's exact version in config;
a change means re-embedding the whole corpus in one run.
EOF

cat > "$M/eval-set.md" <<'EOF'
---
name: eval-set
description: 60 tagged questions in evals/golden, run with pnpm eval
metadata:
  type: reference
---

# Eval set lives in evals/golden

- 60 tagged questions with their expected sources
- Run it with `pnpm eval`; scores land in `evals/runs/`
- Tags: `missed-source`, `wrong-source`, `no-answer`
EOF

cat > "$M/MEMORY.md" <<'EOF'
# docs-rag — project memory

- [Embedding + chunking defaults](embedding-chunking-defaults.md) — the settings that moved recall
- [Pin the embedding model version](pin-embedding-model.md) — a new model moves every vector
- [Eval set lives in evals/golden](eval-set.md) — 60 tagged questions
EOF

# --- plans (~/.claude/plans, what plan mode writes) -------------------------
cat > "$PLANS/mcp-server-for-docs.md" <<'EOF'
# Plan: Add an MCP server for docs

Agents in other repos ask docs-rag by copy and paste.
An MCP server would let them call it as a tool.

1. Expose one `search_docs` tool that returns cited chunks
2. Run it over stdio first, with no network listener
3. Add it to `.mcp.json` and try it from a real session
4. Log each call's query and latency, never the answer text
EOF

cat > "$PLANS/fine-tune-router.md" <<'EOF'
# Plan: Fine-tune a small router

Every request goes to the large model, even a status check.
A small classifier could send the easy half elsewhere.

1. Label 2k past requests as easy or hard
2. Fine-tune a small model on the labels (LoRA, one GPU)
3. Compare its accuracy with a prompt-only baseline
4. Ship it behind a flag only if accuracy stays above 95%
EOF

cat > "$PLANS/stream-agent-steps.md" <<'EOF'
# Plan: Stream agent steps to the UI

The console shows a run only when it ends, so a long run
looks stuck.

1. Emit each tool call and its result as its own SSE event
2. Render a collapsed row per step, expandable on click
3. Keep the view scrolled to the newest step
4. Add a Playwright case for a run with two tool calls
EOF

echo "demo home staged at: $DEMOHOME"
