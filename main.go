// d9 (nvimos-designation) gives every project folder a stable identity and a description that
// travel with it, and copies the descriptions into inventory.md. The command is cmd/d9.
package designation

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/tox2ik/go-gnargs"
)

const usage = `d9 (desi9nate) - a stable identity for every project folder

  id <folder>...       create or update .meta/designation.md
  id --all <root>...   the same for every project in the root
  scan [root...]       list projects and their identities (default: all known roots)
  similar <folder>     list projects with the most similar wording
  sync <inventory.md>  copy the descriptions into the inventory
  sync -D <inventory.md>  let an agent refresh the table, the stars and the priorities
  moves <inventory.md> show what the "move to" lists would do; --apply does it
  write-skill          install the project-inventory skill in ~/.claude/skills

  -n, --dry-run   write nothing
  -v, --verbose   more detail
  -d, --describe  id: print the prompt and the commands that let an agent write the
                  description; runs nothing
  -D, --describe-with [claude|opencode]
                  id: run that command (default opencode) and store the text;
                  with -n only print it; with --all one run per project that has
                  no description, after a question; with -n only list them
  -f, --file <f>  id: use the text in this file as the description ("-" reads stdin)
                  sync: with -d, -D, -n and -f the same, for the table and the priorities
                  of the inventory; --force: also when it has them already
  --brief         sync: print the prompt for that, with facts about every folder
  --refresh       id: draft again from the docs, unless the text was written by hand
  --force         id: also linked worktrees and submodules;
                  id -D: also over an existing description, with --all only
                  over drafts;
                  write-skill: also over a newer version
  --apply         moves: ask once, then move
  --yes           moves, id --all -D: do not ask
  --skip <a,b>    moves: leave these projects where they are;
                  id --all -D: do not describe these

A folder on its own means id: d9 <folder>
`

type cli struct {
	in       io.Reader
	out      io.Writer
	opt      options
	all      bool
	apply    bool
	yes      bool
	askAgent bool
	runAgent bool
	agent    string // the tool to run
	brief    bool
	descFile string
	skip     string
}

// Main runs d9 with the arguments of the process.
func Main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "error", err)
		os.Exit(1)
	}
}

var flags = gnargs.Spec{
	Shorts: map[byte]gnargs.Arity{'n': gnargs.NoArg, 'v': gnargs.NoArg, 'h': gnargs.NoArg,
		'd': gnargs.NoArg, 'D': gnargs.RequiredArg, 'f': gnargs.RequiredArg},
	ShortLong: map[byte]string{'n': "dry-run", 'v': "verbose", 'h': "help", 'd': "describe",
		'D': "describe-with", 'f': "file"},
	Longs: map[string]gnargs.Arity{
		"dry-run": gnargs.NoArg, "verbose": gnargs.NoArg, "help": gnargs.NoArg, "refresh": gnargs.NoArg,
		"force": gnargs.NoArg, "all": gnargs.NoArg, "apply": gnargs.NoArg, "yes": gnargs.NoArg,
		"brief": gnargs.NoArg, "describe": gnargs.NoArg, "describe-with": gnargs.RequiredArg, "file": gnargs.RequiredArg, "skip": gnargs.RequiredArg,
	},
}

var agentFlagRe = regexp.MustCompile(`^(-[nvd]*D|--describe-(w|wi|wit|with)?)$`)

// fillAgent names the default tool after each -D that has none. gnargs knows no optional
// values: it would take the next word, be it a folder or an option.
func fillAgent(argv []string) []string {
	var out []string
	for i, w := range argv {
		if w == "--" {
			return append(out, argv[i:]...)
		}
		out = append(out, w)
		if agentFlagRe.MatchString(w) && (i+1 == len(argv) || !isAgent(argv[i+1])) {
			out = append(out, defaultAgent)
		}
	}
	return out
}

