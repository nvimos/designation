package designation

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// sync -D lets an agent refresh what a person or the project-inventory skill would write: the
// rows with their stars, and the priorities. The agent only returns text; this file puts it
// in place, so move lists, descriptions and everything else cannot get lost.

const rowIndent = "    "

type row struct{ name, what, stars, why string }

var (
	starsRe     = regexp.MustCompile(`^★+☆*$`)
	generatedRe = regexp.MustCompile(`(?m)^Generated: \d{4}-\d\d-\d\d`)
)

func parseRow(line string) (row, bool) {
	if !strings.HasPrefix(line, rowIndent) {
		return row{}, false
	}
	cells := strings.SplitN(line, "·", 4)
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	if cells[0] == "" || len(cells) < 2 {
		return row{}, false
	}
	cells = append(cells, "", "")
	return row{cells[0], cells[1], cells[2], cells[3]}, true
}

func (r row) render(nameWidth, whatWidth int) string {
	pad := func(s string, w int) string { return s + strings.Repeat(" ", max(0, w-utf8.RuneCountInString(s))) }
	return rowIndent + pad(r.name, nameWidth) + " · " + pad(r.what, whatWidth) + " · " + r.stars + " · " + r.why
}

type lineKind int

const (
	other      lineKind = iota
	tableHead           // ## Projects
	tableRow            // a row d9 may replace
	queuedRow           // a row in a move list, never touched
	priorities          // ## Prioritization and what is below it
)

const blockMark = "\x00descriptions\n" // stands for the generated section while editing

// doc is an inventory cut into lines, each with its kind. Lines keep their endings.
type doc struct {
	inv   *inventory
	block string
	lines []string
	kinds []lineKind
}

func newDoc(inv *inventory) *doc {
	d := &doc{inv: inv}
	text := inv.raw
	if inv.section != "" {
		d.block = inv.raw[len(inv.before) : len(inv.raw)-len(inv.after)]
		text = inv.before + blockMark + inv.after
	}
	d.lines = strings.SplitAfter(text, "\n")
	d.kinds = make([]lineKind, len(d.lines))
	inTable, inMoves, inPriorities, ended, blanks := false, false, false, false, 0
	for i, raw := range d.lines {
		line := strings.TrimRight(raw, "\r\n")
		if h := headingRe.FindStringSubmatch(line); h != nil {
			top := h[1] == "##"
			if inPriorities && !top {
				d.kinds[i] = priorities
				continue
			}
			inTable = top && strings.EqualFold(h[2], "Projects")
			inPriorities = top && strings.EqualFold(h[2], "Prioritization")
			inMoves, ended, blanks = moveAnyRe.MatchString(h[2]), false, 0
			if inTable {
				d.kinds[i] = tableHead
			} else if inPriorities {
				d.kinds[i] = priorities
			}
			continue
		}
		if strings.HasPrefix(line, "<!--") || raw == blockMark {
			inTable, inMoves, inPriorities = false, false, false
			continue
		}
		if inPriorities {
			d.kinds[i] = priorities
			continue
		}
		// The same rule as in parseMoves: two blank lines end a move list.
		if strings.TrimSpace(line) != "" {
			blanks = 0
		} else if blanks++; blanks == 2 {
			ended = true
		}
		if _, ok := parseRow(line); ok && (inTable || inMoves) {
			d.kinds[i] = tableRow
			if inMoves && !ended {
				d.kinds[i] = queuedRow
			}
		}
	}
	return d
}

func (d *doc) rows(kind lineKind) []row {
	var out []row
	for i, k := range d.kinds {
		if k == kind {
			r, _ := parseRow(strings.TrimRight(d.lines[i], "\r\n"))
			out = append(out, r)
		}
	}
	return out
}

func (d *doc) has(kind lineKind) bool { return slices.Contains(d.kinds, kind) }

