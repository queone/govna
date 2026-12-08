package buildtest

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// treeDigest maps every entry under dir, ignored files and .git included, to
// its type and content hash.
func treeDigest(t *testing.T, dir string) map[string]string {
	t.Helper()
	digest := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		if entry.IsDir() {
			digest[rel] = "dir"
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		digest[rel] = fmt.Sprintf("%x", sha256.Sum256(data))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

// TestFitChecksReleaseMessageInEveryScript runs ./build.sh fit in every
// rendered script and the root script: it passes 80-byte ASCII and multibyte
// messages, refuses each message release refuses, and changes no file.
func TestFitChecksReleaseMessageInEveryScript(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	multibyte80 := strings.Repeat("é", 40)
	if len(multibyte80) != 80 {
		t.Fatal("multibyte fixture has unexpected UTF-8 length")
	}
	cases := []struct {
		name, message, want string
		code                int
	}{
		{"ascii 80 bytes", strings.Repeat("a", 80), "fit: message fits (80 of 80 bytes)", 0},
		{"multibyte 80 bytes", multibyte80, "fit: message fits (80 of 80 bytes)", 0},
		{"81 bytes", strings.Repeat("a", 81), "fit: message must be 80 bytes or fewer (got 81)", 1},
		{"empty", "", "fit: message must be non-empty", 1},
		{"line feed", "AC1 first\nsecond", "fit: message must be one line", 1},
		{"carriage return", "AC1 first\rsecond", "fit: message must be one line", 1},
		{"pipe", "AC1 a | b", "fit: message must fit one Markdown table cell and cannot contain |", 1},
	}
	for _, profile := range []struct{ name, path string }{
		{"Root Go", "build.sh"},
		{"Go", "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl"},
		{"Rust", "internal/canon/assets/overlays/code/stacks/rust/build.sh.tmpl"},
		{"Swift", "internal/canon/assets/overlays/code/stacks/swift/build.sh.tmpl"},
		{"DOC", "internal/canon/assets/overlays/doc/files/build.sh.tmpl"},
	} {
		t.Run(profile.name, func(t *testing.T) {
			dir := t.TempDir()
			writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, profile.path)), 0o755)
			writeBuildFixture(t, filepath.Join(dir, ".gitignore"), []byte("ignored.txt\n"), 0o644)
			writeBuildFixture(t, filepath.Join(dir, "ignored.txt"), []byte("ignored\n"), 0o644)
			gitFixture(t, dir, "init", "-q")
			gitFixture(t, dir, "add", ".")
			gitFixture(t, dir, "-c", "user.email=fixture@example.invalid", "-c", "user.name=Fixture", "commit", "-qm", "baseline")
			before := treeDigest(t, dir)
			for _, tc := range cases {
				out, err := run(t, dir, "", "./build.sh", "fit", tc.message)
				code := 0
				if exitErr, ok := err.(*exec.ExitError); ok {
					code = exitErr.ExitCode()
				} else if err != nil {
					t.Fatalf("%s: %v", tc.name, err)
				}
				if code != tc.code || strings.TrimSpace(out) != tc.want {
					t.Fatalf("%s: code=%d output=%q, want %d and %q", tc.name, code, out, tc.code, tc.want)
				}
				after := treeDigest(t, dir)
				if fmt.Sprint(after) != fmt.Sprint(before) {
					t.Fatalf("%s: fit changed the fixture tree", tc.name)
				}
			}
		})
	}
}

