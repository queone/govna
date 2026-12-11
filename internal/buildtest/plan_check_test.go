package buildtest

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/queone/govna/internal/canon"
)

const (
	planCheckBlockStart = "# --- plan.md check (one fragment in every build script) ---\n"
	planCheckBlockEnd   = "# --- end plan.md check ---\n"
	planCheckPassLine   = "plan.md lines fit and its IE items sit under ### Deferred or ### Open."
)

// TestPlanCheckIsSharedByEveryScript checks that every CODE build script,
// the root one included, carries the same plan.md check block, and that the
// DOC block differs only in skipping the direction rule.
func TestPlanCheckIsSharedByEveryScript(t *testing.T) {
	t.Parallel()
	block := func(t *testing.T, name, text string) string {
		t.Helper()
		start, end := strings.Index(text, planCheckBlockStart), strings.Index(text, planCheckBlockEnd)
		if strings.Count(text, planCheckBlockStart) != 1 || strings.Count(text, planCheckBlockEnd) != 1 || end < start {
			t.Fatalf("%s lacks exactly one plan.md check block", name)
		}
		return text[start : end+len(planCheckBlockEnd)]
	}
	want := block(t, "root build.sh", string(mustRead(t, filepath.Join(repoRoot(t), "build.sh"))))
	for _, stack := range canon.Stacks() {
		files, err := canon.Render(canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: stack, ModulePath: "example.com/widget"})
		if err != nil {
			t.Fatal(err)
		}
		if got := block(t, stack, renderedFile(t, files, "build.sh")); got != want {
			t.Errorf("%s plan.md check block differs from the root build.sh block", stack)
		}
	}
	files, err := canon.Render(canon.Config{Flavor: canon.Doc, RepoName: "handbook"})
	if err != nil {
		t.Fatal(err)
	}
	doc := block(t, "DOC", renderedFile(t, files, "build.sh"))
	code := strings.Replace(want, "\n# plan.md also has no `## Product Direction`, which arch.md holds.", "", 1)
	if doc != strings.Replace(code, "-v direction=1", "-v direction=0", 1) {
		t.Error("DOC plan.md check block differs from the CODE block beyond the direction rule")
	}
}

func renderedFile(t *testing.T, files []canon.File, path string) string {
	t.Helper()
	for _, file := range files {
		if file.Path == path {
			return string(file.Content)
		}
	}
	t.Fatalf("render omits %s", path)
	return ""
}

// planFixture says what a plan check fixture holds at HEAD for plan.md. The
// zero value keeps each runner's default: the rendered stub for a CODE stack,
// and the plan under test for DOC.
type planFixture struct {
	committed string
}

// planCheckRun runs one stack's plan.md check against an uncommitted plan in
// the given fixture and returns the output and exit code.
type planCheckRun func(t *testing.T, plan string, fixture planFixture) (string, int)

// planHead returns a conforming plan.md head, 12 lines long, whose Highest IE
// number used line sits on line 7 and reads highest.
func planHead(highest int) string {
	return fmt.Sprintf("# widget Plan\n\n## Ideas To Explore\n\nIdeas captured for future reference.\n\nHighest IE number used: %d\n\n### Deferred\n\n### Open\n\n", highest)
}

// planCheckFlavor returns the flavor that a planCheckStacks runner name checks.
func planCheckFlavor(name string) canon.Flavor {
	if strings.HasPrefix(name, "DOC") {
		return canon.Doc
	}
	return canon.Code
}

