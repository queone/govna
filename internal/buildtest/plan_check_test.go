package buildtest

import (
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

// planCheckRun runs one stack's plan.md check against plan and returns the
// output and exit code.
type planCheckRun func(t *testing.T, plan string) (string, int)

// planCheckStacks returns a runner per stack: a full build and a --markdown
// build for each CODE stack, and prep for DOC, whose only check point it is.
func planCheckStacks() map[string]planCheckRun {
	out := map[string]planCheckRun{}
	for _, p := range markdownModeProfiles() {
		for _, mode := range []string{"full", "markdown"} {
			out[p.stack+" "+mode] = func(t *testing.T, plan string) (string, int) {
				t.Helper()
				var dir, path string
				if p.stack == "Terraform" {
					dir, path = writeMarkdownModeFixture(t, p), fakeTerraformPath(t, p)
				} else {
					dir, path = writeNoPackageFixture(t, p), toolchainFreePath(t, p.toolchain)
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
	out["DOC prep"] = func(t *testing.T, plan string) (string, int) {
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
		writeBuildFixture(t, filepath.Join(dir, "plan.md"), []byte(plan), 0o644)
		gitFixture(t, dir, "init", "-q")
		gitFixture(t, dir, "config", "user.name", "Fixture")
		gitFixture(t, dir, "config", "user.email", "fixture@example.com")
		gitFixture(t, dir, "add", ".")
		gitFixture(t, dir, "commit", "-qm", "adopt Govna")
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
	head := "# widget Plan\n\n## Ideas To Explore\n\nIdeas captured for future reference.\n\n### Deferred\n\n### Open\n\n"
	pass := map[string]string{
		"conforming":        head + "- IE1: One.\n  Two.\n",
		"single token":      head + "- IE1: " + strings.Repeat("t", 130) + "\n",
		"pointer only":      head + "- IE1: x\n  → govna/ac1-" + strings.Repeat("p", 120) + ".md\n",
		"fenced line":       head + "```\n" + strings.Repeat("f ", 60) + "f\n```\n",
		"nested fence":      head + "````\n```\n" + strings.Repeat("n ", 60) + "n\n````\n",
		"multibyte at 120":  head + strings.Repeat("é", 120) + "\n",
		"conformed old one": "",
	}
	old := "# widget Plan\n\n## Ideas To Explore\n\n- IE1: " + strings.Repeat("word ", 30) + "end.\n"
	fail := map[string]string{
		"121 characters": head + strings.Repeat("a ", 60) + "b\n",
		"loose item":     "# widget Plan\n\n## Ideas To Explore\n\n- IE1: x\n\n### Deferred\n\n### Open\n",
		"missing open":   "# widget Plan\n\n## Ideas To Explore\n\n### Deferred\n",
		"open first":     "# widget Plan\n\n## Ideas To Explore\n\n### Open\n\n### Deferred\n",
		"split pointer":  head + "- IE1: x →\n  govna/ac1-a.md\n",
		"old layout":     old,
		"after nested":   head + "````\n```\n````\n" + strings.Repeat("a ", 60) + "b\n",
	}
	for name, runPlan := range planCheckStacks() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			flavor := canon.Code
			if strings.HasPrefix(name, "DOC") {
				flavor = canon.Doc
			}
			conformed, _, _ := canon.ConformPlan(flavor, []byte(old), []byte("# widget Architecture\n"))
			for label, plan := range pass {
				if plan == "" {
					plan = string(conformed)
				}
				out, code := runPlan(t, plan)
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
				out, code := runPlan(t, plan)
				if code == 0 || !strings.Contains(out, "    plan.md:") || !strings.Contains(out, "plan.md check found") {
					t.Errorf("%s: plan check passed or gave no plan.md:<line>: finding (exit %d):\n%s", label, code, out)
				}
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
		stripMain         bool
	}{
		{"Go", "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl", `lines=$(_prep_find_ie_lines "$PWD" "$refs") && _prep_remove_ie_lines "$PWD" "$lines"`, false},
		{"Terraform", "internal/canon/assets/overlays/code/stacks/terraform/build.sh.tmpl", `lines=$(_prep_find_ie_lines "$PWD" "$refs") && _prep_remove_ie_lines "$PWD" "$lines"`, false},
		{"DOC", "internal/canon/assets/overlays/doc/files/build.sh.tmpl", `lines=$(_prep_find_ie_lines "$PWD" "$refs") && _prep_remove_ie_lines "$PWD" "$lines"`, false},
		{"Rust", "internal/canon/assets/overlays/code/stacks/rust/build.sh.tmpl", `_color_init && _remove_plan_pointers "$refs"`, false},
		{"Swift", "internal/canon/assets/overlays/code/stacks/swift/build.sh.tmpl", `_prep_remove_plan_pointers AC70 && _prep_remove_plan_pointers AC71`, true},
	}
	for _, stack := range stacks {
		t.Run(stack.name, func(t *testing.T) {
			t.Parallel()
			script := string(mustRead(t, filepath.Join(root, stack.path)))
			if stack.stripMain {
				body, ok := strings.CutSuffix(script, "main \"$@\"\n")
				if !ok {
					t.Fatalf("%s template does not end with its main call", stack.name)
				}
				script = body
			}
			dir := t.TempDir()
			writeBuildFixture(t, filepath.Join(dir, "build.sh"), []byte(script), 0o755)
			writeBuildFixture(t, filepath.Join(dir, "plan.md"), []byte(plan), 0o644)
			cmd := exec.Command("/bin/bash", "-c", "source ./build.sh\nrefs=$'70\\n71'\n"+stack.sweep+"\n")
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
