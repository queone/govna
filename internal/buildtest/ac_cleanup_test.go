package buildtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	acCleanupBlockStart = "# --- AC cleanup (one fragment in every build script) ---\n"
	acCleanupBlockEnd   = "# --- end AC cleanup ---\n"
	// cleanupPlan holds one wrapped AC-pointer item for AC7 between two
	// items that stay.
	cleanupPlan = "# Plan\n\n## Ideas To Explore\n\n### Deferred\n\n### Open\n\n- IE1: keep\n\n- IE2: ship the change\n" +
		"  in full → govna/ac7-ship.md\n\n- IE3: keep\n"
	cleanupPlanAfter = "# Plan\n\n## Ideas To Explore\n\n### Deferred\n\n### Open\n\n- IE1: keep\n\n- IE3: keep\n"
)

// skipAsRoot skips a test whose read-only fixture root would ignore.
func skipAsRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("read-only fixtures do not stop root")
	}
}

// TestACCleanupFragmentIsSharedByEveryScript checks that every build script
// holds the same AC cleanup block once and defines its functions nowhere else.
func TestACCleanupFragmentIsSharedByEveryScript(t *testing.T) {
	t.Parallel()
	var want string
	for name, script := range changelogScripts(t) {
		start, end := strings.Index(script, acCleanupBlockStart), strings.Index(script, acCleanupBlockEnd)
		if strings.Count(script, acCleanupBlockStart) != 1 || strings.Count(script, acCleanupBlockEnd) != 1 || end < start {
			t.Fatalf("%s lacks exactly one AC cleanup block", name)
		}
		block := script[start : end+len(acCleanupBlockEnd)]
		if want == "" {
			want = block
		} else if block != want {
			t.Errorf("%s AC cleanup block differs from the others", name)
		}
		for _, fn := range []string{"_prep_parse_ac_refs", "_prep_find_ac_files", "_prep_validate_ac_selection", "_prep_find_ie_lines", "_prep_remove_ie_lines", "_prep_delete_ac_files", "_prep_sweep_plan"} {
			if got := len(regexp.MustCompile(`(?m)^`+fn+`\(\) *\{`).FindAllString(script, -1)); got != 1 {
				t.Errorf("%s defines %s %d times, want once in the block", name, fn, got)
			}
		}
		if got := strings.Count(script, "\n_prep_ie_err=''\n"); got != 1 {
			t.Errorf("%s sets _prep_ie_err at top level %d times, want once in the block", name, got)
		}
		if old := regexp.MustCompile(`(?m)^(_ac_refs|_matching_ac_files|_remove_plan_pointers|_prep_remove_plan_pointers|_prep_refs)\(\)`).FindString(script); old != "" {
			t.Errorf("%s still defines %s", name, old)
		}
	}
}

// TestACCleanupFragmentFunctions sources a rendered build script and calls the
// block's functions directly.
func TestACCleanupFragmentFunctions(t *testing.T) {
	t.Parallel()
	skipAsRoot(t)
	dir := t.TempDir()
	writeBuildFixture(t, filepath.Join(dir, "build.sh"), []byte(changelogScripts(t)["Go"]), 0o755)
	for _, name := range []string{"ac7-ship.md", "ac8-one.md", "ac8-two.md", "ac-template.md"} {
		writeBuildFixture(t, filepath.Join(dir, "govna", name), []byte("fixture\n"), 0o644)
	}
	writeBuildFixture(t, filepath.Join(dir, "plan.md"), []byte(cleanupPlan), 0o644)
	script := `source ./build.sh
{
_prep_parse_ac_refs 'AC8+AC7+AC8 delivered' | tr '\n' ' '; echo
_prep_find_ac_files "$PWD" $'7\n9'
_prep_validate_ac_selection "$PWD" 7 "$(_prep_find_ac_files "$PWD" 7)" && echo one-selected
_prep_validate_ac_selection "$PWD" 9 "" || echo missing-rejected
_prep_validate_ac_selection "$PWD" 8 "$(_prep_find_ac_files "$PWD" 8)" || echo doubled-rejected
lines=$(_prep_find_ie_lines "$PWD" 7)
_prep_delete_ac_files "$(_prep_find_ac_files "$PWD" 7)"
_prep_sweep_plan "$PWD" "$lines"
cat plan.md
chmod 0444 plan.md
_prep_sweep_plan "$PWD" '- IE1: keep' || echo sweep-stopped
} 2>&1 | sed "s|$PWD|<root>|g"
`
	cmd := exec.Command(bash5, "-c", script)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "TERM=dumb")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fragment probe: %v\n%s", err, out)
	}
	want := `7 8 
<root>/govna/ac7-ship.md
one-selected
prep: AC9 must select exactly one govna/ac9-*.md file; found 0
missing-rejected
prep: AC8 must select exactly one govna/ac8-*.md file; found 2
doubled-rejected
prep: deleted <root>/govna/ac7-ship.md
prep: removed plan.md IE line: - IE2: ship the change
` + cleanupPlanAfter + `prep: sweep plan.md AC-pointer IEs: write failed: <root>/plan.md
sweep-stopped
`
	if string(out) != want {
		t.Fatalf("fragment probe output:\n%s\nwant:\n%s", out, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "govna", "ac7-ship.md")); !os.IsNotExist(err) {
		t.Fatalf("selected AC file survived: %v", err)
	}
}

