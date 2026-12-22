# Proposal decisions: contradictions, copy-vs-move tiebreak, normalization

Updated 2026-12-21: merged the review-pass findings into the existing decisions below.

Closed 2026-12-22: OP asked the agent to decide what was open. Decided by Opus 5.6, see
`openspec/changes/local-identity-artifact/decisions.md`: 3 and 4 option A without `deferred`,
copy-vs-move option 1, whitespace option 1, 5 backups.

## Confirmed points

- **Descriptions:** agent/skill writes `## Description`; CLI is pure computation over the stored description; either the skill or the agent invokes the CLI. Migration copies the existing `inventory.md` descriptions verbatim.
- **One-line table text:** the `## Projects` one-liner is a projection only. It never enters the canonical description, `description_sha256`, the lexical code, or any identifier.
- **Leaving known roots / missing targets:** no special handling needed for folders that leave the known roots. When a move target's parent segments don't exist, create them, then move. Only a pre-existing destination folder itself remains the conflict case: stop and report.
- **Field names (applied):** SimHash-64 is `lexical_model` / `lexical_input_sha256` / `lexical_code` / `lexical_status` / `lexical_id`; `semantic_*` is reserved for a true embedding. `embedding_id` and `semantic_code` are gone.
- **Queue preservation (applied):** regeneration preserves `### move to ~/...` subsections verbatim until the move runner drains them; only the table and `## Descriptions` are regenerated.
- **Hand-move drift (applied):** match by `identity` first; fall back to `name` + `description_sha256` + `aliases` when a lost artifact was regenerated with a new identity.
- **Submodules / worktrees (applied):** skip when detectable, with a warning; `--force` generates hashes anyway.
- **Description travel (applied):** the artifact travels with the folder; descriptions stay flat under `## Descriptions` and need no relocation in `inventory.md`.

## Overlaps merged in this pass

- The hand-edit contradiction (below, 1) was already an option set: the review pass chose A and aligned tasks 1.4 / 2.5 to backup + regeneration, rather than adding a new decision.
- The `deferred` contradiction (below, 3) overlaps the naming/embedding question: keeping `semantic_*` reserved and `deferred` retained reopens it; recorded as contradiction 4 instead of a separate thread.
- Copy-vs-move tiebreak overlapped the applied fallback match: fallback is in, the `path_history` tiebreak is not; the remaining gap is recorded under that section.

## Contradictions — options

### 1. Hand-edited `inventory.md` copy

- **A (matches proposal + pinned decision):** auto-backup to `.bak`, log one line, regenerate from artifact, no prompt. Rewrite tasks 1.4 and 2.5 to expect backup + regeneration rather than a "which wins?" prompt. Add a retention rule (keep last N backups, sortable UTC timestamp).
- **B (matches current tasks):** prompt the user. Conflicts with set-and-forget and the pinned decision. Not recommended.
- **C:** backup and regenerate, but also write a `hand_edit` status line into the artifact so it's visible on the next run. More visible, still no prompt.

Recommendation: **A**. Status 2026-12-21: **A chosen and applied** — tasks now expect backup + regeneration. Still open: the backup retention rule (keep last N, sortable UTC timestamp).

### 2. Identity seeding

- **A (matches proposal + pinned decision):** `identity` is always `inv-` + 12 hex from `crypto/rand`, assigned once; rewrite task 1.3 to say exactly that (drop "from name/purpose").
- **B (matches task 1.3):** seed/derive from name/purpose. Breaks on rename, duplicates identical names, contradicts pinned decision. Not recommended.

Recommendation: **A**. Status 2026-12-21: **A chosen and applied** — task 1.4 assigns `inv-` + 12 hex from `crypto/rand`; the old "from name/purpose" wording is gone.

### 3. `deferred` status

- **A:** drop `deferred` entirely. Status enum becomes `fresh | stale | no-signal`; remove `| deferred` placeholders in the format block and tasks 1.4 language. Since SimHash is pinned and computed by the CLI in the same pass, "no local model pinned" never happens.
- **B:** keep `deferred` only as a transitional value meaning "CLI doesn't compute semantics yet"; remove it when SimHash lands.
- **C:** keep it reserved for a future pinned-model gap. Weakest: there is no such gap under the current decision.

Recommendation: **A** (or **B** if artifacts are expected to be migrated before the SimHash implementation exists). Status 2026-12-21: **reopened** — the review pass kept `lexical_status: deferred` and reserved `semantic_*` for a real embedding. See 4.

### 4. Lexical code vs a true embedding (new in this pass)

- **A (current proposals):** keep SimHash-64 as `lexical_*`, retain `deferred`, reserve `semantic_*`. Honest naming; a real model can be pinned later without a schema change.
- **B (original recommendation for 3):** drop `deferred` from the enum and drop the `semantic_*` reservation; SimHash is the only code.
- **C:** pin a real embedding now — bundle a local model (ONNX weights + Go inference) or a small static word-vector table with averaged vectors. No hosted API either way. Closer to "all identification from the get go", but adds weights and a dependency.

Recommendation: open — user decision needed. A real embedding is feasible; SimHash was pinned for zero dependencies, not capability.

## Copy-vs-move tiebreak

Which folder keeps the identity when both old and new paths have the same artifact?

- **Option 1 — `path_history` match (recommended):** the folder whose path matches the artifact's most recent `path_history` entry keeps the identity; the other is treated as a copy, gets a freshly minted identity, its `path_history` reset to its own path, and the copy is logged. Deterministic and cheap.
- **Option 2 — modification time:** newest folder is the copy (or oldest is original). Fragile: copies can preserve mtimes, Windows directory mtimes change on any child write. Not recommended.
- **Option 3 — don't auto-decide:** mark a conflict state and skip both folders until the next run. Requires a manual fix or retry logic. Against set-and-forget.
- **Option 4 — root priority:** prefer the folder under the earlier/configured root. Arbitrary when both are under configured roots.

Edge cases under Option 1:

- Only the new path exists and the old path is gone: append new path to `path_history`, same identity.
- Neither path matches the last history entry (both were moved): keep the one whose path is in `path_history`; else log a conflict without minting.

Status 2026-12-21: partially applied. Proposals mint a fresh identity for a copy and fall back to `name` + `description_sha256` + `aliases` when identity cannot match, but the `path_history` tiebreak of Option 1 is not implemented. Still open.

## Normalization whitespace class (`normalization_version: 1`)

- **Option 1 — Unicode White_Space (recommended):** after NFC, collapse any run of Unicode whitespace (e.g. Go `unicode.IsSpace` / `\p{White_Space}`: space, tab, LF, CR, NBSP, U+2000–200A, etc.) to a single ASCII space, then trim, UTF-8 no BOM. Stable across editors/OSes that insert NBSP.
- **Option 2 — ASCII only:** collapse `[ \t\r\n\f\v]` only. Simpler, but NBSP and other Unicode spaces survive and can make identical-looking text hash differently.
- **Option 3 — Unicode whitespace plus zero-width/format stripping:** also remove U+200B, U+FEFF (other than BOM handling), soft hyphen. Most normalized, most rules to pin and test.