// planCheckStacks returns a runner per stack: a full build and a --markdown
// build for each CODE stack, and prep for DOC, whose only check point it is.
func planCheckStacks() map[string]planCheckRun {
	out := map[string]planCheckRun{}
	for _, p := range markdownModeProfiles() {
		for _, mode := range []string{"full", "markdown"} {
			out[p.stack+" "+mode] = func(t *testing.T, plan string, fixture planFixture) (string, int) {
				t.Helper()
				dir, path := writeNoPackageFixture(t, p), toolchainFreePath(t, p.toolchain)
				if fixture.committed != "" {
					writeBuildFixture(t, filepath.Join(dir, "plan.md"), []byte(fixture.committed), 0o644)
					gitFixture(t, dir, "add", "plan.md")
					gitFixture(t, dir, "commit", "-qm", "commit plan.md")
				}
				writeBuildFixture(t, filepath.Join(dir, "plan.md"), []byte(plan), 0o644)
				var args []string
				if mode == "markdown" {
					args = []string{"--markdown"}
				}
				out, err := runNoPackageBuild(t, dir, path, args...)
				return out, buildExitCode(t, err)
			}
		}
	}
	out["DOC prep"] = func(t *testing.T, plan string, fixture planFixture) (string, int) {
		t.Helper()
		dir := t.TempDir()
		files, err := canon.Render(canon.Config{Flavor: canon.Doc, RepoName: "handbook"})
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			mode := os.FileMode(0o644)
			if strings.HasSuffix(file.Path, ".sh") {
				mode = 0o755
			}
			writeBuildFixture(t, filepath.Join(dir, filepath.FromSlash(file.Path)), file.Content, mode)
		}
		committed := plan
		if fixture.committed != "" {
			committed = fixture.committed
		}
		writeBuildFixture(t, filepath.Join(dir, "plan.md"), []byte(committed), 0o644)
		gitFixture(t, dir, "init", "-q")
		gitFixture(t, dir, "config", "user.name", "Fixture")
		gitFixture(t, dir, "config", "user.email", "fixture@example.com")
		gitFixture(t, dir, "add", ".")
		gitFixture(t, dir, "commit", "-qm", "adopt Govna")
		writeBuildFixture(t, filepath.Join(dir, "plan.md"), []byte(plan), 0o644)
		out, err := run(t, dir, "", "./build.sh", "prep", "--dry-run", "v1.0.0", "Docs release")
		return out, buildExitCode(t, err)
	}
	return out
}

// TestRenderedPlanCheckPerStack runs every stack's plan.md check on a
// conforming plan, on each defect, on each exempt long line, and on an old
// layout before and after the shared conform function.
func TestRenderedPlanCheckPerStack(t *testing.T) {
	t.Parallel()
	head := planHead(1)
	pass := map[string]string{
		"conforming":       head + "- IE1: One.\n  Two.\n",
		"single token":     head + "- IE1: " + strings.Repeat("t", 130) + "\n",
		"pointer only":     head + "- IE1: x\n  → govna/ac1-" + strings.Repeat("p", 110) + ".md\n",
		"fenced line":      head + "```\n" + strings.Repeat("f ", 55) + "f\n```\n",
		"nested fence":     head + "````\n```\n" + strings.Repeat("n ", 55) + "n\n````\n",
		"multibyte at 110": head + strings.Repeat("é", 110) + "\n",
		"prose at 110":     head + strings.Repeat("a ", 54) + "ab\n",
		"multibyte prose":  head + strings.Repeat("é ", 54) + "éé\n",
		"one blank line":   planHead(2) + "- IE1: One.\n\n- IE2: Two.\n",
		"line and no item": planHead(0),
		"fenced items":     planHead(0) + "```\n- IE1: One.\n- IE1: Two.\nHighest IE number used: 9\n```\n",
	}
	old := "# widget Plan\n\n## Ideas To Explore\n\n- IE1: " + strings.Repeat("word ", 30) + "end.\n"
	line := "## Ideas To Explore\n\nHighest IE number used: 1\n\n"
	fail := map[string]string{
		"111 characters": head + strings.Repeat("a ", 55) + "b\n",
		"multibyte 111":  head + strings.Repeat("é ", 55) + "é\n",
		"loose item":     "# widget Plan\n\n" + line + "- IE1: x\n\n### Deferred\n\n### Open\n",
		"missing open":   "# widget Plan\n\n" + line + "### Deferred\n",
		"open first":     "# widget Plan\n\n" + line + "### Open\n\n### Deferred\n",
		"split pointer":  head + "- IE1: x →\n  govna/ac1-a.md\n",
		"old layout":     old,
		"after nested":   head + "````\n```\n````\n" + strings.Repeat("a ", 55) + "b\n",
	}
	for name, runPlan := range planCheckStacks() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			flavor := planCheckFlavor(name)
			conformed, _, _ := canon.ConformPlan(flavor, []byte(old), []byte("# widget Architecture\n"))
			passing := maps.Clone(pass)
			passing["conformed old one"] = string(conformed)
			passing["rendered stub"] = renderedPlanStub(t, flavor)
			for label, plan := range passing {
				out, code := runPlan(t, plan, planFixture{})
				if code != 0 || !strings.Contains(out, planCheckPassLine) {
					t.Errorf("%s: plan check failed (exit %d):\n%s", label, code, out)
				}
			}
			cases := fail
			if flavor == canon.Code {
				cases = map[string]string{"direction": head + "## Product Direction\n\nx\n"}
				maps.Copy(cases, fail)
			}
			for label, plan := range cases {
				out, code := runPlan(t, plan, planFixture{})
				if code == 0 || !strings.Contains(out, "    plan.md:") || !strings.Contains(out, "plan.md check found") {
					t.Errorf("%s: plan check passed or gave no plan.md:<line>: finding (exit %d):\n%s", label, code, out)
				}
			}
		})
	}
}

