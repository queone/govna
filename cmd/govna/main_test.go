package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/queone/govna/internal/repository"
	"github.com/queone/govna/internal/update"
)

// Stub the Claude Code version probe so no test runs the real program.
func init() {
	repository.AgentVersionHook = func() ([]byte, error) { return []byte("2.1.277 (Claude Code)"), nil }
}

// stubUpdate stands in for the update check so no test asks the module proxy.
func stubUpdate() (update.Result, error) {
	return update.Result{Current: "v" + programVersion, Skipped: "test stub"}, nil
}

func plainEnvironment() environment {
	return environment{lookupEnv: func(string) (string, bool) { return "", false }, checkUpdate: stubUpdate}
}

func mapEnvironment(stdoutTerminal, stderrTerminal bool, values map[string]string) environment {
	return environment{stdoutTerminal: stdoutTerminal, stderrTerminal: stderrTerminal, lookupEnv: func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}, checkUpdate: stubUpdate}
}

func execute(args ...string) (string, string, int) {
	return executeIn(plainEnvironment(), args...)
}

func executeIn(env environment, args ...string) (string, string, int) {
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr, env)
	return stdout.String(), stderr.String(), code
}

// noUpdateEnvironment fails the test when a command runs the update check.
func noUpdateEnvironment(t *testing.T) environment {
	env := plainEnvironment()
	env.checkUpdate = func() (update.Result, error) {
		t.Error("command ran the update check")
		return update.Result{}, nil
	}
	return env
}

func pageHeader() string {
	return fmt.Sprintf("govna v%s\nAdd and maintain Govna governance files\ngithub.com/queone/govna\n\n", programVersion)
}

func topLevelPage() string {
	return pageHeader() +
		"Usage\n" +
		"  govna COMMAND [options]\n" +
		"\n" +
		"Commands\n" +
		"  apply    add Govna governance files to a repository\n" +
		"  audit    check a repository with Govna for updates and local changes\n" +
		"  rm       write a reviewable AC for removing Govna files\n" +
		"  suspend  turn Govna off in this worktree until resume\n" +
		"  resume   put back the AGENTS.md that suspend saved\n" +
		"  render   write the selected built-in Govna files to a directory\n" +
		"  version  print versions and whether an update or audit is due\n" +
		"  help     show this help\n" +
		"\n" +
		"  Run 'govna COMMAND -h' for command-specific options.\n" +
		"\n" +
		"Options\n" +
		"  -v, --version   print executable version\n" +
		"  -h, -?, --help  show this help\n"
}

func TestVersionAliases(t *testing.T) {
	for _, alias := range []string{"-v", "--version", "ver", "v"} {
		t.Run(alias, func(t *testing.T) {
			stdout, stderr, code := executeIn(noUpdateEnvironment(t), alias)
			assertResult(t, stdout, stderr, code, fmt.Sprintf("govna v%s\n", programVersion), "", 0)
		})
	}
}

func TestCommandVersionFlags(t *testing.T) {
	for _, command := range []string{"apply", "audit", "rm", "render", "suspend", "resume"} {
		for _, flag := range []string{"-v", "--version"} {
			t.Run(command+" "+flag, func(t *testing.T) {
				stdout, stderr, code := executeIn(noUpdateEnvironment(t), command, flag)
				assertResult(t, stdout, stderr, code, fmt.Sprintf("govna v%s\n", programVersion), "", 0)
			})
		}
	}
}

func TestDetailedVersion(t *testing.T) {
	stdout, stderr, code := execute("version")
	assertResult(t, stdout, stderr, code, fmt.Sprintf("govna v%s\nEmbedded governance-file version (canon version): v%s\nupdate: skipped (test stub)\n", programVersion, canonVersion), "", 0)

	stdout, stderr, code = execute("version", "extra", "ignored")
	assertResult(t, stdout, stderr, code, "", "unexpected argument for version: extra\nUsage: govna version\n", 2)
}

