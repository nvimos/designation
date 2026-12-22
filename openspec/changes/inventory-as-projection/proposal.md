# inventory as projection

Status: Built 2026-12-22 (depends on `local-identity-artifact`). Decisions made by a model are in
`../local-identity-artifact/decisions.md`; it wins over this text.

## Why

`inventory.md` is the only home for the tight `## Projects` table and the hand-written descriptions;
the `### move to ~/...` subsections duplicate descriptions a second time. When a folder moves, the
text stays behind and drifts. Once each project carries `.meta/designation.md`, the inventory
becomes a projection of artifacts: one source of truth. The same mechanism must handle a description
changing, not just a folder moving.

## What Changes

- Keep the `## Projects` table exactly as it is: four-space indent, 39-char folder column, 30-char
  description column, `·` separators, ★ ratings, and the begin marker carrying
  `vim: tw=170 foldlevel=77`. One row per project, including those outside `~/es` — path history
  keeps them indexed.
- Add `## Descriptions` at the end, between its own marks, one `### <project>` per project with the
  identity and path in a comment (decided by Opus 5.6, `../local-identity-artifact/decisions.md` 12, 14), body
  copied verbatim from the artifact's canonical description. The artifact is canonical; this section is a copy/projection.
- Sync rule: on each run compare the current `description_sha256` with `sync.last_description_sha`.
  On mismatch, resync the `## Descriptions` copy and set `sync.stale` / `lexical_status: stale` until
  the lexical code is regenerated with the pinned code. Update `sync.last_description_sha` only
  after a successful resync.
- Hand-edited inventory copy: detect divergence by hash. The artifact is always canonical; on a
  mismatch the hand-edited copy is backed up to `inventory.md.hand-edit-<UTC time>.bak`
  next to it (the last 5 are kept, (decided by Opus 5.6, `../local-identity-artifact/decisions.md` 15)), a one-line note is logged, and `## Descriptions` is regenerated from the
  artifact. No interactive prompt — this is a set-and-forget flow.
- Mirror the three description events from the artifact:
  - reword: content hash changes, `identity` stable — resync copy, mark lexical code stale;
  - pivot: new hash + lexical code, linked via `aliases` — update the same row, do not add a project;
  - model upgrade: `model@version`/code change — leave description and identity untouched.
- Drift detection for moved folders: search known roots (`~/es`, `~/gs`, `~/ts`, `~/ps/`, `~/os/*`,
  `~/ws`) one level deep (skip `.git`, `node_modules`, junctions, submodules and worktrees) for a
  folder whose artifact `identity` matches. If identity cannot match (the artifact was lost and a
  new identity was minted), fall back to `name` + `description_sha256` + `aliases`. On a match where
  the old path no longer exists, update `path_history` instead of creating a duplicate row —
  e.g. `reg2` found under `~/gs`. If both the old and new paths still exist (a copy, not a move),
  mint a fresh identity for the copy and log it, rather than silently merging.
- Descriptions stay flat under `## Descriptions`; a project's location lives in `path_history`,
  so no description text is relocated when a folder moves.
- Scope/index: fixed root list in `openspec/config.yaml` (already enumerated) plus the
  one-level walk above. No global index or manifest for now.
- Regeneration preserves the hand-written `### move to ~/...` subsections verbatim until the move
  runner drains them; only `## Descriptions` is regenerated. The tool never writes the table rows,
  the one-liners and ★ ratings are the skill's (decided by Opus 5.6, `../local-identity-artifact/decisions.md` 13). The
  one-line table text is a projection, never an input to the artifacts.

## Impact

- `C:\Users\jazzo\es\inventory.md`: new `## Descriptions`, unchanged table and vim marker.
- `openspec/config.yaml`: known roots used by drift detection.
- Existing hand-written descriptions migrate once into artifacts; the separate
  `skill-runner-and-move-queue` change removes the queue subsections.
