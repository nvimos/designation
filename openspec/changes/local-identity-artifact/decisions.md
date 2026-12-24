# Decisions made by a model

On 2026-12-22 OP asked the agent to make the remaining decisions and mark them. Each one
below was **decided by Opus 5.6**, not by OP, and may be overturned. Where one differs from
older text in a proposal, this file wins.

## Artifact

| # | Topic | Decided by Opus 5.6 | Why |
|---|---|---|---|
| 1 | Embedding | SimHash-64 only. `semantic_*` stays reserved in the schema (a table row since v2). | OP: the embedding is not important, the hash is enough. |
| 2 | `deferred` | Belongs to `semantic_*` only. `lexical_status` is `fresh`, `stale` or `no-signal`. | The code is always computed together with the text. |
| 3 | SimHash input | Distinct words without about 70 common English ones. | With common words counted, unrelated projects looked alike in the trial. |
| 4 | NFC | Dropped from normalisation v1. | Go's standard library has no NFC, and the tool uses nothing else. |
| 5 | Whitespace | Every run of Unicode whitespace becomes one space. | A no-break space must not change the hash. |
| 6 | No description yet | The tool drafts one from the docs: `description_source: extracted`. | It is useful at once; a written text replaces it and is never overwritten. |
| 7 | Length | 150–250 words is a goal, not a check. | Small projects do not need 150 words. |
| 8 | No signal | Fewer than 10 words gives no similarity code. | Too short to compare. |
| 9 | Lost artifact | Restored, identity included, from the entry in `inventory.md`. Without one, a new identity. | The inventory now records the identity (12). |
| 10 | Copied folder | The folder at the last `path_history` entry keeps the identity; the copy gets a new one. If neither is there, report a conflict and write nothing. | Option 1 of the note. |
| 11 | Git | `/.meta/` goes in `.git/info/exclude` of each repository. | No tracked file changes. |

## Inventory

| # | Topic | Decided by Opus 5.6 | Why |
|---|---|---|---|
| 12 | Identity in `inventory.md` | A comment on each description heading: identity and path. | Without it a moved folder cannot be matched to its entry. |
| 13 | Table rows | The tool never writes or sorts them. | The one-liner and the ★ rating exist nowhere else. |
| 14 | Place of `## Descriptions` | At the end, between its own marks. | The rest of the file stays the same, byte for byte. |
| 15 | Hand-edit backups | The last 5, UTC time in the name. | |

## Moves

| # | Topic | Decided by Opus 5.6 | Why |
|---|---|---|---|
| 16 | Method | One rename per folder. No copy, no delete, no other drive. | A rename happens whole or not at all; an open file stops it. |
| 17 | Moved rows | They go under `### moved to <folder>`, unchanged. | Removing them would lose the rating. |
| 18 | End of a list | The next heading, or two blank lines. Rows below the gap are shown as `not-queued`. | In `~/ws/inventory.md` the general list follows the `~/ts` rows that way. |
| 19 | Never moved | Linked worktrees, repositories that have them, folders without an identity, shared identities, taken targets. | |
| 20 | `~/as` | Skipped. | That is the archive space, which has its own skill. |