// wanted lists the folders that need a row: all but those waiting in a move list.
func (d *doc) wanted() []string {
	queued := d.rows(queuedRow)
	var out []string
	for _, p := range projects(filepath.Dir(d.inv.path)) {
		name := filepath.Base(p)
		if !slices.ContainsFunc(queued, func(r row) bool { return strings.EqualFold(r.name, name) }) {
			out = append(out, name)
		}
	}
	return out
}

// parseAnswer checks what the agent returned: one good row per wanted folder, no others, and
// priorities that cannot be mistaken for another part of the file.
func parseAnswer(text string, wanted []string) (map[string]row, string, error) {
	text = strings.ReplaceAll(strings.ToValidUTF8(text, "\uFFFD"), "\r\n", "\n")
	_, text, ok := strings.Cut("\n"+text, "\n## Projects\n")
	if !ok {
		return nil, "", errors.New("the answer has no ## Projects")
	}
	table, prio, ok := strings.Cut(text, "\n## Prioritization\n")
	if !ok {
		return nil, "", errors.New("the answer has no ## Prioritization")
	}
	rows := map[string]row{}
	for _, line := range strings.Split(table, "\n") {
		if !strings.Contains(line, "·") {
			continue
		}
		r, ok := parseRow(rowIndent + strings.TrimSpace(line))
		switch {
		case !ok || r.what == "" || r.why == "" || !starsRe.MatchString(r.stars) || utf8.RuneCountInString(r.stars) != 5:
			return nil, "", fmt.Errorf("the answer has a bad row: %q", strings.TrimSpace(line))
		case !slices.Contains(wanted, r.name):
			return nil, "", fmt.Errorf("the answer has a row for %q, which was not asked for", r.name)
		case rows[r.name].name != "":
			return nil, "", fmt.Errorf("the answer has two rows for %s", r.name)
		}
		rows[r.name] = r
	}
	for _, name := range wanted {
		if rows[name].name == "" {
			return nil, "", fmt.Errorf("the answer has no row for %s", name)
		}
	}
	prio = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(prio), "```"))
	if prio == "" {
		return nil, "", errors.New("the answer has no priorities")
	}
	for _, line := range strings.Split(prio, "\n") {
		h := headingRe.FindStringSubmatch(line)
		if strings.HasPrefix(line, "# ") || strings.Contains(line, "<!--") || strings.Contains(line, "\x00") ||
			(h != nil && (h[1] == "##" || strings.HasPrefix(strings.ToLower(h[2]), "move"))) {
			return nil, "", fmt.Errorf("the priorities have a line that would change the file's structure: %q", line)
		}
	}
	return rows, prio, nil
}

