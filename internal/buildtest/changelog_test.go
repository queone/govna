package buildtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/queone/govna/internal/canon"
)

const (
	changelogBlockStart = "# --- CHANGELOG checks (one fragment in every build script) ---\n"
	changelogBlockEnd   = "# --- end CHANGELOG checks ---\n"
	canonicalChangelog  = "# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n"
	// summaryOnlyRows hold 0.1.0 only inside a summary, where "| 0.1.0 |" is a
	// substring, and a first cell that matches 0.1.0 as an unescaped regex.
	summaryOnlyRows = "| 0.0.9 | prepares \\| 0.1.0 |\n| 0a1b0 | dotless |\n"
)

// changelogScripts returns the root build.sh and every rendered build.sh by
// name.
func changelogScripts(t *testing.T) map[string]string {
	t.Helper()
	scripts := map[string]string{"root": string(mustRead(t, filepath.Join(repoRoot(t), "build.sh")))}
	for _, stack := range canon.Stacks() {
		files, err := canon.Render(canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: stack, ModulePath: "example.com/widget"})
		if err != nil {
			t.Fatal(err)
		}
		scripts[stack] = renderedFile(t, files, "build.sh")
	}
	files, err := canon.Render(canon.Config{Flavor: canon.Doc, RepoName: "handbook"})
	if err != nil {
		t.Fatal(err)
	}
	scripts["DOC"] = renderedFile(t, files, "build.sh")
	return scripts
}

// TestChangelogFragmentIsSharedByEveryScript checks that every build script
// holds the same CHANGELOG block once and defines its functions nowhere else.
func TestChangelogFragmentIsSharedByEveryScript(t *testing.T) {
	t.Parallel()
	var want string
	for name, script := range changelogScripts(t) {
		start, end := strings.Index(script, changelogBlockStart), strings.Index(script, changelogBlockEnd)
		if strings.Count(script, changelogBlockStart) != 1 || strings.Count(script, changelogBlockEnd) != 1 || end < start {
			t.Fatalf("%s lacks exactly one CHANGELOG block", name)
		}
		block := script[start : end+len(changelogBlockEnd)]
		if want == "" {
			want = block
		} else if block != want {
			t.Errorf("%s CHANGELOG block differs from the others", name)
		}
		for _, fn := range []string{"_tmp_root", "_validate_changelog_shape", "_validate_changelog_release_row", "_changelog_prep_check", "_prep_apply_changelog_insert"} {
			if got := len(regexp.MustCompile(`(?m)^`+fn+`\(\) *\{`).FindAllString(script, -1)); got != 1 {
				t.Errorf("%s defines %s %d times, want once in the block", name, fn, got)
			}
		}
		if strings.Contains(script, "_insert_changelog_row") {
			t.Errorf("%s still holds _insert_changelog_row", name)
		}
	}
}

// TestChangelogFragmentFunctions sources a rendered build script and calls
// the block's functions directly.
func TestChangelogFragmentFunctions(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeBuildFixture(t, filepath.Join(dir, "build.sh"), []byte(changelogScripts(t)["Go"]), 0o755)
	writeBuildFixture(t, filepath.Join(dir, "good.md"), []byte(canonicalChangelog+summaryOnlyRows), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "bad.md"), []byte("# Changes\n\n| Version | Summary |\n|---|---|\n| Unreleased | |\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "row.md"), []byte(canonicalChangelog+"| 0.0.9 | a | b |\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "dup.md"), []byte(canonicalChangelog+"|  0.1.0  | earlier |\n"), 0o644)
	script := `source ./build.sh
_validate_changelog_shape good.md && echo shape-ok
_validate_changelog_shape bad.md || echo "shape-bad: $_prep_cl_err"
_validate_changelog_shape row.md || echo row-bad
_changelog_prep_check good.md 0.1.0 && echo summary-ok
_changelog_prep_check dup.md 0.1.0 || echo "dup: $_prep_cl_err"
_changelog_prep_check missing.md 0.1.0 || echo "missing: $_prep_cl_err"
_prep_apply_changelog_insert good.md 0.1.0 'fix \n parsing' && echo inserted
sed -n 6p good.md
_validate_changelog_release_row good.md 0.1.0 'fix \n parsing' && echo row-ok
`
	cmd := exec.Command(bash5, "-c", script)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "TERM=dumb")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fragment probe: %v\n%s", err, out)
	}
	want := `shape-ok
shape-bad: bad.md does not use the canonical changelog heading and two-column table shape
row-bad
summary-ok
dup: dup.md already has a row for 0.1.0 (prep is not idempotent on CHANGELOG)
missing: no canonical CHANGELOG.md target was found
inserted
| 0.1.0 | fix \n parsing |
row-ok
`
	if string(out) != want {
		t.Fatalf("fragment probe output:\n%s\nwant:\n%s", out, want)
	}
}

// changelogStack runs one stack's build.sh in a fresh committed fixture.
type changelogStack struct {
	name      string
	templates bool
	fixture   func(t *testing.T) (dir, path string)
}

