# nvimos-designation

desi9nate, or `d9` for short: the nine letters of "designate", after Seven of Nine. Part of
the nvimos suite; called `inventory-identifier` until 2026-12-22.

Gives every project folder a stable identity and a description that travel with it when it
moves, and copies the descriptions into `inventory.md`. A Go command line tool, no
network, one binary for Windows 11. Besides the standard library it uses only the option
parser `github.com/tox2ik/go-gnargs`. To build with a local copy of that, make a (git-ignored)
workspace: `go work init . ../../ls/go-gnargs`.

## Install

With Go, without cloning:

    go install github.com/nvimos/designation/cmd/d9@latest
    d9 write-skill               # optional: the project-inventory skill for Claude Code

From a clone: `make install` builds `d9` and copies it to `~/.local/bin`; `make skill` builds it
and runs `d9 write-skill`.

The folders that `d9 scan` looks in are built in, from `openspec/config.yaml`. The other
commands take any path.

## Use

    d9 id --all ~/es             # identify every project in ~/es
    d9 scan                      # list all projects with their identities
    d9 similar ~/es/buss-sjekk   # nearest projects by wording
    d9 sync ~/es/inventory.md    # copy the descriptions into the inventory
    d9 moves ~/es/inventory.md   # show what the move lists would do
    d9 id -D ~/es/bus            # let an agent write the description

`-n` makes `id`, `sync` and `moves` write nothing. `scan`, `similar` and `moves` without
`--apply` never write. `d9 help` lists all options.

Without a description the tool drafts one from the readme. Your own text is never
overwritten: use `id -f text.txt <folder>`, or edit the text at the top of the artifact and
run `id` again.

### Descriptions by an agent

    d9 id -d <folder>            # print the prompt and the commands, run nothing
    d9 id -D <folder>            # run the opencode command and store the text
    d9 id -D claude <folder>     # the same with claude, model opus

`-D` (`--describe-with`) runs exactly what `-d` prints. It refuses a project that already has a
description, also a drafted one; `--force` replaces it. With `-n` it only prints the command of
that tool. It gives up after 10 minutes.

    d9 id --all -D -n ~/es       # list the projects that would be described
    d9 id --all -D ~/es          # list them, ask once, then describe them

With `--all`, the tool runs once per project, 4 at a time, never with several projects in one
prompt. Each text is stored as soon as it arrives. Projects that have a description are left out,
so the same command continues after an interruption. Linked worktrees and submodules are always
left out, and so are folders of worktrees, also with `--force`, which here replaces only drafts.
An empty folder is never described, with or without `--all`. `--skip a,b` leaves out more, and
`--yes` drops the question. After 3 failures in a row no new runs start.

To use another model or tool, change a printed command: it pipes the answer into `d9 id -f -`,
which stores it.

The prompt tells the agent to ignore `doc-wip/`, any other work-in-progress documentation, `.meta/`, and
meta-project files such as `.github/` or linter rules.

The agent sends the files it reads to its provider. For a folder with private documents, write
the text yourself.

`-f` refuses a text under 10 words, so an error message is not stored as a description, and
remarks on one outside 150-250 words.

### The inventory by an agent

    d9 sync -d <inventory.md>          # print the commands, run nothing
    d9 sync -D <inventory.md>          # opencode refreshes the table and the priorities
    d9 sync -D claude <inventory.md>   # the same with claude
    d9 sync --brief <inventory.md>     # print the prompt that the agent gets

Plain `sync` copies the descriptions and runs no agent. `-D` starts one agent for the whole
inventory, since stars and priorities compare projects. The agent gets the scale of the skill and
facts that `d9` collects: descriptions, commit counts, the last commit, file counts, and the present
rows. It reads no files itself. It returns text; `d9` checks it and puts it in place.

- An inventory that has a table or priorities is refused; `--force` refreshes it. The old file is
  kept beside it as a backup. Without an inventory, `-D` makes one.
- An answer is refused when a folder has no row or two, when a row is malformed, or when the
  priorities would change the structure of the file.
- Rows in a `move to` list stay as they are. Rows below two blank lines are not in the list, and are
  refreshed. Rows of folders that are gone are dropped from the table.
- `-n` only prints the command. `-f <file>` stores an answer you already have; with `-n` it shows the
  result.

### The skill

`d9 write-skill` installs the `project-inventory` skill in `~/.claude/skills`, from inside the
binary. The skill has a version in its header. A different installed copy is backed up beside it
first; one with a newer version is only replaced with `--force`. `-n` shows what would happen.

### Moving

`moves --apply` asks once, then renames one folder at a time and stops at the first problem.
It never copies, deletes or overwrites a project. If a file inside is open, Windows refuses
the rename and nothing changes. The tool does not know who refers to a folder by path
(scripts, skills, installed apps, Python environments): check that first, and leave those
folders out with `--skip a,b`.

## What it writes