func run(argv []string, in io.Reader, out io.Writer) error {
	res, err := flags.Parse(fillAgent(argv))
	if err != nil {
		return err
	}
	c := &cli{in: in, out: out, all: res.Bool("all"), apply: res.Bool("apply"), yes: res.Bool("yes"),
		askAgent: res.Bool("describe"), brief: res.Bool("brief")}
	c.opt = options{dryRun: res.Bool("dry-run"), verbose: res.Bool("verbose"),
		force: res.Bool("force"), refresh: res.Bool("refresh")}
	c.descFile, _ = res.Value("file")
	c.skip, _ = res.Value("skip")
	words := res.Args
	c.agent, c.runAgent = res.Value("describe-with")
	if len(words) == 0 || words[0] == "help" || res.Help() {
		fmt.Fprint(out, usage)
		return nil
	}
	cmd, rest := words[0], words[1:]
	if !slices.Contains([]string{"id", "scan", "similar", "sync", "moves", "write-skill"}, cmd) {
		if len(rest) > 0 || !isDir(expand(cmd)) {
			return fmt.Errorf("unknown command or folder %q, see help", cmd)
		}
		cmd, rest = "id", words
	}
	for i := range rest {
		rest[i] = expand(rest[i])
	}
	if cmd != "scan" && cmd != "write-skill" && len(rest) == 0 {
		return fmt.Errorf("%s needs a path, see help", cmd)
	}
	switch cmd {
	case "write-skill":
		if len(rest) > 0 {
			return errors.New("write-skill takes no path")
		}
		return c.writeSkill()
	case "id":
		return c.id(rest)
	case "scan":
		return c.scan(rest)
	case "similar":
		return c.similar(rest)
	case "sync":
		return c.sync(rest)
	}
	if len(rest) > 1 {
		return errors.New("moves takes one inventory.md")
	}
	return c.moves(rest[0])
}

// line prints one result: the label right-aligned to the longest one, then the rest.
func (c *cli) line(label, what, note string) {
	fmt.Fprintln(c.out, strings.TrimRight(fmt.Sprintf("%11s %-39s %s", label, what, note), " "))
}