// changelogStacks returns the five stacks with a fixture each that prep and
// release can run in without a toolchain.
func changelogStacks() []changelogStack {
	var out []changelogStack
	for _, p := range noPackageProfiles() {
		out = append(out, changelogStack{name: p.stack, templates: p.stack == "Go", fixture: func(t *testing.T) (string, string) {
			return writeNoPackageFixture(t, p), toolchainFreePath(t, p.toolchain)
		}})
	}
	terraform := markdownModeProfiles()[len(markdownModeProfiles())-1]
	out = append(out, changelogStack{name: "Terraform", templates: true, fixture: func(t *testing.T) (string, string) {
		return writeNoPackageFixture(t, terraform), fakeTerraformPath(t, terraform)
	}})
	out = append(out, changelogStack{name: "DOC", fixture: func(t *testing.T) (string, string) {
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
		gitFixture(t, dir, "init", "-q")
		gitFixture(t, dir, "config", "user.name", "Fixture")
		gitFixture(t, dir, "config", "user.email", "fixture@example.com")
		gitFixture(t, dir, "add", ".")
		gitFixture(t, dir, "commit", "-qm", "adopt Govna")
		return dir, os.Getenv("PATH")
	}})
	return out
}

// commitChangelogFixture applies change in dir and commits the result.
func commitChangelogFixture(t *testing.T, dir string, change func()) {
	t.Helper()
	change()
	gitFixture(t, dir, "add", "-A")
	gitFixture(t, dir, "commit", "-qm", "change CHANGELOG")
}

// TestPrepChangelogChecksPerStack checks that prep and prep --dry-run in every
// stack fail before any write on a missing, misshapen, or already released
// CHANGELOG, and that prep passes when the version only resembles an earlier
// row.
func TestPrepChangelogChecksPerStack(t *testing.T) {
	t.Parallel()
	for _, stack := range changelogStacks() {
		t.Run(stack.name, func(t *testing.T) {
			t.Parallel()
			cases := map[string]struct {
				change func(dir string)
				want   string
			}{
				"missing": {func(dir string) { os.Remove(filepath.Join(dir, "CHANGELOG.md")) }, "no canonical CHANGELOG.md target was found"},
				"shape": {func(dir string) {
					writeBuildFixture(t, filepath.Join(dir, "CHANGELOG.md"), []byte("# Changes\n"), 0o644)
				}, "does not use the canonical changelog heading and two-column table shape"},
				"released": {func(dir string) {
					writeBuildFixture(t, filepath.Join(dir, "CHANGELOG.md"), []byte(canonicalChangelog+"| 0.1.0 | earlier |\n"), 0o644)
				}, "already has a row for 0.1.0"},
			}
			if stack.templates {
				cases["second target only"] = struct {
					change func(dir string)
					want   string
				}{func(dir string) {
					os.Remove(filepath.Join(dir, "CHANGELOG.md"))
					writeBuildFixture(t, filepath.Join(dir, "internal", "templates", "CHANGELOG.md"), []byte(canonicalChangelog), 0o644)
				}, "no canonical CHANGELOG.md target was found"}
			}
			for label, tc := range cases {
				dir, path := stack.fixture(t)
				commitChangelogFixture(t, dir, func() { tc.change(dir) })
				for _, args := range [][]string{{"prep", "--dry-run", "v0.1.0", "Fix parsing"}, {"prep", "v0.1.0", "Fix parsing"}} {
					out, err := runNoPackageBuild(t, dir, path, args...)
					if err == nil || !strings.Contains(out, tc.want) {
						t.Errorf("%s %v: err=%v, want %q:\n%s", label, args, err, tc.want, out)
					}
					if status := strings.TrimSpace(string(gitFixtureOutput(t, dir, "status", "--porcelain"))); status != "" {
						t.Errorf("%s %v changed files:\n%s", label, args, status)
					}
				}
			}
			dir, path := stack.fixture(t)
			commitChangelogFixture(t, dir, func() {
				writeBuildFixture(t, filepath.Join(dir, "CHANGELOG.md"), []byte(canonicalChangelog+summaryOnlyRows), 0o644)
			})
			for _, args := range [][]string{{"prep", "--dry-run", "v0.1.0", "Fix parsing"}, {"prep", "v0.1.0", "Fix parsing"}} {
				if out, err := runNoPackageBuild(t, dir, path, args...); err != nil {
					t.Errorf("%v failed when the version only resembles an earlier row: %v\n%s", args, err, out)
				}
			}
		})
	}
}

// TestPrepAndReleaseKeepBackslashesPerStack checks that a release message
// with a literal backslash sequence passes prep and then the release's
// CHANGELOG row check in every stack.
func TestPrepAndReleaseKeepBackslashesPerStack(t *testing.T) {
	t.Parallel()
	const version, message = "v0.1.0", `Fix \n parsing`
	for _, stack := range changelogStacks() {
		t.Run(stack.name, func(t *testing.T) {
			t.Parallel()
			dir, path := stack.fixture(t)
			if out, err := runNoPackageBuild(t, dir, path, "prep", version, message); err != nil {
				t.Fatalf("prep: %v\n%s", err, out)
			}
			if changelog := string(mustRead(t, filepath.Join(dir, "CHANGELOG.md"))); !strings.Contains(changelog, "| 0.1.0 | "+message+" |\n") {
				t.Fatalf("prep row lost the backslash:\n%s", changelog)
			}
			remote := filepath.Join(t.TempDir(), "origin.git")
			if err := os.MkdirAll(remote, 0o755); err != nil {
				t.Fatal(err)
			}
			gitFixture(t, remote, "init", "--bare", "-q")
			gitFixture(t, dir, "remote", "add", "origin", remote)
			gitFixture(t, dir, "push", "-qu", "origin", "HEAD")
			if out, err := runNoPackageBuild(t, dir, path, version, message, "--yes"); err != nil {
				t.Fatalf("release refused the prepared row: %v\n%s", err, out)
			}
			if !strings.Contains(remoteRefs(t, remote), "refs/tags/"+version+" ") {
				t.Fatal("release did not push the tag")
			}
		})
	}
}
