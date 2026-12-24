package designation

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	beginMark   = "<!-- designation:begin - generated from .meta/designation.md, edit there -->"
	endMark     = "<!-- designation:end -->"
	outerEnd    = "<!-- project-inventory:end -->"
	keepBackups = 5

	// The marks until 2026-12-22; the next sync replaces them.
	oldBeginMark = "<!-- inventory-identifier:begin - generated from .meta/inventory-identifier.md, edit there -->"
	oldEndMark   = "<!-- inventory-identifier:end -->"
)

var entryRe = regexp.MustCompile(`(?m)^### (.+?) <!-- (inv-[0-9a-f]{12}) (.+?) -->$`)

type entry struct{ name, identity, path, body string }

// inventory is an inventory.md split around the generated section. Everything outside the
// section is the user's and is written back byte for byte.
type inventory struct {
	path          string
	raw           string
	before, after string
	section       string // LF line endings, without the marks; empty when there is none yet
	entries       []entry
	eol           string
}

func readInventory(path string) (*inventory, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	inv := &inventory{path: path, raw: string(raw), eol: "\n"}
	if strings.Contains(inv.raw, "\r\n") {
		inv.eol = "\r\n"
	}
	begin, end := beginMark, endMark
	if strings.Contains(inv.raw, oldBeginMark) || strings.Contains(inv.raw, oldEndMark) {
		if strings.Contains(inv.raw, beginMark) || strings.Contains(inv.raw, endMark) {
			return nil, fmt.Errorf("%s: has both designation and inventory-identifier marks", path)
		}
		begin, end = oldBeginMark, oldEndMark
	}
	b, e := strings.Index(inv.raw, begin), strings.Index(inv.raw, end)
	switch {
	case b >= 0 && e > b:
		inv.before, inv.after = inv.raw[:b], inv.raw[e+len(end):]
		inv.section = strings.ReplaceAll(inv.raw[b+len(begin):e], "\r\n", "\n")
		inv.entries = parseEntries(inv.section)
		return inv, nil
	case b >= 0 || e >= 0:
		return nil, fmt.Errorf("%s: only one of the two designation marks is there", path)
	case regexp.MustCompile(`(?m)^## Descriptions\s*$`).MatchString(inv.raw):
		return nil, fmt.Errorf("%s: has its own ## Descriptions section, rename it first", path)
	}
	// First sync: the section goes last, inside the outer mark when there is one.
	at := strings.LastIndex(inv.raw, outerEnd)
	if at < 0 {
		at = len(inv.raw)
	}
	inv.before, inv.after = inv.raw[:at], inv.raw[at:]
	if inv.before != "" && !strings.HasSuffix(inv.before, "\n") {
		inv.before += inv.eol
	}
	inv.before += inv.eol
	inv.after = inv.eol + inv.after
	return inv, nil
}

func parseEntries(section string) []entry {
	var out []entry
	heads := entryRe.FindAllStringSubmatchIndex(section, -1)
	for i, h := range heads {
		end := len(section)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		out = append(out, entry{
			name:     section[h[2]:h[3]],
			identity: section[h[4]:h[5]],
			path:     section[h[6]:h[7]],
			body:     strings.TrimSpace(section[h[1]:end]),
		})
	}
	return out
}

func renderEntries(entries []entry) string {
	var b strings.Builder
	b.WriteString("\n## Descriptions\n")
	for _, e := range entries {
		fmt.Fprintf(&b, "\n### %s <!-- %s %s -->\n", e.name, e.identity, e.path)
		if e.body != "" {
			b.WriteString("\n" + e.body + "\n")
		}
	}
	b.WriteString("\n")
	return b.String()
}

