package designation

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const none = "-" // an empty cell

// table is an aligned Markdown table. Columns are found by their header when it is read
// back, so their order does not matter.
type table struct {
	head []string
	rows [][]string
}

func (t *table) add(cells ...string) { t.rows = append(t.rows, cells) }

func (t *table) render() string {
	width := make([]int, len(t.head))
	lines := [][]string{t.head}
	for _, row := range t.rows {
		cells := make([]string, len(row))
		for i, c := range row {
			c = strings.ReplaceAll(strings.ReplaceAll(c, "|", `\|`), "\n", "<br>")
			if c == "" {
				c = none
			}
			cells[i] = c
		}
		lines = append(lines, cells)
	}
	for _, cells := range lines {
		for i, c := range cells {
			width[i] = max(width[i], utf8.RuneCountInString(c), 3)
		}
	}
	var b strings.Builder
	put := func(cells []string) {
		for i, c := range cells {
			b.WriteString("| " + c + strings.Repeat(" ", width[i]-utf8.RuneCountInString(c)) + " ")
		}
		b.WriteString("|\n")
	}
	put(lines[0])
	rule := make([]string, len(width))
	for i, w := range width {
		rule[i] = strings.Repeat("-", w)
	}
	put(rule)
	for _, cells := range lines[1:] {
		put(cells)
	}
	return b.String()
}

// readTable returns the rows of the first table in text, each as column name -> cell.
func readTable(text string) []map[string]string {
	var head []string
	var out []map[string]string
	rule := false // the line under the header is still to come
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") {
			if head != nil {
				break
			}
			continue
		}
		cells := splitRow(line)
		if head == nil {
			head, rule = cells, true
			continue
		}
		if rule {
			rule = false
			if strings.Trim(line, "|-: ") == "" {
				continue
			}
		}
		row := map[string]string{}
		for i, name := range head {
			if i < len(cells) && cells[i] != none {
				row[name] = strings.ReplaceAll(cells[i], "<br>", "\n")
			}
		}
		out = append(out, row)
	}
	return out
}

func splitRow(line string) []string {
	const bar = "\x00"
	line = strings.ReplaceAll(line, `\|`, bar)
	cells := strings.Split(strings.TrimSuffix(strings.TrimPrefix(line, "|"), "|"), "|")
	for i, c := range cells {
		cells[i] = strings.ReplaceAll(strings.TrimSpace(c), bar, "|")
	}
	return cells
}

// A line that starts with one of these would be a heading, list, quote or table.
var blockStart = regexp.MustCompile(`^(#+|[-*+]|>.*|\|.*|\d+[.)]|[-=*_]{3,}|(` + "```" + `|~~~).*)$`)

// wrap breaks normalised text into lines of at most width characters, never before a word
// that Markdown would read as the start of a block.
func wrap(text string, width int) string {
	var b strings.Builder
	n := 0
	for i, w := range strings.Fields(text) {
		l := utf8.RuneCountInString(w)
		switch {
		case i == 0:
		case n+1+l > width && !blockStart.MatchString(w):
			b.WriteString("\n")
			n = 0
		default:
			b.WriteString(" ")
			n++
		}
		b.WriteString(w)
		n += l
	}
	return b.String()
}
