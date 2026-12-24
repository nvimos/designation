package designation

import (
	_ "embed"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// The known roots live in one place; changing them needs a rebuild.
//
//go:embed openspec/config.yaml
var configYAML string

var rootRe = regexp.MustCompile(`~/[A-Za-z0-9._/-]+`)

func knownRoots() []string {
	var roots []string
	for _, line := range strings.Split(configYAML, "\n") {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "- ~/") {
			for _, r := range rootRe.FindAllString(t, -1) {
				roots = append(roots, expand(r))
			}
		}
	}
	return roots
}

func home() string {
	h, _ := os.UserHomeDir()
	return h
}

// expand turns ~/x into a full path, short does the reverse with forward slashes.
func expand(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		p = filepath.Join(home(), p[1:])
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return filepath.Clean(p)
}

func short(p string) string {
	if rel, err := filepath.Rel(home(), p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "~/" + filepath.ToSlash(rel)
	}
	return filepath.ToSlash(p)
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(expand(a), expand(b))
	}
	return expand(a) == expand(b)
}

// projects lists the project folders one level below root. Junctions and symlinks are not
// directories to ReadDir, so they fall out here.
func projects(root string) []string {
	entries, _ := os.ReadDir(root)
	var out []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") &&
			!slices.Contains([]string{"node_modules", "venv", "dist", "build"}, e.Name()) {
			out = append(out, filepath.Join(root, e.Name()))
		}
	}
	return out
}

// isWorktree is true for linked worktrees and submodules: both have a .git file.
func isWorktree(folder string) bool {
	fi, err := os.Lstat(filepath.Join(folder, ".git"))
	return err == nil && fi.Mode().IsRegular()
}

func isDir(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && fi.IsDir()
}

// index maps each identity to the folders that carry it.
type index map[string][]string

func buildIndex(roots ...string) index {
	ix := index{}
	seen := map[string]bool{}
	for _, root := range append(knownRoots(), roots...) {
		for _, p := range projects(root) {
			key := strings.ToLower(p)
			if seen[key] {
				continue
			}
			seen[key] = true
			if a, _ := loadArtifact(p); a != nil {
				ix[a.identity] = append(ix[a.identity], p)
			}
		}
	}
	return ix
}

// indexAround also covers the folders that these projects are in.
func indexAround(folders []string) index {
	var roots []string
	for _, f := range folders {
		roots = append(roots, filepath.Dir(f))
	}
	slices.Sort(roots)
	return buildIndex(slices.Compact(roots)...)
}

// isEmpty is true when a folder has no file outside .meta and .git, so there is nothing to
// describe. What cannot be read counts as a file.
func isEmpty(folder string) bool {
	empty := true
	filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		if err == nil && filepath.Dir(path) == folder && (d.Name() == ".meta" || d.Name() == ".git") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if err != nil || !d.IsDir() {
			empty = false
			return fs.SkipAll
		}
		return nil
	})
	return empty
}

// holdsWorktrees is true for a folder that is no repository itself and whose subfolders are
// mostly linked worktrees. An agent would describe the project they belong to.
func holdsWorktrees(folder string) bool {
	if _, err := os.Lstat(filepath.Join(folder, ".git")); err == nil {
		return false
	}
	all := projects(folder)
	linked := 0
	for _, p := range all {
		if isWorktree(p) {
			linked++
		}
	}
	return linked*2 > len(all)
}