// syncInventory copies the descriptions of all identified projects into inventory.md.
func syncInventory(path string, opt options, report func(label, what, note string)) error {
	dir := filepath.Dir(path)
	inv, err := readInventory(path)
	if err != nil {
		return err
	}
	ix := buildIndex(dir)

	type source struct {
		folder string
		a      *artifact
	}
	sources := map[string]source{}
	failed := false
	take := func(folder string) {
		res, err := identify(folder, ix, opt, false)
		if err != nil {
			report("error", filepath.Base(folder), err.Error())
			failed = true
			return
		}
		if res.label != "same" && res.label != "no-id" && res.label != "updated" {
			report(res.label, filepath.Base(folder), res.note)
		}
		if res.a != nil {
			sources[res.a.identity] = source{folder, res.a}
		}
	}
	for _, p := range projects(dir) {
		take(p)
	}
	// Projects this inventory already lists that now live under another root.
	for _, e := range inv.entries {
		if _, ok := sources[e.identity]; !ok {
			for _, p := range ix[e.identity] {
				if !samePath(filepath.Dir(p), dir) {
					take(p)
				}
			}
		}
	}

	handEdited := inv.section != "" && renderEntries(inv.entries) != inv.section
	var next []entry
	for _, s := range sources {
		if normalise(s.a.description) == "" {
			continue // nothing to copy
		}
		next = append(next, entry{s.a.name, s.a.identity, short(s.folder), s.a.description})
	}
	for _, e := range inv.entries {
		sha := descriptionHash(e.body)
		if s, ok := sources[e.identity]; ok {
			knownText := sha == s.a.sha || sameText(sha, s.a.syncSha)
			knownHead := slices.ContainsFunc(s.a.history, func(p string) bool {
				return p == e.path && filepath.Base(p) == e.name
			})
			if !knownText || !knownHead || e.body != normalise(e.body) {
				handEdited = true
			}
			continue
		}
		// The artifact was lost and made anew: same name and same (or older) text.
		replaced := false
		for _, s := range sources {
			if s.a.name == e.name && sha != "" && (s.a.sha == sha || slices.Contains(s.a.aliases, sha)) {
				replaced = true
			}
		}
		if !replaced {
			report("missing", e.name, "kept, last at "+e.path)
			next = append(next, e)
		}
	}
	slices.SortFunc(next, func(x, y entry) int {
		if c := strings.Compare(strings.ToLower(x.name), strings.ToLower(y.name)); c != 0 {
			return c
		}
		return strings.Compare(x.identity, y.identity)
	})

	section := strings.ReplaceAll(renderEntries(next), "\n", inv.eol)
	text := inv.before + beginMark + section + endMark + inv.after
	if len(next) == 0 && len(inv.entries) == 0 {
		text = inv.raw
	}
	if text != inv.raw {
		if handEdited {
			name, err := backup(inv, opt.dryRun)
			if err != nil {
				return err
			}
			report("backup", name, "descriptions were edited by hand")
		}
		if !opt.dryRun {
			if err := writeInventory(inv, text); err != nil {
				return err
			}
		}
		report("synced", short(path), fmt.Sprintf("%d descriptions", len(next)))
	}
	if !opt.dryRun {
		for _, s := range sources {
			if s.a.syncStale() {
				s.a.syncSha = s.a.sha
				if _, err := saveArtifact(s.folder, s.a); err != nil {
					return err
				}
			}
		}
	}
	if failed {
		return errors.New("some projects were not synced")
	}
	return nil
}

// writeInventory refuses to write over a file that changed since it was read.
func writeInventory(inv *inventory, text string) error {
	now, err := os.ReadFile(inv.path)
	if err != nil {
		return err
	}
	if string(now) != inv.raw {
		return fmt.Errorf("%s changed while the tool ran, run it again", inv.path)
	}
	if err := writeAtomic(inv.path, text); err != nil {
		return err
	}
	inv.raw = text
	return nil
}

var backupRe = regexp.MustCompile(`\.hand-edit-\d{8}T\d{6}\.\d{3}Z\.bak$`)

// backup copies the inventory aside and drops all but the newest of its own backups.
func backup(inv *inventory, dryRun bool) (string, error) {
	stamp := time.Now().UTC().Format("20060102T150405.000Z")
	path := inv.path + ".hand-edit-" + stamp + ".bak"
	if dryRun {
		return filepath.Base(path), nil
	}
	if err := writeAtomic(path, inv.raw); err != nil {
		return "", err
	}
	old, _ := filepath.Glob(inv.path + ".hand-edit-*.bak")
	old = slices.DeleteFunc(old, func(p string) bool { return !backupRe.MatchString(p) })
	slices.Sort(old)
	for len(old) > keepBackups {
		if err := os.Remove(old[0]); err != nil {
			return "", err
		}
		old = old[1:]
	}
	return filepath.Base(path), nil
}