// TestReleaseCoreRejectsCorruptedResults exercises each guard with a result
// that would reach push if the corresponding verification were removed.
func TestReleaseCoreRejectsCorruptedResults(t *testing.T) {
	t.Parallel()
	for _, profile := range allReleaseProfiles() {
		for _, scenario := range []struct{ name, mutation, refusal string }{
			{"staged-tree", `if [ "$1" = add ] && [ -z "${GIT_INDEX_FILE:-}" ]; then printf 'corrupt\n' >> notes.txt; command git add notes.txt; fi`, "staged tree differs from the approved candidate"},
			{"committed-tree", `if [ "$1" = commit ]; then printf 'corrupt\n' >> notes.txt; command git add notes.txt; command git commit --amend --no-verify -qm 'guard safety'; fi`, "new commit differs from the approved candidate tree"},
			{"commit-message", `if [ "$1" = commit ]; then command git commit --amend --no-verify -qm 'wrong message'; fi`, "new commit message differs from the approved release message"},
			{"post-commit-dirt", `if [ "$1" = commit ]; then printf 'corrupt\n' >> notes.txt; fi`, "working tree is not clean after commit"},
			{"tag-target", `if [ "$1" = tag ]; then command git tag -f v1.0.0 HEAD^; fi`, "created tag does not identify verified HEAD"},
		} {
			t.Run(profile.name+"/"+scenario.name, func(t *testing.T) {
				dir := t.TempDir()
				remote := prepareUnbornReleaseFixture(t, profile.config, dir, "1.0.0", "guard safety")
				gitFixture(t, dir, "add", ".")
				gitFixture(t, dir, "commit", "-qm", "baseline")
				writeBuildFixture(t, filepath.Join(dir, "notes.txt"), []byte("candidate\n"), 0o644)
				entry := "rel_run"
				if profile.name == "Swift" {
					entry = "release_main"
				}
				probe := `source ./build.sh
_color_init
_rel_assume_yes=1
_release_stack_after_commit() { :; }
git() {
  if [ "$1" = push ]; then printf 'UNEXPECTED PUSH\n'; return 99; fi
  command git "$@" || return $?
` + scenario.mutation + `
  return 0
}
` + entry + " v1.0.0 'guard safety'\n"
				out, err := run(t, dir, "", "-c", probe)
				if err == nil || !strings.Contains(out, scenario.refusal) || strings.Contains(out, "UNEXPECTED PUSH") {
					t.Fatalf("corrupted %s was not refused before push: %v\n%s", scenario.name, err, out)
				}
				if remoteRefs(t, remote) != "" {
					t.Fatal("corrupted release changed the remote")
				}
			})
		}
	}
}

// TestPrepAndReleaseKeepTemporaryStateOutsideWorktree uses real entry points
// with absolute, relative, and symlinked repository-local temporary roots.
func TestPrepAndReleaseKeepTemporaryStateOutsideWorktree(t *testing.T) {
	t.Parallel()
	for _, stack := range changelogStacks() {
		for _, kind := range []string{"absolute", "relative", "symlink"} {
			t.Run(stack.name+"/"+kind, func(t *testing.T) {
				dir, path := stack.fixture(t)
				local := filepath.Join(dir, "local-tmp")
				if err := os.Mkdir(local, 0o755); err != nil {
					t.Fatal(err)
				}
				tmp := local
				if kind == "relative" {
					tmp = "local-tmp"
				}
				if kind == "symlink" {
					tmp = filepath.Join(t.TempDir(), "linked-tmp")
					if err := os.Symlink(local, tmp); err != nil {
						t.Fatal(err)
					}
				}
				log := filepath.Join(t.TempDir(), "owned.log")
				probe := `source ./build.sh
_color_init
mktemp() {
  local created
  created=$(command mktemp "$@") || return $?
  case "$created" in */govna-prep.* | */govna-go-prep.* | */govna-release.* | */govna-go-release.*)
    printf '%s\n' "$created" >> "$OWNED_LOG" ;;
  esac
  printf '%s\n' "$created"
}
root=$(_release_temp_root prep) || exit 20
case "$root/" in "$PWD/"*) exit 21 ;; esac
requested_tmpdir="$TMPDIR"
_prep_owned_open || exit 22
owned="$_prep_owned_dir"
_prep_owned_close
[ ! -e "$owned" ] || exit 23
export TMPDIR="$requested_tmpdir"
prep_main v0.1.0 'temp safety' || exit 24
export TMPDIR="$requested_tmpdir"
_rel_assume_yes=1
_release_stack_after_commit() { :; }
git() { if [ "$1" = push ]; then return 0; fi; command git "$@"; }
`
				entry := "rel_run"
				if stack.name == "Swift" {
					entry = "release_main"
				}
				probe += entry + " v0.1.0 'temp safety' || exit 25\n"
				probe += "if " + entry + " v0.1.0 'temp safety'; then exit 27; fi\n"
				probe += `for owned in "${_release_core_dir:-}" "${_build_owned_dir:-}" "${_prep_owned_dir:-}"; do
  [ -z "$owned" ] || [ ! -e "$owned" ] || exit 26
done
`
				cmd := exec.Command(bash5, "-c", probe)
				cmd.Dir = dir
				cmd.Env = append(environWithout("PATH", "TMPDIR", "GOVNA_PREP_VALIDATION_TOKEN"), "PATH="+path, "TMPDIR="+tmp, "OWNED_LOG="+log, "NO_COLOR=1", "TERM=dumb")
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("local TMPDIR: %v\n%s", err, out)
				}
				ownedPaths := strings.Fields(string(mustRead(t, log)))
				if len(ownedPaths) < 4 {
					t.Fatalf("missing invocation directory evidence: %v", ownedPaths)
				}
				for _, owned := range ownedPaths {
					relative, err := filepath.Rel(dir, owned)
					if err != nil || (relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator))) {
						t.Fatalf("temporary directory is inside worktree: %s", owned)
					}
					if _, err := os.Stat(owned); !os.IsNotExist(err) {
						t.Fatalf("invocation directory survived: %s: %v", owned, err)
					}
				}
				entries, err := os.ReadDir(local)
				if err != nil || len(entries) != 0 {
					t.Fatalf("temporary state entered worktree: %v, %v", entries, err)
				}
			})
		}
	}
}

