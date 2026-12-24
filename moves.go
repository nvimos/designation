package designation

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	headingRe = regexp.MustCompile(`^(#{2,6})\s+(.*?)\s*$`)
	moveToRe  = regexp.MustCompile(`(?i)^move to\s+(~/\S+|[a-zA-Z]:[\\/]\S+)$`)
	moveAnyRe = regexp.MustCompile(`(?i)^move\b`)
)

type move struct {
	name   string
	target string // the folder to move into, as written
	line   string // the whole row, without its line ending
	from   string
	to     string
	block  string // why it cannot move, one token; empty when it can
	note   string
	resume bool // renamed by an earlier run that could not finish its bookkeeping
}

// parseMoves reads the rows under "move to <folder>" headings of any level.
func parseMoves(inv *inventory) []move {
	var out []move
	target, inMoves, blanks, ended := "", false, 0, false
	text := inv.raw
	if i := strings.Index(text, beginMark); i >= 0 {
		text = text[:i] + inv.after
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if h := headingRe.FindStringSubmatch(line); h != nil {
			target, inMoves, blanks = "", moveAnyRe.MatchString(h[2]), 0
			ended = false
			if m := moveToRe.FindStringSubmatch(h[2]); m != nil {
				target = m[1]
			}
			continue
		}
		// Two blank lines end a list: rows after them are shown, but never moved.
		if strings.TrimSpace(line) != "" {
			blanks = 0
		} else if blanks++; blanks == 2 {
			ended = true
		}
		if !inMoves || !strings.HasPrefix(line, "    ") {
			continue
		}
		name, _, _ := strings.Cut(line, "·")
		if name = strings.TrimSpace(name); name != "" {
			m := move{name: name, target: target, line: line}
			if ended {
				m.block, m.note = "not-queued", "below two blank lines, so not part of the list"
			}
			out = append(out, m)
		}
	}
	return out
}

