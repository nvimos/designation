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
  moves <inventory.md> show what the "move to" lists would do; --apply does it

  -n, --dry-run   write nothing
  -v, --verbose   more detail
  -d <file>       id: use this text as the description ("-" reads stdin)
  --refresh       id: draft again from the docs, unless the text was written by hand
  --force         id: also linked worktrees and submodules
  --apply         moves: ask once, then move
  --yes           moves: do not ask
  --skip <a,b>    moves: leave these projects where they are

A folder on its own means id: d9 <folder>
`

type cli struct {
	in       io.Reader
	out      io.Writer
	opt      options
	all      bool
	apply    bool
	yes      bool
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
	Shorts:    map[byte]gnargs.Arity{'n': gnargs.NoArg, 'v': gnargs.NoArg, 'h': gnargs.NoArg, 'd': gnargs.RequiredArg},
	ShortLong: map[byte]string{'n': "dry-run", 'v': "verbose", 'h': "help"},
	Longs: map[string]gnargs.Arity{
		"dry-run": gnargs.NoArg, "verbose": gnargs.NoArg, "help": gnargs.NoArg, "refresh": gnargs.NoArg,
		"force": gnargs.NoArg, "all": gnargs.NoArg, "apply": gnargs.NoArg, "yes": gnargs.NoArg,
		"skip": gnargs.RequiredArg,
	},
}

func run(argv []string, in io.Reader, out io.Writer) error {
	res, err := flags.Parse(argv)
	if err != nil {
		return err
	}
	c := &cli{in: in, out: out, all: res.Bool("all"), apply: res.Bool("apply"), yes: res.Bool("yes")}
	c.opt = options{dryRun: res.Bool("dry-run"), verbose: res.Bool("verbose"),
		force: res.Bool("force"), refresh: res.Bool("refresh")}
	c.descFile, _ = res.Value("d")
	c.skip, _ = res.Value("skip")
	words := res.Args
	if len(words) == 0 || words[0] == "help" || res.Help() {
		fmt.Fprint(out, usage)
		return nil
	}
	cmd, rest := words[0], words[1:]
	if !slices.Contains([]string{"id", "scan", "similar", "sync", "moves"}, cmd) {
		if len(rest) > 0 || !isDir(expand(cmd)) {
			return fmt.Errorf("unknown command or folder %q, see help", cmd)
		}
		cmd, rest = "id", words
	}
	for i := range rest {
		rest[i] = expand(rest[i])
	}
	if cmd != "scan" && len(rest) == 0 {
		return fmt.Errorf("%s needs a path, see help", cmd)
	}
	switch cmd {
	case "id":
		return c.id(rest)
	case "scan":
		return c.scan(rest)
	case "similar":
		return c.similar(rest)
	case "sync":
		for _, p := range rest {
			if err := syncInventory(p, c.opt, c.line); err != nil {
				return err
			}
		}
		return nil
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
	if c.descFile != "" {
		if len(folders) != 1 {
			return errors.New("-d takes exactly one folder")
		}
		var raw []byte
		var err error
		if c.descFile == "-" {
			raw, err = io.ReadAll(c.in)
		} else {
			raw, err = os.ReadFile(expand(c.descFile))
		}
		if err != nil {
			return err
		}
		if c.opt.description = normalise(string(raw)); c.opt.description == "" {
			return errors.New("the description is empty")
		}
	}
	roots := []string{}
	for _, f := range folders {
		roots = append(roots, filepath.Dir(f))
	}
	slices.Sort(roots)
	ix := buildIndex(slices.Compact(roots)...)
	failed := 0
	for _, f := range folders {
		res, err := identify(f, ix, c.opt, true)
		if err != nil {
			c.line("error", filepath.Base(f), err.Error())
			failed++
			continue
		}
		note := res.note
		if res.a != nil {
			note = fmt.Sprintf("%s  %s, %d words", res.a.identity, res.a.source, len(strings.Fields(res.a.description)))
			if res.note != "" {
				note += "  " + res.note
			}
		}
		c.line(res.label, filepath.Base(f), note)
		if c.opt.verbose && res.a != nil {
			c.line("read", strings.Join(res.read, " "), "")
			c.line("code", res.a.code, res.a.status+" "+res.a.model)
		}
		if c.opt.dryRun && res.a != nil && len(folders) == 1 {
			fmt.Fprint(c.out, "\n", res.a.render())
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d failed", failed, len(folders))
	}
	return nil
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