// merge puts the answer in place. Rows stay where they are, new ones go to the end of the
// table, and rows of folders that are gone are dropped and returned.
func (d *doc) merge(rows map[string]row, prio string) (text string, gone []string, err error) {
	eol := d.inv.eol
	nameWidth, whatWidth := 0, 0
	measure := func(r row) {
		nameWidth = max(nameWidth, utf8.RuneCountInString(r.name))
		whatWidth = max(whatWidth, utf8.RuneCountInString(r.what))
	}
	for i, k := range d.kinds { // line up with the rows that stay as they are
		if cells := strings.Split(d.lines[i], " ·"); k == queuedRow && len(cells) == 4 {
			nameWidth = max(nameWidth, utf8.RuneCountInString(strings.TrimPrefix(cells[0], rowIndent)))
			whatWidth = max(whatWidth, utf8.RuneCountInString(strings.TrimPrefix(cells[1], " ")))
		}
	}
	for _, r := range rows {
		measure(r)
	}
	placed := map[string]bool{}
	lastRow, inTable, head := -1, false, -1
	for i, k := range d.kinds {
		switch k {
		case tableHead:
			head, inTable = i, true
		case tableRow:
			r, _ := parseRow(strings.TrimRight(d.lines[i], "\r\n"))
			placed[r.name] = true
			if inTable {
				lastRow = i
			}
		default:
			if strings.TrimSpace(d.lines[i]) != "" {
				inTable = false
			}
		}
	}
	var fresh []row
	for name, r := range rows {
		if !placed[name] {
			fresh = append(fresh, r)
		}
	}
	slices.SortFunc(fresh, func(a, b row) int { // the most stars first, then by name
		if c := strings.Count(b.stars, "★") - strings.Count(a.stars, "★"); c != 0 {
			return c
		}
		return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
	})
	added := ""
	for _, r := range fresh {
		added += r.render(nameWidth, whatWidth) + eol
	}
	prio = "## Prioritization" + eol + eol + strings.ReplaceAll(prio, "\n", eol) + eol + eol

	var b strings.Builder
	if head < 0 && added != "" {
		return "", nil, errors.New("the inventory has no ## Projects heading for the new rows")
	}
	donePrio := false
	for i, line := range d.lines {
		switch d.kinds[i] {
		case tableHead:
			b.WriteString(line)
			if i == head && lastRow < 0 && added != "" {
				b.WriteString(eol + added)
			}
		case tableRow:
			r, _ := parseRow(strings.TrimRight(line, "\r\n"))
			if now, ok := rows[r.name]; ok {
				b.WriteString(now.render(nameWidth, whatWidth) + eol)
			} else {
				gone = append(gone, r.name)
			}
			if i == lastRow {
				b.WriteString(added)
			}
		case priorities:
			if !donePrio {
				b.WriteString(prio)
				donePrio = true
			}
		default:
			if !donePrio && !d.has(priorities) && (line == blockMark || strings.HasPrefix(line, outerEnd)) {
				b.WriteString(prio)
				donePrio = true
			}
			b.WriteString(line)
		}
	}
	if !donePrio {
		b.WriteString(eol + prio)
	}
	text = b.String()
	if at := generatedRe.FindStringIndex(text); at != nil {
		text = text[:at[0]] + "Generated: " + today() + text[at[1]:]
	}
	text = strings.Replace(text, blockMark, d.block, 1)

	// What must not change is compared once more, on the finished text.
	queue := func(text string) (out []string) {
		for _, m := range parseMoves(&inventory{raw: text}) {
			if m.block == "" {
				out = append(out, m.target+"\x00"+m.line)
			}
		}
		return out
	}
	if !slices.Equal(queue(d.inv.raw), queue(text)) || !strings.Contains(text, d.block) {
		return "", nil, errors.New("the move lists or descriptions would change")
	}
	return text, gone, nil
}

// emptyInventory is the frame for a folder that has no inventory yet.
func emptyInventory(path string) *inventory {
	scale := ""
	for _, line := range strings.Split(strings.ReplaceAll(skillText, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "Completion is scored") {
			scale = line + "\n\n"
		}
	}
	return &inventory{path: path, eol: "\n", raw: "<!-- project-inventory:begin -->\n# Project inventory\n\n" +
		"Scope: `" + filepath.Dir(path) + "` (the level that holds the project folders).\nGenerated: " + today() + ".\n\n" +
		scale + "## Projects\n\n## Prioritization\n\n" + outerEnd + "\n"}
}

func openDoc(path string) (d *doc, isNew bool, err error) {
	if isDir(path) || !isDir(filepath.Dir(path)) {
		return nil, false, fmt.Errorf("%s: give the path of an inventory.md beside the projects", short(path))
	}
	inv, err := readInventory(path)
	if errors.Is(err, fs.ErrNotExist) {
		inv, isNew, err = emptyInventory(path), true, nil
	}
	if err != nil {
		return nil, false, err
	}
	return newDoc(inv), isNew, nil
}