func TestTopLevelUsage(t *testing.T) {
	expected := topLevelPage()

	stdout, stderr, code := execute()
	assertResult(t, stdout, stderr, code, "", expected, 2)
	for _, alias := range []string{"-h", "--help", "-?", "help", "h"} {
		t.Run(alias, func(t *testing.T) {
			stdout, stderr, code := execute(alias)
			assertResult(t, stdout, stderr, code, expected, "", 0)
		})
	}
	for _, hidden := range []string{"render-canon", "drift-scan", "ver,", " v ", " h "} {
		if strings.Contains(expected, hidden) {
			t.Fatalf("hidden alias %q must stay unlisted", hidden)
		}
	}

	stdout, stderr, code = execute("deps")
	assertResult(t, stdout, stderr, code, "", "unknown command: deps\n"+expected, 2)
}

func TestCommandHelpPages(t *testing.T) {
	render := pageHeader() +
		"Usage\n" +
		"  govna render [options] TARGET\n" +
		"\n" +
		"  Write the selected built-in Govna files to TARGET/ using repository-relative\n" +
		"  paths. This command does not add an adoption AC. Existing target files remain\n" +
		"  unless render replaces them; empty the directory first when you need only the\n" +
		"  rendered files.\n" +
		"\n" +
		"Options\n" +
		"  -f, --flavor code|doc   select Govna file set: CODE or DOC (default: inferred from cwd)\n" +
		"  -s, --stack NAME        select CODE stack (default: inferred from cwd manifests)\n" +
		"  -m, --module-path PATH  module path for Go CODE files (default: read from cwd's go.mod)\n" +
		"  -k, --with-children     include the rules for a CODE parent that declares a child repository\n" +
		"  -u, --with-utilities    include the command-line rules before the first utility exists\n" +
		"  -c, --child             write only the child repository files for the CODE stack\n" +
		"  -o, --orphan            write only the orphan note for a dropped child repository\n" +
		"  -v, --version           print executable version\n" +
		"  -h, -?, --help          show this help\n"
	audit := pageHeader() +
		"Usage\n" +
		"  govna audit [options]\n" +
		"\n" +
		"  Compare a repository's Govna files with the files built into this executable.\n" +
		"  Run from the repository root with no positional arguments. Writes a reviewable\n" +
		"  AC under govna/ when updates or Director choices are needed.\n" +
		"  Use --check to report the result without writing anything.\n" +
		"\n" +
		"Options\n" +
		"  -f, --flavor code|doc  Govna file set (CODE or DOC; default: auto-detect)\n" +
		"  -s, --stack NAME       CODE stack (default: inferred from manifests)\n" +
		"  -u, --with-utilities   compare against the command-line rules before the first utility exists\n" +
		"  -c, --check            report updates without writing an AC (exit 3 when found)\n" +
		"  -j, --json             emit JSON report alongside markdown emission\n" +
		"  -l, --diff-lines N     diff truncation limit (default: 200)\n" +
		"  -n, --repo-name NAME   override repo name (default: basename of cwd)\n" +
		"  -v, --version          print executable version\n" +
		"  -h, -?, --help         show this help\n"
	apply := pageHeader() +
		"Usage\n" +
		"  govna apply [options]\n" +
		"\n" +
		"  Add Govna governance files to the current directory. Govna identifies the\n" +
		"  repository type, reports any required option it cannot determine, and writes an\n" +
		"  AC for review.\n" +
		"\n" +
		"Options\n" +
		"  -f, --flavor code|doc   Govna file set (CODE or DOC; default: auto-detect)\n" +
		"  -s, --stack NAME        CODE stack (default: inferred from manifests)\n" +
		"  -n, --repo-name NAME    repo name (default: basename of cwd)\n" +
		"  -m, --module-path PATH  module path for Go CODE files (default: read from go.mod)\n" +
		"  -g, --init-git          initialize git if the target is not a repo\n" +
		"  -c, --child PATH        add the repository at PATH as a child of this CODE parent\n" +
		"  -v, --version           print executable version\n" +
		"  -h, -?, --help          show this help\n"
	rm := pageHeader() +
		"Usage\n" +
		"  govna rm [options]\n" +
		"\n" +
		"  Write an AC that lists which Govna files can be removed and which files\n" +
		"  need a Director choice. Run from the repository root with no positional\n" +
		"  arguments. This command deletes nothing.\n" +
		"\n" +
		"Options\n" +
		"  -f, --flavor code|doc  Govna file set (CODE or DOC; default: auto-detect)\n" +
		"  -s, --stack NAME       CODE stack (default: inferred from manifests)\n" +
		"  -n, --repo-name NAME   override repo name (default: basename of cwd)\n" +
		"  -c, --child PATH       write an AC that drops one declared child repository\n" +
		"  -v, --version          print executable version\n" +
		"  -h, -?, --help         show this help\n"
	suspendPage := pageHeader() +
		"Usage\n" +
		"  govna suspend\n" +
		"\n" +
		"  Turn Govna off in this Git worktree: save AGENTS.md in the worktree's Git\n" +
		"  directory and leave only its ## Project Rules section. Run from the worktree's\n" +
		"  top level with no arguments. Run govna resume to put AGENTS.md back.\n" +
		"\n" +
		"Options\n" +
		"  -v, --version   print executable version\n" +
		"  -h, -?, --help  show this help\n"
	resumePage := pageHeader() +
		"Usage\n" +
		"  govna resume\n" +
		"\n" +
		"  Put back the AGENTS.md that govna suspend saved in this Git worktree. Run\n" +
		"  from the worktree's top level with no arguments. Resume changes nothing when\n" +
		"  AGENTS.md changed since the suspend, and says how to recover.\n" +
		"\n" +
		"Options\n" +
		"  -v, --version   print executable version\n" +
		"  -h, -?, --help  show this help\n"
	for _, tc := range []struct {
		command string
		want    string
	}{
		{"suspend", suspendPage},
		{"resume", resumePage},
		{"render", render},
		{"render-canon", render},
		{"audit", audit},
		{"drift-scan", audit},
		{"apply", apply},
		{"rm", rm},
	} {
		for _, flag := range []string{"-h", "-?", "--help"} {
			t.Run(tc.command+" "+flag, func(t *testing.T) {
				stdout, stderr, code := execute(tc.command, flag)
				assertResult(t, stdout, stderr, code, tc.want, "", 0)
			})
		}
	}
}

