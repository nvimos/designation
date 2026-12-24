# local identity artifact

Status: Built 2026-12-22. Decisions made by a model are in `decisions.md`; it wins over this text.

## Why

Descriptions live only in `C:\Users\jazzo\es\inventory.md`, hand-written and easy to lose when a
folder moves — the `### move to ~/...` queue is exactly that risk. A project should carry its own
identity inside its folder so description and identifiers travel with it. The identifiers are a
deterministic content fingerprint and a lexical similarity code; a true semantic embedding is
reserved in the schema until a local model is pinned. Everything is local: no hosted API, no build
step for the CLI.

## What Changes

- `.meta/designation.md` stores the canonical 150–250 word description as the source of truth.
  The `## Descriptions` copy in inventory.md is a projection of it, never a second source.
- The canonical description is drafted and approved by the agent invoking the skill; the Go CLI
  stores it and computes every field from it. The one-line text in the `## Projects` table is never
  an input to the description, hashes or identifiers.
- That description is the single input to the identifiers, so a moved folder keeps them reproducible:
  - `identity`: a stable anchor — assigned once on first generation as `inv-` + 12 hex chars
    from `crypto/rand` (see Wire format) — with name/path history in separate fields. It survives
    rewords and model/code upgrades.
  - `description_sha256`: hash of the normalised canonical description — the content version / the
    deterministic fingerprint. It changes when the text changes.
  - `lexical`: a locally computed SimHash-64 fingerprint (`lexical_code`, 16 hex chars) of the
    SAME description, recorded with `lexical_model` (`simhash-64-v1`) and `lexical_input_sha256`
    (hash of the exact input), so "text changed" and "code changed" are distinguishable.
    This is lexical similarity, not meaning: different words for the same idea give different
    codes. Stateless per document — no corpus or IDF table to maintain.
  - `lexical_id`: hash of `lexical_model` + `lexical_input_sha256` — identifies this lexical code
    artifact for an index. It changes on reword and code upgrade, but stays stable across
    recomputing the same text with the same code; unlike `identity`, it is not the project's anchor.
- A true semantic embedding is deliberately deferred: `semantic_*` fields are reserved in the
  schema. Pin a local model (weights + Go inference) before using them; no hosted API in any case.
  SimHash needs no model and works today.
- Pin what is read: root `README*`, `*.md`, `PLAN.md` only, never the whole tree. First targets:
  `b4b-laptop-ranking`, `buss-sjekk`, `jumpstart`, `grafana-cloud-minikube-terraform.claude`.
- Pin the input: one normalisation rule (trim, collapse whitespace, fixed encoding) used for both
  `description_sha256` and the lexical code input.
- Submodules and git worktrees are ignored when they can be detected: the generator warns that
  these files must not be touched. A `--force` flag overrides and generates hashes anyway.
- `.meta/` stays out of commits through `.git/info/exclude` (decided by Opus 5.6, `decisions.md` 11).

### Normalisation (v1)

One rule, used for both `description_sha256` and the lexical code input, pinned as
`normalization_version: 1`: drop a BOM → collapse every run of Unicode whitespace to one
space → trim → UTF-8. No NFC (decided by Opus 5.6, `decisions.md` 4, 5). The description is stored as a single paragraph (no
newlines) so section parsing stays unambiguous. The normalised text is what gets hashed
and coded.

### Wire format (pinned)

- `description_sha256` / `sync_last_description_sha` / `lexical_input_sha256`: lowercase
  SHA-256 hex (64 chars) of the normalised description.
- `identity`: `inv-` + 12 lowercase hex chars from `crypto/rand` (48 bits). Assigned once
  on first generation; never regenerated on reword, pivot or code/model upgrade. A lost artifact
  is restored from its entry in `inventory.md`, or else gets a new identity (decided by Opus 5.6, `decisions.md` 9). The
  generator checks known roots for a collision and regenerates on clash.
- `aliases`: one hash per line, newest first, cap 5 (evict oldest). Empty body = empty list.
- `path_history`: one path per line, oldest first, append on move. Empty body = empty list.
- `lexical_code`: 16 lowercase hex chars (SimHash-64 fingerprint of the normalised description).
- `lexical_id`: SHA-256 hex of `simhash-64-v1\n<lexical_input_sha256>`.
- `lexical_status`: `fresh | stale | no-signal` (decided by Opus 5.6, `decisions.md` 2).
- `description_source`: `written | extracted | none` (decided by Opus 5.6, `decisions.md` 6).
- `sync_stale`: `true | false`.

The generator writes the artifact with atomic temp-file + rename, UTF-8 without BOM, LF
line endings and a single trailing newline. Unknown or missing `###` subsections are
tolerated (ignored / defaulted) for forward compatibility.

