---
name: project-inventory
description: Scan a folder of sibling project directories and create or update inventory.md at that same level — next to the projects, never inside one. Every project gets a ~20-character one-line description and an honest 1–5 star completion score with a short rationale, then a short prioritization section. Use this whenever the user wants to tidy, inventory, summarize or rate their projects: "what do I have in this folder", "rate how complete my projects are", "document the state", "prioritize my projects", "update inventory.md", /project-inventory. Trigger even when they never name the file or the skill.
metadata:
  version: "1"
---

# project-inventory

Produces a single inventory of the projects in a folder: a terse description and a completion score for each, plus a short prioritization. The point is a quick, honest state-of-the-world snapshot the user can act on, not a deep code review.

## Find the scope level

The inventory file lives **at the same level as the project folders**, never inside a project folder.

1. If `inventory.md` exists in the current directory or an ancestor, that directory is the scope.
2. Otherwise use the current directory when it holds 2+ immediate child directories that look like projects.
3. If the current directory is itself a project (its own README/PLAN/package.json, possibly `.git`), walk up to the parent and look there.
4. If still ambiguous, ask which folder to scan. Do not guess.

When enumerating, use only immediate child directories. Skip `inventory.md` itself, `.git`, `node_modules`, `venv`/`.venv`, `dist`, `build`, hidden/cache dirs and obvious tool output dirs.

## Gather evidence cheaply

For each project folder, collect just enough to place it on the scale:

- Git: `git -C <dir> rev-list --count HEAD` and `git -C <dir> log -1 --format='%ci | %s'`.
- Root files and a recursive file count with dependency dirs excluded.
- The first ~40–60 lines of the obvious docs: `README*`, `readme*`, `CLAUDE.md`, `AGENTS.md`, `PLAN.md`, `NOTES.md`, `to-do.md`, `backlog.md`, or whatever passes for a statement of intent.

Look for explicit status claims — "draft", "not done yet", "WIP", "in active development", unchecked phase logs, to-do lists. Those outrank code volume.

## Score on a 1–5 scale

| Stars | Meaning |
|---|---|
| ★☆☆☆☆ | Empty folder, bare idea, plan only, or a single dead asset/link. |
| ★★☆☆☆ | Scaffold or research done; little or nothing implemented. |
| ★★★☆☆ | Working subset, or a finished one-off with no further scope; clear gaps remain. |
| ★★★★☆ | Functional and mature for its size, used or maintained, with known remaining work. |
| ★★★★★ | Mature and close to its own stated goal; shipped or continuously maintained. |

Score against the project's **own goal**, not raw commit count or file size. A small finished utility can be 5; a large active repo with an unmet goal stays lower. An upstream clone/fork someone tracks is mature but note that it is not locally authored. Back every score with a one-sentence rationale naming concrete evidence (commit count, status line, phase log, empty folder).

## Write inventory.md

Use this exact shape:

```markdown
<!-- project-inventory:begin -->
# Project inventory

Scope: `<absolute path>` (the level that holds the project folders).
Generated: <yyyy-mm-dd>.

Completion is scored relative to each project's own stated goal: ★ = 1/5 (idea, plan or empty), ★★★ = 3/5 (working subset or finished one-off, clear gaps), ★★★★★ = 5/5 (mature, actively used, essentially done). Scores are judgement calls from git history and the project's own docs, not a measure of activity alone.

## Projects

    b4b-laptop-ranking                      · Laptop ranking TUI (Go)       · ★★★★★ · 99 commits, rich features, active today.
    mattpocock-skills                       · Agent skills collection       · ★★★★★ · Mature upstream repo, 579 commits.

## Prioritization

### Push now — real momentum, near finish
1. **<project>** — <why now, concrete first step>
2. ...

### Quick wins — half a session each
- **<project>**: <the single next action, research already done>

### Cleanup candidates — empty or one-file dead weight
`<project>`, `<project>`, ...
<!-- project-inventory:end -->
```

Rules:

- Each row starts with exactly four spaces (never a tab), so consecutive rows render as one monospace block.
- Keep the folder column tight: pad to 39 characters (just enough for the longest name, `grafana-cloud-minikube-terraform.claude`). Pad the description to 30 characters. Put `·` immediately after the padded folder, one space after each `·`, and ` · ` before the rationale. Match the existing rows in the file exactly when updating.
- Keep the stars inline in the row: five glyphs (★ / ☆) between the second and third `·`.
- Keep the descriptions around 20 characters of actual text — terse, no marketing language.
- In `## Projects`, rank by completion first: most filled stars at the top, then alphabetically by folder name (case-insensitive) within the same score. Do not keep the previous file's order when updating.
- No Markdown tables. The aligned rows are the table; keep them consecutive with no blank line between them.
- Prioritization is three short groups with concrete first actions, not a restatement of the scores. Use real signals — recent activity, "almost done" status, available research — to decide what goes first.
- Never invent evidence. If a folder is opaque, say what is actually there.

## Updating an existing inventory

- Re-check every folder; do not carry old scores forward without looking.
- If the file contains the `project-inventory:begin` / `project-inventory:end` markers, replace only the text between them and preserve anything outside them verbatim — that is the user's own material.
- Without markers, rewrite the file but keep any sections that clearly aren't generated inventory.

## Identities and descriptions

`d9` (the nvimos-designation project) gives each project a stable identity in
`.meta/designation.md` and copies the descriptions into `inventory.md`. Without it, skip this
section and say so; https://github.com/nvimos/designation tells how to install it. This skill
comes from `d9 write-skill`: do not edit the installed copy.

- After writing the inventory, run `d9 id --all <scope>` and then
  `d9 sync <scope>/inventory.md`.
- `extracted` in the Identity table means a machine draft, `none` means no text. Write a better one
  when the user asks: run `d9 id --describe <folder>`, follow the prompt in the printed command
  yourself instead of running it, and store the text with `d9 id -f <text file> <folder>`. That
  prompt is the only rule for what a description should be. Never replace a `written` one unasked.
- Never edit the text between the `designation:begin` and `:end` marks, and keep it when
  updating the inventory, also inside the project-inventory marks. Change the artifact instead.
- Keep `move to ...` and `moved to ...` sections and their rows exactly as they are.
- `d9 moves <inventory.md>` shows what the move lists would do. Add `--apply` only when the user asks
  to move, and never with `--yes` on your own.

## Reply

One or two lines: the path written, how many projects were inventoried, and the most notable score changes since the last run. Do not paste the whole file back.
