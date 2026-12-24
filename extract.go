package designation

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	enoughWords = 40
	maxWords    = 250
	maxDocBytes = 256 << 10
)

var (
	linkRe     = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	htmlRe     = regexp.MustCompile(`(?s)<!--.*?-->|</?[a-zA-Z][^>]*>`)
	listRe     = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+(?:\[[ xX]\]\s+)?`)
	emphasisRe = regexp.MustCompile("\\*\\*|__|`")
)

// docs lists the root documents worth reading, the best statement of intent first.
func docs(folder string) []string {
	entries, _ := os.ReadDir(folder)
	var names []string
	for _, e := range entries {
		low := strings.ToLower(e.Name())
		if e.Type().IsRegular() && (strings.HasPrefix(low, "readme") || strings.HasSuffix(low, ".md")) {
			names = append(names, e.Name())
		}
	}
	rank := func(name string) int {
		low := strings.ToLower(name)
		switch {
		case low == "readme.md" || low == "readme" || low == "readme.txt":
			return 0
		case low == "description.md":
			return 1
		case strings.HasPrefix(low, "readme"):
			return 2
		case low == "plan.md":
			return 3
		case low == "claude.md" || low == "agents.md":
			return 4
		}
		return 5 // to-do lists, notes, prompts
	}
	slices.SortStableFunc(names, func(a, b string) int { return rank(a) - rank(b) })
	return names
}

// extract drafts a description from the docs: their prose, in order, up to maxWords.
// The next file is read only while there is too little to go on, since a readme says what a
// project is and the files after it mostly do not.
func extract(folder string) (text string, read []string) {
	var out []string
	for _, name := range docs(folder) {
		if len(out) >= enoughWords {
			break
		}
		raw, err := readCapped(filepath.Join(folder, name))
		if err != nil {
			continue
		}
		read = append(read, name)
		out = append(out, strings.Fields(prose(raw))...)
	}
	if len(out) > maxWords {
		out = out[:maxWords]
		// End on a sentence when one ends in the second half.
		for i := len(out) - 1; i > maxWords/2; i-- {
			if strings.HasSuffix(out[i], ".") {
				out = out[:i+1]
				break
			}
		}
	}
	return normalise(strings.Join(out, " ")), read
}

func readCapped(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxDocBytes))
	return string(raw), err
}

// prose keeps running text and drops headings, code, tables, quotes and markup.
func prose(md string) string {
	md = strings.ReplaceAll(strings.TrimPrefix(md, "\ufeff"), "\r\n", "\n")
	if strings.HasPrefix(md, "---\n") {
		if _, after, ok := strings.Cut(md[4:], "\n---\n"); ok {
			md = after
		}
	}
	md = htmlRe.ReplaceAllString(md, " ")
	var out []string
	fenced := false
	for _, line := range strings.Split(md, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced || t == "" || strings.ContainsRune("#|>=@", rune(t[0])) ||
			strings.Trim(t, "-*_ ") == "" {
			continue
		}
		t = listRe.ReplaceAllString(t, "")
		t = linkRe.ReplaceAllString(linkRe.ReplaceAllString(t, "$1"), "$1") // twice: a badge is a link in a link
		out = append(out, emphasisRe.ReplaceAllString(t, ""))
	}
	return strings.Join(out, " ")
}
