package designation

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type options struct {
	dryRun      bool
	verbose     bool
	force       bool
	refresh     bool   // draft an extracted description again
	description string // a written description, replaces the stored one
}

type result struct {
	label  string // what happened, one token
	note   string
	a      *artifact
	read   []string
	folder string
}

var errConflict = errors.New("conflict")

// identify creates or updates the artifact of one folder. With create false, a folder
// without an artifact is left alone.
func identify(folder string, ix index, opt options, create bool) (result, error) {
	res := result{folder: folder}
	if !isDir(folder) {
		return res, fmt.Errorf("%s is not a folder", folder)
	}
	if isWorktree(folder) && !opt.force {
		res.label, res.note = "worktree", "skipped, --force overrides"
		return res, nil
	}
	a, err := loadArtifact(folder)
	if err != nil {
		return res, err
	}
	here := short(folder)
	switch {
	case a == nil && !create:
		res.label = "no-id"
		return res, nil
	case a == nil:
		if a = recoverArtifact(folder, ix); a != nil {
			res.label = "restored"
			break
		}
		res.label = "new"
		a = &artifact{identity: mint(ix), history: []string{here}}
	default:
		label, note, err := settlePath(a, folder, ix)
		if err != nil {
			return res, err
		}
		res.label, res.note = label, note
	}
	a.name = filepath.Base(folder)

	before := a.sha
	switch {
	case opt.description != "":
		a.description, a.source = opt.description, "written"
	case normalise(a.description) == "" || (opt.refresh && a.source == "extracted"):
		if text, read := extract(folder); text != "" {
			a.description, a.source, res.read = text, "extracted", read
		}
	case before != "" && descriptionHash(a.description) != before:
		a.source = "written" // edited by hand in the artifact
	}
	a.refresh()
	if res.label == "" && before != a.sha {
		res.label = "reworded"
	}
	res.a = a
	if !opt.dryRun {
		if create {
			if err := excludeFromGit(folder); err != nil {
				return res, err
			}
		}
		changed, err := saveArtifact(folder, a)
		if err != nil {
			return res, err
		}
		if res.label == "" && changed {
			res.label = "updated"
		}
	}
	if res.label == "" {
		res.label = "same"
	}
	if !contains(ix[a.identity], folder) {
		ix[a.identity] = append(ix[a.identity], folder)
	}
	return res, nil
}

func contains(paths []string, p string) bool {
	for _, q := range paths {
		if samePath(p, q) {
			return true
		}
	}
	return false
}

func mint(ix index) string {
	for {
		if id := newIdentity(); len(ix[id]) == 0 {
			return id
		}
	}
}

// settlePath decides whether a folder that is not where its artifact last saw it was moved
// or copied. The folder at the last recorded path keeps the identity.
func settlePath(a *artifact, folder string, ix index) (label, note string, err error) {
	here := short(folder)
	if len(a.history) == 0 {
		a.history = []string{here}
		return "", "", nil
	}
	last := a.history[len(a.history)-1]
	if samePath(last, folder) {
		return "", "", nil
	}
	if other, _ := loadArtifact(expand(last)); other != nil && other.identity == a.identity {
		a.identity, a.history = mint(ix), []string{here}
		a.aliases, a.syncSha = nil, ""
		return "copy", "of " + last + ", new identity", nil
	}
	for _, p := range ix[a.identity] {
		if !samePath(p, folder) {
			return "", "", fmt.Errorf("%w: %s and %s share %s and neither is at %s",
				errConflict, here, short(p), a.identity, last)
		}
	}
	a.history = append(a.history, here)
	return "moved", "from " + last, nil
}

// recoverArtifact rebuilds a lost artifact from the copy in the inventory next to the
// folder, unless that identity lives on in another folder.
func recoverArtifact(folder string, ix index) *artifact {
	inv, err := readInventory(filepath.Join(filepath.Dir(folder), "inventory.md"))
	if err != nil {
		return nil
	}
	for _, e := range inv.entries {
		if e.name == filepath.Base(folder) && samePath(e.path, folder) && len(ix[e.identity]) == 0 {
			sha := descriptionHash(e.body)
			return &artifact{description: e.body, source: "written", sha: sha, syncSha: sha,
				identity: e.identity, history: []string{short(folder)}}
		}
	}
	return nil
}

// excludeFromGit keeps .meta/ out of git status through .git/info/exclude, which is local
// to the clone, so no tracked file changes.
func excludeFromGit(folder string) error {
	if !isDir(filepath.Join(folder, ".git")) {
		return nil
	}
	path := filepath.Join(folder, ".git", "info", "exclude")
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if t := strings.TrimSpace(line); t == ".meta/" || t == "/.meta/" {
			return nil
		}
	}
	text := string(raw)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeAtomic(path, text+"/.meta/\n")
}
