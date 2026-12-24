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
	"time"
)

const (
	artifactRel    = ".meta/designation.md"
	oldArtifactRel = ".meta/inventory-identifier.md" // name until 2026-12-22, renamed on the next save
	maxAliases     = 5
)

const (
	formatName    = "designation v2"
	textWidth     = 88
	shortHash     = 12 // how much of an older text's hash the other tables show
	semanticState = "deferred"
)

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
	since       []string // per place, the day d9 first saw the project there; may be ""
	model       string
	code        string
	status      string
	syncSha     string  // the text last copied to inventory.md; the start of the hash is enough
	extra       []field // fields this version does not know; written back as they were
	tail        string  // sections this version does not know, as they were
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
		a.model, a.code, a.status = "", "", "no-signal"
		return
	}
	a.model, a.code, a.status = lexicalModel, code, "fresh"
}

// sameText compares a full hash with a stored one, which may be shortened.
func sameText(sha, stored string) bool {
	return stored != "" && strings.HasPrefix(sha, stored)
}

func (a *artifact) syncStale() bool { return a.sha != "" && !sameText(a.sha, a.syncSha) }

var today = func() string { return time.Now().Format(time.DateOnly) }

// startAt forgets the older places; arriveAt adds one.
func (a *artifact) startAt(path string) { a.history, a.since = []string{path}, []string{today()} }

func (a *artifact) arriveAt(path string) {
	a.since = append(a.dates(), today())
	a.history = append(a.history, path)
}

// dates is since with one entry per place, also when a file had fewer.
func (a *artifact) dates() []string {
	return append(slices.Clone(a.since), make([]string, max(0, len(a.history)-len(a.since)))...)
}

func ago(i int) string {
	if i == 0 {
		return "current"
	}
	return fmt.Sprintf("%d ago", i)
}

func (a *artifact) render() string {
	var b strings.Builder
	b.WriteString("# " + a.name + "\n")
	if a.description != "" {
		b.WriteString("\n" + wrap(a.description, textWidth) + "\n")
	}
	put := func(title string, t table) {
		b.WriteString("\n## " + title + "\n\n" + t.render())
	}

	t := table{head: []string{"identity", "name", "description", "words", "format"}}
	t.add(a.identity, a.name, a.source, fmt.Sprint(len(strings.Fields(a.description))), formatName)
	put("Identity", t)

	t = table{head: []string{"place", "since", "path"}}
	dates := a.dates()
	for i := range a.history { // newest first
		k := len(a.history) - 1 - i
		t.add(ago(i), dates[k], a.history[k])
	}
	put("Places", t)

	t = table{head: []string{"text", "sha256"}}
	t.add(ago(0), a.sha)
	for i, sha := range a.aliases {
		t.add(ago(i+1), sha)
	}
	put("Texts", t)

	t = table{head: []string{"kind", "model", "status", "code"}}
	t.add("lexical", a.model, a.status, a.code)
	t.add("semantic", "", semanticState, "")
	put("Similarity", t)

	t = table{head: []string{"copied to", "text", "state"}}
	switch {
	case a.syncSha == "":
		t.add("inventory.md", "", "not copied")
	case sameText(a.sha, a.syncSha):
		t.add("inventory.md", ago(0), "up to date")
	default:
		t.add("inventory.md", a.syncSha[:min(shortHash, len(a.syncSha))], "behind")
	}
	put("Copies", t)

	if len(a.extra) > 0 {
		t = table{head: []string{"field", "value"}}
		for _, f := range a.extra {
			t.add(f.name, f.body)
		}
		put("Other", t)
	}
	if a.tail != "" {
		b.WriteString("\n" + a.tail + "\n")
	}
	return b.String()
}

func parseArtifact(text string) (*artifact, error) {
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	parse := parseV2
	if title, _, _ := strings.Cut(text, "\n"); title == "# Designation v1" || title == "# Inventory identifier v1" {
		parse = parseV1
	}
	a, err := parse(text)
	if err != nil {
		return nil, err
	}
	if !identityRe.MatchString(a.identity) {
		return nil, fmt.Errorf("bad identity %q", a.identity)
	}
	a.description = normalise(a.description)
	return a, nil
}

func parseV2(text string) (*artifact, error) {
	// The last one: a heading in the description comes before it.
	const first = "\n## Identity\n"
	at := strings.LastIndex(text, first)
	if at < 0 {
		return nil, errors.New("no ## Identity section")
	}
	description := text[:at]
	if strings.HasPrefix(description, "# ") {
		_, description, _ = strings.Cut(description, "\n")
	}
	a := &artifact{description: strings.TrimSpace(description)}
	copied := ""
	var tail []string
	for _, part := range strings.Split(text[at:], "\n## ")[1:] {
		title, body, _ := strings.Cut(part, "\n")
		rows := readTable(body)
		switch strings.TrimSpace(title) {
		case "Identity":
			if len(rows) != 1 {
				return nil, errors.New("the Identity table needs one row")
			}
			if f := rows[0]["format"]; f != formatName {
				return nil, fmt.Errorf("format %q, this d9 knows %q", f, formatName)
			}
			a.identity, a.name, a.source = rows[0]["identity"], rows[0]["name"], rows[0]["description"]
		case "Places":
			for _, r := range slices.Backward(rows) {
				if r["path"] != "" {
					a.history, a.since = append(a.history, r["path"]), append(a.since, r["since"])
				}
			}
		case "Texts":
			for _, r := range rows {
				if r["text"] == ago(0) {
					a.sha = r["sha256"]
				} else if r["sha256"] != "" {
					a.aliases = append(a.aliases, r["sha256"])
				}
			}
		case "Similarity":
			for _, r := range rows {
				if r["kind"] == "lexical" {
					a.model, a.status, a.code = r["model"], r["status"], r["code"]
				}
			}
		case "Copies":
			for _, r := range rows {
				if r["copied to"] == "inventory.md" {
					copied = r["text"]
				}
			}
		case "Other":
			for _, r := range rows {
				a.extra = append(a.extra, field{r["field"], r["value"]})
			}
		default:
			tail = append(tail, "## "+strings.TrimSpace(part))
		}
	}
	if a.syncSha = copied; copied == ago(0) {
		a.syncSha = a.sha
	}
	a.tail = strings.Join(tail, "\n\n")
	return a, nil
}

// parseV1 reads the format used until 2026-12-22; the next save writes v2.
func parseV1(text string) (*artifact, error) {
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
		case "lexical_code":
			a.code = body
		case "lexical_status":
			a.status = body
		case "sync_last_description_sha":
			a.syncSha = body
		case "sync_stale", "lexical_input_sha256", "lexical_id": // derived
		default:
			a.extra = append(a.extra, field{name, body})
		}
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