// TestPrepRefusalCleansTemporaryState covers EXIT cleanup after prep has
// opened its invocation directory and a later transformation refuses.
func TestPrepRefusalCleansTemporaryState(t *testing.T) {
	t.Parallel()
	for _, stack := range changelogStacks() {
		t.Run(stack.name, func(t *testing.T) {
			dir, path := stack.fixture(t)
			local := filepath.Join(dir, "local-tmp")
			if err := os.Mkdir(local, 0o755); err != nil {
				t.Fatal(err)
			}
			log := filepath.Join(t.TempDir(), "owned.log")
			probe := `source ./build.sh
_color_init
mktemp() {
  local created
  created=$(command mktemp "$@") || return $?
  printf '%s\n' "$created" >> "$OWNED_LOG"
  printf '%s\n' "$created"
}
_prep_sweep_plan() { printf 'injected prep refusal\n' >&2; return 1; }
prep_main v0.1.0 'temp refusal'
`
			cmd := exec.Command(bash5, "-c", probe)
			cmd.Dir = dir
			cmd.Env = append(environWithout("PATH", "TMPDIR", "GOVNA_PREP_VALIDATION_TOKEN"), "PATH="+path, "TMPDIR="+local, "OWNED_LOG="+log, "NO_COLOR=1", "TERM=dumb")
			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), "injected prep refusal") {
				t.Fatalf("prep did not reach the injected refusal: %v\n%s", err, out)
			}
			owned := strings.Fields(string(mustRead(t, log)))
			if len(owned) == 0 {
				t.Fatal("prep created no invocation state")
			}
			for _, path := range owned {
				if relative, err := filepath.Rel(dir, path); err != nil || (relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator))) {
					t.Fatalf("prep scratch entered worktree: %s", path)
				}
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("prep scratch survived refusal: %s: %v", path, err)
				}
			}
			if entries, err := os.ReadDir(local); err != nil || len(entries) != 0 {
				t.Fatalf("repository-local TMPDIR changed: %v: %v", entries, err)
			}
		})
	}
}