// renderedPlanStub returns the plan.md that canon renders for flavor.
func renderedPlanStub(t *testing.T, flavor canon.Flavor) string {
	t.Helper()
	config := canon.Config{Flavor: canon.Doc, RepoName: "handbook"}
	if flavor == canon.Code {
		config = canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: "Go", ModulePath: "example.com/widget"}
	}
	files, err := canon.Render(config)
	if err != nil {
		t.Fatal(err)
	}
	stub := renderedFile(t, files, "plan.md")
	if !strings.Contains(stub, "\nHighest IE number used: 0\n\n### Deferred\n") {
		t.Fatalf("%s plan.md stub lacks the Highest IE number used line above ### Deferred:\n%s", flavor, stub)
	}
	return stub
}

// planCheckOneFinding is the count line the check prints for one finding.
const planCheckOneFinding = "plan.md check found 1 issue(s)"

// TestRenderedPlanCheckNumberFindingsPerStack runs every stack's plan.md check
// on a plan.md that holds one IE number or IE spacing defect, and checks the
// finding's line number and text. The Go check must report the same finding
// for each defect it owns, and none for IE spacing, which SpaceIdeas owns.
func TestRenderedPlanCheckNumberFindingsPerStack(t *testing.T) {
	t.Parallel()
	const (
		head = "# widget Plan\n\n## Ideas To Explore\n\n"
		tail = "### Deferred\n\n### Open\n\n"
		one  = "Highest IE number used: 1\n\n"
		two  = "Highest IE number used: 2\n\n"
	)
	cases := []struct {
		name, plan, want string
		spacing          bool
	}{
		{name: "no line", plan: head + tail + "- IE1: One.\n",
			want: `plan.md:3: ## Ideas To Explore lacks a Highest IE number used line; add "Highest IE number used: <N>" above ### Deferred, with the highest IE number ever used`},
		{name: "two lines", plan: head + one + one + tail + "- IE1: One.\n",
			want: "plan.md:7: second Highest IE number used line; keep one line above ### Deferred"},
		{name: "item above the line", plan: head + one + tail + "- IE2: Two.\n",
			want: "plan.md:11: IE2 is above Highest IE number used: 1; raise that line to the highest IE number"},
		{name: "two items with one number", plan: head + two + tail + "- IE2: Two.\n\n- IE2: Again.\n",
			want: "plan.md:13: IE2 repeats the number of an earlier item; number it one above the Highest IE number used line and raise that line"},
		{name: "no blank line", plan: head + two + tail + "- IE1: One.\n  More.\n- IE2: Two.\n", spacing: true,
			want: "plan.md:13: IE item follows the item above with 0 blank lines; keep exactly one blank line between adjacent IE items"},
		{name: "two blank lines", plan: head + two + tail + "- IE1: One.\n\n\n- IE2: Two.\n", spacing: true,
			want: "plan.md:14: IE item follows the item above with 2 blank lines; keep exactly one blank line between adjacent IE items"},
	}
	for _, flavor := range []canon.Flavor{canon.Code, canon.Doc} {
		for _, tc := range cases {
			got := canon.PlanProblems(flavor, []byte(tc.plan))
			if tc.spacing && len(got) != 0 {
				t.Errorf("%s %s: the Go check reported %q, want no finding for IE spacing", flavor, tc.name, got)
			}
			if !tc.spacing && (len(got) != 1 || got[0] != tc.want) {
				t.Errorf("%s %s: the Go check reported %q, want only %q", flavor, tc.name, got, tc.want)
			}
		}
	}
	for name, runPlan := range planCheckStacks() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, tc := range cases {
				out, code := runPlan(t, tc.plan, planFixture{})
				if code == 0 || !strings.Contains(out, "    "+tc.want+"\n") || !strings.Contains(out, planCheckOneFinding) {
					t.Errorf("%s: exit %d, want only the finding %q:\n%s", tc.name, code, tc.want, out)
				}
			}
		})
	}
}

