# skill runner and move queue

Status: Built 2026-12-22 as `moves <inventory.md>` in the CLI. Decisions made by a model are in
`../local-identity-artifact/decisions.md` (16–20); it wins over this text.
(depends on `local-identity-artifact` and `inventory-as-projection`)

## Why

The `### move to ~/...` subsections in `inventory.md` are a hand-written queue of desired directory
moves: `reg2` → `~/gs`, `buss-sjekk` and `rew` → `~/ts`, `MyHomeForAndroid` → `~/os/repos`, and so
on. Nothing executes them today, and a hand-move separates a project from its description. With
artifacts in place the queue can be drained safely and the inventory regenerated.

## What Changes

- The global `project-inventory` skill runs the local generator in place with
  `go run . <project-folder>` for each project that lacks an artifact; no build step, no hosted API.
  The generator produces **both** identifiers — the `description_sha256` fingerprint and the
  `lexical_code` similarity code — from the same description stored in the artifact.
- The skill treats the `### move to ~/...` subsections as an ordered queue and executes one project
  at a time: `~/gs` (reg2), `~/ts` (buss-sjekk, rew), `~/os/hold` (ai-slop-plan), `~/os/repos`
  (MyHomeForAndroid), `~/os/template` (empty-project-Copy, nvim-distro-start), `~/ps/`
  (warofworlds-meta), `~/os/idea` (win11-cpu-monitor, ringnotes), `~/os/examples`
  (wev-design-examples-2026), `~/os/practice` (grafana-cloud-minikube-terraform,
  grafana-cloud-minikube-terraform.claude).
- On success: move the folder, put its line under `### moved to <folder>`, delete empty
  subsections, then regenerate `inventory.md`. The artifact travels with the folder, so its description and
  identifiers stay with it and the project keeps one row. Description-change handling stays in
  the artifact and projection changes; this change only runs the generator.
- Safety: dry-run prints the whole plan first; one explicit confirmation before any move; skip
  large worktrees (`b4b-laptop-ranking.ws`, 11 worktrees) and anything not listed in the queue
  (skip = contains `.git` worktrees or is on an explicit skip list); no destructive fallback —
  on a failed move (target exists, cross-device, locked) stop and report, never delete or
  overwrite. Moves to another drive are refused (decided by Opus 5.6, `../local-identity-artifact/decisions.md` 16).

## Impact

- The `project-inventory` skill source in this repo tells the agent to run the CLI.
- `inventory.md` queue subsections shrink as moves complete; artifacts carry descriptions and
  identifiers with their folders.
- Real filesystem moves are gated behind dry-run + one confirmation; failures never destroy data.