// TestRustBuildTokenStaysCurrentWithRepositoryLocalTMPDIR passes the actual
// build's printed token into prep, including relative and symlinked paths.
func TestRustBuildTokenStaysCurrentWithRepositoryLocalTMPDIR(t *testing.T) {
	t.Parallel()
	for _, stack := range changelogStacks() {
		if stack.name != "Rust" {
			continue
		}
		for _, kind := range []string{"absolute", "relative", "symlink"} {
			t.Run(kind, func(t *testing.T) {
				dir, path := stack.fixture(t)
				local := filepath.Join(dir, "local-tmp")
				if err := os.Mkdir(local, 0o755); err != nil {
					t.Fatal(err)
				}
				tmp := local
				if kind == "relative" {
					tmp = "local-tmp"
				}
				if kind == "symlink" {
					tmp = filepath.Join(t.TempDir(), "linked-tmp")
					if err := os.Symlink(local, tmp); err != nil {
						t.Fatal(err)
					}
				}
				runCommand := func(args ...string) (string, error) {
					cmd := exec.Command(bash5, args...)
					cmd.Dir = dir
					cmd.Env = append(environWithout("PATH", "TMPDIR", "GOVNA_PREP_VALIDATION_TOKEN"), "PATH="+path, "TMPDIR="+tmp, "NO_COLOR=1", "TERM=dumb")
					out, err := cmd.CombinedOutput()
					return string(out), err
				}
				out, err := runCommand("./build.sh")
				if err != nil {
					t.Fatalf("Rust build: %v\n%s", err, out)
				}
				match := regexp.MustCompile(`(?m)^\s*(v2:[^\s]+)\s*$`).FindStringSubmatch(out)
				if len(match) != 2 {
					t.Fatalf("build printed no validation token:\n%s", out)
				}
				out, err = runCommand("./build.sh", "prep", "-t", match[1], "v0.1.0", "token safety")
				if err != nil || !strings.Contains(out, "validation evidence: current") || strings.Contains(out, "fallback pre-change build") {
					t.Fatalf("printed build token went stale: %v\n%s", err, out)
				}
				if entries, err := os.ReadDir(local); err != nil || len(entries) != 0 {
					t.Fatalf("local TMPDIR changed: %v: %v", entries, err)
				}
			})
		}
	}
}

// TestGoReleaseKeepsCompilerTMPDIROutsideWorktree exercises the compilation
// hook with a toolchain fixture that refuses repository-local temporary data.
func TestGoReleaseKeepsCompilerTMPDIROutsideWorktree(t *testing.T) {
	t.Parallel()
	profile := allReleaseProfiles()[0]
	dir := t.TempDir()
	remote := prepareUnbornReleaseFixture(t, profile.config, dir, "1.0.0", "compiler temp safety")
	local := filepath.Join(dir, "local-tmp")
	if err := os.Mkdir(local, 0o755); err != nil {
		t.Fatal(err)
	}
	external := t.TempDir()
	fakeBin := filepath.Join(external, "fakebin")
	fake := strings.Replace(fakeReleaseGo, "set -euo pipefail\n", `set -euo pipefail
resolved_tmp=$(cd "$TMPDIR" && pwd -P)
repo=$(pwd -P)
case "$resolved_tmp/" in "$repo/"*) printf 'compiler TMPDIR entered worktree\n' >&2; exit 98 ;; esac
`, 1)
	writeBuildFixture(t, filepath.Join(fakeBin, "go"), []byte(fake), 0o755)
	cmd := exec.Command(bash5, "./build.sh", "v1.0.0", "compiler temp safety", "--yes")
	cmd.Dir = dir
	cmd.Env = append(environWithout("PATH", "TMPDIR"), "PATH="+fakeBin+":"+os.Getenv("PATH"), "TMPDIR="+local,
		"FAKE_GOPATH="+filepath.Join(external, "gopath"), "FAKE_VERSION=1.0.0", "NO_COLOR=1", "TERM=dumb")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Go release with local compiler TMPDIR: %v\n%s", err, out)
	}
	if string(gitFixtureOutput(t, remote, "rev-parse", "v1.0.0^{commit}")) != string(gitFixtureOutput(t, dir, "rev-parse", "HEAD")) {
		t.Fatal("release did not push the compiled commit")
	}
	if entries, err := os.ReadDir(local); err != nil || len(entries) != 0 {
		t.Fatalf("compiler changed local TMPDIR: %v: %v", entries, err)
	}
}