| File | Content |
|---|---|
| `<project>/.meta/designation.md` | the artifact: description, identity, older hashes, paths; an `inventory-identifier.md` there is read and renamed |
| `<project>/.git/info/exclude` | one line, so git does not show `.meta/` |
| `inventory.md` | the text between its own two marks; `moves --apply` also moves rows from `move to` to `moved to` |
| `inventory.md.hand-edit-<UTC time>.bak` | a copy, made before a hand edit between the marks is replaced; the last 5 |

### The artifact

`.meta/designation.md` starts with the project's name and its description. That text is the
only part to edit; `d9` writes the tables below it.

| Table | Columns |
|---|---|
| Identity | `identity` never changes; `description` is `written`, `extracted` (drafted from the docs) or `none`; `words`; `format` |
| Places | where the folder is and was, newest first; `since` is the day `d9` first saw it there, `-` when not recorded |
| Texts | the SHA-256 of the description, and of the 5 before it |
| Similarity | the SimHash code: `fresh`, or `no-signal` under 10 words; `semantic` is reserved |
| Copies | which text `inventory.md` has: `current`, or the first 12 characters of an older hash |
| Other | only when there are fields this version does not know |

Sections of your own after the tables are kept. The first format, a list of `###` fields, is
still read; the next `id`, `sync` or move that touches a project converts its file.

## Implementation

The artifact is the source of truth and `inventory.md` holds a copy. Every file is written
to a temporary file first and then renamed over the old one.

| File | Job |
|---|---|
| `cmd/d9` | the command; everything else is the package in the root |
| `main.go` | commands, options, output |
| `describe.go` | the prompt for a description and the commands around it |
| `refresh.go` | the table and priorities of the inventory: check an answer, put it in place |
| `brief.go` | the prompt for that, with facts about every folder |
| `describe_all.go` | the same for every project in a folder |
| `skill.go` | install the embedded skill |
| `artifact.go` | read, compute and write the artifact |
| `table.go` | write and read aligned tables, wrap text |
| `lexical.go` | normalisation, hashes, SimHash |
| `extract.go` | draft a description from the docs |
| `identify.go` | new, moved, copied or lost: which identity a folder gets |
| `inventory.go` | the `## Descriptions` section and the backups |
| `moves.go` | read the move lists, check, rename |
| `roots.go` | the known roots, embedded from `openspec/config.yaml` at build time |

### Algorithms in use

- **Identity: 48 random bits**, as `inv-` and 12 hex digits. It is assigned once and does not
  depend on the name, path or text, so all three can change.
- **Description hash: SHA-256** of the normalised text. It tells whether the text changed.
  Normalised means that every run of Unicode whitespace becomes one space.
- **Similarity: SimHash, 64 bits.**
  1. Split the text into lower-case words, drop about 70 common English ones, and keep each
     word once.
  2. Hash each word to 64 bits (the first 8 bytes of its SHA-256).
  3. Each word votes on each of the 64 bits: plus one for a 1, minus one for a 0.
  4. A bit of the result is 1 where the sum is positive.

  Texts that share many words get codes that differ in few bits (Hamming distance).
  `similar` prints the share of equal bits: 100% is the same set of words, and about 50% is
  chance. Under 10 words there is no code.
- **Moved or copied:** the folder at the last recorded path keeps the identity. If that path
  still holds it, the other folder is a copy and gets a new identity. If two folders share an
  identity and neither is at that path, the tool reports a conflict and writes nothing.
- **Lost artifact:** restored from the entry in `inventory.md`, which records the identity in
  a comment.
- **Draft:** the running text of the best document (readme first, to-do lists last), at most
  250 words. The next document is read only while there are fewer than 40 words.

### Considered, not used

| Alternative | For | Why not |
|---|---|---|
| Local embedding model (weights and ONNX inference in Go) | similar meaning | large files and a dependency; may be added later, `semantic_*` is reserved |
| Word-vector table, averaged over the text | similar meaning, smaller | still a data file to ship and choose |
| Hosted embedding API | similar meaning | sends private descriptions to a service |
| TF-IDF | similarity | needs statistics over all projects, so codes change when a project is added |
| SimHash with word pairs and common words | similarity | the first version; unrelated projects looked alike in the trial |
| Identity derived from name or purpose | identity | changes on a rename, and equal names collide |
| Unicode NFC | normalisation | not in Go's standard library |
| ASCII-only whitespace | normalisation | a no-break space would change the hash |
| Folder dates | moved or copied | Windows changes them on any write inside, and copies can keep them |
| Global index of projects | finding moved folders | a second source to keep in step; a look one level into the known roots is enough |
| Copy, verify, then delete | moves to another drive | deletes project files; such moves are refused |

### Limits

SimHash compares words, not meaning: the same idea in other words looks unrelated. In the
trial on about 60 projects, unrelated ones scored up to 68% and related ones did not stand
out, so read anything below about 75% as noise. It finds near-copies, not related projects.

Two spellings of an accented letter (composed and decomposed) give different hashes, since
NFC is left out.

## Tests

`make test` runs them, with a temporary folder as home. They cover moves with a locked file,
an interrupted move, and that no inventory row is ever lost.

## Design

`openspec/changes/` holds the four proposals.
`openspec/changes/local-identity-artifact/decisions.md` lists what a model decided.
