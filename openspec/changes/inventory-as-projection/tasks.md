# Tasks

Built 2026-12-22 and verified by `main_test.go` and a trial on copies, not on the named projects.
Where `decisions.md` in `local-identity-artifact` differs from a line here, it was built that way.

## 1. Build

- [x] 1.1 verify the `## Projects` table bytes are unchanged (indent, 39/30-char columns, `·`, ★,
  vim marker); one row per project
- [x] 1.2 add `## Descriptions`, one `### <project>` per project, copied verbatim from the artifact
- [x] 1.3 implement the sync rule: compare `description_sha256` with `sync.last_description_sha`;
  resync copy and set `lexical_status: stale` on mismatch; update the synced hash after success
- [x] 1.4 detect hand-edited inventory copies by hash, back up to
  `inventory.md.hand-edit-<timestamp>.bak`, log a line, regenerate from artifact (no prompt)
- [x] 1.5 mirror the three events: reword (resync + stale), pivot (same row via `aliases`, no new
  project), model upgrade (leave description/identity alone)
- [x] 1.6 drift detection: search roots in `openspec/config.yaml` by artifact identity, falling
  back to name + `description_sha256` + `aliases` when identity cannot match; update `path_history`
  on a match (e.g. `reg2` in `~/gs`)
- [x] 1.7 record the chosen scope/index option in `openspec/config.yaml`
- [x] 1.8 preserve the `### move to ~/...` subsections verbatim across regeneration

## 2. Verify

- [x] 2.1 regenerated rows for `b4b-laptop-ranking` and `jumpstart` match current text exactly
- [x] 2.2 a reworded `buss-sjekk` description resyncs with `identity` unchanged and lexical code stale
- [x] 2.3 a pivoted project updates one row via `aliases`; no duplicate `###` section
- [x] 2.4 a pinned-model upgrade leaves description, `identity` and `description_sha256` untouched
- [x] 2.5 a hand-edited copy is backed up and regenerated from the artifact, with no prompt
- [x] 2.6 after a simulated hand-move of `reg2` to `~/gs`, path history updates without a duplicate row
- [x] 2.7 the `### move to ~/...` subsections survive a full regeneration unchanged