// TestReleaseCoreIsSharedByEveryScript checks block identity and helper closure.
func TestReleaseCoreIsSharedByEveryScript(t *testing.T) {
	t.Parallel()
	const start = "# --- release core (one fragment in every build script) ---\n"
	const end = "# --- end release core ---\n"
	want := string(mustRead(t, filepath.Join(repoRoot(t), "internal/canon/assets/build-scan/release-core.sh")))
	functions := regexp.MustCompile(`(?m)^([a-zA-Z_][a-zA-Z_0-9]*)\(\) *\{`)
	for name, script := range changelogScripts(t) {
		i, j := strings.Index(script, start), strings.Index(script, end)
		if strings.Count(script, start) != 1 || strings.Count(script, end) != 1 || j < i {
			t.Fatalf("%s lacks exactly one release core", name)
		}
		if script[i:j+len(end)] != want {
			t.Errorf("%s release core differs from source", name)
		}
		for _, fn := range functions.FindAllStringSubmatch(want, -1) {
			if got := len(regexp.MustCompile(`(?m)^`+fn[1]+`\(\) *\{`).FindAllString(script, -1)); got != 1 {
				t.Errorf("%s defines %s %d times", name, fn[1], got)
			}
		}
	}
}

// TestReleaseCoreCandidateAndRetry exercises each stack's release entry point.
func TestReleaseCoreCandidateAndRetry(t *testing.T) {
	t.Parallel()
	for _, profile := range allReleaseProfiles() {
		for _, unborn := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/unborn=%v", profile.name, unborn), func(t *testing.T) {
				dir := t.TempDir()
				remote := prepareUnbornReleaseFixture(t, profile.config, dir, "1.0.0", "release safety")
				if !unborn {
					gitFixture(t, dir, "add", ".")
					gitFixture(t, dir, "commit", "-qm", "baseline")
				}
				writeBuildFixture(t, filepath.Join(dir, "notes.txt"), []byte("candidate\n"), 0o644)
				before := pathSnapshot(t, filepath.Join(dir, ".git"), "objects", "index")
				index := string(gitFixtureOutput(t, dir, "ls-files", "--stage"))
				probe := `source ./build.sh
type _color_init >/dev/null 2>&1 && _color_init
read() {
  if [ "$#" -eq 2 ] && [ "$2" = answer ]; then
    printf 'changed\n' >> notes.txt
    printf -v "$2" '%s' y
    return 0
  fi
  builtin read "$@"
}
rel_run v1.0.0 'release safety'
`
				if profile.name == "Swift" {
					probe = strings.ReplaceAll(probe, "rel_run v1.0.0", "release_main v1.0.0")
				}
				out, err := run(t, dir, "", "-c", probe)
				if err == nil || !strings.Contains(out, "candidate tree changed after approval; nothing was staged") {
					t.Fatalf("candidate change accepted: %v\n%s", err, out)
				}
				if pathSnapshot(t, filepath.Join(dir, ".git"), "objects", "index") != before || string(gitFixtureOutput(t, dir, "ls-files", "--stage")) != index || remoteRefs(t, remote) != "" {
					t.Fatal("candidate rejection changed HEAD, index, tags, or remote")
				}
				// Fail immediately after the verified commit, then retry through
				// the same stack entry point without creating a second commit.
				probe = `source ./build.sh
type _color_init >/dev/null 2>&1 && _color_init
_rel_assume_yes=1
_release_stack_after_commit() { return 9; }
rel_run v1.0.0 'release safety'
`
				if profile.name == "Swift" {
					probe = strings.ReplaceAll(probe, "rel_run v1.0.0", "release_main v1.0.0")
				}
				out, err = run(t, dir, "", "-c", probe)
				if err == nil || !strings.Contains(out, "Candidate tree files:") || !strings.Contains(out, "release sequence:") {
					t.Fatalf("post-commit failure: %v\n%s", err, out)
				}
				committed := string(gitFixtureOutput(t, dir, "rev-parse", "HEAD"))
				if strings.TrimSpace(string(gitFixtureOutput(t, dir, "show", "-s", "--format=%B", "HEAD"))) != "release safety" {
					t.Fatal("release commit message differs from approved message")
				}
				if status := string(gitFixtureOutput(t, dir, "status", "--porcelain")); status != "" {
					t.Fatalf("release commit left a dirty tree: %s", status)
				}
				if tags := string(gitFixtureOutput(t, dir, "tag", "--list")); tags != "" {
					t.Fatalf("tag created after failure: %s", tags)
				}
				out, err = runRelease(t, dir, "1.0.0", "v1.0.0", "release safety", "--yes")
				if err != nil || !strings.Contains(out, "reuse the displayed clean HEAD commit") {
					t.Fatalf("retry failed: %v\n%s", err, out)
				}
				for _, ref := range []string{"HEAD", "v1.0.0^{commit}"} {
					if string(gitFixtureOutput(t, dir, "rev-parse", ref)) != committed {
						t.Fatalf("%s differs from verified commit", ref)
					}
				}
				if string(gitFixtureOutput(t, remote, "rev-parse", "v1.0.0^{commit}")) != committed {
					t.Fatal("remote tag differs from verified commit")
				}
				if profile.name == "DOC" && strings.TrimSpace(string(gitFixtureOutput(t, dir, "cat-file", "-t", "v1.0.0"))) != "tag" {
					t.Fatal("DOC tag is not annotated")
				}
			})
		}
	}
}

