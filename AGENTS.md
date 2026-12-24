# AGENTS.md — nvimos-designation

## What this repo is

A Go CLI (`*.go` in the root) and its design. Four ordered OpenSpec changes under `openspec/changes/`:

1. `local-identity-artifact` — artifact format + Go CLI (must land first)
2. `inventory-as-projection` — inventory.md as projection of artifacts
3. `skill-source-of-truth` — this project owns the `project-inventory` skill
4. `skill-runner-and-move-queue` — skill runs generator and drains move queue

The detailed requirements live in each `proposal.md` / `tasks.md`. This file holds the
meta-level guidance for working in the repo; do not duplicate spec details here.

## Pinned decisions (do not re-litigate)

- Names (OP, 2026-12-22): project `nvimos-designation`, command `d9`. Until then both were
  `inventory-identifier`; the old artifact name and inventory marks are still read.
- Similarity code: SimHash-64 (`simhash-64-v1`), 16 hex chars in the Similarity table.
  Stateless, pure Go, no corpus/IDF table. Its `semantic` row is reserved for a true embedding.
- Identity: `inv-` + 12 hex chars from `crypto/rand`, assigned once. Never regenerated on
  reword/pivot/model upgrade.
- Normalisation v1: collapse Unicode whitespace → trim → UTF-8, no BOM, no NFC.
  `normalization_version: 1`.
- Scope/index: fixed root list in `openspec/config.yaml` + one-level walk (skip `.git`,
  `node_modules`, junctions). No global index.
- Global harness destination: only `~/.claude/skills/`.
- Set-and-forget: no interactive prompts in normal flow. Artifact is canonical; inventory
  is a projection. Hand-edited inventory copies are backed up, not queried.


Decided by Opus 5.6 on OP's request (2026-12-22), open to change by OP:
`openspec/changes/local-identity-artifact/decisions.md`.

## Meta requirement not yet in a proposal

A true local embedding is feasible: bundle model weights plus Go inference (e.g. ONNX), or ship
a small static word-vector table and average vectors. No hosted API either way. Choose the route
before filling the `semantic` row. See the doc-wip note.

## Conventions

- Planning artefacts: `openspec/changes/<name>/proposal.md` + `tasks.md`.
- Build/verify split in tasks.md: `## 1. Build` then `## 2. Verify`.
- Finished/dropped changes move to `changes/archive/` (per sibling repos).
- `.meta/` is gitignored in forks/clones; never commit it.
- The Go CLI uses the standard library and `github.com/tox2ik/go-gnargs` (option parser, OP,
  2026-12-22), nothing else — no CGO, no network at run time. On OP's machine
  the git-ignored `go.work` uses the local copy, `~/ls/go-gnargs` (OP, 2026-12-22); check with
  `GOWORK=off` that the published version works too.
  Invocation: `go run ./cmd/d9 <project-folder>` with `-n`/`--dry-run` and `-v`/`--verbose`.
- Artifact path: `.meta/designation.md`. Format `designation v2` (OP, 2026-12-22): the
  description, then one table per category; see "The artifact" in `readme.md` — do not redefine
  it here. v1 is still read and is converted by the next write.

## Skill install

`d9 write-skill` installs the skill that is embedded in the binary, so nobody needs a clone (OP,
2026-12-22); `make skill` builds and runs it. "Install the skill from this project" means
`make skill`. Edit only `skill/project-inventory/SKILL.md`, and raise `version` in its header
with every change; `TestSkillVersionIsRaised` checks that. What a description should be like
is said once, in `describe.go`; the skill refers to it. The star scale is said once too, in the
skill; `brief.go` copies that section into its prompt, so keep its heading.

## Editing rules

- Use hashline tools (`hashline_read` then `hashline_edit`) for edits; fall back to native
  edit when unavailable.
- Structural changes across files: `ast-grep run -p ... -r ... -l <lang>`.
- Find files by name: `es.exe` (see es-search skill). Search contents: `rg`.
- Do not copy proposal requirements into this file; reference the proposal instead.

## Status

All four changes are built. `make test` runs the tests; they use a temp folder as home.
Never run `moves --apply` on real folders without OP asking for it.