func (c *cli) id(folders []string) error {
	remark := ""
	if c.all {
		var all []string
		for _, root := range folders {
			if !isDir(root) {
				return fmt.Errorf("%s is not a folder", root)
			}
			all = append(all, projects(root)...)
		}
		folders = all
	}
	if (c.askAgent && c.runAgent) || (c.descFile != "" && (c.askAgent || c.runAgent)) {
		return errors.New("use one of -d, -D and -f")
	}
	if c.askAgent {
		return c.describe(folders)
	}
	if c.runAgent {
		for _, f := range folders {
			if !isDir(f) {
				return fmt.Errorf("%s is neither a folder nor a tool (claude, opencode)", filepath.Base(f))
			}
		}
	}
	if c.runAgent && c.all {
		return c.describeAll(folders)
	}
	if c.skip != "" {
		return errors.New("--skip goes with moves and with id --all -D")
	}
	if c.runAgent && len(folders) != 1 {
		return errors.New("-D takes exactly one folder, or --all <root>")
	}
	if c.runAgent && c.opt.dryRun {
		return c.printAgent(c.agent, folders[0])
	}
	if c.descFile != "" || c.runAgent {
		if len(folders) != 1 {
			return errors.New("-f takes exactly one folder")
		}
		var raw []byte
		var err error
		switch c.descFile {
		case "":
			var text string
			text, err = c.describeWith(c.agent, folders[0])
			raw = []byte(text)
		case "-":
			raw, err = io.ReadAll(c.in)
		default:
			raw, err = os.ReadFile(expand(c.descFile))
		}
		if err != nil {
			return err
		}
		if c.opt.description, remark, err = checkText(string(raw)); err != nil {
			return err
		}
	}
	ix := indexAround(folders)
	failed := 0
	for _, f := range folders {
		res, err := identify(f, ix, c.opt, true)
		if err != nil {
			c.line("error", filepath.Base(f), err.Error())
			failed++
			continue
		}
		c.report(res, remark)
		if c.opt.dryRun && res.a != nil && len(folders) == 1 {
			fmt.Fprint(c.out, "\n", res.a.render())
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d failed", failed, len(folders))
	}
	return nil
}

// report prints what happened to one project.
func (c *cli) report(res result, remark string) {
	note := res.note
	if res.a != nil {
		note = fmt.Sprintf("%s  %s, %d words", res.a.identity, res.a.source, len(strings.Fields(res.a.description)))
		if res.note != "" {
			note += "  " + res.note
		}
		if remark != "" {
			note += "  " + remark
		}
	}
	c.line(res.label, filepath.Base(res.folder), note)
	if c.opt.verbose && res.a != nil {
		c.line("read", strings.Join(res.read, " "), "")
		c.line("code", res.a.code, res.a.status+" "+res.a.model)
	}
}

// checkText refuses a text that is too short to be a description, such as an error message,
// and remarks on one outside the goal.
func checkText(raw string) (text, remark string, err error) {
	text = normalise(raw)
	n := len(strings.Fields(text))
	switch {
	case n == 0:
		return "", "", errors.New("the description is empty")
	case n < minSignalWords:
		return "", "", fmt.Errorf("%d words is too short for a description, nothing stored: %q", n, text)
	case n < goalMin || n > goalMax:
		remark = fmt.Sprintf("the goal is %d-%d words", goalMin, goalMax)
	}
	return text, remark, nil
}

func (c *cli) scan(roots []string) error {
	if len(roots) == 0 {
		roots = knownRoots()
	}
	ix := buildIndex(roots...)
	for _, root := range roots {
		for _, p := range projects(root) {
			a, err := loadArtifact(p)
			switch {
			case err != nil:
				c.line("error", short(p), err.Error())
			case a == nil && isWorktree(p):
				c.line("worktree", short(p), "")
			case a == nil:
				c.line("no-id", short(p), "")
			default:
				label := a.status
				if descriptionHash(a.description) != a.sha {
					label = "stale"
				}
				if len(ix[a.identity]) > 1 {
					label = "shared-id"
				} else if len(a.history) == 0 || !samePath(a.history[len(a.history)-1], p) {
					label = "moved"
				}
				note := a.identity
				if c.opt.verbose {
					note += "  " + a.description
				}
				c.line(label, short(p), note)
			}
		}
	}
	return nil
}

func (c *cli) similar(folders []string) error {
	for _, f := range folders {
		me, err := loadArtifact(f)
		if err != nil {
			return err
		}
		if me == nil || me.code == "" {
			return fmt.Errorf("%s has no similarity code", short(f))
		}
		type hit struct {
			bits int
			path string
		}
		var hits []hit
		for _, paths := range buildIndex(filepath.Dir(f)) {
			for _, p := range paths {
				if samePath(p, f) {
					continue
				}
				if a, _ := loadArtifact(p); a != nil {
					if d, ok := distance(me.code, a.code); ok {
						hits = append(hits, hit{d, short(p)})
					}
				}
			}
		}
		slices.SortFunc(hits, func(a, b hit) int {
			if a.bits != b.bits {
				return a.bits - b.bits
			}
			return strings.Compare(a.path, b.path)
		})
		if len(hits) > 10 && !c.opt.verbose {
			hits = hits[:10]
		}
		for _, h := range hits {
			c.line(fmt.Sprintf("%d%%", 100*(64-h.bits)/64), h.path, "")
		}
	}
	return nil
}

func (c *cli) moves(path string) error {
	_, moves, err := planMoves(path)
	if err != nil {
		return err
	}
	for _, name := range strings.Split(c.skip, ",") {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		i := slices.IndexFunc(moves, func(m move) bool { return strings.EqualFold(m.name, name) })
		if i < 0 {
			return fmt.Errorf("--skip %s: not in a move list", name)
		}
		if moves[i].block == "" {
			moves[i].block, moves[i].note = "skip", "asked to stay"
		}
	}
	ready := 0
	for _, m := range moves {
		if m.block != "" {
			c.line(m.block, m.name, m.note)
			continue
		}
		ready++
		label := "move"
		if m.resume {
			label = "finish"
		}
		c.line(label, m.name, "-> "+short(m.to))
	}
	if !c.apply || c.opt.dryRun || ready == 0 {
		return nil
	}
	if !c.yes {
		fmt.Fprintf(c.out, "\nmove %d folders? type yes: ", ready)
		answer, _ := bufio.NewReader(c.in).ReadString('\n')
		if strings.TrimSpace(answer) != "yes" {
			return errors.New("nothing moved")
		}
	}
	// List the projects first, so the inventory still knows them after they leave.
	if err := syncInventory(path, c.opt, c.line); err != nil {
		return fmt.Errorf("nothing moved: %w", err)
	}
	for _, m := range moves {
		if m.block != "" {
			continue
		}
		if err := runMove(path, m); err != nil {
			return fmt.Errorf("stopped: %w", err)
		}
		c.line("moved", m.name, "-> "+short(m.to))
	}
	return syncInventory(path, c.opt, c.line)
}
