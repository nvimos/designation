package designation

import (
	"bufio"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

const (
	agentsAtOnce = 4
	maxFailures  = 3 // in a row; then the tool itself is probably the problem
)

// describeAll runs the tool once per project that has no description. One prompt for all of
// them would mix the texts and lose everything on one failure.
func (c *cli) describeAll(folders []string) error {
	todo, err := c.planAll(folders)
	if err != nil || c.opt.dryRun || len(todo) == 0 {
		return err
	}
	if err := findTool(c.agent); err != nil {
		return err
	}
	if !c.yes {
		fmt.Fprintf(c.out, "\n%s reads these %d projects and sends what it reads to its provider. type yes: ", c.agent, len(todo))
		answer, _ := bufio.NewReader(c.in).ReadString('\n')
		if strings.TrimSpace(answer) != "yes" {
			return errors.New("nothing started")
		}
	}
	c.line("asking", c.agent, fmt.Sprintf("%d projects, %d at a time", len(todo), agentsAtOnce))

	type answer struct {
		folder, text string
		err          error
	}
	answers := make(chan answer)
	ix := indexAround(folders)
	next, running, failed, inARow := 0, 0, 0, 0
	for {
		for running < agentsAtOnce && next < len(todo) && inARow < maxFailures {
			go func(folder string) {
				argv, err := agentCommand(c.agent, folder)
				if err != nil {
					answers <- answer{folder, "", err}
					return
				}
				text, err := runAgent(argv, "")
				answers <- answer{folder, text, err}
			}(todo[next])
			next++
			running++
		}
		if running == 0 {
			break
		}
		// Only this goroutine stores and prints.
		a := <-answers
		running--
		if a.err == nil {
			a.err = c.storeAnswer(a.folder, a.text, ix)
		}
		if a.err == nil {
			inARow = 0
			continue
		}
		failed++
		inARow++
		note := []rune(normalise(a.err.Error()))
		c.line("error", filepath.Base(a.folder), string(note[:min(len(note), 300)]))
	}
	if left := len(todo) - next; left > 0 {
		return fmt.Errorf("stopped after %d failures in a row, %d projects not started; the same command continues", maxFailures, left)
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d failed; the same command tries them again", failed, len(todo))
	}
	return nil
}

// storeAnswer looks again whether there is a text: someone may have written one meanwhile.
func (c *cli) storeAnswer(folder, text string, ix index) error {
	text, remark, err := checkText(text)
	if err != nil {
		return err
	}
	if a, err := described(folder, ix); err != nil {
		return err
	} else if c.keeps(a) {
		return errors.New("got a description meanwhile, which is kept")
	}
	opt := c.opt
	opt.description = text
	res, err := identify(folder, ix, opt, true)
	if err != nil {
		return err
	}
	c.report(res, remark)
	return nil
}

// keeps says whether --all leaves this description alone. Even --force replaces only drafts.
func (c *cli) keeps(a *artifact) bool {
	return a != nil && (!c.opt.force || a.source != "extracted")
}

// planAll prints what happens to each project and returns those to describe.
func (c *cli) planAll(folders []string) ([]string, error) {
	var names []string
	for _, name := range strings.Split(c.skip, ",") {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		if !slices.ContainsFunc(folders, func(f string) bool { return strings.EqualFold(filepath.Base(f), name) }) {
			return nil, fmt.Errorf("--skip %s: no such project", name)
		}
		names = append(names, name)
	}
	ix := indexAround(folders)
	var todo []string
	seen := map[string]bool{}
	for _, f := range folders {
		if key := strings.ToLower(f); seen[key] {
			continue
		} else {
			seen[key] = true
		}
		name := filepath.Base(f)
		if slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, name) }) {
			c.line("skip", name, "asked to leave out")
			continue
		}
		if isWorktree(f) { // also with --force
			c.line("worktree", name, "")
			continue
		}
		if holdsWorktrees(f) {
			c.line("worktrees", name, "a folder of worktrees")
			continue
		}
		if isEmpty(f) {
			c.line("empty", name, "")
			continue
		}
		a, err := described(f, ix)
		if err == nil {
			_, err = agentCommand(c.agent, f)
		}
		switch {
		case err != nil:
			c.line("error", name, err.Error())
		case c.keeps(a):
			c.line("has-text", name, fmt.Sprintf("%s, %d words", a.source, len(strings.Fields(a.description))))
		default:
			c.line("ask", name, "")
			todo = append(todo, f)
		}
	}
	return todo, nil
}
