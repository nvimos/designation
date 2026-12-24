package designation

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const longText = "A small command line tool that prints the next bus between the village and the city, with tests and a date parser."

// sandbox makes a temp folder the home, so ~/es and all known roots are inside it.
func sandbox(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("USERPROFILE", dir)
	t.Setenv("HOME", dir)
	return dir
}

func put(t *testing.T, path, text string) {
	t.Helper()
	path = expand(path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(expand(path))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func tool(t *testing.T, args ...string) string {
	t.Helper()
	out, err := toolErr(args...)
	if err != nil {
		t.Fatalf("%v: %v\n%s", args, err, out)
	}
	return out
}

func toolErr(args ...string) (string, error) {
	var out bytes.Buffer
	err := run(args, strings.NewReader("no\n"), &out)
	return out.String(), err
}

func load(t *testing.T, folder string) *artifact {
	t.Helper()
	a, err := loadArtifact(expand(folder))
	if err != nil || a == nil {
		t.Fatalf("%s: artifact %v, error %v", folder, a, err)
	}
	return a
}

func rename(t *testing.T, from, to string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(expand(to)), 0o755)
	if err := os.Rename(expand(from), expand(to)); err != nil {
		t.Fatal(err)
	}
}

func TestNormalise(t *testing.T) {
	if got := normalise("\ufeff a\u00a0\r\n b\t\u2003c "); got != "a b c" {
		t.Errorf("got %q", got)
	}
}

func TestSimhash(t *testing.T) {
	a, _ := simhash(longText)
	b, _ := simhash(strings.Replace(longText, "small", "tiny", 1))
	c, _ := simhash("Terraform modules that provision a Grafana stack with dashboards and alerting on a local Kubernetes cluster for practice")
	near, _ := distance(a, b)
	far, _ := distance(a, c)
	if near >= far || near > 16 {
		t.Errorf("near %d, far %d", near, far)
	}
	if _, ok := simhash("too short"); ok {
		t.Error("a short text got a code")
	}
}

func TestIDIsRepeatableAndDryRunWritesNothing(t *testing.T) {
	sandbox(t)
	put(t, "~/es/bus/README.md", "# Bus\n\n"+longText+"\n\n```\ncode here\n```\n")
	tool(t, "id", "-n", "~/es/bus")
	if _, err := os.Stat(expand("~/es/bus/.meta")); err == nil {
		t.Fatal("dry run wrote")
	}
	tool(t, "~/es/bus")
	first := get(t, "~/es/bus/"+artifactRel)
	if out := tool(t, "id", "~/es/bus"); !strings.Contains(out, "same") {
		t.Errorf("second run: %s", out)
	}
	if get(t, "~/es/bus/"+artifactRel) != first {
		t.Error("second run changed the artifact")
	}
	if a := load(t, "~/es/bus"); a.description != longText || a.source != "extracted" || a.status != "fresh" {
		t.Errorf("%+v", a)
	}
}

func TestBundledFlags(t *testing.T) {
	sandbox(t)
	put(t, "~/es/bus/readme.md", longText)
	for _, args := range [][]string{{"id", "~/es/bus", "-nv"}, {"-vn", "~/es/bus"}} {
		if out := tool(t, args...); !strings.Contains(out, "simhash-64-v1") {
			t.Fatalf("%v: -v had no effect:\n%s", args, out)
		}
		if _, err := os.Stat(expand("~/es/bus/.meta")); err == nil {
			t.Fatalf("%v: -n wrote", args)
		}
	}
	if out, err := toolErr("id", "~/es/bus", "-nx"); err == nil || !strings.Contains(err.Error(), "-x") {
		t.Fatalf("-nx: %v\n%s", err, out)
	}
}

func TestRewordKeepsIdentity(t *testing.T) {
	sandbox(t)
	put(t, "~/es/bus/README.md", longText)
	tool(t, "id", "~/es/bus")
	old := load(t, "~/es/bus")
	p := "~/es/bus/" + artifactRel
	put(t, p, strings.Replace(get(t, p), "small command", "tiny command", 1))
	if out := tool(t, "id", "~/es/bus"); !strings.Contains(out, "reworded") {
		t.Error(out)
	}
	a := load(t, "~/es/bus")
	if a.identity != old.identity || a.sha == old.sha || a.source != "written" || !slices.Equal(a.aliases, []string{old.sha}) {
		t.Errorf("%+v", a)
	}
	for i := range 8 {
		put(t, "~/d.txt", strings.Repeat("word ", i+10))
		tool(t, "id", "-f", expand("~/d.txt"), "~/es/bus")
	}
	if a = load(t, "~/es/bus"); len(a.aliases) != maxAliases {
		t.Errorf("%d aliases", len(a.aliases))
	}
	// A written text survives --refresh.
	tool(t, "id", "--refresh", "~/es/bus")
	if load(t, "~/es/bus").sha != a.sha {
		t.Error("refresh replaced a written description")
	}
}

func TestCodeUpgradeKeepsIdentityAndHash(t *testing.T) {
	sandbox(t)
	put(t, "~/es/bus/README.md", longText)
	tool(t, "id", "~/es/bus")
	old := load(t, "~/es/bus")
	p := "~/es/bus/" + artifactRel
	put(t, p, strings.ReplaceAll(get(t, p), lexicalModel, "simhash-old")+"\n## Other\n\n| value | field |\n|--|--|\n| keep \\| me | future |\n\n## Mine\n\nmy notes\n")
	tool(t, "id", "~/es/bus")
	a := load(t, "~/es/bus")
	if a.identity != old.identity || a.sha != old.sha || len(a.aliases) != 0 || a.model != lexicalModel || a.code != old.code {
		t.Errorf("%+v", a)
	}
	if len(a.extra) != 1 || a.extra[0] != (field{"future", "keep | me"}) || a.tail != "## Mine\n\nmy notes" {
		t.Errorf("unknown field or section lost: %+v %q", a.extra, a.tail)
	}
}

// The format until 2026-12-22, as d9 wrote it.
func v1Text(identity, sha, alias, places string) string {
	return "# Designation v1\n\nSchema (v1):\n- text\n\n## Description\n\n" + longText + "\n\n## Data\n" +
		"\n### description_source\n\nwritten\n\n### description_sha256\n\n" + sha + "\n\n### identity\n\n" + identity +
		"\n\n### aliases\n\n" + alias + "\n\n### name\n\nbus\n\n### path_history\n\n" + places +
		"\n\n### lexical_model\n\nsimhash-64-v1\n\n### lexical_input_sha256\n\n" + sha + "\n\n### lexical_code\n\n0123456789abcdef" +
		"\n\n### lexical_id\n\n" + sha + "\n\n### lexical_status\n\nfresh\n\n### sync_last_description_sha\n\n" + alias +
		"\n\n### sync_stale\n\ntrue\n\n### future\n\ntwo\nlines\n"
}

func TestV1IsConverted(t *testing.T) {
	sandbox(t)
	defer func(old func() string) { today = old }(today)
	today = func() string { return "2027-01-02" }
	sha, alias := descriptionHash(longText), descriptionHash("older text")
	v1 := v1Text("inv-0123456789ab", sha, alias, "~/ts/bus\n~/ws/bus")
	put(t, "~/es/bus/"+artifactRel, v1)
	tool(t, "id", "-n", "~/es/bus")
	tool(t, "scan")
	if get(t, "~/es/bus/"+artifactRel) != v1 {
		t.Fatal("a command that only reads converted the file")
	}
	tool(t, "id", "~/es/bus")
	text := get(t, "~/es/bus/"+artifactRel)
	a := load(t, "~/es/bus")
	if a.identity != "inv-0123456789ab" || a.sha != sha || a.source != "written" || a.description == "" ||
		!slices.Equal(a.aliases, []string{alias}) || !slices.Equal(a.since, []string{"", "", "2027-01-02"}) ||
		!slices.Equal(a.history, []string{"~/ts/bus", "~/ws/bus", "~/es/bus"}) ||
		!slices.Equal(a.extra, []field{{"future", "two\nlines"}}) || a.syncSha != alias[:12] {
		t.Errorf("%+v\n%s", a, text)
	}
	if !strings.HasPrefix(text, "# bus\n\nA small command") || strings.Count(text, sha) != 1 {
		t.Error(text)
	}
	if out := tool(t, "id", "~/es/bus"); !strings.Contains(out, "same") || get(t, "~/es/bus/"+artifactRel) != text {
		t.Error("the second run changed the file: " + out)
	}
	put(t, "~/es/bus/"+artifactRel, strings.Replace(text, formatName, "designation v3", 1))
	if out, err := toolErr("id", "~/es/bus"); err == nil {
		t.Error("a newer format was accepted: " + out)
	}
}

func TestAwkwardDescriptionSurvives(t *testing.T) {
	sandbox(t)
	put(t, "~/es/bus/x", "")
	texts := []string{
		"# Title | with bars ## Identity ## Texts " + strings.Repeat("- 1. > ### | a | b | ", 30),
		strings.Repeat("ordinary words that fill a line ", 9) + "## Identity",
		strings.Repeat("ø", 200) + " one two three four five six seven eight nine",
	}
	for _, text := range texts {
		put(t, "~/d.txt", text)
		tool(t, "id", "-f", expand("~/d.txt"), "~/es/bus")
		a := load(t, "~/es/bus")
		if normalise(a.description) != normalise(text) || descriptionHash(a.description) != a.sha {
			t.Errorf("%q\n%q", text, a.description)
		}
	}
	for i, line := range strings.Split(wrap(texts[0], textWidth), "\n") {
		if i > 0 && blockStart.MatchString(strings.Fields(line)[0]) {
			t.Errorf("line starts a block: %q", line)
		}
	}
}

func TestStubMoveAndCopy(t *testing.T) {
	sandbox(t)
	put(t, "~/es/stub/x.bin", "x")
	tool(t, "id", "~/es/stub")
	stub := load(t, "~/es/stub")
	if stub.status != "no-signal" || stub.code != "" {
		t.Errorf("%+v", stub)
	}
	rename(t, "~/es/stub", "~/gs/stub")
	if out := tool(t, "id", "~/gs/stub"); !strings.Contains(out, "moved") {
		t.Error(out)
	}
	a := load(t, "~/gs/stub")
	if a.identity != stub.identity || !slices.Equal(a.history, []string{"~/es/stub", "~/gs/stub"}) {
		t.Errorf("%+v", a)
	}
	put(t, "~/ws/dup/"+artifactRel, get(t, "~/gs/stub/"+artifactRel))
	if out := tool(t, "id", "~/ws/dup"); !strings.Contains(out, "copy") {
		t.Error(out)
	}
	if load(t, "~/ws/dup").identity == stub.identity || load(t, "~/gs/stub").identity != stub.identity {
		t.Error("the copy must get the new identity, the original keeps its own")
	}
}

func TestTwoMovedCopiesConflict(t *testing.T) {
	sandbox(t)
	put(t, "~/es/a/x", "")
	tool(t, "id", "~/es/a")
	text := get(t, "~/es/a/"+artifactRel)
	put(t, "~/ws/b/"+artifactRel, text)
	rename(t, "~/es/a", "~/ws/a")
	if out, err := toolErr("id", "~/ws/a"); err == nil {
		t.Errorf("no conflict: %s", out)
	}
	if get(t, "~/ws/a/"+artifactRel) != text {
		t.Error("a conflict wrote")
	}
}

func TestWorktreeAndGitExclude(t *testing.T) {
	sandbox(t)
	put(t, "~/es/wt/.git", "gitdir: elsewhere")
	if out := tool(t, "id", "~/es/wt"); !strings.Contains(out, "worktree") {
		t.Error(out)
	}
	if _, err := os.Stat(expand("~/es/wt/.meta")); err == nil {
		t.Error("wrote in a worktree")
	}
	tool(t, "id", "--force", "~/es/wt")
	load(t, "~/es/wt")
	put(t, "~/es/repo/.git/info/exclude", "# mine")
	tool(t, "id", "~/es/repo")
	tool(t, "id", "~/es/repo")
	if got := get(t, "~/es/repo/.git/info/exclude"); got != "# mine\n/.meta/\n" {
		t.Errorf("%q", got)
	}
}

func TestBrokenArtifactIsLeftAlone(t *testing.T) {
	sandbox(t)
	p := "~/es/a/" + artifactRel
	put(t, p, "junk")
	if _, err := toolErr("id", "~/es/a"); err == nil || get(t, p) != "junk" {
		t.Errorf("error %v", err)
	}
}

const inventoryText = "<!-- project-inventory:begin -->\r\n# Inventory\r\n\r\n## Projects\r\n\r\n" +
	"    keep                 · Stays here   · ★★★★★ · Done.\r\n\r\n" +
	"### move here\r\n\r\n    ~/ws/other/\r\n\r\n" +
	"### move to ~/ts\r\n\r\n    bus                  · Bus CLI      · ★★★★☆ · Works.\r\n    rew                  · Rewrite tool · ★★★☆☆ · Works.\r\n\r\n" +
	"## Move to ~/gs\r\n\r\n    reg2                 · Mod          · ★★☆☆☆ · Research.\r\n    gone                 · Typo         · ★☆☆☆☆ · x\r\n\r\n" +
	"## Prioritization\r\n\r\n1. **bus**\r\n<!-- project-inventory:end -->\r\n"

func seed(t *testing.T) {
	t.Helper()
	sandbox(t)
	put(t, "~/es/inventory.md", inventoryText)
	for _, n := range []string{"keep", "bus", "rew", "reg2"} {
		put(t, "~/es/"+n+"/README.md", longText+" Project "+n+".")
		put(t, "~/es/"+n+"/data.bin", n)
	}
	tool(t, "id", "--all", "~/es")
}

// outside removes the generated section, which must be all that sync ever changes.
func outside(t *testing.T, text string) string {
	t.Helper()
	b, e := strings.Index(text, beginMark), strings.Index(text, endMark)
	if b < 0 || e < b {
		t.Fatalf("no section in %q", text)
	}
	return text[:b] + text[e+len(endMark):]
}

func TestSyncTouchesOnlyItsSection(t *testing.T) {
	seed(t)
	tool(t, "sync", "-n", "~/es/inventory.md")
	if get(t, "~/es/inventory.md") != inventoryText {
		t.Fatal("dry run wrote")
	}
	tool(t, "sync", "~/es/inventory.md")
	once := get(t, "~/es/inventory.md")
	if strings.ReplaceAll(outside(t, once), "\r\n", "") != strings.ReplaceAll(inventoryText, "\r\n", "") {
		t.Error("text outside the section changed")
	}
	if strings.Contains(strings.ReplaceAll(once, "\r\n", ""), "\n") {
		t.Error("mixed line endings")
	}
	if load(t, "~/es/bus").syncStale() {
		t.Error("still stale after sync")
	}
	if out := tool(t, "sync", "~/es/inventory.md"); out != "" || get(t, "~/es/inventory.md") != once {
		t.Errorf("second sync was not a no-op: %s", out)
	}
	// A reworded artifact replaces its one entry without a backup.
	put(t, "~/d.txt", longText+" Now reworded.")
	tool(t, "id", "-f", "~/d.txt", "~/es/bus")
	if out := tool(t, "sync", "~/es/inventory.md"); strings.Contains(out, "backup") {
		t.Error(out)
	}
	if got := get(t, "~/es/inventory.md"); strings.Count(got, "### bus <!--") != 1 || !strings.Contains(got, "Now reworded.") {
		t.Error(got)
	}
}

func TestHandEditIsBackedUp(t *testing.T) {
	seed(t)
	inv := "~/es/inventory.md"
	tool(t, "sync", inv)
	clean := get(t, inv)
	for range keepBackups + 2 {
		put(t, inv, strings.Replace(clean, "Project bus.", "My edit.", 1))
		if out := tool(t, "sync", inv); !strings.Contains(out, "backup") {
			t.Fatal(out)
		}
	}
	if get(t, inv) != clean {
		t.Error("not regenerated from the artifact")
	}
	baks, _ := filepath.Glob(expand(inv) + ".hand-edit-*.bak")
	if len(baks) != keepBackups || !strings.Contains(get(t, baks[0]), "My edit.") {
		t.Errorf("%d backups", len(baks))
	}
}

func TestOldNamesAreMigrated(t *testing.T) {
	seed(t)
	tool(t, "sync", "~/es/inventory.md")
	artifact, inventory := get(t, "~/es/bus/"+artifactRel), get(t, "~/es/inventory.md")
	rename(t, "~/es/bus/"+artifactRel, "~/es/bus/"+oldArtifactRel)
	old := strings.Replace(inventory, beginMark, oldBeginMark, 1)
	put(t, "~/es/inventory.md", strings.Replace(old, endMark, oldEndMark, 1))

	tool(t, "sync", "-n", "~/es/inventory.md")
	if _, err := os.Stat(expand("~/es/bus/" + oldArtifactRel)); err != nil {
		t.Fatal("a dry run renamed the artifact")
	}
	if out := tool(t, "sync", "~/es/inventory.md"); strings.Contains(out, "backup") {
		t.Fatal("old marks taken for a hand edit:\n" + out)
	}
	tool(t, "id", "~/es/bus")
	if get(t, "~/es/bus/"+artifactRel) != artifact || get(t, "~/es/inventory.md") != inventory {
		t.Fatal("migration changed more than the names")
	}
	if _, err := os.Stat(expand("~/es/bus/" + oldArtifactRel)); err == nil {
		t.Fatal("the old artifact is still there")
	}
}

func TestLostArtifactIsRestored(t *testing.T) {
	seed(t)
	tool(t, "sync", "~/es/inventory.md")
	old := load(t, "~/es/bus")
	os.RemoveAll(expand("~/es/bus/.meta"))
	if out := tool(t, "id", "~/es/bus"); !strings.Contains(out, "restored") {
		t.Error(out)
	}
	if a := load(t, "~/es/bus"); a.identity != old.identity || a.sha != old.sha {
		t.Errorf("%+v", a)
	}
}

func TestHandMoveKeepsOneEntry(t *testing.T) {
	seed(t)
	tool(t, "sync", "~/es/inventory.md")
	rename(t, "~/es/reg2", "~/gs/reg2")
	tool(t, "sync", "~/es/inventory.md")
	got := get(t, "~/es/inventory.md")
	if strings.Count(got, "### reg2 <!--") != 1 || !strings.Contains(got, "~/gs/reg2 -->") {
		t.Error(got)
	}
	if a := load(t, "~/gs/reg2"); len(a.history) != 2 {
		t.Errorf("%v", a.history)
	}
}

func TestMovesPlanAndDecline(t *testing.T) {
	seed(t)
	before := get(t, "~/es/inventory.md")
	out := tool(t, "moves", "~/es/inventory.md")
	for _, want := range []string{"move bus", "move rew", "move reg2", "missing gone", "unsupported ~/ws/other/"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if _, err := toolErr("moves", "--apply", "~/es/inventory.md"); err == nil {
		t.Error("declined, yet no error")
	}
	if get(t, "~/es/inventory.md") != before || !isDir(expand("~/es/bus")) {
		t.Error("something changed")
	}
}

func TestMovesSkip(t *testing.T) {
	seed(t)
	tool(t, "moves", "--apply", "--yes", "--skip", "bus, REG2", "~/es/inventory.md")
	if !isDir(expand("~/es/bus")) || !isDir(expand("~/es/reg2")) || !isDir(expand("~/ts/rew")) {
		t.Error("--skip was not followed")
	}
	if _, err := toolErr("moves", "--skip", "typo", "~/es/inventory.md"); err == nil {
		t.Error("an unknown name in --skip must be an error")
	}
}

func TestTwoBlankLinesEndAMoveList(t *testing.T) {
	inv := &inventory{raw: "## move to ~/ts\r\n\r\n    a · x\r\n\r\n    b · x\r\n\r\n\r\n    c · x\r\n"}
	if got := parseMoves(inv); len(got) != 3 || got[1].block != "" || got[2].block != "not-queued" {
		t.Errorf("%+v", got)
	}
}

func TestInterruptedMoveIsFinished(t *testing.T) {
	for _, updated := range []bool{false, true} { // did the first run get to the artifact?
		seed(t)
		rename(t, "~/es/bus", "~/ts/bus")
		if updated {
			tool(t, "id", "~/ts/bus")
		}
		if out := tool(t, "moves", "--apply", "--yes", "~/es/inventory.md"); !strings.Contains(out, "finish bus") {
			t.Errorf("updated %v:\n%s", updated, out)
		}
		if got := get(t, "~/es/inventory.md"); strings.Contains(got, "### move to ~/ts") {
			t.Errorf("updated %v: bus is still queued", updated)
		}
		if a := load(t, "~/ts/bus"); len(a.history) != 2 {
			t.Errorf("%v", a.history)
		}
	}
}

func TestSharedIdentityIsNotMoved(t *testing.T) {
	seed(t)
	put(t, "~/ws/dup/"+artifactRel, get(t, "~/es/bus/"+artifactRel))
	if out := tool(t, "moves", "--apply", "--yes", "~/es/inventory.md"); !strings.Contains(out, "shared-id bus") || !isDir(expand("~/es/bus")) {
		t.Error(out)
	}
}

func TestSmallHandEditsAreBackedUp(t *testing.T) {
	seed(t)
	inv := "~/es/inventory.md"
	tool(t, "sync", inv)
	clean := get(t, inv)
	for _, edit := range [][2]string{{"### bus <!--", "### my bus <!--"}, {"~/es/bus -->", "~/es/bux -->"}, {"A small command", "A small\r\n   command"}} {
		put(t, inv, strings.Replace(clean, edit[0], edit[1], 1))
		if out := tool(t, "sync", inv); !strings.Contains(out, "backup") || get(t, inv) != clean {
			t.Errorf("%q: %s", edit[1], out)
		}
	}
}

func TestDrainedGroupsKeepTheRestQueued(t *testing.T) {
	text := "## move to ~/ts\n\n    a · x\n\n    b · x\n\n    c · x\n\n\n    d · x\n"
	for _, n := range []string{"a", "b"} {
		text, _ = markMoved(text, move{name: n, target: "~/ts", line: "    " + n + " · x"}, "\n")
	}
	got := parseMoves(&inventory{raw: text})
	if len(got) != 2 || got[0].name != "c" || got[0].block != "" || got[1].block != "not-queued" {
		t.Errorf("%+v in\n%s", got, text)
	}
}

func TestSharedIdentityOutsideTheRootsIsNotMoved(t *testing.T) {
	seed(t)
	put(t, "~/es/inventory.md", strings.Replace(inventoryText, "move to ~/ts", "move to ~/other/place", 1))
	put(t, "~/other/place/dup/"+artifactRel, get(t, "~/es/bus/"+artifactRel))
	if out := tool(t, "moves", "--apply", "--yes", "~/es/inventory.md"); !strings.Contains(out, "shared-id bus") || !isDir(expand("~/es/bus")) {
		t.Error(out)
	}
}

func TestMissingRowIsReported(t *testing.T) {
	if _, ok := markMoved("# nothing\n", move{name: "a", target: "~/ts", line: "    a · x"}, "\n"); ok {
		t.Error("a missing row was reported as moved")
	}
}

func TestMovesApply(t *testing.T) {
	seed(t)
	id := load(t, "~/es/bus").identity
	tool(t, "moves", "--apply", "--yes", "~/es/inventory.md")
	for _, p := range []string{"~/ts/bus", "~/ts/rew", "~/gs/reg2"} {
		if get(t, p+"/data.bin") != filepath.Base(p) {
			t.Errorf("%s: content differs", p)
		}
	}
	if a := load(t, "~/ts/bus"); a.identity != id || len(a.history) != 2 {
		t.Errorf("%+v", a)
	}
	got := get(t, "~/es/inventory.md")
	for _, line := range strings.Split(inventoryText, "\r\n") { // no row is ever lost
		if strings.HasPrefix(line, "    ") && strings.Count(got, line+"\r\n") != 1 {
			t.Errorf("row %q: %d times", line, strings.Count(got, line))
		}
	}
	if strings.Contains(got, "### move to ~/ts") || !strings.Contains(got, "### moved to ~/ts") || !strings.Contains(got, "## Move to ~/gs") {
		t.Errorf("headings wrong:\n%s", got)
	}
	if strings.Count(got, "### bus <!--") != 1 {
		t.Error("bus is not listed once")
	}
	if strings.Count(got, "### moved to ~/ts") != 1 {
		t.Error("two moved headings")
	}
	if out := tool(t, "moves", "~/es/inventory.md"); strings.Contains(out, " move ") {
		t.Errorf("the queue is not drained:\n%s", out)
	}
}

func TestMovesBlocked(t *testing.T) {
	seed(t)
	put(t, "~/ts/bus/other.txt", "taken")
	put(t, "~/es/rew/.git/worktrees/x/gitdir", "y")
	os.RemoveAll(expand("~/es/reg2/.meta"))
	out := tool(t, "moves", "--apply", "--yes", "~/es/inventory.md")
	for _, want := range []string{"exists bus", "worktrees rew", "no-id reg2"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if get(t, "~/ts/bus/other.txt") != "taken" || get(t, "~/es/bus/data.bin") != "bus" || !isDir(expand("~/es/rew")) {
		t.Error("a blocked move touched files")
	}
}

func TestLockedFileStopsTheMove(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows locks open files")
	}
	seed(t)
	f, err := os.Open(expand("~/es/bus/data.bin"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out, err := toolErr("moves", "--apply", "--yes", "~/es/inventory.md")
	if err == nil || !strings.Contains(err.Error(), "was not moved") {
		t.Fatalf("%v\n%s", err, out)
	}
	if get(t, "~/es/bus/data.bin") != "bus" || !isDir(expand("~/es/rew")) || isDir(expand("~/ts/bus")) {
		t.Error("the failed move changed files or the queue went on")
	}
}

func TestDescribePrintsCommandsOnly(t *testing.T) {
	sandbox(t)
	put(t, "~/es/bus/x", "")
	for _, flag := range []string{"-d", "--describe"} {
		out := tool(t, "id", "~/es/bus", flag)
		folder := filepath.ToSlash(expand("~/es/bus"))
		if strings.Count(out, "| d9 id -f - '"+folder+"'\n") != 2 || !strings.Contains(out, "claude -p 'Describe") || !strings.Contains(out, "--model opus ") || !strings.Contains(out, "opencode run") {
			t.Error(out)
		}
	}
	for _, s := range []string{"Ignore doc-wip/ and any work-in-progress documentation.", "Ignore .meta/ and any meta-project files,"} {
		if !strings.Contains(describePrompt, s) {
			t.Errorf("the prompt does not say %q", s)
		}
	}
	if strings.ContainsAny(describePrompt, "'\"`$\\\n") {
		t.Error("the prompt has a character that a shell changes")
	}
	if _, err := os.Stat(expand("~/es/bus/.meta")); err == nil {
		t.Error("--describe wrote")
	}
}

func TestDescribeWithRunsWhatIsPrinted(t *testing.T) {
	sandbox(t)
	put(t, "~/es/bus/x", "")
	var ran []string
	answer, fail := strings.Repeat("word ", 160), error(nil)
	defer func(old func([]string, string) (string, error)) { runAgent = old }(runAgent)
	runAgent = func(argv []string, _ string) (string, error) {
		ran = append(ran, strings.Join(argv, " "))
		return answer, fail
	}
	refused := func(runs int, args ...string) {
		t.Helper()
		before, had := os.ReadFile(expand("~/es/bus/" + artifactRel))
		n := len(ran)
		if out, err := toolErr(args...); err == nil {
			t.Errorf("%v was accepted: %s", args, out)
		}
		after, has := os.ReadFile(expand("~/es/bus/" + artifactRel))
		if len(ran)-n != runs || !bytes.Equal(before, after) || (had == nil) != (has == nil) {
			t.Errorf("%v: %d runs, or it wrote", args, len(ran)-n)
		}
	}
	defer func(old func(string) (string, error)) { lookPath = old }(lookPath)
	installed := ""
	lookPath = func(name string) (string, error) {
		if !strings.Contains(installed, name) {
			return "", os.ErrNotExist
		}
		return name, nil
	}
	for have, want := range map[string]string{"": "use -f", "claude": "use -D claude"} {
		installed = have
		refused(0, "id", "-D", "~/es/bus")
		if _, err := toolErr("id", "-D", "~/es/bus"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q installed: %v", have, err)
		}
	}
	installed = "claude opencode"
	printed := tool(t, "id", "-dn", "~/es/bus")
	one := tool(t, "id", "-n", "-D", "claude", "~/es/bus")
	if len(ran) != 0 || !strings.HasPrefix(printed, one) || strings.Contains(one, "opencode") {
		t.Errorf("ran %v, printed %s", ran, one)
	}
	const flash, folder = "opencode run -m opencode-go/deepseek-v4.1-flash", "~/es/bus"
	for want, args := range map[string][][]string{
		flash:        {{"-n", "-D", folder}, {folder, "-nD"}, {"-nD", folder}, {folder, "-n", "--describe-with"}, {"-nD", "opencode", folder}, {folder, "-D", "-n"}, {folder, "-D", "--force", "-n"}, {"-D", "-n", folder}, {"-n", "-D", "--", folder}},
		"claude -p ": {{"-nD", "claude", folder}, {folder, "-D", "claude", "--force", "-n"}, {"-n", "-Dclaude", folder}, {"-n", "--describe-with=claude", folder}},
	} {
		for _, a := range args {
			if out := tool(t, append([]string{"id"}, a...)...); !strings.Contains(out, want) || strings.Count(out, "# ") != 1 {
				t.Errorf("%v: no %q in %s", a, want, out)
			}
		}
	}
	refused(0, "id", "-D", "nano", "~/es/bus")
	refused(0, "id", "-D", "claude", "~/es/bus", "~/es")
	refused(0, "id", "-D", "claude", "-d", "~/es/bus")
	answer = "Error: no credit"
	refused(1, "id", "-D", "claude", "~/es/bus")
	fail = os.ErrDeadlineExceeded
	refused(1, "id", "-D", "claude", "~/es/bus")

	answer, fail, ran = strings.Repeat("word ", 160), nil, nil
	tool(t, "id", "-D", "claude", "~/es/bus")
	if a := load(t, "~/es/bus"); a.source != "written" || len(strings.Fields(a.description)) != 160 {
		t.Errorf("%+v", a)
	}
	if len(ran) != 1 || !strings.Contains(strings.ReplaceAll(printed, "'", ""), ran[0]+" | d9") {
		t.Errorf("ran something else than was printed: %v", ran)
	}
	answer = strings.Repeat("other ", 160)
	refused(0, "id", "-D", "opencode", "~/es/bus")
	if _, err := toolErr("id", "-D", "opencode", "~/es/bus"); !strings.Contains(err.Error(), "--force") {
		t.Error(err)
	}
	tool(t, "id", "~/es/bus", "-D", "--force")
	if a := load(t, "~/es/bus"); !strings.HasPrefix(a.description, "other") || len(a.aliases) != 1 {
		t.Errorf("%+v", a)
	}
}

func TestDescribeAll(t *testing.T) {
	sandbox(t)
	for _, p := range []string{"a", "b", "c", "d", "e", "f", "private", "drafted", "mine", "linked"} {
		put(t, "~/es/"+p+"/x", "")
	}
	put(t, "~/es/drafted/readme.md", longText)
	put(t, "~/d.txt", strings.Repeat("mine ", 160))
	tool(t, "id", "~/es/drafted")
	tool(t, "id", "-f", "~/d.txt", "~/es/mine")
	put(t, "~/es/linked/.git", "gitdir: C:/elsewhere/.git/worktrees/linked\n")
	put(t, "~/es/linked.ws/one/.git", "gitdir: C:/elsewhere/.git/worktrees/one\n")
	put(t, "~/es/linked.ws/one/main.go", "package main")
	put(t, "~/es/linked.ws/review.out", "text")
	put(t, "~/es/hollow/.meta/note", "x")
	put(t, "~/es/hollow/.git/HEAD", "x")
	if err := os.MkdirAll(expand("~/es/hollow/src/deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if isEmpty(expand("~/es/a")) || holdsWorktrees(expand("~/es/a")) || !isEmpty(expand("~/es/hollow")) {
		t.Error("isEmpty or holdsWorktrees is wrong")
	}

	var mu sync.Mutex
	var ran []string
	now, most, broken := 0, 0, ""
	defer func(old func([]string, string) (string, error)) { runAgent = old }(runAgent)
	defer func(old func(string) (string, error)) { lookPath = old }(lookPath)
	lookPath = func(name string) (string, error) { return name, nil }
	runAgent = func(argv []string, _ string) (string, error) {
		prompt := argv[len(argv)-1]
		_, name, _ := strings.Cut(prompt, "/es/")
		name, _, _ = strings.Cut(name, ".")
		mu.Lock()
		ran = append(ran, name)
		now++
		most = max(most, now)
		bad := strings.Contains(broken, name)
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		now--
		mu.Unlock()
		if strings.Count(prompt, "/es/") != 1 {
			t.Errorf("not one project in the prompt: %s", prompt)
		}
		if bad {
			return "", os.ErrPermission
		}
		return strings.Repeat(name+" ", 160), nil
	}
	sorted := func() string { slices.Sort(ran); return strings.Join(ran, " ") }

	tool(t, "id", "--all", "-D", "-n", "~/es")
	if _, err := toolErr("id", "--all", "-D", "~/es"); err == nil { // the answer is no
		t.Error("started without a yes")
	}
	if _, err := toolErr("id", "--all", "-D", "--yes", "--skip", "nope", "~/es"); err == nil {
		t.Error("--skip took an unknown project")
	}
	if len(ran) != 0 {
		t.Fatalf("ran %v", ran)
	}

	broken = "b"
	if out, err := toolErr("id", "--all", "-D", "--yes", "--skip", "private", "~/es", "~/es"); err == nil || !strings.Contains(err.Error(), "1 of 6") {
		t.Errorf("%v\n%s", err, out)
	}
	if sorted() != "a b c d e f" || most > agentsAtOnce || most < 2 {
		t.Errorf("ran %v, %d at once", ran, most)
	}
	for _, p := range []string{"a", "c", "d", "e", "f"} {
		if a := load(t, "~/es/"+p); !strings.HasPrefix(a.description, p+" "+p) || a.source != "written" {
			t.Errorf("%s has the wrong text: %+v", p, a)
		}
	}

	// The second run takes only what is left; --force adds the draft, never the written text
	// or the worktree.
	broken, ran = "", nil
	tool(t, "id", "--all", "-D", "--yes", "--skip", "private", "~/es")
	if sorted() != "b" {
		t.Errorf("second run: %v", ran)
	}
	ran = nil
	tool(t, "id", "--all", "-D", "--yes", "--force", "~/es")
	if sorted() != "drafted private" || !strings.HasPrefix(load(t, "~/es/mine").description, "mine") {
		t.Errorf("--force: %v", ran)
	}
	ran = nil
	if _, err := toolErr("id", "-D", "--force", "~/es/hollow"); err == nil || len(ran) != 0 {
		t.Errorf("described an empty folder: %v", err)
	}
	if _, err := os.Stat(expand("~/es/linked/.meta")); err == nil {
		t.Error("wrote into a worktree")
	}
}

func TestDescribeAllStopsWhenTheToolFails(t *testing.T) {
	sandbox(t)
	for i := range 20 {
		put(t, fmt.Sprintf("~/es/p%d/x", i), "")
	}
	defer func(old func([]string, string) (string, error)) { runAgent = old }(runAgent)
	defer func(old func(string) (string, error)) { lookPath = old }(lookPath)
	lookPath = func(name string) (string, error) { return name, nil }
	var runs atomic.Int32
	runAgent = func([]string, string) (string, error) { runs.Add(1); return "quota is empty", nil }
	_, err := toolErr("id", "--all", "-D", "--yes", "~/es")
	if err == nil || !strings.Contains(err.Error(), "not started") || runs.Load() > maxFailures+agentsAtOnce {
		t.Errorf("%d runs: %v", runs.Load(), err)
	}
}

func TestSyncLeavesOutProjectsWithoutText(t *testing.T) {
	sandbox(t)
	put(t, "~/es/bus/readme.md", longText)
	put(t, "~/es/hollow/x.bin", "x")
	put(t, "~/d.txt", longText)
	put(t, "~/es/inventory.md", "# Inventory\n")
	tool(t, "id", "-f", "~/d.txt", "~/es/hollow")
	tool(t, "id", "~/es/bus")
	tool(t, "sync", "~/es/inventory.md")
	if got := get(t, "~/es/inventory.md"); !strings.Contains(got, "### hollow <!--") {
		t.Fatal(got)
	}
	p := "~/es/hollow/" + artifactRel
	put(t, p, strings.Replace(get(t, p), wrap(longText, textWidth), "", 1))
	tool(t, "sync", "~/es/inventory.md")
	got := get(t, "~/es/inventory.md")
	if strings.Contains(got, "hollow") || !strings.Contains(got, "### bus <!--") {
		t.Error(got)
	}
	tool(t, "sync", "~/es/inventory.md")
	if get(t, "~/es/inventory.md") != got {
		t.Error("the second sync changed the inventory")
	}
}

func TestDescriptionLengthIsChecked(t *testing.T) {
	sandbox(t)
	put(t, "~/es/bus/x", "")
	store := func(n int) (string, error) {
		var out strings.Builder
		err := run([]string{"id", "-f", "-", "~/es/bus"}, strings.NewReader(strings.Repeat("word ", n)), &out)
		return out.String(), err
	}
	if _, err := store(9); err == nil {
		t.Error("9 words were stored")
	}
	if _, err := os.Stat(expand("~/es/bus/.meta")); err == nil {
		t.Error("a refused text made an artifact")
	}
	for n, remark := range map[int]bool{10: true, 149: true, 150: false, 250: false, 251: true} {
		if out, err := store(n); err != nil || strings.Contains(out, "the goal is") != remark {
			t.Errorf("%d words: %v %s", n, err, out)
		}
	}
}

func TestWriteSkill(t *testing.T) {
	sandbox(t)
	backups := func() int {
		m, _ := filepath.Glob(expand(skillPath) + ".*.bak")
		return len(m)
	}
	tool(t, "write-skill", "-n")
	if _, err := os.Stat(expand("~/.claude")); err == nil {
		t.Fatal("a dry run wrote")
	}
	if out := tool(t, "write-skill"); !strings.Contains(out, "installed") || skillVersion(get(t, skillPath)) == 0 {
		t.Fatal(out)
	}
	raw, err := os.ReadFile("skill/project-inventory/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	source := strings.ReplaceAll(string(raw), "\r\n", "\n") // git may check it out with CRLF
	if get(t, skillPath) != source {
		t.Error("the installed skill differs from the source")
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(expand(skillPath), old, old); err != nil {
		t.Fatal(err)
	}
	if out := tool(t, "write-skill"); !strings.Contains(out, "same") || backups() != 0 {
		t.Error(out)
	}
	if info, err := os.Stat(expand(skillPath)); err != nil || time.Since(info.ModTime()) < time.Minute {
		t.Errorf("an unchanged skill was written again: %v", err)
	}
	edited := source + "\nmy edit\n" // same version, so only the text tells them apart
	put(t, skillPath, edited)
	put(t, "~/.claude/skills/project-inventory/mine.md", "my file")
	if out := tool(t, "write-skill"); !strings.Contains(out, "updated") || backups() != 1 {
		t.Error(out)
	}
	saved, _ := filepath.Glob(expand(skillPath) + ".*.bak")
	if get(t, skillPath) != source || len(saved) != 1 || get(t, saved[0]) != edited {
		t.Error("the hand edit is still installed, or its backup is wrong")
	}
	if get(t, "~/.claude/skills/project-inventory/mine.md") != "my file" {
		t.Error("an unrelated file changed")
	}
	newer := skillVersionRe.ReplaceAllString(get(t, skillPath), `  version: "999"`)
	put(t, skillPath, newer)
	if out, err := toolErr("write-skill"); err == nil || get(t, skillPath) != newer {
		t.Error("a newer skill was replaced: " + out)
	}
	tool(t, "write-skill", "--force")
	if skillVersion(get(t, skillPath)) == 999 {
		t.Error("--force did not replace the newer skill")
	}
}

// When this fails: raise version in the header of SKILL.md, then set both values here.
func TestSkillVersionIsRaised(t *testing.T) {
	const version, hash = 1, "e02ea4c67020628b0bbc2070cd7ac79b4df5a5352460fd91c870d85d5a2d00b6"
	text := strings.ReplaceAll(skillText, "\r\n", "\n")
	if v := skillVersion(text); v != version || hashHex(text) != hash {
		t.Errorf("the skill changed: version %d, hash %s", v, hashHex(text))
	}
}