// TestRenderedPlanCheckAgainstHeadPerStack commits a plan.md whose line reads
// 3 and that holds items 1 and 2, then runs every stack's check on uncommitted
// changes: a new item may not take a number at or below the committed line,
// and the line may not drop. It also checks that the comparison is skipped,
// with no git error, when HEAD holds no line and outside a git work tree.
func TestRenderedPlanCheckAgainstHeadPerStack(t *testing.T) {
	t.Parallel()
	const items = "- IE1: One.\n\n- IE2: Two.\n"
	committed := planFixture{committed: planHead(3) + items}
	cases := []struct {
		name, plan, want string
	}{
		{"new item at the committed line", planHead(3) + items + "\n- IE3: Three.\n",
			"plan.md:17: IE3 is a new item, but the committed Highest IE number used is 3; number it one above the line and raise the line"},
		{"new item above a raised line", planHead(4) + items + "\n- IE4: Four.\n", ""},
		{"lowered line", planHead(2) + items, "plan.md:7: Highest IE number used dropped from 3 to 2; restore 3 or a higher number"},
		{"reworded item", planHead(3) + "- IE1: One, reworded.\n\n- IE2: Two.\n", ""},
		{"removed item", planHead(3) + "- IE1: One.\n", ""},
	}
	newItem := planHead(3) + items + "\n- IE3: Three.\n"
	noLine := planFixture{committed: "# widget Plan\n\n## Ideas To Explore\n\n### Deferred\n\n### Open\n\n" + items}
	for name, runPlan := range planCheckStacks() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, tc := range cases {
				out, code := runPlan(t, tc.plan, committed)
				switch {
				case strings.Contains(out, "fatal:"):
					t.Errorf("%s: output holds a git error:\n%s", tc.name, out)
				case tc.want == "" && (code != 0 || !strings.Contains(out, planCheckPassLine)):
					t.Errorf("%s: plan check failed (exit %d):\n%s", tc.name, code, out)
				case tc.want != "" && (code == 0 || !strings.Contains(out, "    "+tc.want+"\n") || !strings.Contains(out, planCheckOneFinding)):
					t.Errorf("%s: exit %d, want only the finding %q:\n%s", tc.name, code, tc.want, out)
				}
			}
			out, code := runPlan(t, newItem, noLine)
			if code != 0 || !strings.Contains(out, planCheckPassLine) || strings.Contains(out, "fatal:") {
				t.Errorf("no line at HEAD: exit %d, want a pass with no git error:\n%s", code, out)
			}
		})
	}
	root := repoRoot(t)
	for _, script := range bareIdentifierScripts() {
		t.Run(script.name+" outside git", func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, script.path)), 0o755)
			writeBuildFixture(t, filepath.Join(dir, "plan.md"), []byte(newItem), 0o644)
			cmd := exec.Command(bash5, "-c", script.loader+"_color_init\n_plan_check\n")
			cmd.Dir = dir
			// The ceiling keeps git from finding a repository above the fixture.
			cmd.Env = append(os.Environ(), "NO_COLOR=1", "TERM=dumb", "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir))
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(out), planCheckPassLine) || strings.Contains(string(out), "fatal:") {
				t.Errorf("plan check outside a git work tree: %v, want a pass with no git error:\n%s", err, out)
			}
		})
	}
}