// addCleanupFixture commits plan.md with an AC7 pointer item and, when
// withAC is set, the AC7 file.
func addCleanupFixture(t *testing.T, dir string, withAC bool) {
	t.Helper()
	commitChangelogFixture(t, dir, func() {
		writeBuildFixture(t, filepath.Join(dir, "plan.md"), []byte(cleanupPlan), 0o644)
		if withAC {
			writeBuildFixture(t, filepath.Join(dir, "govna", "ac7-ship.md"), []byte("# AC7 Ship\n"), 0o644)
		}
	})
}

// TestPrepACSelectionPerStack checks that prep and prep --dry-run in every
// stack fail before any write when the message names an AC with no file, and
// that Terraform runs its read-only checks before its pre-check build.
func TestPrepACSelectionPerStack(t *testing.T) {
	t.Parallel()
	const want = "AC7 must select exactly one govna/ac7-*.md file; found 0"
	for _, stack := range changelogStacks() {
		t.Run(stack.name, func(t *testing.T) {
			t.Parallel()
			dir, path := stack.fixture(t)
			addCleanupFixture(t, dir, false)
			for _, args := range [][]string{{"prep", "--dry-run", "v0.1.0", "AC7 Ship it"}, {"prep", "v0.1.0", "AC7 Ship it"}} {
				out, err := runNoPackageBuild(t, dir, path, args...)
				if err == nil || !strings.Contains(out, want) {
					t.Errorf("%v: err=%v, want %q:\n%s", args, err, want, out)
				}
				if status := strings.TrimSpace(string(gitFixtureOutput(t, dir, "status", "--porcelain"))); status != "" {
					t.Errorf("%v changed files:\n%s", args, status)
				}
			}
		})
	}
	t.Run("Terraform before the pre-check build", func(t *testing.T) {
		t.Parallel()
		terraform := markdownModeProfiles()[len(markdownModeProfiles())-1]
		fake := filepath.Join(t.TempDir(), "fakebin")
		writeBuildFixture(t, filepath.Join(fake, "terraform"), []byte("#!/bin/sh\nprintf 'ran\\n' >\"$PWD/build-wrote.txt\"\nexit 0\n"), 0o755)
		path := fake + string(os.PathListSeparator) + toolchainFreePath(t, terraform.toolchain)
		for label, setup := range map[string]func(dir string){
			"missing AC file": func(dir string) { addCleanupFixture(t, dir, false) },
			"missing CHANGELOG.md": func(dir string) {
				commitChangelogFixture(t, dir, func() { os.Remove(filepath.Join(dir, "CHANGELOG.md")) })
			},
		} {
			dir := writeNoPackageFixture(t, terraform)
			setup(dir)
			message := "Fix parsing"
			if label == "missing AC file" {
				message = "AC7 Ship it"
			}
			out, err := runNoPackageBuild(t, dir, path, "prep", "v0.1.0", message)
			if err == nil {
				t.Errorf("%s: prep passed:\n%s", label, out)
			}
			if _, statErr := os.Stat(filepath.Join(dir, "build-wrote.txt")); !os.IsNotExist(statErr) {
				t.Errorf("%s: the pre-check build ran before prep failed:\n%s", label, out)
			}
		}
	})
}