func TestRenderAliasesOperational(t *testing.T) {
	cwd := t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, "Cargo.toml"), []byte("[package]\nname = \"widget\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(cwd)
	for _, command := range []string{"render", "render-canon"} {
		target := command + "-out"
		stdout, stderr, code := execute(command, target)
		if code != 0 || stderr != "" || stdout != filepath.Join(cwd, target)+"\n" {
			t.Fatalf("%s: stdout=%q stderr=%q code=%d", command, stdout, stderr, code)
		}
	}
}

func TestTopLevelGeneratedVersionAxes(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	stdout, stderr, code := execute("apply", "--flavor", "doc")
	if code != 0 {
		t.Fatalf("apply code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	applyBody, err := os.ReadFile(filepath.Join(root, "govna", "ac1-govna-apply.md"))
	if err != nil {
		t.Fatal(err)
	}
	wantApply := fmt.Sprintf("Govna executable v%s added its embedded governance files (canon v%s) for the DOC repository", programVersion, canonVersion)
	if !strings.Contains(string(applyBody), wantApply) {
		t.Fatalf("apply body omits top-level version axes: %s", applyBody)
	}

	gitMainTest(t, root, "init", "-q")
	gitMainTest(t, root, "config", "user.email", "fixture@example.invalid")
	gitMainTest(t, root, "config", "user.name", "Fixture")
	gitMainTest(t, root, "add", ".")
	gitMainTest(t, root, "commit", "-qm", "govna apply")
	if err := os.Remove(filepath.Join(root, "govna", "roles.md")); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code = execute("audit")
	if code != 0 {
		t.Fatalf("audit code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	auditMatches, err := filepath.Glob(filepath.Join(root, "govna", "ac*-audit-"+"v"+canonVersion+".md"))
	if err != nil || len(auditMatches) != 1 {
		t.Fatalf("audit matches=%v err=%v", auditMatches, err)
	}
	assertGeneratedMarkerAxes(t, auditMatches[0], "<!-- audit: emitted-by govna ")

	stdout, stderr, code = execute("rm")
	if code != 0 {
		t.Fatalf("rm code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	removalMatches, err := filepath.Glob(filepath.Join(root, "govna", "ac*-govna-rm-"+"v"+canonVersion+".md"))
	if err != nil || len(removalMatches) != 1 {
		t.Fatalf("removal matches=%v err=%v", removalMatches, err)
	}
	assertGeneratedMarkerAxes(t, removalMatches[0], "<!-- govna-rm: emitted-by govna ")
}

func assertGeneratedMarkerAxes(t *testing.T, path, markerPrefix string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("%sexecutable v%s with embedded canon v%s sha256:", markerPrefix, programVersion, canonVersion)
	if !strings.HasPrefix(string(content), want) {
		t.Fatalf("%s marker omits top-level version axes: %s", path, content)
	}
}

func gitMainTest(t *testing.T, root string, args ...string) {
	t.Helper()
	commandArgs := append([]string{"-C", root}, args...)
	if output, err := exec.Command("git", commandArgs...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", commandArgs, err, output)
	}
}

func TestColorGating(t *testing.T) {
	tests := []struct {
		name     string
		terminal bool
		env      map[string]string
		colored  bool
	}{
		{"non-terminal", false, map[string]string{"TERM": "xterm-256color"}, false},
		{"NO_COLOR empty", true, map[string]string{"NO_COLOR": "", "TERM": "xterm-256color"}, false},
		{"TERM dumb", true, map[string]string{"TERM": "dumb", "COLORTERM": "truecolor"}, false},
		{"unsupported", true, map[string]string{"TERM": "xterm"}, false},
		{"truecolor", true, map[string]string{"COLORTERM": "truecolor"}, true},
		{"24bit", true, map[string]string{"COLORTERM": "24bit"}, true},
		{"256color", true, map[string]string{"TERM": "screen-256color"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run([]string{"-h"}, &stdout, &stderr, mapEnvironment(tc.terminal, false, tc.env)); code != 0 || stderr.Len() != 0 {
				t.Fatalf("help exit=%d stderr=%q", code, stderr.String())
			}
			got := stdout.String()
			if !tc.colored {
				if strings.Contains(got, "\x1b[") {
					t.Fatalf("unexpected color: %q", got)
				}
				return
			}
			wantPrefix := fmt.Sprintf("\x1b[1;38;5;231mgovna\x1b[0m v%s\n\x1b[38;5;245mAdd and maintain Govna governance files\x1b[0m\n\x1b[38;5;242mgithub.com/queone/govna\x1b[0m\n\n\x1b[1;38;5;231mUsage\x1b[0m\n", programVersion)
			if !strings.HasPrefix(got, wantPrefix) {
				t.Fatalf("color prefix mismatch: %q", got)
			}
			for _, heading := range []string{"Commands", "Options"} {
				if !strings.Contains(got, "\n\x1b[1;38;5;231m"+heading+"\x1b[0m\n") {
					t.Fatalf("colored heading %s missing: %q", heading, got)
				}
			}
			if strings.Contains(got, "\x1b[1m") {
				t.Fatalf("bold must be one sequence with the color: %q", got)
			}
		})
	}
}

func TestColorFollowsWrittenStream(t *testing.T) {
	env := mapEnvironment(false, true, map[string]string{"TERM": "xterm-256color"})
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-h"}, &stdout, &stderr, env); code != 0 || strings.Contains(stdout.String(), "\x1b[") {
		t.Fatalf("requested help on a non-terminal stdout must be plain: code=%d %q", code, stdout.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := run(nil, &stdout, &stderr, env); code != 2 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "\x1b[1;38;5;231mgovna\x1b[0m v") {
		t.Fatalf("usage error on a color stderr must be colored: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func assertResult(t *testing.T, stdout, stderr string, code int, wantStdout, wantStderr string, wantCode int) {
	t.Helper()
	if stdout != wantStdout || stderr != wantStderr || code != wantCode {
		t.Fatalf("result mismatch\nstdout: %q\nwant:   %q\nstderr: %q\nwant:   %q\ncode: %d, want %d", stdout, wantStdout, stderr, wantStderr, code, wantCode)
	}
}

func TestDetailedVersionUpdateLine(t *testing.T) {
	checked := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	stamp := checked.Local().Format(time.DateTime)
	current := "v" + programVersion
	install := "run go install github.com/queone/govna/cmd/govna@v99.0.0"
	cases := []struct {
		name   string
		result update.Result
		err    error
		color  bool
		want   string
	}{
		{"available", update.Result{Current: current, Latest: "v99.0.0", Available: true, CheckedAt: checked}, nil, false, "v99.0.0 available; " + install},
		{"available in color", update.Result{Current: current, Latest: "v99.0.0", Available: true, CheckedAt: checked}, nil, true, "\x1b[38;5;220mv99.0.0 available; " + install + "\x1b[0m"},
		{"current", update.Result{Current: current, Latest: current, CheckedAt: checked}, nil, true, "none (" + current + " is the latest, checked " + stamp + ")"},
		{"latest is not a release", update.Result{Current: current, CheckedAt: checked}, nil, false, "none (checked " + stamp + ")"},
		{"proxy lags the running version", update.Result{Current: current, Latest: "v0.0.1", CheckedAt: checked}, nil, false, "none (checked " + stamp + ")"},
		{"skipped", update.Result{Current: current, Skipped: "NO_UPDATE_CHECK is set"}, nil, false, "skipped (NO_UPDATE_CHECK is set)"},
		{"failed", update.Result{Current: current}, errors.New("check for update of github.com/queone/govna: proxy answered 500"), false, "unknown (check for update of github.com/queone/govna: proxy answered 500)"},
		{"joined errors", update.Result{Current: current}, errors.Join(errors.New("check for update: offline"), errors.New("write update cache: read-only")), false, "unknown (check for update: offline; write update cache: read-only)"},
		{"recent failure with nothing cached", update.Result{Current: current, FromCache: true, Skipped: update.SkippedRecentFailure}, nil, false, "unknown (recent check failed)"},
		{"recent failure with a cached release", update.Result{Current: current, Latest: "v99.0.0", Available: true, CheckedAt: checked, FromCache: true, Skipped: update.SkippedRecentFailure}, nil, false, "v99.0.0 available; " + install},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := mapEnvironment(tc.color, false, map[string]string{"TERM": "xterm-256color"})
			env.checkUpdate = func() (update.Result, error) { return tc.result, tc.err }
			stdout, stderr, code := executeIn(env, "version")
			want := fmt.Sprintf("govna v%s\nEmbedded governance-file version (canon version): v%s\nupdate: %s\n", programVersion, canonVersion, tc.want)
			assertResult(t, stdout, stderr, code, want, "", 0)
		})
	}
}

// versionFixture applies Govna to a new Go repository, commits it, and returns
// its root with the working directory moved there.
func versionFixture(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "widget")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/widget\n\ngo 1.27.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	if stdout, stderr, code := execute("apply", "--flavor", "code", "--stack", "go"); code != 0 {
		t.Fatalf("apply code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if err := os.Remove(filepath.Join(root, "govna", "ac1-govna-apply.md")); err != nil {
		t.Fatal(err)
	}
	gitMainTest(t, root, "init", "-q")
	gitMainTest(t, root, "config", "user.email", "fixture@example.invalid")
	gitMainTest(t, root, "config", "user.name", "Fixture")
	gitMainTest(t, root, "add", ".")
	gitMainTest(t, root, "commit", "-qm", "adopt")
	return root
}

// ageCanonStamps rewrites both version stamps to version, as a version-only
// update leaves them.
func ageCanonStamps(t *testing.T, root, version string) {
	t.Helper()
	metaPath := filepath.Join(root, "govna", "metadata.txt")
	meta, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	aged := strings.Replace(string(meta), "canon_version = v"+canonVersion, "canon_version = "+version, 1)
	basePath := filepath.Join(root, "govna", "canon-baseline.txt")
	baseline, err := os.ReadFile(basePath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(baseline), "\n")
	lines[1] = "canon_version = " + version
	for i, line := range lines {
		if fields := strings.Split(line, "\t"); len(fields) == 3 && fields[0] == "govna/metadata.txt" {
			lines[i] = fmt.Sprintf("%s\t%s\t%x", fields[0], fields[1], sha256.Sum256([]byte(aged)))
		}
	}
	if err := os.WriteFile(metaPath, []byte(aged), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(basePath, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestVersionRecommendsAuditForOlderCanonWithUpdates(t *testing.T) {
	root := versionFixture(t)
	ageCanonStamps(t, root, "v0.1.0")
	rolesPath := filepath.Join(root, "govna", "roles.md")
	roles, err := os.ReadFile(rolesPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rolesPath, append(roles, []byte("\nA local edit.\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := execute("version")
	want := fmt.Sprintf("govna v%s\nEmbedded governance-file version (canon version): v%s\nupdate: skipped (test stub)\nrecommend: run govna audit (repository canon v0.1.0, installed v%s)\n", programVersion, canonVersion, canonVersion)
	assertResult(t, stdout, stderr, code, want, "", 0)
}

func TestVersionStaysQuietWithoutAuditWork(t *testing.T) {
	plain := fmt.Sprintf("govna v%s\nEmbedded governance-file version (canon version): v%s\nupdate: skipped (test stub)\n", programVersion, canonVersion)
	t.Run("no metadata", func(t *testing.T) {
		t.Chdir(t.TempDir())
		stdout, stderr, code := execute("version")
		assertResult(t, stdout, stderr, code, plain, "", 0)
	})
	t.Run("embedded canon", func(t *testing.T) {
		versionFixture(t)
		stdout, stderr, code := execute("version")
		assertResult(t, stdout, stderr, code, plain, "", 0)
	})
	t.Run("newer canon", func(t *testing.T) {
		root := versionFixture(t)
		ageCanonStamps(t, root, "v999.0.0")
		stdout, stderr, code := execute("version")
		assertResult(t, stdout, stderr, code, plain, "", 0)
	})
	t.Run("version-only update", func(t *testing.T) {
		root := versionFixture(t)
		ageCanonStamps(t, root, "v0.1.0")
		if stdout, stderr, code := execute("audit", "--check"); code != 0 || !strings.HasPrefix(stdout, "Only the canon version changed: ") {
			t.Fatalf("fixture is not a version-only update: code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		stdout, stderr, code := execute("version")
		assertResult(t, stdout, stderr, code, plain, "", 0)
	})
}

func TestVersionReportsFailedAuditCheckOnce(t *testing.T) {
	plain := fmt.Sprintf("govna v%s\nEmbedded governance-file version (canon version): v%s\nupdate: skipped (test stub)\n", programVersion, canonVersion)
	cases := map[string]func(t *testing.T, root string){
		"malformed baseline": func(t *testing.T, root string) {
			ageCanonStamps(t, root, "v0.1.0")
			if err := os.WriteFile(filepath.Join(root, "govna", "canon-baseline.txt"), []byte("not a baseline\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"unreadable metadata": func(t *testing.T, root string) {
			path := filepath.Join(root, "govna", "metadata.txt")
			if err := os.Chmod(path, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
			if _, err := os.ReadFile(path); err == nil {
				t.Skip("running with privileges that read a mode-0 file")
			}
		},
		"invalid canon version": func(t *testing.T, root string) {
			path := filepath.Join(root, "govna", "metadata.txt")
			meta, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(meta), "canon_version = v"+canonVersion, "canon_version = 0.1", 1)), 0o644); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, breakRepo := range cases {
		t.Run(name, func(t *testing.T) {
			root := versionFixture(t)
			breakRepo(t, root)
			stdout, stderr, code := execute("version")
			if stdout != plain || code != 0 {
				t.Fatalf("stdout=%q code=%d, want %q and 0", stdout, code, plain)
			}
			if !strings.HasPrefix(stderr, "audit check: ") || strings.Count(stderr, "\n") != 1 || !strings.HasSuffix(stderr, "\n") {
				t.Fatalf("stderr=%q, want exactly one audit check line", stderr)
			}
		})
	}
}

// TestAuditReportsConsumerStillCarryingToolRules checks that a consumer whose
// AGENTS.md keeps the rules this canon moved into its tools sees AGENTS.md as
// an update.
func TestAuditReportsConsumerStillCarryingToolRules(t *testing.T) {
	root := versionFixture(t)
	path := filepath.Join(root, "AGENTS.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	current := "- Run `./build.sh fit` on one private provisional prefix-plus-summary string for the projected complete pending release batch before another AC enters Implement.\n"
	retired := "- Measure the projected complete pending release batch with one private provisional prefix-plus-summary string before another AC enters Implement.\n"
	if strings.Count(string(data), current) != 1 {
		t.Fatal("fixture AGENTS.md lacks the current fit-check rule")
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), current, retired, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := execute("audit", "--check", "--json")
	if code != 3 {
		t.Fatalf("audit --check --json code=%d, want 3\nstdout=%q\nstderr=%q", code, stdout, stderr)
	}
	var report struct {
		Files []struct {
			Relpath        string `json:"relpath"`
			Classification string `json:"classification"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("audit JSON: %v\n%s", err, stdout)
	}
	for _, file := range report.Files {
		if file.Relpath == "AGENTS.md" {
			if file.Classification == "match" {
				t.Fatalf("AGENTS.md classified match, want drift")
			}
			return
		}
	}
	t.Fatalf("audit report omits AGENTS.md: %s", stdout)
}

func TestVersionOnlyRepositoryStillRemovesAndAddsChildren(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "widget")
	child := filepath.Join(base, "engine")
	for dir, module := range map[string]string{root: "example.com/widget", child: "example.com/engine"} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+module+"\n\ngo 1.27.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
	if stdout, stderr, code := execute("apply", "--flavor", "code", "--stack", "go"); code != 0 {
		t.Fatalf("apply code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	metaPath := filepath.Join(root, "govna", "metadata.txt")
	meta, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	aged := strings.Replace(string(meta), "canon_version = v"+canonVersion, "canon_version = v0.1.0", 1)
	basePath := filepath.Join(root, "govna", "canon-baseline.txt")
	baseline, err := os.ReadFile(basePath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(baseline), "\n")
	lines[1] = "canon_version = v0.1.0"
	for i, line := range lines {
		if fields := strings.Split(line, "\t"); len(fields) == 3 && fields[0] == "govna/metadata.txt" {
			lines[i] = fmt.Sprintf("%s\t%s\t%x", fields[0], fields[1], sha256.Sum256([]byte(aged)))
		}
	}
	if err := os.WriteFile(metaPath, []byte(aged), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(basePath, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "govna", "ac1-govna-apply.md")); err != nil {
		t.Fatal(err)
	}
	gitMainTest(t, root, "init", "-q")
	gitMainTest(t, root, "config", "user.email", "fixture@example.invalid")
	gitMainTest(t, root, "config", "user.name", "Fixture")
	gitMainTest(t, root, "add", ".")
	gitMainTest(t, root, "commit", "-qm", "older canon stamps")
	if stdout, stderr, code := execute("audit", "--check"); code != 0 || !strings.HasPrefix(stdout, "Only the canon version changed: ") {
		t.Fatalf("audit --check code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if stdout, stderr, code := execute("apply", "--child", "../engine"); code != 0 {
		t.Fatalf("apply --child in a version-only repository code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if stdout, stderr, code := execute("rm"); code != 0 {
		t.Fatalf("rm in a version-only repository code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if matches, err := filepath.Glob(filepath.Join(root, "govna", "ac*-govna-rm-v*.md")); err != nil || len(matches) != 1 {
		t.Fatalf("rm wrote %v err=%v, want one removal AC", matches, err)
	}
}

func TestVersionReportsSuspensionInPlaceOfTheAuditCheck(t *testing.T) {
	root := versionFixture(t)
	ageCanonStamps(t, root, "v0.1.0")
	rolesPath := filepath.Join(root, "govna", "roles.md")
	roles, err := os.ReadFile(rolesPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rolesPath, append(roles, []byte("\nA local edit.\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	plain := fmt.Sprintf("govna v%s\nEmbedded governance-file version (canon version): v%s\nupdate: skipped (test stub)\n", programVersion, canonVersion)
	if stdout, _, _ := execute("version"); !strings.Contains(stdout, "recommend: run govna audit") {
		t.Fatalf("fixture does not reach the audit recommendation: %q", stdout)
	}
	if stdout, stderr, code := execute("suspend"); code != 0 {
		t.Fatalf("suspend code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	env := plainEnvironment()
	env.auditCheck = func(string, io.Writer, io.Writer) { t.Error("version ran the audit check while suspended") }
	stdout, stderr, code := executeIn(env, "version")
	assertResult(t, stdout, stderr, code, plain+"suspended: Govna is suspended in this worktree; run govna resume to restore AGENTS.md\n", "", 0)
	if stdout, stderr, code := execute("resume"); code != 0 {
		t.Fatalf("resume code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	called := false
	env.auditCheck = func(string, io.Writer, io.Writer) { called = true }
	executeIn(env, "version")
	if !called {
		t.Fatal("version skipped the audit check after resume")
	}
}
