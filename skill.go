package designation

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The project-inventory skill. Raise its version with every change; a test checks that.
//
//go:embed skill/project-inventory/SKILL.md
var skillText string

const skillPath = "~/.claude/skills/project-inventory/SKILL.md"

var skillVersionRe = regexp.MustCompile(`(?m)^  version: "?(\d+)"?$`)

// skillVersion is 0 for a skill from before it had versions.
func skillVersion(text string) int {
	parts := strings.SplitN(text, "---\n", 3)
	if len(parts) < 3 {
		return 0
	}
	m := skillVersionRe.FindStringSubmatch(parts[1])
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// writeSkill installs the skill for all Claude Code sessions. A different installed copy is
// kept beside it, since it may hold someone's edits.
func (c *cli) writeSkill() error {
	text := strings.ReplaceAll(skillText, "\r\n", "\n")
	path := expand(skillPath)
	mine := skillVersion(text)
	label, note := "installed", fmt.Sprintf("version %d", mine)

	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	default:
		old := strings.ReplaceAll(string(raw), "\r\n", "\n")
		theirs := skillVersion(old)
		if old == text {
			c.line("same", skillPath, note)
			return nil
		}
		if theirs > mine && !c.opt.force {
			return fmt.Errorf("the installed skill has version %d, this d9 has %d; --force replaces it", theirs, mine)
		}
		label = "updated"
		if theirs > 0 {
			note += fmt.Sprintf(", was %d", theirs)
		}
		stamp := time.Now().UTC().Format("20060102T150405.000Z")
		if !c.opt.dryRun {
			if err := writeAtomic(path+"."+stamp+".bak", string(raw)); err != nil {
				return err
			}
		}
		c.line("backup", "SKILL.md."+stamp+".bak", "")
	}
	if !c.opt.dryRun {
		if err := os.MkdirAll(expand("~/.claude/skills/project-inventory"), 0o755); err != nil {
			return err
		}
		if err := writeAtomic(path, text); err != nil {
			return err
		}
	}
	c.line(label, skillPath, note)
	return nil
}