// TestGoPrepStopsOnPlanCheckFinding checks that Go prep, in the rendered Go
// script and in the root script, runs the plan.md check before any write: an
// IE item above the line stops a real prep and a dry run, and neither changes
// the repository or prints a release command.
func TestGoPrepStopsOnPlanCheckFinding(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	changelog := "# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n"
	const want = "    plan.md:13: IE2 is above Highest IE number used: 1; raise that line to the highest IE number\n"
	for name, path := range map[string]string{"root Go": "build.sh", "Go": "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, path)), 0o755)
			writeBuildFixture(t, filepath.Join(dir, "CHANGELOG.md"), []byte(changelog), 0o644)
			writeBuildFixture(t, filepath.Join(dir, "plan.md"), []byte(planHead(1)+"- IE2: Two.\n"), 0o644)
			writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte("module example.com/widget\n\ngo 1.27.0\n"), 0o644)
			gitFixture(t, dir, "init", "-q")
			gitFixture(t, dir, "add", "-A")
			gitFixture(t, dir, "-c", "user.email=fixture@example.invalid", "-c", "user.name=Fixture", "commit", "-qm", "fixture")
			before := string(gitFixtureOutput(t, dir, "status", "--porcelain"))
			for _, args := range [][]string{{"prep", "--dry-run", "v1.0.0", "Fix docs"}, {"prep", "v1.0.0", "Fix docs"}} {
				out, err := run(t, dir, "", append([]string{"./build.sh"}, args...)...)
				if err == nil {
					t.Fatalf("%v passed with an IE item above the line:\n%s", args, out)
				}
				if !strings.Contains(out, want) || !strings.Contains(out, planCheckOneFinding) {
					t.Fatalf("%v output omits the plan.md finding:\n%s", args, out)
				}
				if strings.Contains(out, "./build.sh v1.0.0") {
					t.Fatalf("%v reported a release command after the finding:\n%s", args, out)
				}
				if after := string(gitFixtureOutput(t, dir, "status", "--porcelain")); after != before {
					t.Fatalf("%v changed the repository: before=%q after=%q", args, before, after)
				}
			}
			writeBuildFixture(t, filepath.Join(dir, "plan.md"), []byte(planHead(2)+"- IE2: Two.\n"), 0o644)
			out, _ := run(t, dir, "", "./build.sh", "prep", "--dry-run", "v1.0.0", "Fix docs")
			if !strings.Contains(out, planCheckPassLine+"\n") {
				t.Fatalf("prep did not pass the plan.md check on a conforming plan.md:\n%s", out)
			}
		})
	}
}

// TestRenderedSweepRemovesWrappedPointerItems runs every stack's prep sweep
// on wrapped IE items whose pointers sit on later lines and checks that each
// whole item goes, one blank line stays, and every other line is unchanged.
func TestRenderedSweepRemovesWrappedPointerItems(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	const head = "# Plan\n\n## Ideas To Explore\n\n### Deferred\n\n- IE0: keep\n  this line too\n\n### Open\n\n"
	plan := head + "- IE1: first item text\n  continues → govna/ac70-first.md\n\n- IE2: keep\n  → govna/ac9-other.md\n\n" +
		"- IE3: second\n  → govna/ac71-second.md\n\n- IE4: keep\n"
	want := head + "- IE2: keep\n  → govna/ac9-other.md\n\n- IE4: keep\n"
	stacks := []struct {
		name, path, sweep string
	}{
		{"Go", "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl", `lines=$(_prep_find_ie_lines "$PWD" "$refs") && _prep_remove_ie_lines "$PWD" "$lines"`},
		{"DOC", "internal/canon/assets/overlays/doc/files/build.sh.tmpl", `lines=$(_prep_find_ie_lines "$PWD" "$refs") && _prep_remove_ie_lines "$PWD" "$lines"`},
		{"Rust", "internal/canon/assets/overlays/code/stacks/rust/build.sh.tmpl", `_color_init && _prep_sweep_plan "$PWD" "$(_prep_find_ie_lines "$PWD" "$refs")"`},
		{"Swift", "internal/canon/assets/overlays/code/stacks/swift/build.sh.tmpl", `_prep_sweep_plan "$PWD" "$(_prep_find_ie_lines "$PWD" "$refs")"`},
	}
	for _, stack := range stacks {
		t.Run(stack.name, func(t *testing.T) {
			t.Parallel()
			script := string(mustRead(t, filepath.Join(root, stack.path)))
			dir := t.TempDir()
			writeBuildFixture(t, filepath.Join(dir, "build.sh"), []byte(script), 0o755)
			writeBuildFixture(t, filepath.Join(dir, "plan.md"), []byte(plan), 0o644)
			cmd := exec.Command(bash5, "-c", "source ./build.sh\nrefs=$'70\\n71'\n"+stack.sweep+"\n")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "NO_COLOR=1", "TERM=dumb")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("sweep: %v: %s", err, out)
			}
			if got := string(mustRead(t, filepath.Join(dir, "plan.md"))); got != want {
				t.Fatalf("plan after sweep=\n%s\nwant\n%s", got, want)
			}
		})
	}
}
