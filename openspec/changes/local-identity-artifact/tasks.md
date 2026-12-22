# Tasks

Built 2026-12-22 and verified by `main_test.go` and a trial on copies, not on the named projects.
Where `decisions.md` in `local-identity-artifact` differs from a line here, it was built that way.

## 1. Build

- [x] 1.1 define `.meta/designation.md`: plain Markdown with a short version + schema header,
  then a `## Description` section (150–250 words), then `## Data` with each identifier as a `###`
  subsection: `description_sha256`, stable `identity`, `aliases` (cap 5), `name`/`path_history`,
  `lexical` (`model`, `input_sha256`, `code`, `status`, `id`), reserved `semantic_*`,
  `sync.last_description_sha`, `sync.stale`
- [x] 1.2 agent drafts/approves the canonical description; CLI stores it and computes every field
- [x] 1.3 implement the normalisation rule and the `description_sha256` fingerprint
- [x] 1.4 assign stable `identity` once (`inv-` + 12 hex from `crypto/rand`); never regenerate on
  reword, pivot or code/model upgrade
- [x] 1.5 compute the SimHash-64 `lexical_code` from the same description; record `lexical_model`,
  `lexical_input_sha256`, `lexical_status`; derive `lexical_id` from model + input hash
- [x] 1.6 pin the read set to root `README*`, `*.md`, `PLAN.md`; never use the one-line table text
- [x] 1.7 implement the three events: reword (stale code, alias old hash), pivot (new hash + code,
  alias link), code/model upgrade (new code/model/id only)
- [x] 1.8 no-signal fallback for `empty-project-Copy`, `nvim-distro-start`, `warofworlds-meta`,
  `ringnotes`, `wev-design-examples-2026` — stable identity, no similarity code
- [x] 1.9 skip submodules/worktrees when detectable with a warning; `--force` overrides
- [x] 1.10 CLI `go run . <project-folder>` with `-n`/`--dry-run`, `-v`/`--verbose`, `--force`;
  document `.gitignore` of `.meta/` for `MyHomeForAndroid`

## 2. Verify

- [x] 2.1 two runs on `b4b-laptop-ranking` produce identical fields and IDs
- [x] 2.2 a reword of `buss-sjekk` changes `description_sha256` but keeps `identity`
- [x] 2.3 a pivot keeps `identity`, links via `aliases`, and does not duplicate the project
- [x] 2.4 a code upgrade changes `lexical_code`/`lexical_model`/`lexical_id` only; `identity`,
  `aliases` and `description_sha256` stay unchanged
- [x] 2.5 a stub gets `lexical_status: no-signal` and still has a stable `identity`
- [x] 2.6 dry-run writes nothing; verbose shows files read and normalisation/code used
- [x] 2.7 a cloned fork keeps `.meta/` untracked
- [x] 2.8 the artifact is readable Markdown: version + schema header, `## Description` first, then `## Data` with `###` fields
- [x] 2.9 recomputing the same text with the same model keeps `lexical_id` stable; a code upgrade changes it while `identity` stays
- [x] 2.10 a submodule/worktree is skipped with a warning; `--force` generates hashes anyway