// TestPrepCoreRejectsUnplannedChanges exercises real prep with mutations at
// build and write boundaries, including changes to otherwise planned files.
func TestPrepCoreRejectsUnplannedChanges(t *testing.T) {
	t.Parallel()
	for _, stack := range changelogStacks() {
		for _, mutation := range []string{"resolution", "build", "post-build", "write", "changelog", "plan"} {
			if mutation == "resolution" && stack.name != "Swift" {
				continue
			}
			if (mutation == "build" || mutation == "post-build") && (stack.name == "Go" || stack.name == "DOC") {
				continue
			}
			t.Run(stack.name+"/"+mutation, func(t *testing.T) {
				dir, path := stack.fixture(t)
				addCleanupFixture(t, dir, true)
				commitChangelogFixture(t, dir, func() {
					writeBuildFixture(t, filepath.Join(dir, "notes.txt"), []byte("unchanged\n"), 0o644)
					if mutation == "resolution" {
						writeBuildFixture(t, filepath.Join(dir, "Package.swift"), []byte("// fixture package\n"), 0o644)
					}
				})
				// Bash can copy an existing function by printing its definition;
				// replacing only its name preserves the real transformation.
				probe := "source ./build.sh\n_color_init\n"
				want := "resulting paths differ from the planned transformations"
				switch mutation {
				case "resolution":
					probe += `_require_swift() { :; }
_require_package() { :; }
_prep_validate_resolution() { printf 'unexpected\n' >> notes.txt; }
build_main() { :; }
`
				case "build":
					probe += `for fn in _build_all_phases build_main _prep_build; do
  if declare -F "$fn" >/dev/null; then
    eval "$fn() { printf 'unexpected\\n' >> notes.txt; }"
  fi
done
`
				case "post-build":
					probe += `_prep_build_count=0
build_main() { _prep_build_count=$((_prep_build_count + 1)); [ "$_prep_build_count" -ne 2 ] || printf 'unexpected\n' >> notes.txt; return 0; }
_prep_build() { build_main; }
_build_all_phases() { :; }
_prep_phase() { local label="$1"; shift; case "$label" in 'post-change build') printf 'unexpected\n' >> notes.txt; return 0 ;; esac; "$@"; }
`
				case "write":
					probe += `eval "$(declare -f _prep_apply_changelog_insert | sed '1s/_prep_apply_changelog_insert/_original_insert/')"
_prep_apply_changelog_insert() { _original_insert "$@"; printf 'unexpected\n' >> notes.txt; }
`
				case "changelog":
					probe += `eval "$(declare -f _prep_apply_changelog_insert | sed '1s/_prep_apply_changelog_insert/_original_insert/')"
_prep_apply_changelog_insert() {
  _original_insert "$@"
  case "$1" in */expected/*) ;; *) printf '| 0.0.8 | unexpected |\n' >> "$1" ;; esac
}
`
					want = "differs from its planned changelog transformation"
				case "plan":
					probe += `eval "$(declare -f _prep_sweep_plan | sed '1s/_prep_sweep_plan/_original_sweep/')"
_prep_sweep_plan() { _original_sweep "$@"; printf 'unexpected\n' >> plan.md; }
`
					want = "plan.md differs from its planned pointer removals"
				}
				probe += "prep_main v0.1.0 'AC7 Ship it'\n"
				cmd := exec.Command(bash5, "-c", probe)
				cmd.Dir = dir
				cmd.Env = append(environWithout("PATH", "GOVNA_PREP_VALIDATION_TOKEN"), "PATH="+path, "NO_COLOR=1", "TERM=dumb")
				out, err := cmd.CombinedOutput()
				if err == nil || !strings.Contains(string(out), want) {
					t.Fatalf("prep accepted %s mutation: %v; want %q\n%s", mutation, err, want, out)
				}
			})
		}
	}
}