### File format

Replaced on 2026-12-22 (OP): the description first, then one table per category, see "The
artifact" in `readme.md`. `lexical_input_sha256`, `lexical_id` and `sync_stale` are no longer
stored, since they follow from the rest. Below is the first format, which d9 still reads.

Plain Markdown, not JSON: `.meta/designation.md`. The header states the version and a
one-line-per-field schema — brief explanations, redundancy is fine, keep it short. The first
section after the header is `## Description` (level two), then `## Data` (level two) holds each
identifier as a level-three `###` subsection.

```markdown
# Designation v1

Schema (v1):
- description — canonical 150–250 word text; the single input to every identifier
- description_sha256 — hash of the normalised description; changes when the text changes
- identity — stable anchor; survives rewords and code/model upgrades
- aliases — prior hashes, cap 5, so old references still match
- name / path_history — folder name and the places it has lived
- lexical_model / lexical_input_sha256 / lexical_code / lexical_status / lexical_id — SimHash-64
  lexical similarity code, its input, freshness, and the code artifact's own ID
- semantic_* — reserved for a true local embedding; deferred until a model is pinned
- sync_last_description_sha / sync_stale — last successfully projected description hash

## Description

<150–250 words>

## Data

### description_source

written | extracted | none

### description_sha256

<hex — hash of the normalised description>

### identity

<inv- + 12 hex>

### aliases

<prior hashes, max 5, one per line>

### name

<folder name>

### path_history

<paths, one per line>

### lexical_model

<simhash-64-v1>

### lexical_input_sha256

<hex>

### lexical_code

<16 hex>

### lexical_id

<hex>

### lexical_status

fresh | stale | no-signal

### sync_last_description_sha

<hex>

### sync_stale

true | false
```

### Description-change handling

Three events, kept distinct:

- (a) reword / typo, same meaning: `description_sha256` changes, `identity` stays; add the old hash to
  `aliases`, mark the lexical code stale until regenerated.
- (b) meaning change / pivot: new `description_sha256` and recomputed lexical code; link via `aliases`
  (prior hashes) so the inventory keeps one row and no duplicate project appears.
- (c) model/code upgrade: `lexical_model` / `lexical_code` / `lexical_id` change; `identity`,
  `aliases` and `description_sha256` stay untouched.
`lexical_id` follows text and code: it changes on (a) and (c), but not on recomputing the same text
with the same model/code.

Artifact fields: `description`, `description_sha256`, `identity`, `aliases` (prior hashes, cap 5 —
no history bloat), `name`, `path_history`, `lexical` (`model`, `input_sha256`, `code`, `status`,
`id`), reserved `semantic_*`, `sync.last_description_sha`, `sync.stale`.

- No-signal fallback: empty/stub projects (`empty-project-Copy`, `nvim-distro-start`,
  `warofworlds-meta`, `ringnotes`, `wev-design-examples-2026`) still get a stable `identity` and
  `lexical_status: no-signal`, never a meaningless code. The one-line table text is not reused.
- CLI `go run . <project-folder>`: `-n`/`--dry-run` prints the artifact, `-v`/`--verbose` shows files
  read and the normalisation/code used, `--force` overrides the submodule/worktree skip.

### Decisions (pinned)

- **Similarity code:** SimHash-64, pinned as `lexical_model = simhash-64-v1`. Stateless per
  document, no corpus/IDF table, pure Go, microseconds per description. The generator emits
  `lexical_code` while `semantic_*` fields stay reserved for a future true embedding.
- **Real embedding:** deferred. `semantic_*` fields stay reserved until a local model (weights
  plus Go inference) is pinned; no hosted API is used either way. SimHash is lexical similarity,
  not semantic meaning — a real model can replace it without changing the schema.
- **Identity seeding:** assigned once (`inv-` + 12 hex chars from `crypto/rand`); never
  regenerated on reword/pivot/model upgrade. A lost artifact is restored from
  `inventory.md` when its entry is there (decided by Opus 5.6, `decisions.md` 9).
- **Normalisation:** v1 rule above; `normalization_version: 1`. The one-line `## Projects` text
  never enters the description, hashes or identifiers.
- **No-signal projects:** stable `identity` + `lexical_status: no-signal`; short description
  allowed; no similarity code. Empty `###` bodies are empty lists.
- **Submodules / worktrees:** skipped when detectable, with a warning; `--force` overrides.

## Impact

- New `.meta/designation.md` in every inventoried project folder; self-contained, so moving a
  project keeps both identifiers reproducible.
- New Go CLI at `C:\Users\jazzo\ws\nvimos-designation` (no binary checked in).
- Downstream: `inventory-as-projection` reads these artifacts; the skill runner is a separate change.
