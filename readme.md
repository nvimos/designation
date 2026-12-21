# inventory-identifier

Planning-only design for giving every project a local identity artifact and making
`C:\Users\jazzo\es\inventory.md` a projection of those artifacts. No Go code, build files or skill
changes live here yet.

Each project's canonical 150–250 word description lives in `.meta/inventory-identifier.md` — plain
Markdown with a short version + schema header, then `## Description` (150–250 words) and a
`## Data` section whose fields are `###` subsections. That description is the input to the
identifiers: a deterministic `description_sha256` fingerprint and a SimHash-64 `lexical_code`
similarity code; `semantic_*` fields are reserved for a true local embedding. The artifact is
self-contained, so both stay reproducible after a move. Changes to the description (reword,
pivot, model/code upgrade) and a hand-edited inventory copy
are handled by explicit sync rules in the proposals.

## Proposals

- `openspec/changes/local-identity-artifact/` — artifact format, both identifiers, description-change
  events and the local Go generator (`go run . <project-folder>`).
- `openspec/changes/inventory-as-projection/` — inventory.md generated from artifacts, with a
  `## Descriptions` projection, hash-based sync and hand-move drift detection.
- `openspec/changes/skill-runner-and-move-queue/` — later: the `project-inventory` skill runs the
  generator and drains the `### move to ~/...` queue (deferred, no moves executed).
- `openspec/changes/skill-source-of-truth/` — this project owns the authoritative `project-inventory`
  skill; "install the skill from this project" copies it into the user's global skill directory.

Order: identity artifact → inventory projection → skill source of truth → skill/move queue.

All open decisions are now pinned in the proposals (similarity code vs reserved embedding, identity
seeding, scope/index, global harness destination). Normalisation and code upgrades are handled by
`normalization_version` and `lexical_model`, with the code-upgrade event covering the rest — no
separate upgrade path needs to be designed up front.