// TestPrepDeletesACAndSweepsPlanPerStack checks that prep in every stack
// deletes the named AC file, sweeps its wrapped plan.md item, keeps plan.md's
// mode, and reports each change once.
func TestPrepDeletesACAndSweepsPlanPerStack(t *testing.T) {
	t.Parallel()
	for _, stack := range changelogStacks() {
		t.Run(stack.name, func(t *testing.T) {
			t.Parallel()
			dir, path := stack.fixture(t)
			addCleanupFixture(t, dir, true)
			out, err := runNoPackageBuild(t, dir, path, "prep", "v0.1.0", "AC7 Ship it")
			if err != nil {
				t.Fatalf("prep: %v\n%s", err, out)
			}
			if _, err := os.Stat(filepath.Join(dir, "govna", "ac7-ship.md")); !os.IsNotExist(err) {
				t.Errorf("AC file survived prep: %v", err)
			}
			planPath := filepath.Join(dir, "plan.md")
			if got := string(mustRead(t, planPath)); got != cleanupPlanAfter {
				t.Errorf("plan.md after prep:\n%s\nwant:\n%s", got, cleanupPlanAfter)
			}
			if info, err := os.Stat(planPath); err != nil || info.Mode().Perm() != 0o644 {
				t.Errorf("plan.md mode after prep: %v %v, want 0644", info.Mode().Perm(), err)
			}
			deleted := regexp.MustCompile(`(?m)^prep: deleted /\S+/govna/ac7-ship\.md$`)
			if got := len(deleted.FindAllString(out, -1)); got != 1 || strings.Count(out, "prep: deleted ") != 1 {
				t.Errorf("prep reported the deleted AC by absolute path %d times, want once:\n%s", got, out)
			}
			if got := strings.Count(out, "prep: removed plan.md IE line: - IE2: ship the change\n"); got != 1 {
				t.Errorf("prep reported the swept item %d times, want once:\n%s", got, out)
			}
		})
	}
}

// TestPrepStopsOnCleanupFailurePerStack checks that prep in every stack fails
// and prints no release command when it cannot delete the AC file or rewrite
// plan.md.
func TestPrepStopsOnCleanupFailurePerStack(t *testing.T) {
	t.Parallel()
	skipAsRoot(t)
	for _, stack := range changelogStacks() {
		t.Run(stack.name, func(t *testing.T) {
			t.Parallel()
			for label, lock := range map[string]string{"read-only govna": "govna", "read-only plan.md": "plan.md"} {
				dir, path := stack.fixture(t)
				addCleanupFixture(t, dir, true)
				target := filepath.Join(dir, lock)
				mode := os.FileMode(0o444)
				restore := os.FileMode(0o644)
				if lock == "govna" {
					mode, restore = 0o555, 0o755
				}
				if err := os.Chmod(target, mode); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { os.Chmod(target, restore) })
				out, err := runNoPackageBuild(t, dir, path, "prep", "v0.1.0", "AC7 Ship it")
				if err == nil || strings.Contains(out, "release command:") {
					t.Errorf("%s: prep did not stop: err=%v\n%s", label, err, out)
				}
			}
		})
	}
}

// TestSwiftDryRunListsACReferencesLexically checks that Swift's prep --dry-run
// still lists AC references in lexical order.
func TestSwiftDryRunListsACReferencesLexically(t *testing.T) {
	t.Parallel()
	for _, stack := range changelogStacks() {
		if stack.name != "Swift" {
			continue
		}
		dir, path := stack.fixture(t)
		commitChangelogFixture(t, dir, func() {
			writeBuildFixture(t, filepath.Join(dir, "govna", "ac2-two.md"), []byte("# AC2 Two\n"), 0o644)
			writeBuildFixture(t, filepath.Join(dir, "govna", "ac10-ten.md"), []byte("# AC10 Ten\n"), 0o644)
		})
		out, err := runNoPackageBuild(t, dir, path, "prep", "--dry-run", "v0.1.0", "AC10+AC2 Ship both")
		if err != nil {
			t.Fatalf("dry run: %v\n%s", err, out)
		}
		if !strings.Contains(out, "AC files: delete referenced AC10 AC2\n") {
			t.Fatalf("dry run did not list AC10 AC2:\n%s", out)
		}
	}
}
