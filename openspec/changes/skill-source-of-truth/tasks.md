# Tasks

Built 2026-12-22. The open lines need a real install, which OP starts with `make skill`.

## 1. Build

- [x] 1.1 place the authoritative `project-inventory` skill source at `skill/project-inventory/SKILL.md`
- [x] 1.2 add a project instruction mapping "install the skill from this project" to the install target
- [x] 1.3 implement the copy from project source to `~/.claude/skills/project-inventory/SKILL.md`,
  creating the directory if needed and leaving unrelated files untouched
- [x] 1.4 warn or confirm on overwrite; print source and destination paths
- [x] 1.5 document that edits belong in the project source, not in the global copy

## 2. Verify

- [ ] 2.1 installing from inside the project makes the global copy byte-identical to the source
- [ ] 2.2 a second install with no changes is a no-op
- [ ] 2.3 the natural-language request triggers the same action as the install target
- [ ] 2.4 a hand edit in the global copy is overwritten by the next install, as documented