// storeRefresh writes the answer of an agent into the inventory.
func (c *cli) storeRefresh(path, answer string) error {
	d, isNew, err := openDoc(path)
	if err != nil {
		return err
	}
	rows, prio, err := parseAnswer(answer, d.wanted())
	if err != nil {
		return fmt.Errorf("nothing stored: %w", err)
	}
	text, gone, err := d.merge(rows, prio)
	if err != nil {
		return fmt.Errorf("nothing stored: %w", err)
	}
	for _, name := range gone {
		c.line("gone", name, "row dropped, no such folder")
	}
	note := fmt.Sprintf("%d rows and the priorities", len(rows))
	if c.opt.dryRun {
		c.line("refreshed", short(path), note)
		if d.block != "" {
			text = strings.Replace(text, d.block, "", 1)
		}
		fmt.Fprint(c.out, "\n", strings.ReplaceAll(text, "\r\n", "\n"))
		return nil
	}
	if isNew {
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s appeared while the tool ran, run it again", short(path))
		}
		// sync puts its own blank line before the descriptions.
		text = strings.Replace(text, "\n\n"+outerEnd, "\n"+outerEnd, 1)
		if err := writeAtomic(path, text); err != nil {
			return err
		}
	} else if text != d.inv.raw {
		name, err := backup(d.inv, false)
		if err != nil {
			return err
		}
		c.line("backup", name, "")
		if err := writeInventory(d.inv, text); err != nil {
			return err
		}
	}
	c.line("refreshed", short(path), note)
	return syncInventory(path, c.opt, c.line)
}

func (c *cli) printRefresh(tool, path string) error {
	argv, err := refreshCommand(tool)
	if err != nil {
		return err
	}
	p := filepath.ToSlash(path)
	if strings.ContainsAny(p, "'%") {
		return fmt.Errorf("%s: a path with ' or %% is not safe in every shell", p)
	}
	fmt.Fprintf(c.out, "# %s, or: d9 sync -D %s '%s'\nd9 sync --brief '%[3]s' | %s | d9 sync -f - '%[3]s'\n",
		tool, tool, p, quoted(argv))
	return nil
}

// sync copies the descriptions; with -d, -D, -f and --brief it is about the table.
func (c *cli) sync(paths []string) error {
	modes := 0
	for _, on := range []bool{c.askAgent, c.runAgent, c.descFile != "", c.brief} {
		if on {
			modes++
		}
	}
	switch {
	case modes > 1:
		return errors.New("use one of -d, -D, -f and --brief")
	case modes == 0:
		for _, p := range paths {
			if err := syncInventory(p, c.opt, c.line); err != nil {
				return err
			}
		}
		return nil
	case len(paths) != 1:
		return errors.New("sync with -d, -D, -f or --brief takes exactly one inventory.md")
	}
	path := paths[0]
	d, isNew, err := openDoc(path)
	if err != nil {
		return err
	}
	switch {
	case c.brief:
		fmt.Fprint(c.out, d.brief())
		return nil
	case c.askAgent:
		for i, a := range agents {
			if i > 0 {
				fmt.Fprintln(c.out)
			}
			if err := c.printRefresh(a.name, path); err != nil {
				return err
			}
		}
		return nil
	case c.descFile != "":
		var raw []byte
		if c.descFile == "-" {
			raw, err = io.ReadAll(c.in)
		} else {
			raw, err = os.ReadFile(expand(c.descFile))
		}
		if err != nil {
			return err
		}
		return c.storeRefresh(path, string(raw))
	case c.opt.dryRun:
		return c.printRefresh(c.agent, path)
	}
	argv, err := refreshCommand(c.agent)
	if err != nil {
		return err
	}
	if !isNew && !c.opt.force && (d.has(tableHead) || d.has(priorities)) {
		return fmt.Errorf("%s already has a table or priorities; run it again with --force to refresh them", short(path))
	}
	if err := findTool(c.agent); err != nil {
		return err
	}
	if !isNew {
		if err := syncInventory(path, c.opt, c.line); err != nil {
			return err
		}
		if d, _, err = openDoc(path); err != nil {
			return err
		}
	}
	brief := d.brief()
	c.line("asking", c.agent, fmt.Sprintf("%d rows, a prompt of %d kB", len(d.wanted()), len(brief)/1000))
	answer, err := runAgent(argv, brief)
	if err != nil {
		return err
	}
	return c.storeRefresh(path, answer)
}
