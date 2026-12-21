# AGENTS.md — inventory-identifier

## What this repo is

Planning-only design repo. No Go code, build files or skill changes live here yet.
Four ordered OpenSpec changes under `openspec/changes/`:

1. `local-identity-artifact` — artifact format + Go CLI (must land first)
2. `inventory-as-projection` — inventory.md as projection of artifacts
3. `skill-source-of-truth` — this project owns the `project-inventory` skill
4. `skill-runner-and-move-queue` — skill runs generator and drains move queue (deferred)

The detailed requirements live in each `proposal.md` / `tasks.md`. This file holds the
meta-level guidance for working in the repo; do not duplicate spec details here.

## Pinned decisions (do not re-litigate)

- Similarity code: SimHash-64 (`lexical_model = simhash-64-v1`), 16 hex chars in `lexical_code`.
  Stateless, pure Go, no corpus/IDF table. `semantic_*` is reserved for a true embedding.
- Identity: `inv-` + 12 hex chars from `crypto/rand`, assigned once. Never regenerated on
  reword/pivot/model upgrade.
- Normalisation v1: NFC → LF → trim → collapse whitespace → UTF-8, no BOM.
  `normalization_version: 1`.
- Scope/index: fixed root list in `openspec/config.yaml` + one-level walk (skip `.git`,
  `node_modules`, junctions). No global index.
- Global harness destination: only `~/.claude/skills/`.
- Set-and-forget: no interactive prompts in normal flow. Artifact is canonical; inventory
  is a projection. Hand-edited inventory copies are backed up, not queried.


## Meta requirement not yet in a proposal

A true local embedding is feasible: bundle model weights plus Go inference (e.g. ONNX), or ship
a small static word-vector table and average vectors. No hosted API either way. Choose the route
before filling `semantic_*`; until then `lexical_status: deferred` stays. See the doc-wip note.
## Conventions

- Planning artefacts: `openspec/changes/<name>/proposal.md` + `tasks.md`.
- Build/verify split in tasks.md: `## 1. Build` then `## 2. Verify`.
- Finished/dropped changes move to `changes/archive/` (per sibling repos).
- `.meta/` is gitignored in forks/clones; never commit it.
- Go CLI (when implemented) must be stdlib-only — no CGO, no network at build/run time.
  Invocation: `go run . <project-folder>` with `-n`/`--dry-run` and `-v`/`--verbose`.
- Artifact path: `.meta/inventory-identifier.md`. Plain Markdown, `## Description` then
  `## Data` with `###` subsections. See `local-identity-artifact/proposal.md` for the
  exact format — do not redefine it here.

## Skill install

`make skill` is a thin layer over `tools/install-skill.sh` (or `.ps1`). It copies
`skill/project-inventory/SKILL.md` into `~/.claude/skills/project-inventory/`, creating
the dir if missing, leaving unrelated files alone, and warning on overwrite. Make is
assumed installed.

## Editing rules

- Use hashline tools (`hashline_read` then `hashline_edit`) for edits; fall back to native
  edit when unavailable.
- Structural changes across files: `ast-grep run -p ... -r ... -l <lang>`.
- Find files by name: `es.exe` (see es-search skill). Search contents: `rg`.
- Do not copy proposal requirements into this file; reference the proposal instead.

## Status

All four changes are `To Do`. None executed: no skill edits, copies, moves or
`inventory.md` edits happen as part of the proposals. Moves are gated behind dry-run +
one confirmation when the skill runner lands.

## Open blocker

`doc-wip/readme.2026-12-21.proposal-options.md` holds the open proposal decisions. Status: 1 and
2 chosen and applied; 3 reopened by the naming/embedding pass (now contradiction 4); copy-vs-move
only partially applied. Options must be chosen and proposals/tasks aligned before further work.