// TestPrepDryRunWritesNoGitObjectsPerStack gives every dry run new content
// that a tree snapshot would add to the object store.
func TestPrepDryRunWritesNoGitObjectsPerStack(t *testing.T) {
	t.Parallel()
	for _, stack := range changelogStacks() {
		t.Run(stack.name, func(t *testing.T) {
			dir, path := stack.fixture(t)
			writeBuildFixture(t, filepath.Join(dir, "pending.txt"), []byte("new dry-run content\n"), 0o644)
			before := pathSnapshot(t, filepath.Join(dir, ".git"), "index")
			work := pathSnapshot(t, dir, ".git")
			for _, flag := range []string{"--dry-run", "-n"} {
				out, err := runNoPackageBuild(t, dir, path, "prep", flag, "v0.1.0", "Ship it")
				if err != nil {
					t.Fatalf("dry run: %v\n%s", err, out)
				}
				if before != pathSnapshot(t, filepath.Join(dir, ".git"), "index") || work != pathSnapshot(t, dir, ".git") {
					t.Fatal("dry run changed files or Git objects")
				}
			}
		})
	}
}

// TestPrepOptionalLockfiles checks lockfile changes through actual prep.
func TestPrepOptionalLockfiles(t *testing.T) {
	t.Parallel()
	for _, stack := range changelogStacks() {
		if stack.name != "Rust" {
			continue
		}
		for _, mode := range []string{"unchanged", "changed", "current-version", "bad-version"} {
			if (mode == "bad-version" || mode == "current-version") && stack.name != "Rust" {
				continue
			}
			t.Run(stack.name+"/"+mode, func(t *testing.T) {
				dir, path := stack.fixture(t)
				lock := "Cargo.lock"
				commitChangelogFixture(t, dir, func() {
					writeBuildFixture(t, filepath.Join(dir, lock), []byte("old lock\n"), 0o644)
					if stack.name == "Rust" {
						writeBuildFixture(t, filepath.Join(dir, "Cargo.toml"), []byte("[package]\nname = \"widget\"\nversion = \"0.0.1\"\n"), 0o644)
					}
				})
				if mode == "current-version" {
					commitChangelogFixture(t, dir, func() {
						data := string(mustRead(t, filepath.Join(dir, "Cargo.toml")))
						writeBuildFixture(t, filepath.Join(dir, "Cargo.toml"), []byte(strings.ReplaceAll(data, "0.0.1", "0.1.0")), 0o644)
					})
				}
				probe := `source ./build.sh
_color_init
_require_cargo() { :; }
_build_all_phases() { :; }
_prep_phase() { local label="$1"; shift; case "$label" in 'post-change build') return 0 ;; esac; "$@"; }
`
				change := ":"
				if mode == "changed" {
					change = "printf 'new lock\\n' > " + lock
				} else if mode == "bad-version" {
					change = "printf '\\n# unexpected\\n' >> Cargo.toml"
				}
				probe += "_refresh_cargo_lock() { " + change + "; }\n_prep_build() { " + change + "; }\nprep_main v0.1.0 'Ship it'\n"
				cmd := exec.Command(bash5, "-c", probe)
				cmd.Dir = dir
				cmd.Env = append(os.Environ(), "PATH="+path, "NO_COLOR=1", "TERM=dumb", "GOVNA_PREP_VALIDATION_TOKEN=")
				out, err := cmd.CombinedOutput()
				if mode == "bad-version" {
					if err == nil || !strings.Contains(string(out), "Cargo.toml differs from its planned version transformation") {
						t.Fatalf("bad version accepted: %v\n%s", err, out)
					}
				} else if err != nil {
					t.Fatalf("optional lock %s: %v\n%s", mode, err, out)
				} else {
					want := "old lock\n"
					if mode == "changed" {
						want = "new lock\n"
					}
					if got := string(mustRead(t, filepath.Join(dir, lock))); got != want {
						t.Fatalf("lock content=%q, want %q", got, want)
					}
				}
			})
		}
	}
}
