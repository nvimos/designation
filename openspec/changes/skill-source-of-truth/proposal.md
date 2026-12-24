# skill source of truth

Status: Built 2026-12-22. A differing global copy is backed up beside itself first, without a
question (decided by Opus 5.6).

Changed on 2026-12-22 (OP): the skill is embedded in `d9` and has a version, and `d9 write-skill`
installs it, so a clone is not needed. `make skill` runs that command; the script in `tools/` is
gone. An installed copy with a newer version is not replaced without `--force` (decided by
Opus 5.6).

## Why

The `project-inventory` skill currently lives only in the user's global skill folder
(`~/.claude/skills/project-inventory/SKILL.md`). This project is supposed to own the runner that the
skill invokes, but cannot evolve the skill itself — edits made globally can drift or be lost.
The project should hold the authoritative copy; the global copy is an installed artifact.
Precedent: `~/es/buss-sjekk` keeps `skill/SKILL.md` in the project and copies it with `make skill`.

## What Changes

- Add `skill/project-inventory/SKILL.md` in this project as the single source of truth. The global
  copy is generated from it and is never edited by hand.
- Add a project instruction (`CLAUDE.md` / `AGENTS.md`) so that, inside this project, a request like
  "install the skill from this project" is understood as: copy the project skill source into the
  user's global skill directory (`~/.claude/skills/project-inventory/`).
- Provide a deterministic install path: a Makefile target that is a thin layer over a script in
  `tools/` (e.g. `tools/install-skill.sh` / `.ps1`). The natural-language request invokes that
  target. The script creates the target directory if missing, leaves unrelated files alone, and
  reports source and destination. Make is assumed to be installed.
- Overwrites are warned about or confirmed — the global copy may contain someone's local edits.
- Keep the skill description, triggers and formatting rules in the project source; change them here,
  then install. No general skill manager: one skill for now, and other harness destinations can be
  listed in `openspec/config.yaml` later.
- This change is the installer only. No skill edits, copies or moves happen as part of the other
  proposals.

## Impact

- New `skill/project-inventory/SKILL.md`, migrated from the current global copy.
- New project instruction and an install target; global `~/.claude/skills/project-inventory/`
  becomes an installed copy.
- Downstream: `skill-runner-and-move-queue` can assume the skill source lives in this project.

Open question resolved: only `~/.claude/skills/` counts as a global harness destination for now;
other harnesses are out of scope. If another is needed later, add it to `openspec/config.yaml`
at that time.
