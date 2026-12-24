package designation

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A description outside this range is stored with a remark; under minSignalWords it is refused.
const goalMin, goalMax = 150, 250

// describePrompt is the one place that says what a description should be like. The skill
// follows it too, by way of d9 id --describe. It has no quotes, so it fits in any shell.
const describePrompt = `Describe the software project in the folder %s. Read its readme, notes, build ` +
	`files and main source files first; change nothing. Ignore doc-wip/ and any work-in-progress documentation. Ignore .meta/ and any meta-project files, for example .github/ or linter rule files. Do not mention what you ignored. Write 150 to 250 words of plain, neutral prose in one ` +
	`paragraph, fewer if the project is small. Begin with what it is. Then say what problem it solves and for ` +
	`whom, how it works, its languages and main tools, and its state: idea, partly working, finished or ` +
	`abandoned. Use the specific names and terms of the project. State only what the files show, and say so ` +
	`when the purpose is unclear. Leave out personal data, secrets, dates, commit counts, folder paths, praise ` +
	`and advice. Reply with the paragraph only: no heading, list, quotation marks, introduction or remark about your work.`

// agents are the tools that can write a description, with their arguments. The prompt goes
// first: --tools and --add-dir of claude take every word that follows them.
var agents = []struct {
	name string
	args func(prompt, folder string) []string
	pipe []string // for a prompt that comes in through a pipe
}{
	{"claude", func(prompt, folder string) []string {
		return []string{"-p", prompt, "--safe-mode", "--no-session-persistence", "--model", "opus",
			"--tools", "Read,Glob,Grep", "--add-dir", folder}
	}, []string{"-p", pipePrompt, "--safe-mode", "--no-session-persistence", "--model", "opus", "--tools", ""}},
	{defaultAgent, func(prompt, _ string) []string {
		return []string{"run", "-m", "opencode-go/deepseek-v4.1-flash", prompt}
	}, []string{"run", "-m", "opencode-go/deepseek-v4.1-flash", pipePrompt}},
}

const (
	defaultAgent = "opencode"
	pipePrompt   = "Follow the instructions in the piped text."
	agentTimeout = 10 * time.Minute
)

func isAgent(name string) bool {
	for _, a := range agents {
		if a.name == name {
			return true
		}
	}
	return false
}

// agentCommand is what --describe prints and --describe-with runs.
func agentCommand(tool, folder string) ([]string, error) {
	if !isDir(folder) {
		return nil, fmt.Errorf("%s is not a folder", folder)
	}
	folder = filepath.ToSlash(folder)
	if strings.ContainsAny(folder, "'%") {
		return nil, fmt.Errorf("%s: a path with ' or %% is not safe in every shell", folder)
	}
	var names []string
	for _, a := range agents {
		if a.name == tool {
			return append([]string{tool}, a.args(fmt.Sprintf(describePrompt, folder), folder)...), nil
		}
		names = append(names, a.name)
	}
	return nil, fmt.Errorf("unknown tool %q, use %s", tool, strings.Join(names, " or "))
}

// refreshCommand gets its prompt through a pipe: opencode is a .cmd file on Windows, which
// takes about 8000 characters, and the facts about a folder of projects are longer.
func refreshCommand(tool string) ([]string, error) {
	for _, a := range agents {
		if a.name == tool {
			return append([]string{tool}, a.pipe...), nil
		}
	}
	return nil, fmt.Errorf("unknown tool %q", tool)
}

func quoted(argv []string) string {
	out := slices.Clone(argv)
	for i, w := range out {
		if !plainWord.MatchString(w) {
			out[i] = "'" + w + "'"
		}
	}
	return strings.Join(out, " ")
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)

func (c *cli) printAgent(tool, folder string) error {
	argv, err := agentCommand(tool, folder)
	if err != nil {
		return err
	}
	fmt.Fprintf(c.out, "# %s, or: d9 id -D %s '%s'\n%s | d9 id -f - '%[3]s'\n",
		tool, tool, filepath.ToSlash(folder), quoted(argv))
	return nil
}

// describe prints the commands and runs nothing: an agent sends what it reads to its
// provider, so starting it is the user's choice.
func (c *cli) describe(folders []string) error {
	for i, f := range folders {
		for j, a := range agents {
			if i+j > 0 {
				fmt.Fprintln(c.out)
			}
			if err := c.printAgent(a.name, f); err != nil {
				return err
			}
		}
	}
	return nil
}

// describeWith lets the tool write the description of a folder that has none. Everything
// that could refuse the text is checked first, since a run costs time and money.
func (c *cli) describeWith(tool, folder string) (string, error) {
	argv, err := agentCommand(tool, folder)
	if err != nil {
		return "", err
	}
	if isEmpty(folder) {
		return "", fmt.Errorf("%s is empty, there is nothing to describe", short(folder))
	}
	if !c.opt.force {
		if isWorktree(folder) {
			return "", fmt.Errorf("%s is a linked worktree or submodule; --force overrides", short(folder))
		}
		a, err := described(folder, indexAround([]string{folder}))
		if err != nil {
			return "", err
		}
		if a != nil {
			return "", fmt.Errorf("%s already has a description (%s, %d words); run it again with --force to replace it",
				short(folder), a.source, len(strings.Fields(a.description)))
		}
	} else if _, err := loadArtifact(folder); err != nil {
		return "", err
	}
	if err := findTool(tool); err != nil {
		return "", err
	}
	c.line("asking", tool, "")
	return runAgent(argv, "")
}

// described returns the artifact of a folder that has a description, else nil. The text may
// also be left in the inventory after the artifact was lost.
func described(folder string, ix index) (*artifact, error) {
	a, err := loadArtifact(folder)
	if err != nil {
		return nil, err
	}
	if a == nil {
		a = recoverArtifact(folder, ix)
	}
	if a == nil || normalise(a.description) == "" {
		return nil, nil
	}
	return a, nil
}

var lookPath = exec.LookPath

func findTool(tool string) error {
	if _, err := lookPath(tool); err == nil {
		return nil
	}
	for _, a := range agents {
		if _, err := lookPath(a.name); err == nil {
			return fmt.Errorf("%s is not in PATH; %s is: use -D %[2]s", tool, a.name)
		}
	}
	return fmt.Errorf("%s is not in PATH; install it, or write the text yourself and use -f", tool)
}

// runAgent returns what the tool prints. The input is never open, so it cannot wait for more.
var runAgent = func(argv []string, input string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), agentTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdin = strings.NewReader(input)
	cmd.WaitDelay = 5 * time.Second
	var out, log strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &log
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", fmt.Errorf("%s gave no answer in %s, nothing stored", argv[0], agentTimeout)
	}
	if err != nil {
		said := strings.TrimSpace(log.String() + "\n" + out.String())
		return "", fmt.Errorf("%s failed, nothing stored: %w\n%s", argv[0], err, said[max(0, len(said)-1000):])
	}
	return out.String(), nil
}
