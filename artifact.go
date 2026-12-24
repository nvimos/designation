package designation

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	artifactRel    = ".meta/designation.md"
	oldArtifactRel = ".meta/inventory-identifier.md" // name until 2026-12-22, renamed on the next save
	maxAliases     = 5
)

const artifactHeader = `# Designation v1

Schema (v1), normalization_version 1:
- description — canonical 150–250 word text; the single input to every identifier
- description_source — written (by a person or agent), extracted (from the docs) or none
- description_sha256 — hash of the normalised description; changes when the text changes
- identity — stable anchor; survives rewords, moves and code upgrades
- aliases — prior description hashes, newest first, cap 5
- name / path_history — folder name and the places it has lived, oldest first
- lexical_* — SimHash-64 similarity code of the wording, its input, state and own ID
- semantic_* — reserved for a true local embedding; deferred until a model is pinned
- sync_* — the description hash last copied to inventory.md, and whether it is behind
`

var identityRe = regexp.MustCompile(`^inv-[0-9a-f]{12}$`)

type field struct{ name, body string }

type artifact struct {
	description string
	source      string
	sha         string
	identity    string
	aliases     []string
	name        string
	history     []string
	model       string
	inputSha    string
	code        string
	lexicalID   string
	status      string
	syncSha     string
	extra       []field // fields this version does not know; written back as they were
}

func newIdentity() string {
	var b [6]byte
	rand.Read(b[:]) // never fails since Go 1.24
	return "inv-" + hex.EncodeToString(b[:])
}

// refresh recomputes everything that follows from the description.
func (a *artifact) refresh() {
	a.description = normalise(a.description)
	sha := descriptionHash(a.description)
	if a.sha != "" && a.sha != sha {
		a.aliases = append([]string{a.sha}, a.aliases...)
	}
	seen := map[string]bool{sha: true}
	a.aliases = slices.DeleteFunc(a.aliases, func(s string) bool {
		drop := seen[s]
		seen[s] = true
		return drop
	})
	if len(a.aliases) > maxAliases {
		a.aliases = a.aliases[:maxAliases]
	}
	a.sha = sha
	if a.description == "" {
		a.source = "none"
	}
	code, ok := simhash(a.description)
	if !ok {
		a.model, a.inputSha, a.code, a.lexicalID, a.status = "", "", "", "", "no-signal"
		return
	}
	a.model, a.inputSha, a.code, a.status = lexicalModel, sha, code, "fresh"
	a.lexicalID = hashHex(lexicalModel + "\n" + sha)
}

func (a *artifact) syncStale() bool { return a.syncSha != a.sha }

func (a *artifact) render() string {
	var b strings.Builder
	b.WriteString(artifactHeader)
	b.WriteString("\n## Description\n\n")
	if a.description != "" {
		b.WriteString(a.description + "\n\n")
	}
	b.WriteString("## Data\n")
	put := func(name, body string) {
		b.WriteString("\n### " + name + "\n")
		if body != "" {
			b.WriteString("\n" + body + "\n")
		}
	}
	put("description_source", a.source)
	put("description_sha256", a.sha)
	put("identity", a.identity)
	put("aliases", strings.Join(a.aliases, "\n"))
	put("name", a.name)
	put("path_history", strings.Join(a.history, "\n"))
	put("lexical_model", a.model)
	put("lexical_input_sha256", a.inputSha)
	put("lexical_code", a.code)
	put("lexical_id", a.lexicalID)
	put("lexical_status", a.status)
	put("sync_last_description_sha", a.syncSha)
	put("sync_stale", fmt.Sprint(a.syncStale()))
	for _, f := range a.extra {
		put(f.name, f.body)
	}
	return b.String()
}

func parseArtifact(text string) (*artifact, error) {
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	const descHead, dataHead = "\n## Description\n", "\n## Data\n"
	d := strings.Index(text, descHead)
	if d < 0 {
		return nil, errors.New("no ## Description section")
	}
	rest := text[d+len(descHead)-1:]
	e := strings.LastIndex(rest, dataHead)
	if e < 0 {
		return nil, errors.New("no ## Data section")
	}
	a := &artifact{description: strings.TrimSpace(rest[:e])}
	for _, part := range strings.Split(rest[e+len(dataHead)-1:], "\n### ")[1:] {
		name, body, _ := strings.Cut(part, "\n")
		name, body = strings.TrimSpace(name), strings.TrimSpace(body)
		switch name {
		case "description_source":
			a.source = body
		case "description_sha256":
			a.sha = body
		case "identity":
			a.identity = body
		case "aliases":
			a.aliases = strings.Fields(body)
		case "name":
			a.name = body
		case "path_history":
			for _, p := range strings.Split(body, "\n") {
				if p = strings.TrimSpace(p); p != "" {
					a.history = append(a.history, p)
				}
			}
		case "lexical_model":
			a.model = body
		case "lexical_input_sha256":
			a.inputSha = body
		case "lexical_code":
			a.code = body
		case "lexical_id":
			a.lexicalID = body
		case "lexical_status":
			a.status = body
		case "sync_last_description_sha":
			a.syncSha = body
		case "sync_stale": // derived
		default:
			a.extra = append(a.extra, field{name, body})
		}
	}
	if !identityRe.MatchString(a.identity) {
		return nil, fmt.Errorf("bad identity %q", a.identity)
	}
	return a, nil
}

// loadArtifact returns nil, nil when the folder has none.
func loadArtifact(folder string) (*artifact, error) {
	path := filepath.Join(folder, artifactRel)
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		path = filepath.Join(folder, oldArtifactRel)
		raw, err = os.ReadFile(path)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a, err := parseArtifact(string(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return a, nil
}

// saveArtifact writes only when the content differs, and reports whether it did.
func saveArtifact(folder string, a *artifact) (bool, error) {
	path := filepath.Join(folder, artifactRel)
	text := a.render()
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		err := os.Rename(filepath.Join(folder, oldArtifactRel), path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
	}
	if old, err := os.ReadFile(path); err == nil && string(old) == text {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	return true, writeAtomic(path, text)
}

func writeAtomic(path, text string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // our own temp file; gone already after the rename
	_, err = tmp.WriteString(text)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
