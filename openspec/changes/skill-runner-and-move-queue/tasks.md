# Tasks

Built 2026-12-22 and verified by `main_test.go` and a trial on copies, not on the named projects.
Where `decisions.md` in `local-identity-artifact` differs from a line here, it was built that way.

## 1. Build

- [x] 1.1 skill invokes `go run . <project-folder>` in place for projects without an artifact; the
  generator emits both the fingerprint and the `lexical_code` similarity code from the stored description
- [x] 1.2 parse the `### move to ~/...` subsections into an ordered move queue, grouped by target
- [x] 1.3 dry-run prints every planned move and target path; require one confirmation to proceed
- [x] 1.4 execute moves one at a time; on success remove the project's line and delete empty
  subsections
- [x] 1.5 regenerate `inventory.md` after each successful move; the artifact carries the
  description and identifiers with the folder
- [x] 1.6 skip large worktrees (`b4b-laptop-ranking.ws`) and any folder not in the queue
- [x] 1.7 no destructive fallback: on a failed move stop, report, never delete or overwrite

## 2. Verify

- [x] 2.1 dry-run for `reg2` → `~/gs` shows the plan and writes nothing
- [x] 2.2 a simulated failure (existing target) leaves both folders untouched and stops the queue
- [x] 2.3 after a successful simulated move of `buss-sjekk` to `~/ts`, its description and IDs are
  unchanged and no duplicate row appears
- [x] 2.4 `b4b-laptop-ranking.ws` is skipped
- [x] 2.5 no real move without OP asking for it
