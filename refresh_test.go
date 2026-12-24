package designation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const oldTable = "<!-- project-inventory:begin\nvim: tw=170\n-->\n# Project inventory\n\nGenerated: 2026-01-01.\n\n## Projects\n\n" +
	"    bus  · Bus CLI · ★☆☆☆☆ · Old.\n    left · Gone    · ★★☆☆☆ · Its folder is gone.\n\n" +
	"## move to ~/ts\n\n    rew       · Rewrite  tool · ★★★☆☆ · Queued,  keep  my spacing.\n\n\n    idle · Not queued · ★☆☆☆☆ · Old.\n\n" +
	"## moved to ~/gs\n\n    reg2 · Mod · ★★☆☆☆ · Elsewhere.\n\n" +
	"## Prioritization\n\n### Push now\n\n1. **left** - old advice\n\n## My notes\n\nkeep me\n\n<!-- project-inventory:end -->\n"

func refreshSandbox(t *testing.T) (inv string, calls *[]string, answer *string) {
	sandbox(t)
	defer func(old func() string) { t.Cleanup(func() { today = old }) }(today)
	today = func() string { return "2027-01-02" }
	for _, p := range []string{"bus", "rew", "idle", "fresh", "hollow"} {
		put(t, "~/es/"+p+"/readme.md", longText)
	}
	os.Remove(expand("~/es/hollow/readme.md"))
	tool(t, "id", "~/es/bus")
	calls, answer = &[]string{}, new(string)
	*answer = "Sure:\n## Projects\n\nbus · Bus times · ★★★★☆ · Works.\n    idle · Idle thing · ★★☆☆☆ · Small.\n" +
		"    hollow · Empty · ★☆☆☆☆ · No files.\n    fresh · New one · ★★★☆☆ · Just began.\n\n## Prioritization\n\n### Push now\n\n1. **bus** - ship it\n"
	oldRun, oldLook := runAgent, lookPath
	t.Cleanup(func() { runAgent, lookPath = oldRun, oldLook })
	lookPath = func(name string) (string, error) { return name, nil }
	runAgent = func(argv []string, input string) (string, error) {
		*calls = append(*calls, strings.Join(argv, " ")+"\n"+input)
		return *answer, nil
	}
	return "~/es/inventory.md", calls, answer
}

func TestSyncWithAnAgent(t *testing.T) {
	inv, calls, _ := refreshSandbox(t)
	before := strings.ReplaceAll(oldTable, "\n", "\r\n")
	put(t, inv, before)
	for want, args := range map[string][]string{
		"# opencode": {"sync", "-n", "-D", inv}, "# claude": {"sync", inv, "-D", "claude", "-n"}, "\n\n# opencode": {"sync", "-dn", inv},
	} {
		if out := tool(t, args...); !strings.Contains(out, want) || !strings.Contains(out, "d9 sync --brief '") {
			t.Errorf("%v: %s", args, out)
		}
	}
	if _, err := toolErr("sync", "-D", inv); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Errorf("an existing table was not refused: %v", err)
	}
	if len(*calls) != 0 || get(t, inv) != before {
		t.Fatal("something ran or was written")
	}

	tool(t, "sync", "-D", "--force", inv)
	got := strings.ReplaceAll(get(t, inv), "\r\n", "\n")
	if strings.Count(get(t, inv), "\n") != strings.Count(get(t, inv), "\r\n") {
		t.Error("mixed line endings")
	}
	outside, _, _ := strings.Cut(got, beginMark)
	want := "<!-- project-inventory:begin\nvim: tw=170\n-->\n# Project inventory\n\nGenerated: 2027-01-02.\n\n## Projects\n\n" +
		"    bus       · Bus times     · ★★★★☆ · Works.\n    fresh     · New one       · ★★★☆☆ · Just began.\n    hollow    · Empty         · ★☆☆☆☆ · No files.\n\n" +
		"## move to ~/ts\n\n    rew       · Rewrite  tool · ★★★☆☆ · Queued,  keep  my spacing.\n\n\n    idle      · Idle thing    · ★★☆☆☆ · Small.\n\n" +
		"## moved to ~/gs\n\n    reg2 · Mod · ★★☆☆☆ · Elsewhere.\n\n" +
		"## Prioritization\n\n### Push now\n\n1. **bus** - ship it\n\n## My notes\n\nkeep me\n\n"
	if strings.TrimSpace(outside) != strings.TrimSpace(want) {
		t.Errorf("got\n%s\nwant\n%s", outside, want)
	}
	if !strings.Contains(got, "### bus <!-- inv-") || !strings.HasSuffix(got, outerEnd+"\n") {
		t.Error("the descriptions or the end mark are missing")
	}
	backups, _ := filepath.Glob(expand(inv) + ".*.bak")
	if len(backups) != 1 {
		t.Errorf("%d backups", len(backups))
	}
	brief := (*calls)[0]
	for _, s := range []string{"opencode run", "### rew\n\nrow: no", "### hollow\n\nrow: yes\nkind: empty", "| ★★★★★ |", "old advice", "current row: Bus CLI", "description: A small command"} {
		if !strings.Contains(brief, s) {
			t.Errorf("the prompt lacks %q", s)
		}
	}
	// A second time, with the descriptions in the file.
	again := get(t, inv)
	tool(t, "sync", "-D", "--force", inv)
	if get(t, inv) != again {
		t.Error("the same answer changed the file")
	}
}

func TestSyncRefusesABadAnswer(t *testing.T) {
	inv, _, answer := refreshSandbox(t)
	put(t, inv, oldTable)
	tool(t, "sync", inv)
	before, good := get(t, inv), *answer
	for _, edit := range [][2]string{
		{"    fresh · New one · ★★★☆☆ · Just began.\n", ""},
		{"    fresh ·", "    fresher ·"},
		{"    fresh ·", "    bus ·"},
		{"★★☆☆☆", "★★☆☆"},
		{"★★☆☆☆", "★☆★☆☆"},
		{"## Prioritization", "## Priorities"},
		{"### Push now", "### move to ~/as\n\n    bus · x"},
		{"### Push now", "## move to ~/as"},
		{"1. **bus**", "<!-- designation:end -->"},
		{"## Projects", "Quota is empty"},
	} {
		if *answer = strings.Replace(good, edit[0], edit[1], 1); *answer == good {
			t.Fatalf("%q does nothing", edit[0])
		}
		if out, err := toolErr("sync", "-D", "--force", inv); err == nil {
			t.Errorf("%q was accepted: %s", edit[1], out)
		}
		if get(t, inv) != before {
			t.Fatalf("%q changed the file", edit[1])
		}
	}
}

func TestSyncMakesANewInventory(t *testing.T) {
	inv, _, answer := refreshSandbox(t)
	*answer = strings.Replace(*answer, "## Projects\n", "## Projects\n\nrew · Rewrite tool · ★★★☆☆ · Works.\n", 1)
	tool(t, "sync", "-D", inv) // no --force: there is nothing yet
	got := get(t, inv)
	if !strings.Contains(got, "## Projects\n\n    bus ") || !strings.Contains(got, "Completion is scored") ||
		strings.Index(got, "    rew ") < strings.Index(got, "    fresh ") || !strings.Contains(got, "### bus <!--") {
		t.Error(got)
	}
	put(t, "~/a.md", *answer)
	tool(t, "sync", "-f", "~/a.md", inv)
	if get(t, inv) != got {
		t.Error("-f gave something else than -D")
	}
}