// check fills in the paths and finds what stands in the way.
func (m *move) check(dir string, ix index) {
	if m.block != "" {
		return
	}
	m.resume = false
	m.from = filepath.Join(dir, m.name)
	if m.target == "" || m.name != filepath.Base(m.from) || strings.ContainsAny(m.name, `/\`) {
		m.block, m.note = "unsupported", "only \"move to <folder>\" with a plain name"
		return
	}
	m.to = filepath.Join(expand(m.target), m.name)
	_, targetErr := os.Lstat(m.to)
	_, fromErr := os.Lstat(m.from)
	archive := expand("~/as")
	switch {
	case samePath(filepath.Dir(m.to), archive) || strings.HasPrefix(strings.ToLower(m.to), strings.ToLower(archive+string(filepath.Separator))):
		m.block, m.note = "archive", "use the move-to-archive-space skill"
	case errors.Is(fromErr, os.ErrNotExist) && arrived(m.from, m.to):
		m.resume = true
	case !isDir(m.from):
		m.block, m.note = "missing", "no such folder"
	case samePath(m.from, m.to):
		m.block, m.note = "in-place", "already there"
	case targetErr == nil:
		m.block, m.note = "exists", short(m.to)+" is taken"
	case !errors.Is(targetErr, os.ErrNotExist):
		m.block, m.note = "error", targetErr.Error()
	case !strings.EqualFold(filepath.VolumeName(m.from), filepath.VolumeName(m.to)):
		m.block, m.note = "other-drive", "only moves on one drive"
	case isWorktree(m.from):
		m.block, m.note = "worktree", "git links would break"
	case hasLinkedWorktrees(m.from):
		m.block, m.note = "worktrees", "linked worktrees would break"
	default:
		if a, err := loadArtifact(m.from); err != nil {
			m.block, m.note = "error", err.Error()
		} else if a == nil {
			m.block, m.note = "no-id", "run id first"
		} else {
			for _, p := range ix[a.identity] {
				if !samePath(p, m.from) {
					m.block, m.note = "shared-id", "run id on "+short(p)+" first"
				}
			}
		}
	}
}

// arrived is true when the folder at to is the one that was at from.
func arrived(from, to string) bool {
	a, err := loadArtifact(to)
	if err != nil || a == nil || !isDir(to) {
		return false
	}
	return contains(a.history[max(0, len(a.history)-2):], from)
}

// hasLinkedWorktrees is true for a repository that has linked worktrees and for a folder
// that holds some: git stores full paths on both sides.
func hasLinkedWorktrees(folder string) bool {
	if entries, _ := os.ReadDir(filepath.Join(folder, ".git", "worktrees")); len(entries) > 0 {
		return true
	}
	for _, p := range projects(folder) {
		if isWorktree(p) {
			return true
		}
	}
	return false
}

func planMoves(path string) (*inventory, []move, error) {
	inv, err := readInventory(path)
	if err != nil {
		return nil, nil, err
	}
	moves := parseMoves(inv)
	roots := []string{filepath.Dir(path)}
	for _, m := range moves {
		if m.target != "" {
			roots = append(roots, expand(m.target))
		}
	}
	ix := buildIndex(roots...)
	for i := range moves {
		moves[i].check(filepath.Dir(path), ix)
	}
	return inv, moves, nil
}

// runMove renames one folder and records it. A rename either happens whole or not at all;
// with a file open inside, Windows refuses it. There is no copy or delete fallback.
func runMove(path string, m move) error {
	m.block, m.note = "", ""
	if m.check(filepath.Dir(path), buildIndex(filepath.Dir(path), expand(m.target))); m.block != "" {
		return fmt.Errorf("%s: %s", m.name, m.note)
	}
	if !m.resume {
		if err := os.MkdirAll(filepath.Dir(m.to), 0o755); err != nil {
			return err
		}
		if err := os.Rename(m.from, m.to); err != nil {
			return fmt.Errorf("%s was not moved: %w", m.name, err)
		}
	}
	// From here the folder is safe at m.to. If the bookkeeping below fails, the next run
	// finds the folder there and finishes it.
	if _, err := identify(m.to, buildIndex(filepath.Dir(path), filepath.Dir(m.to)), options{}, false); err != nil {
		return fmt.Errorf("%s moved, artifact not updated: %w", m.name, err)
	}
	inv, err := readInventory(path)
	if err != nil {
		return fmt.Errorf("%s moved, inventory not updated: %w", m.name, err)
	}
	text, ok := markMoved(inv.raw, m, inv.eol)
	if !ok {
		return fmt.Errorf("%s moved, but its row is no longer in the list", m.name)
	}
	if err := writeInventory(inv, text); err != nil {
		return fmt.Errorf("%s moved, inventory not updated: %w", m.name, err)
	}
	return nil
}

// markMoved takes the row out of its "move to" list and puts it, unchanged, under "moved to"
// just above. The row holds a rating that exists nowhere else, so it is never dropped.
func markMoved(text string, m move, eol string) (string, bool) {
	lines := strings.SplitAfter(text, "\n")
	bare := func(i int) string { return strings.TrimRight(lines[i], "\r\n") }
	head, row := -1, -1
	for i := range lines {
		if h := headingRe.FindStringSubmatch(bare(i)); h != nil {
			head = -1
			if t := moveToRe.FindStringSubmatch(h[2]); t != nil && t[1] == m.target {
				head = i
			}
		} else if head >= 0 && bare(i) == m.line {
			row = i
			break
		}
	}
	if row < 0 {
		return text, false
	}
	end := row + 1
	for end < len(lines) && headingRe.FindString(bare(end)) == "" && !strings.HasPrefix(bare(end), "<!--") {
		end++
	}
	level := headingRe.FindStringSubmatch(bare(head))[1]
	movedHead := level + " moved to " + m.target
	rowText := m.line + eol

	rest := row + 1
	if rest < end && strings.TrimSpace(bare(row-1)) == "" && strings.TrimSpace(bare(rest)) == "" {
		rest++ // or the gap it leaves would read as the end of the list
	}
	queue := append(append([]string{}, lines[head:row]...), lines[rest:end]...)
	if strings.TrimSpace(strings.Join(queue[1:], "")) == "" {
		queue = nil
	}
	before := append([]string{}, lines[:head]...)
	at := -1
	for i := range before {
		if strings.TrimRight(before[i], "\r\n") == movedHead {
			at = i + 1
		} else if at >= 0 && at == i && (strings.TrimSpace(before[i]) == "" && i+1 < len(before) && strings.HasPrefix(before[i+1], "    ") || strings.HasPrefix(before[i], "    ")) {
			at = i + 1
		}
	}
	if at >= 0 {
		before = append(before[:at], append([]string{rowText}, before[at:]...)...)
	} else {
		before = append(before, movedHead+eol, eol, rowText, eol)
	}
	return strings.Join(before, "") + strings.Join(queue, "") + strings.Join(lines[end:], ""), true
}
