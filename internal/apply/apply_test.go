package apply

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/queone/govna/internal/canon"
	"github.com/queone/govna/internal/repository"
)

// testCanonV is the embedded canon version as tests expect it in output.
var testCanonV = "v" + canon.Version

const testProgramVersion = "9.8.7"

const upgradeHint = `hint: Claude Code 2.1.276 cannot read AGENTS.md; upgrade to v2.1.277 or later with "claude update"`

// Stub the Claude Code version probe so no test runs the real program.
func init() { stubAgentVersion("2.1.277 (Claude Code)", nil) }

func stubAgentVersion(output string, err error) {
	repository.AgentVersionHook = func() ([]byte, error) { return []byte(output), err }
}

func runAt(t *testing.T, d string, args ...string) (string, string, int) {
	t.Helper()
	var out, err bytes.Buffer
	code := Run(args, &out, &err, d, testProgramVersion, func(string, ...string) ([]byte, error) { return nil, nil })
	return out.String(), err.String(), code
}

func TestAdoptionVersionAxesAndInstructions(t *testing.T) {
	created := adoption(7, "widget", "CODE", testProgramVersion, nil, repository.AgentFileAbsent)
	for _, want := range []string{
		"# AC7 Review Files Added by Govna",
		"Govna executable v9.8.7 added its embedded governance files (canon " + testCanonV + ") for the CODE repository widget.",
		"Govna executable v9.8.7 added its embedded governance files (canon " + testCanonV + "). The list below records whether each file was written, merged, or preserved.",
		"Files Govna processed:",
		"- Files not listed above.",
		hashCheck,
		"`PENDING` — apply emission; awaiting explicit Director Audit.",
	} {
		if !strings.Contains(created, want) {
			t.Errorf("created adoption omits %q", want)
		}
	}
	for _, invalid := range []string{"Applied govna " + testCanonV, "Director reads", "review applied governance", "overlay", "consumer-owned", "CLAUDE.md", "**AT2**", "Verify AGENTS.md reflects", "delivery model", "repository-owned section"} {
		if strings.Contains(created, invalid) {
			t.Errorf("created adoption retains invalid text %q", invalid)
		}
	}
	kept := adoption(8, "widget", "CODE", testProgramVersion, nil, repository.AgentFileOwned)
	for _, want := range []string{
		"- `CLAUDE.md` (existing file kept — Claude Code reads it instead of AGENTS.md; see the apply hint)\n",
		"**AT2** [Manual] [Pre-release gate] — Verify CLAUDE.md is deleted or deliberately kept.",
	} {
		if !strings.Contains(kept, want) {
			t.Errorf("kept adoption omits %q", want)
		}
	}
	removed := adoption(9, "widget", "CODE", testProgramVersion, nil, repository.AgentFileRetiredLink)
	for _, want := range []string{
		"- `CLAUDE.md` (retired Govna link removed)\n",
		"**AT2** [Automated] [Pre-release gate] — Verify CLAUDE.md no longer exists.",
	} {
		if !strings.Contains(removed, want) {
			t.Errorf("removed-link adoption omits %q", want)
		}
	}
}

const (
	hashCheck   = "**AT1** [Automated] [Pre-release gate] — Verify AGENTS.md and govna/roles.md match their hashes in govna/canon-baseline.txt."
	ownedReview = "**AT2** [Manual] [Pre-release gate] — Verify each repository-owned section still holds this repository's own rules."
)

func TestAdoptionReviewsRepositoryOwnedSectionsOnlyForExistingContent(t *testing.T) {
	for _, tc := range []struct {
		name     string
		outcomes []Outcome
		review   bool
	}{
		{"fresh files", []Outcome{{"AGENTS.md", "written"}, {"govna/roles.md", "written"}, {"README.md", "written"}}, false},
		{"kept repository documents", []Outcome{{"AGENTS.md", "written"}, {"README.md", "kept existing file"}, {"CHANGELOG.md", "kept existing file"}, {"arch.md", "kept existing file"}, {"plan.md", "kept existing file"}}, false},
		{"merged contract", []Outcome{{"AGENTS.md", "updated Govna-managed section; kept repository-owned section"}}, true},
		{"replaced contract", []Outcome{{"AGENTS.md", "replaced whole file because the Govna/local boundary was missing"}}, true},
		{"merged DOC guidelines", []Outcome{{"AGENTS.md", "written"}, {"govna/editing-guidelines.md", "updated Govna-managed section; kept repository-owned section"}}, true},
		{"kept release document", []Outcome{{"AGENTS.md", "written"}, {"govna/build-release.md", "kept existing file; add the missing Govna/local boundary and merge the Govna-managed section manually"}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := adoption(3, "widget", "CODE", testProgramVersion, tc.outcomes, repository.AgentFileOwned)
			if !strings.Contains(body, hashCheck+"\n") {
				t.Errorf("adoption omits the hash check:\n%s", body)
			}
			agentCheck := "**AT2** [Manual] [Pre-release gate] — Verify CLAUDE.md is deleted or deliberately kept.\n"
			if tc.review {
				agentCheck = "**AT3** [Manual] [Pre-release gate] — Verify CLAUDE.md is deleted or deliberately kept.\n"
			}
			if got := strings.Contains(body, ownedReview+"\n"); got != tc.review {
				t.Errorf("repository-owned review emitted=%v want %v:\n%s", got, tc.review, body)
			}
			if !strings.Contains(body, agentCheck) {
				t.Errorf("adoption omits %q:\n%s", agentCheck, body)
			}
		})
	}
}

func TestFreshAdoptionMatchesBaselineHashes(t *testing.T) {
	for _, args := range [][]string{{"-f", "code", "-s", "go", "-m", "example.com/widget"}, {"-f", "doc"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			d := filepath.Join(t.TempDir(), "widget")
			if err := os.Mkdir(d, 0o755); err != nil {
				t.Fatal(err)
			}
			if _, stderr, code := runAt(t, d, args...); code != 0 {
				t.Fatal(stderr)
			}
			baseline, err := os.ReadFile(filepath.Join(d, "govna", "canon-baseline.txt"))
			if err != nil {
				t.Fatal(err)
			}
			for path, scope := range map[string]string{"AGENTS.md": "before:## Project Rules", "govna/roles.md": "full"} {
				content, err := os.ReadFile(filepath.Join(d, filepath.FromSlash(path)))
				if err != nil {
					t.Fatal(err)
				}
				region, ok := canon.ComparisonRegion(path, content)
				if !ok {
					t.Fatalf("%s lacks its Govna-managed region", path)
				}
				want := fmt.Sprintf("%s\t%s\t%x\n", path, scope, sha256.Sum256(region))
				if !strings.Contains(string(baseline), "\n"+want) {
					t.Errorf("govna/canon-baseline.txt omits %q", want)
				}
			}
		})
	}
}
func TestFreshAndReapply(t *testing.T) {
	d := filepath.Join(t.TempDir(), "widget")
	os.Mkdir(d, 0755)
	out, err, code := runAt(t, d, "-f", "code", "-s", "rust")
	if code != 0 {
		t.Fatalf("%s", err)
	}
	for _, p := range []string{"AGENTS.md", "govna/ac1-govna-apply.md"} {
		if !exists(filepath.Join(d, p)) {
			t.Fatalf("missing %s", p)
		}
	}
	if _, statErr := os.Lstat(filepath.Join(d, "CLAUDE.md")); !os.IsNotExist(statErr) {
		t.Fatalf("fresh apply created CLAUDE.md: %v", statErr)
	}
	if strings.Contains(out, "symlink") || strings.Contains(out, "CLAUDE.md") || strings.Contains(err, "CLAUDE.md") {
		t.Fatalf("fresh apply mentions the link: stdout=%q stderr=%q", out, err)
	}
	if record, _ := os.ReadFile(filepath.Join(d, "govna/ac1-govna-apply.md")); strings.Contains(string(record), "CLAUDE.md") {
		t.Fatalf("fresh adoption AC mentions CLAUDE.md:\n%s", record)
	}
	if !strings.Contains(out, "wrote govna/ac1-govna-apply.md (review AC)") {
		t.Fatal(out)
	}
	for _, line := range []string{"mode: apply\n", "repository type: empty\n", "type evidence: CODE score=0 DOC score=0\n", "existing files: none\n", "risk of replacing content: low\n"} {
		if !strings.Contains(out, line) {
			t.Fatalf("assessment missing %q in %q", line, out)
		}
	}
	assertGolden(t, filepath.Join(d, "govna/ac1-govna-apply.md"), "fresh-code-golden.md")
	_, err, code = runAt(t, d, "-f", "code", "-s", "rust")
	if code != 0 || !strings.Contains(err, "existing governance") {
		t.Fatalf("code=%d err=%s", code, err)
	}
	if !exists(filepath.Join(d, "govna/ac2-govna-apply.md")) {
		t.Fatal("reapply AC missing")
	}
}

func TestFreshDocGolden(t *testing.T) {
	d := filepath.Join(t.TempDir(), "handbook")
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	_, stderr, code := runAt(t, d, "-f", "doc")
	if code != 0 {
		t.Fatal(stderr)
	}
	gotIgnore, err := os.ReadFile(filepath.Join(d, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	wantIgnore, err := os.ReadFile(filepath.Join("..", "canon", "assets", "overlays", "doc", "files", ".gitignore.tmpl"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotIgnore, wantIgnore) {
		t.Fatalf("fresh DOC .gitignore differs from its intended source\ngot:\n%s\nwant:\n%s", gotIgnore, wantIgnore)
	}
	assertGolden(t, filepath.Join(d, "govna/ac1-govna-apply.md"), "fresh-doc-golden.md")
}

func TestExistingGolden(t *testing.T) {
	d := filepath.Join(t.TempDir(), "widget")
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := runAt(t, d, "-f", "code", "-s", "rust"); code != 0 {
		t.Fatal(stderr)
	}
	if err := os.WriteFile(filepath.Join(d, "CLAUDE.md"), []byte("local claude\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	agents, err := os.OpenFile(filepath.Join(d, "AGENTS.md"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := agents.WriteString("\n- Local rule.\n"); err != nil {
		t.Fatal(err)
	}
	agents.Close()
	if _, stderr, code := runAt(t, d, "-f", "code", "-s", "rust"); code != 0 {
		t.Fatal(stderr)
	}
	assertGolden(t, filepath.Join(d, "govna/ac2-govna-apply.md"), "existing-golden.md")
}

func TestAssessmentForExistingCodeRepository(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "go.mod"), []byte("module example.com/widget\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(d, "cmd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "cmd", "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "README.md"), []byte("# Widget\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, stderr, code := runAt(t, d, "--flavor", "code", "--stack", "go")
	if code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr)
	}
	for _, line := range []string{"repository type: likely CODE\n", "type evidence: CODE score=4 DOC score=2\n", "existing files: README.md\n", "risk of replacing content: medium\n"} {
		if !strings.Contains(out, line) {
			t.Fatalf("assessment missing %q in %q", line, out)
		}
	}
}

func TestExistingRepositoryWarningsExplainTheEffectAndRecovery(t *testing.T) {
	t.Run("whole file replacement", func(t *testing.T) {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("local rules without boundary\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		stdout, stderr, code := runAt(t, root, "--flavor", "doc")
		if code != 0 {
			t.Fatalf("code=%d stderr=%q", code, stderr)
		}
		for _, want := range []string{
			"existing governance files detected; Govna will report whether each file is written, merged, or preserved",
			"warning: AGENTS.md has no `## Project Rules` boundary; replacing the whole file because the named Govna/local boundary is missing",
		} {
			if !strings.Contains(stderr, want) {
				t.Errorf("stderr %q omits %q", stderr, want)
			}
		}
		if !strings.Contains(stdout, "wrote AGENTS.md (Govna-managed file)") {
			t.Errorf("stdout=%q", stdout)
		}
	})

	t.Run("manual boundary merge", func(t *testing.T) {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("canon\n\n## Project Rules\n\n- Local.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(root, "govna"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "govna", "build-release.md"), []byte("local release rules\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, stderr, code := runAt(t, root, "--flavor", "code", "--stack", "rust")
		if code != 0 {
			t.Fatalf("code=%d stderr=%q", code, stderr)
		}
		want := "warning: govna/build-release.md has no `## Project Practices` boundary; kept the existing file; add the named boundary and merge the Govna-managed section manually"
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr %q omits %q", stderr, want)
		}
		content, err := os.ReadFile(filepath.Join(root, "govna", "ac1-govna-apply.md"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(content), "kept existing file; add the missing Govna/local boundary and merge the Govna-managed section manually") {
			t.Errorf("adoption AC omits recovery action: %s", content)
		}
	})
}

func assertGolden(t *testing.T, actual, golden string) {
	t.Helper()
	got, err := os.ReadFile(actual)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join("testdata", golden))
	want = bytes.ReplaceAll(want, []byte("{{CANON_VERSION}}"), []byte(testCanonV))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("%s differs from %s", actual, golden)
	}
}
func TestExistingPreservationAndGovernaIgnored(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "governa"), 0755)
	os.WriteFile(filepath.Join(d, "governa/metadata.txt"), []byte("legacy\n"), 0600)
	os.WriteFile(filepath.Join(d, "README.md"), []byte("mine\n"), 0600)
	os.WriteFile(filepath.Join(d, "CLAUDE.md"), []byte("mine\n"), 0600)
	_, err, code := runAt(t, d, "-f", "doc")
	if code != 0 {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "README.md")); string(b) != "mine\n" {
		t.Fatal("README changed")
	}
	if b, _ := os.ReadFile(filepath.Join(d, "governa/metadata.txt")); string(b) != "legacy\n" {
		t.Fatal("governa changed")
	}
	if !strings.Contains(err, repository.DeletableHint+"\n") {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "CLAUDE.md")); string(b) != "mine\n" {
		t.Fatal("CLAUDE.md changed")
	}
}
func TestGitMain(t *testing.T) {
	d := t.TempDir()
	calls := ""
	var out, err bytes.Buffer
	code := Run([]string{"-f", "doc", "-g"}, &out, &err, d, testProgramVersion, func(name string, args ...string) ([]byte, error) {
		calls = name + " " + strings.Join(args, " ")
		return nil, nil
	})
	if code != 0 || !strings.Contains(calls, "git init -b main ") {
		t.Fatalf("code=%d calls=%s err=%s", code, calls, err.String())
	}
}
func TestParseErrors(t *testing.T) {
	for _, args := range [][]string{{"x"}, {"-f"}, {"-f", "bad"}, {"-s", " "}, {"-m"}} {
		var out, err bytes.Buffer
		if Run(args, &out, &err, t.TempDir(), testProgramVersion, nil) != 2 {
			t.Fatalf("accepted %v", args)
		}
	}
}

func TestUnsupportedCODEStacksNameSupportedChoices(t *testing.T) {
	for _, stack := range []string{"Java", "Node", "Python"} {
		t.Run(stack, func(t *testing.T) {
			_, stderr, code := runAt(t, t.TempDir(), "--flavor", "code", "--stack", stack)
			if code != 1 || !strings.Contains(stderr, "use Go, Rust, or Swift") {
				t.Fatalf("code=%d stderr=%q", code, stderr)
			}
		})
	}
}

func writeMode(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func assertFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != content {
		t.Fatalf("%s content=%q err=%v want %q", path, data, err, content)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != mode {
		t.Fatalf("%s mode=%v err=%v want %v", path, info.Mode(), err, mode)
	}
}

func newSentinel(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sentinel.md")
	writeMode(t, path, "sentinel\n", 0o600)
	return path
}

func assertSentinel(t *testing.T, path string) {
	t.Helper()
	assertFile(t, path, "sentinel\n", 0o600)
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("sentinel directory gained entries: %v err=%v", entries, err)
	}
}

func TestFirstAdoptionPreservesProjectDocumentsWithoutAgentFiles(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		docs []string
	}{
		{"code", []string{"-f", "code", "-s", "rust"}, []string{"README.md", "CHANGELOG.md", "arch.md", "plan.md"}},
		{"doc", []string{"-f", "doc"}, []string{"README.md", "CHANGELOG.md", "plan.md"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := filepath.Join(t.TempDir(), "widget")
			if err := os.Mkdir(d, 0o755); err != nil {
				t.Fatal(err)
			}
			for _, doc := range tc.docs {
				writeMode(t, filepath.Join(d, doc), "local "+doc+"\n", 0o600)
			}
			out, stderr, code := runAt(t, d, tc.args...)
			if code != 0 {
				t.Fatal(stderr)
			}
			if strings.Contains(stderr, "existing governance files detected") {
				t.Fatalf("notice no longer keyed to agent instruction files: %s", stderr)
			}
			ac, err := os.ReadFile(filepath.Join(d, "govna", "ac1-govna-apply.md"))
			if err != nil {
				t.Fatal(err)
			}
			for _, doc := range tc.docs {
				if doc == "plan.md" {
					// Apply brings an existing plan.md to the canon layout and
					// keeps its text; the plan.md tests cover the details.
					got, err := os.ReadFile(filepath.Join(d, doc))
					if err != nil || !strings.HasPrefix(string(got), "local plan.md\n") || !strings.Contains(out, "conformed plan.md (existing file") {
						t.Errorf("plan.md=%q err=%v stdout=%s", got, err, out)
					}
					continue
				}
				assertFile(t, filepath.Join(d, doc), "local "+doc+"\n", 0o600)
				if !strings.Contains(out, "kept "+doc+" (existing file)\n") {
					t.Errorf("stdout omits kept %s: %s", doc, out)
				}
				if !strings.Contains(string(ac), "- `"+doc+"` (kept existing file)\n") {
					t.Errorf("adoption AC omits kept %s", doc)
				}
			}
			for _, written := range []string{"AGENTS.md", "govna/metadata.txt", ".gitignore"} {
				if !exists(filepath.Join(d, filepath.FromSlash(written))) {
					t.Errorf("missing %s", written)
				}
			}
		})
	}
}

func TestReapplyCreatesMissingCounterpartsAndReportsKeptFiles(t *testing.T) {
	d := filepath.Join(t.TempDir(), "widget")
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := runAt(t, d, "-f", "code", "-s", "rust"); code != 0 {
		t.Fatal(stderr)
	}
	if err := os.Remove(filepath.Join(d, "arch.md")); err != nil {
		t.Fatal(err)
	}
	writeMode(t, filepath.Join(d, "README.md"), "local readme\n", 0o600)
	out, stderr, code := runAt(t, d, "-f", "code", "-s", "rust")
	if code != 0 || !strings.Contains(stderr, "existing governance files detected") {
		t.Fatalf("code=%d stderr=%s", code, stderr)
	}
	if !strings.Contains(out, "wrote arch.md (Govna-managed file)\n") || !strings.Contains(out, "kept README.md (existing file)\n") {
		t.Fatalf("stdout=%s", out)
	}
	assertFile(t, filepath.Join(d, "README.md"), "local readme\n", 0o600)
	if !exists(filepath.Join(d, "arch.md")) {
		t.Fatal("arch.md not recreated")
	}
	ac, err := os.ReadFile(filepath.Join(d, "govna", "ac2-govna-apply.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"- `README.md` (kept existing file)\n", "- `arch.md` (written)\n"} {
		if !strings.Contains(string(ac), want) {
			t.Errorf("adoption AC omits %q", want)
		}
	}
}

func TestMergeBoundaryVariants(t *testing.T) {
	for _, path := range []string{"AGENTS.md", "govna/build-release.md", "govna/development-guidelines.md", "govna/editing-guidelines.md"} {
		boundary, _ := canon.Boundary(path)
		fresh := []byte("fresh canon\n\n" + boundary + "\n\n- Seed.\n")
		for _, tc := range []struct{ name, old, tail string }{
			{"lf", "old canon\n\n" + boundary + "\n\n- Local.\n", boundary + "\n\n- Local.\n"},
			{"crlf", "old canon\r\n\r\n" + boundary + "\r\n\r\n- Local.\r\n", boundary + "\r\n\r\n- Local.\r\n"},
			{"boundary at start", boundary + "\n\n- Local.\n", boundary + "\n\n- Local.\n"},
			{"boundary at eof without newline", "old canon\n" + boundary, boundary},
			{"first exact boundary wins", "old\n" + boundary + "\n- First.\n" + boundary + "\n- Second.\n", boundary + "\n- First.\n" + boundary + "\n- Second.\n"},
		} {
			got, ok := merge([]byte(tc.old), fresh, path)
			want := "fresh canon\n\n" + tc.tail
			if !ok || string(got) != want {
				t.Errorf("%s %s: ok=%v got=%q want=%q", path, tc.name, ok, got, want)
			}
		}
		for _, tc := range []struct{ name, old string }{
			{"trailing space", "old\n" + boundary + " \n- Local.\n"},
			{"deeper heading", "old\n#" + boundary + "\n- Local.\n"},
			{"inline", "old\nprefix " + boundary + "\n- Local.\n"},
			{"missing", "old\n- Local.\n"},
		} {
			if _, ok := merge([]byte(tc.old), fresh, path); ok {
				t.Errorf("%s %s: near match accepted as boundary", path, tc.name)
			}
		}
	}
	if _, ok := merge([]byte("x\n"), []byte("y\n"), "README.md"); ok {
		t.Error("unregistered path merged")
	}
}

func TestMergePreservesLocalTailWithoutAgentFiles(t *testing.T) {
	for _, tc := range []struct{ name, eol string }{{"lf", "\n"}, {"crlf", "\r\n"}} {
		t.Run(tc.name, func(t *testing.T) {
			d := filepath.Join(t.TempDir(), "widget")
			tail := "## Project Practices" + tc.eol + tc.eol + "- Local practice." + tc.eol
			writeMode(t, filepath.Join(d, "govna", "development-guidelines.md"), "stale canon"+tc.eol+tc.eol+tail, 0o644)
			_, stderr, code := runAt(t, d, "-f", "code", "-s", "rust")
			if code != 0 || strings.Contains(stderr, "existing governance files detected") {
				t.Fatalf("code=%d stderr=%s", code, stderr)
			}
			got, err := os.ReadFile(filepath.Join(d, "govna", "development-guidelines.md"))
			if err != nil {
				t.Fatal(err)
			}
			files, err := canon.Render(canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: "Rust"})
			if err != nil {
				t.Fatal(err)
			}
			var head []byte
			for _, file := range files {
				if file.Path == "govna/development-guidelines.md" {
					head, _ = canon.ComparisonRegion(file.Path, file.Content)
				}
			}
			if len(head) == 0 || string(got) != string(head)+tail {
				t.Fatalf("merged=%q\nwant head+%q", got, tail)
			}
			ac, err := os.ReadFile(filepath.Join(d, "govna", "ac1-govna-apply.md"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(ac), "- `govna/development-guidelines.md` (updated Govna-managed section; kept repository-owned section)\n") {
				t.Fatalf("adoption AC omits merge outcome: %s", ac)
			}
		})
	}
}

func TestApplyRejectsUnsafeDestinationsBeforeWriting(t *testing.T) {
	sentinel := newSentinel(t)
	outside := filepath.Dir(sentinel)
	link := func(target, name string) func(string) {
		return func(d string) {
			if err := os.Symlink(target, filepath.Join(d, filepath.FromSlash(name))); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, tc := range []struct {
		name  string
		setup func(string)
		want  string
	}{
		{"escaping leaf link", link(sentinel, "plan.md"), "apply: check destination plan.md: plan.md is a symbolic link; replace the link with a regular file and retry"},
		{"linked intermediate directory", link(outside, "govna"), "apply: read govna/metadata.txt: govna is a symbolic link; replace the link with a real directory and retry"},
		{"dangling link", link("missing.md", "plan.md"), "apply: check destination plan.md: plan.md is a symbolic link; replace the link with a regular file and retry"},
		{"multi-hop link", func(d string) { link("hop.md", "plan.md")(d); link(sentinel, "hop.md")(d) }, "apply: check destination plan.md: plan.md is a symbolic link; replace the link with a regular file and retry"},
		{"in-repository link", func(d string) {
			writeMode(t, filepath.Join(d, "docs", "plan.md"), "docs plan\n", 0o644)
			link("docs/plan.md", "plan.md")(d)
		}, "apply: check destination plan.md: plan.md is a symbolic link; replace the link with a regular file and retry"},
		{"directory at file path", func(d string) {
			if err := os.Mkdir(filepath.Join(d, "plan.md"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, "apply: check destination plan.md: plan.md is a directory, not a regular file; move the directory aside and retry"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := filepath.Join(t.TempDir(), "widget")
			if err := os.Mkdir(d, 0o755); err != nil {
				t.Fatal(err)
			}
			writeMode(t, filepath.Join(d, "build.sh"), "#!/bin/sh\n", 0o600)
			tc.setup(d)
			out, stderr, code := runAt(t, d, "-f", "code", "-s", "rust")
			if code != 1 || !strings.Contains(stderr, tc.want) {
				t.Fatalf("code=%d stderr=%q", code, stderr)
			}
			if strings.Contains(out, "wrote ") || strings.Contains(out, "symlink ") {
				t.Fatalf("output claims writes: %s", out)
			}
			for _, untouched := range []string{".gitignore", "AGENTS.md", "govna/ac1-govna-apply.md", "govna/README.md"} {
				if exists(filepath.Join(d, filepath.FromSlash(untouched))) && tc.name != "linked intermediate directory" {
					t.Errorf("%s created before validation finished", untouched)
				}
			}
			assertFile(t, filepath.Join(d, "build.sh"), "#!/bin/sh\n", 0o600)
			assertSentinel(t, sentinel)
			if tc.name == "in-repository link" {
				assertFile(t, filepath.Join(d, "docs", "plan.md"), "docs plan\n", 0o644)
				if info, err := os.Lstat(filepath.Join(d, "plan.md")); err != nil || info.Mode()&os.ModeSymlink == 0 {
					t.Fatalf("in-repository link changed: %v err=%v", info, err)
				}
			}
		})
	}
}

func TestApplyAcceptsRootAliasAndKeepsForeignLink(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(base, "alias")
	if err := os.Symlink(real, alias); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("elsewhere.md", filepath.Join(real, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	out, stderr, code := runAt(t, alias, "-f", "doc")
	if code != 0 {
		t.Fatal(stderr)
	}
	if !strings.Contains(out, "target: "+alias+"\n") {
		t.Fatalf("stdout=%s", out)
	}
	for _, p := range []string{"AGENTS.md", "govna/metadata.txt", "govna/ac1-govna-apply.md"} {
		if info, err := os.Lstat(filepath.Join(real, filepath.FromSlash(p))); err != nil || !info.Mode().IsRegular() {
			t.Errorf("%s missing from resolved root: %v", p, err)
		}
	}
	if got, err := os.Readlink(filepath.Join(real, "CLAUDE.md")); err != nil || got != "elsewhere.md" {
		t.Fatalf("CLAUDE.md link=%q err=%v", got, err)
	}
	assertKeptAgentFile(t, real, out, stderr)
}

func assertKeptAgentFile(t *testing.T, d, stdout, stderr string) {
	t.Helper()
	if !strings.Contains(stderr, repository.DeletableHint+"\n") || strings.Count(stderr, "hint:") != 1 {
		t.Fatalf("stderr=%q", stderr)
	}
	if strings.Contains(stdout, "removed CLAUDE.md") {
		t.Fatalf("stdout claims a removal: %s", stdout)
	}
	record, err := os.ReadFile(filepath.Join(d, "govna", "ac1-govna-apply.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"- `CLAUDE.md` (existing file kept — Claude Code reads it instead of AGENTS.md; see the apply hint)\n",
		"**AT2** [Manual] [Pre-release gate] — Verify CLAUDE.md is deleted or deliberately kept.\n",
	} {
		if !strings.Contains(string(record), want) {
			t.Errorf("adoption AC omits %q", want)
		}
	}
}

func TestApplyKeepsRegularAgentFile(t *testing.T) {
	d := filepath.Join(t.TempDir(), "handbook")
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	writeMode(t, filepath.Join(d, "CLAUDE.md"), "local claude\n", 0o600)
	out, stderr, code := runAt(t, d, "-f", "doc")
	if code != 0 {
		t.Fatal(stderr)
	}
	assertFile(t, filepath.Join(d, "CLAUDE.md"), "local claude\n", 0o600)
	assertKeptAgentFile(t, d, out, stderr)
}

func TestApplyRemovesRetiredLink(t *testing.T) {
	d := filepath.Join(t.TempDir(), "handbook")
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("AGENTS.md", filepath.Join(d, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	out, stderr, code := runAt(t, d, "-f", "doc")
	if code != 0 {
		t.Fatal(stderr)
	}
	if _, err := os.Lstat(filepath.Join(d, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Fatalf("retired link remains: %v", err)
	}
	if !strings.Contains(out, "removed CLAUDE.md (retired Govna link)\n") {
		t.Fatalf("stdout=%s", out)
	}
	if strings.Contains(stderr, "hint:") {
		t.Fatalf("stderr=%q", stderr)
	}
	record, err := os.ReadFile(filepath.Join(d, "govna", "ac1-govna-apply.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"- `CLAUDE.md` (retired Govna link removed)\n",
		"**AT2** [Automated] [Pre-release gate] — Verify CLAUDE.md no longer exists.\n",
	} {
		if !strings.Contains(string(record), want) {
			t.Errorf("adoption AC omits %q", want)
		}
	}
}

func TestApplyIgnoresAgentFileDirectory(t *testing.T) {
	d := filepath.Join(t.TempDir(), "handbook")
	if err := os.MkdirAll(filepath.Join(d, "CLAUDE.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, stderr, code := runAt(t, d, "-f", "doc")
	if code != 0 || strings.Contains(stderr, "hint:") {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	if info, err := os.Lstat(filepath.Join(d, "CLAUDE.md")); err != nil || !info.IsDir() {
		t.Fatalf("directory changed: %v err=%v", info, err)
	}
	record, err := os.ReadFile(filepath.Join(d, "govna", "ac1-govna-apply.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(record), "CLAUDE.md") {
		t.Errorf("adoption AC mentions the directory:\n%s", record)
	}
}

func TestApplyUpgradeHint(t *testing.T) {
	defer stubAgentVersion("2.1.277 (Claude Code)", nil)
	run := func(t *testing.T) (string, string, int) {
		t.Helper()
		d := filepath.Join(t.TempDir(), "handbook")
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
		return runAt(t, d, "-f", "doc")
	}
	stubAgentVersion("2.1.277 (Claude Code)", nil)
	baseOut, _, _ := run(t)
	for _, tc := range []struct {
		name, output string
		err          error
		want         string
	}{
		{"one patch below", "2.1.276 (Claude Code)", nil, upgradeHint + "\n"},
		{"old major", "1.0.0 (Claude Code)", nil, strings.Replace(upgradeHint, "2.1.276", "1.0.0", 1) + "\n"},
		{"minimum", "2.1.277 (Claude Code)", nil, ""},
		{"next patch", "2.1.278 (Claude Code)", nil, ""},
		{"next minor", "2.2.0 (Claude Code)", nil, ""},
		{"next major", "3.0.0 (Claude Code)", nil, ""},
		{"absent program", "", os.ErrNotExist, ""},
		{"failing probe", "2.1.276 (Claude Code)", os.ErrDeadlineExceeded, ""},
		{"unparseable output", "Claude Code, probably", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stubAgentVersion(tc.output, tc.err)
			out, stderr, code := run(t)
			if code != 0 || stderr != tc.want {
				t.Fatalf("code=%d stderr=%q want=%q", code, stderr, tc.want)
			}
			if normalizeTarget(out) != normalizeTarget(baseOut) {
				t.Fatalf("stdout changed:\n%s\nwant:\n%s", out, baseOut)
			}
		})
	}
}

// normalizeTarget drops the per-test target line so stdout comparisons ignore the temporary path.
func normalizeTarget(out string) string {
	var kept []string
	for line := range strings.SplitSeq(out, "\n") {
		if !strings.HasPrefix(line, "target: ") {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// childManifests names one manifest per CODE stack for child-mode fixtures.
var childManifests = map[string][2]string{
	"Go":    {"go.mod", "module example.com/engine\n\ngo 1.27.0\n"},
	"Rust":  {"Cargo.toml", "[package]\nname = \"engine\"\nversion = \"0.1.0\"\n"},
	"Swift": {"Package.swift", "// swift-tools-version: 6.0\n"},
}

// childParentFixture writes an adopted CODE parent named zq-private-parent and an
// empty child named engine beside it, and returns both directories.
func childParentFixture(t *testing.T, stack string) (string, string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(base, "zq-private-parent")
	child := filepath.Join(base, "engine")
	module := ""
	if stack == "Go" {
		module = "example.com/zq-private-parent"
	}
	files, err := canon.Render(canon.Config{Flavor: canon.Code, RepoName: "zq-private-parent", Stack: stack, ModulePath: module})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		writeFixture(t, filepath.Join(parent, filepath.FromSlash(file.Path)), file.Content)
	}
	manifest := childManifests[stack]
	writeFixture(t, filepath.Join(parent, manifest[0]), []byte(manifest[1]))
	writeFixture(t, filepath.Join(child, manifest[0]), []byte(manifest[1]))
	return parent, child
}

func writeFixture(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestApplyChildWritesChildFilesAndRegistry(t *testing.T) {
	for _, stack := range canon.Stacks() {
		t.Run(stack, func(t *testing.T) {
			parent, child := childParentFixture(t, stack)
			out, errOut, code := runAt(t, parent, "--child", "../engine")
			if code != 0 || errOut != "" {
				t.Fatalf("code=%d stdout=%s stderr=%s", code, out, errOut)
			}
			want, err := canon.RenderChild(stack)
			if err != nil {
				t.Fatal(err)
			}
			manifest := childManifests[stack][0]
			got := map[string]bool{}
			if err := filepath.WalkDir(child, func(path string, entry os.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}
				rel, _ := filepath.Rel(child, path)
				got[filepath.ToSlash(rel)] = true
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if len(got) != len(want)+1 || !got[manifest] {
				t.Fatalf("child files=%v, want the child files plus %s", got, manifest)
			}
			for _, file := range want {
				data, err := os.ReadFile(filepath.Join(child, filepath.FromSlash(file.Path)))
				if err != nil || !bytes.Equal(data, file.Content) {
					t.Fatalf("%s differs from the child render: %v", file.Path, err)
				}
				if bytes.Contains(data, []byte("zq-private-parent")) || bytes.Contains(data, []byte(parent)) {
					t.Fatalf("child %s names the parent", file.Path)
				}
			}
			if registry, err := os.ReadFile(filepath.Join(parent, "govna", "children.txt")); err != nil || string(registry) != "govna-children-v1\n../engine\n" {
				t.Fatalf("registry=%q err=%v", registry, err)
			}
			if _, err := os.Stat(filepath.Join(child, "govna")); !os.IsNotExist(err) {
				t.Fatalf("child received a govna directory: %v", err)
			}
			if stack == "Go" {
				assertGolden(t, filepath.Join(parent, "govna", "ac1-govna-apply-child.md"), "child-golden.md")
			}
			lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
			if note := "note: the parent's full ./build.sh builds ../engine first and fails until ../engine/build.sh passes; run ./build.sh in ../engine before the parent's next full build"; lines[len(lines)-1] != note || !strings.HasPrefix(lines[len(lines)-2], "wrote govna/ac1-govna-apply-child.md") {
				t.Fatalf("apply --child does not end with the build note after its wrote lines:\n%s", out)
			}
		})
	}
}

func TestApplyChildRoutesReplacedChildRules(t *testing.T) {
	children, err := canon.RenderChild("Go")
	if err != nil {
		t.Fatal(err)
	}
	orphan, err := canon.RenderOrphan()
	if err != nil {
		t.Fatal(err)
	}
	const move = "- Move the replaced child `AGENTS.md` rules into this parent's `AGENTS.md` `## Project Rules` under `### engine`.\n"
	const manual = "**AT3** [Manual] [Pre-release gate] — Verify each rule from the replaced `../engine/AGENTS.md` is in this parent's `## Project Rules` under `### engine` or was dropped on purpose.\n"
	const warning = "warning: replaced the existing ../engine/AGENTS.md with the child pointer; move its rules into this parent's AGENTS.md ## Project Rules under ### engine, recovering the old content from Git\n"
	for _, tc := range []struct {
		name   string
		agents []byte
		routed bool
	}{
		{"own rules", []byte("# AGENTS.md\n\n- Keep the engine deterministic.\n"), true},
		{"pointer", agentsOf(children), false},
		{"orphan note", orphan[0].Content, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parent, child := childParentFixture(t, "Go")
			writeFixture(t, filepath.Join(child, "AGENTS.md"), tc.agents)
			_, errOut, code := runAt(t, parent, "--child", "../engine")
			if code != 0 {
				t.Fatalf("code=%d stderr=%s", code, errOut)
			}
			ac, err := os.ReadFile(filepath.Join(parent, "govna", "ac1-govna-apply-child.md"))
			if err != nil {
				t.Fatal(err)
			}
			if got := errOut == warning; got != tc.routed {
				t.Fatalf("warning routed=%v want %v: %q", got, tc.routed, errOut)
			}
			if !tc.routed && errOut != "" {
				t.Fatalf("unexpected stderr: %q", errOut)
			}
			for _, want := range []string{move, manual} {
				if got := strings.Count(string(ac), want); got != map[bool]int{true: 1, false: 0}[tc.routed] {
					t.Fatalf("review AC count=%d for %q, routed=%v:\n%s", got, want, tc.routed, ac)
				}
			}
		})
	}
}

func TestApplyChildRejectsBeforeWriting(t *testing.T) {
	cases := []struct {
		name, arg, want string
		setup           func(t *testing.T, parent, child string)
	}{
		{"DOC parent", "../engine", "applies only to a CODE parent", func(t *testing.T, parent, child string) {
			writeFixture(t, filepath.Join(parent, "govna", "metadata.txt"), []byte("schema_version = 1\ncanon_version = "+testCanonV+"\nrepo_type = DOC\n"))
		}},
		{"unadopted parent", "../engine", "has no govna/metadata.txt; run govna apply here first", func(t *testing.T, parent, child string) {
			os.Remove(filepath.Join(parent, "govna", "metadata.txt"))
		}},
		{"stack mismatch", "../engine", "uses the Rust stack but the parent uses Go; a child must use its parent's stack", func(t *testing.T, parent, child string) {
			os.Remove(filepath.Join(child, "go.mod"))
			writeFixture(t, filepath.Join(child, "Cargo.toml"), []byte("[package]\nname = \"engine\"\n"))
		}},
		{"child inside parent", "inner", "is inside the parent repository", func(t *testing.T, parent, child string) {
			writeFixture(t, filepath.Join(parent, "inner", "go.mod"), []byte("module example.com/inner\n"))
		}},
		{"parent inside child", "..", "contains the parent repository", nil},
		{"adopted child", "../engine", "has already adopted Govna (govna/metadata.txt exists)", func(t *testing.T, parent, child string) {
			writeFixture(t, filepath.Join(child, "govna", "metadata.txt"), []byte("repo_type = CODE\n"))
		}},
		{"link", "../link", "is a symbolic link; pass the child repository's real directory", func(t *testing.T, parent, child string) {
			if err := os.Symlink(child, filepath.Join(filepath.Dir(parent), "link")); err != nil {
				t.Fatal(err)
			}
		}},
		{"missing path", "../missing", "does not exist; clone or restore the child repository there", nil},
		{"file", "../file", "is not a directory; pass the child repository's root directory", func(t *testing.T, parent, child string) {
			writeFixture(t, filepath.Join(filepath.Dir(parent), "file"), []byte("x\n"))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parent, child := childParentFixture(t, "Go")
			if tc.setup != nil {
				tc.setup(t, parent, child)
			}
			_, errOut, code := runAt(t, parent, "--child", tc.arg)
			if code != 1 || !strings.Contains(errOut, tc.want) {
				t.Fatalf("code=%d stderr=%q, want %q", code, errOut, tc.want)
			}
			if _, err := os.Stat(filepath.Join(child, "AGENTS.md")); !os.IsNotExist(err) {
				t.Fatalf("rejected child mode wrote a child file: %v", err)
			}
			if _, err := os.Stat(filepath.Join(parent, "govna", "children.txt")); !os.IsNotExist(err) {
				t.Fatalf("rejected child mode wrote the registry: %v", err)
			}
		})
	}
	parent, _ := childParentFixture(t, "Go")
	if _, errOut, code := runAt(t, parent, "--child", "../engine", "--stack", "Go"); code != 2 || !strings.Contains(errOut, "--child takes its flavor and stack from the parent") {
		t.Fatalf("combined options code=%d stderr=%q", code, errOut)
	}
}

func TestApplyReplacesChildPointerAndOrphanNote(t *testing.T) {
	pointer, err := canon.RenderChild("Go")
	if err != nil {
		t.Fatal(err)
	}
	orphan, err := canon.RenderOrphan()
	if err != nil {
		t.Fatal(err)
	}
	full, err := canon.Render(canon.Config{Flavor: canon.Code, RepoName: "engine", Stack: "Go", ModulePath: "example.com/engine"})
	if err != nil {
		t.Fatal(err)
	}
	canonAgents := agentsOf(full)
	for name, agents := range map[string][]byte{"pointer": agentsOf(pointer), "orphan": agentsOf(orphan)} {
		t.Run(name, func(t *testing.T) {
			d := t.TempDir()
			writeFixture(t, filepath.Join(d, "go.mod"), []byte("module example.com/engine\n\ngo 1.27.0\n"))
			writeFixture(t, filepath.Join(d, "AGENTS.md"), agents)
			out, errOut, code := runAt(t, d)
			if code != 0 || strings.Contains(errOut, "boundary") || !strings.Contains(out, "replaced AGENTS.md (child pointer or orphan note)") {
				t.Fatalf("code=%d stdout=%s stderr=%s", code, out, errOut)
			}
			if got, _ := os.ReadFile(filepath.Join(d, "AGENTS.md")); !bytes.Equal(got, canonAgents) {
				t.Fatal("AGENTS.md is not the full canon file")
			}
			if ac, _ := os.ReadFile(filepath.Join(d, "govna", "ac1-govna-apply.md")); !strings.Contains(string(ac), "- `AGENTS.md` (replaced the child pointer or orphan note with the full Govna file)") {
				t.Fatalf("adoption AC omits the replacement:\n%s", ac)
			}
		})
	}
	d := t.TempDir()
	writeFixture(t, filepath.Join(d, "go.mod"), []byte("module example.com/engine\n\ngo 1.27.0\n"))
	writeFixture(t, filepath.Join(d, "AGENTS.md"), append(append([]byte{}, agentsOf(pointer)...), []byte("- Local rule.\n")...))
	if _, errOut, code := runAt(t, d); code != 0 || !strings.Contains(errOut, "replacing the whole file because the named Govna/local boundary is missing") {
		t.Fatalf("edited pointer code=%d stderr=%s", code, errOut)
	}
}

func agentsOf(files []canon.File) []byte {
	for _, file := range files {
		if file.Path == "AGENTS.md" {
			return file.Content
		}
	}
	return nil
}

// TestApplySpacesCompactPlanIdeas checks that apply spaces a compact plan.md
// IE list in an existing repository, keeping each item's text, order, and the
// file mode, and keeps an already-spaced plan.md byte-identical.
func TestApplySpacesCompactPlanIdeas(t *testing.T) {
	const head = "# Plan\n\n## Ideas To Explore\n\nIdeas captured for future reference.\n\nHighest IE number used: 5\n\n### Deferred\n\n### Open\n\n"
	const compact = head + "- IE1: One.\n- IE2: Two.\n- IE3: Three.\n- IE4: Four.\n- IE5: Five.\n"
	const spaced = head + "- IE1: One.\n\n- IE2: Two.\n\n- IE3: Three.\n\n- IE4: Four.\n\n- IE5: Five.\n"
	for _, tc := range []struct {
		name, plan, want, stdout, label string
	}{
		{"compact list", compact, spaced, "spaced plan.md (existing file; one blank line between IE items)\n", "spaced IE items in existing file"},
		{"spaced list", spaced, spaced, "kept plan.md (existing file)\n", "kept existing file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := filepath.Join(t.TempDir(), "widget")
			if err := os.Mkdir(d, 0o755); err != nil {
				t.Fatal(err)
			}
			writeMode(t, filepath.Join(d, "plan.md"), tc.plan, 0o600)
			out, stderr, code := runAt(t, d, "-f", "code", "-s", "rust")
			if code != 0 {
				t.Fatal(stderr)
			}
			assertFile(t, filepath.Join(d, "plan.md"), tc.want, 0o600)
			if !strings.Contains(out, tc.stdout) {
				t.Errorf("stdout omits %q: %s", tc.stdout, out)
			}
			ac, err := os.ReadFile(filepath.Join(d, "govna", "ac1-govna-apply.md"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(ac), "- `plan.md` ("+tc.label+")\n") {
				t.Errorf("adoption AC omits plan.md (%s):\n%s", tc.label, ac)
			}
		})
	}
}

// TestApplyConformsOldLayoutPlan checks that apply brings an old-layout
// plan.md to the canon layout, moves its direction into arch.md in each arch.md
// state, keeps every word, and labels the outcome.
func TestApplyConformsOldLayoutPlan(t *testing.T) {
	long := "- IE2: " + strings.Repeat("idea ", 30) + "done."
	plan := "# Plan\n\n## Product Direction\n\nShip it.\n\n## Ideas To Explore\n\n- IE1: One.\n\n" + long + "\n"
	for _, tc := range []struct {
		name, arch, want string
	}{
		{"no arch.md", "", "## Product Direction\n\nShip it.\n\n## Conventions\n"},
		{"arch.md without the section", "# A\n\n## Notes\n\n- n\n\n## Conventions\n\n- c\n", "- n\n\n## Product Direction\n\nShip it.\n\n## Conventions\n"},
		{"arch.md with the stub line only", "# A\n\n## Product Direction\n\nDescribe the product direction.\n\n## Conventions\n", "## Product Direction\n\nShip it.\n\n## Conventions\n"},
		{"arch.md with its own text", "# A\n\n## Product Direction\n\nStay small.\n\n## Conventions\n", "## Product Direction\n\nStay small.\n\nShip it.\n\n## Conventions\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := filepath.Join(t.TempDir(), "widget")
			if err := os.Mkdir(d, 0o755); err != nil {
				t.Fatal(err)
			}
			writeMode(t, filepath.Join(d, "plan.md"), plan, 0o600)
			if tc.arch != "" {
				writeMode(t, filepath.Join(d, "arch.md"), tc.arch, 0o644)
			}
			out, stderr, code := runAt(t, d, "-f", "code", "-s", "rust")
			if code != 0 {
				t.Fatal(stderr)
			}
			gotPlan, err := os.ReadFile(filepath.Join(d, "plan.md"))
			if err != nil {
				t.Fatal(err)
			}
			gotArch, err := os.ReadFile(filepath.Join(d, "arch.md"))
			if err != nil {
				t.Fatal(err)
			}
			if problems := canon.PlanProblems(canon.Code, gotPlan); len(problems) != 0 {
				t.Fatalf("conformed plan.md fails the plan check: %v\n%s", problems, gotPlan)
			}
			if !strings.Contains(string(gotArch), tc.want) {
				t.Fatalf("arch.md=\n%s\nwant it to contain\n%s", gotArch, tc.want)
			}
			before := strings.Fields(strings.Replace(plan, "## Product Direction\n\nShip it.\n\n", "", 1))
			const added = "Highest IE number used: 2\n\n### Deferred\n"
			if strings.Count(string(gotPlan), added) != 1 {
				t.Fatalf("apply did not add %q once:\n%s", added, gotPlan)
			}
			after := strings.Fields(strings.NewReplacer(added, "", "### Open\n", "").Replace(string(gotPlan)))
			if strings.Join(before, " ") != strings.Join(after, " ") {
				t.Fatalf("apply changed the plan's words:\n%s", gotPlan)
			}
			if !strings.Contains(out, "conformed plan.md (existing file; canon plan.md layout, every word kept)\n") {
				t.Errorf("stdout omits the conform line: %s", out)
			}
			// apply reports arch.md as conformed, never as kept, once it takes the direction.
			archLine := "conformed arch.md (existing file; took ## Product Direction from plan.md, every word kept)\n"
			if strings.Contains(out, "kept arch.md") || strings.Contains(out, archLine) != (tc.arch != "") {
				t.Errorf("stdout misreports arch.md: %s", out)
			}
			ac, err := os.ReadFile(filepath.Join(d, "govna", "ac1-govna-apply.md"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(ac), "- `plan.md` (conformed existing file to the canon plan.md layout)\n") {
				t.Errorf("adoption AC omits the conform label:\n%s", ac)
			}
		})
	}
}

// parentProfile reads the parent files that hold child profile text, plus the
// saved baseline.
func parentProfile(t *testing.T, parent string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, path := range append(canon.ChildProfilePaths(), "govna/canon-baseline.txt") {
		data, err := os.ReadFile(filepath.Join(parent, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		out[path] = data
	}
	return out
}

func appendFixture(t *testing.T, path, text string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, path, append(data, []byte(text)...))
}

func TestApplyFirstChildLeavesTheParentProfileToTheReviewAC(t *testing.T) {
	parent, _ := childParentFixture(t, "Go")
	appendFixture(t, filepath.Join(parent, "AGENTS.md"), "\n- Keep the widget blue.\n")
	appendFixture(t, filepath.Join(parent, "govna", "build-release.md"), "\n- Release on Fridays.\n")
	before := parentProfile(t, parent)
	out, errOut, code := runAt(t, parent, "--child", "../engine")
	if code != 0 || errOut != "" {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, out, errOut)
	}
	for path, want := range before {
		got, err := os.ReadFile(filepath.Join(parent, filepath.FromSlash(path)))
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("apply --child changed the parent file %s: %v", path, err)
		}
	}
	ac, err := os.ReadFile(filepath.Join(parent, "govna", "ac1-govna-apply-child.md"))
	if err != nil {
		t.Fatal(err)
	}
	for path := range before {
		if !strings.Contains(string(ac), "- `"+path+"` (update: child rules)\n") {
			t.Errorf("review AC omits the parent file %s", path)
		}
	}
	for _, want := range []string{
		"### Parent Profile Update\n",
		"- Complete this section before any other work in this AC.\n",
		"- Create a temporary copy of the parent's Govna files with `govna render --with-children <scratch>`.\n",
		"- Keep that boundary heading and every line below it.\n",
	} {
		if !strings.Contains(string(ac), want) {
			t.Errorf("review AC omits %q", want)
		}
	}
	// Follow the emitted steps, then check the repository-owned text and the baseline.
	with, err := canon.Render(canon.Config{Flavor: canon.Code, RepoName: "zq-private-parent", Stack: "Go", ModulePath: "example.com/zq-private-parent", Children: true})
	if err != nil {
		t.Fatal(err)
	}
	rendered := map[string][]byte{}
	for _, file := range with {
		rendered[file.Path] = file.Content
	}
	baseline := string(before["govna/canon-baseline.txt"])
	for _, path := range canon.ChildProfilePaths() {
		updated := rendered[path]
		if _, mixed := canon.Boundary(path); mixed {
			merged, ok := merge(before[path], rendered[path], path)
			if !ok {
				t.Fatalf("%s lost its boundary", path)
			}
			oldTail, _ := canon.ProtectedRegion(path, before[path])
			newTail, _ := canon.ProtectedRegion(path, merged)
			if !bytes.Equal(oldTail, newTail) {
				t.Errorf("%s repository-owned text changed", path)
			}
			updated = merged
		}
		if bytes.Equal(updated, before[path]) {
			t.Errorf("%s gains no child rules", path)
		}
		gotRegion, _ := canon.ComparisonRegion(path, updated)
		wantRegion, _ := canon.ComparisonRegion(path, rendered[path])
		if !bytes.Equal(gotRegion, wantRegion) {
			t.Errorf("%s canon region differs from the render with children", path)
		}
		baseline = replaceBaselineLine(t, baseline, string(rendered["govna/canon-baseline.txt"]), path)
	}
	if baseline != string(rendered["govna/canon-baseline.txt"]) {
		t.Error("the baseline differs from the render with children after the listed lines are replaced")
	}
}

// replaceBaselineLine replaces path's line in baseline with its line in fresh.
func replaceBaselineLine(t *testing.T, baseline, fresh, path string) string {
	t.Helper()
	find := func(text string) string {
		for line := range strings.SplitSeq(text, "\n") {
			if strings.HasPrefix(line, path+"\t") {
				return line
			}
		}
		t.Fatalf("baseline omits %s", path)
		return ""
	}
	return strings.Replace(baseline, find(baseline), find(fresh), 1)
}

func TestApplyFirstChildStopsBeforeWritingForAnUnsafeProfileFile(t *testing.T) {
	for name, tc := range map[string]struct {
		damage func(t *testing.T, parent string)
		want   string
	}{
		"boundary-less": {func(t *testing.T, parent string) {
			path := filepath.Join(parent, "AGENTS.md")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			writeFixture(t, path, bytes.Replace(data, []byte("\n## Project Rules\n"), []byte("\n"), 1))
		}, "AGENTS.md lacks its \"## Project Rules\" heading"},
		"stale": {func(t *testing.T, parent string) {
			path := filepath.Join(parent, "govna", "development-cycle.md")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			writeFixture(t, path, append([]byte("local edit\n"), data...))
		}, "govna/development-cycle.md differs from this executable's Govna files"},
		"linked": {func(t *testing.T, parent string) {
			path := filepath.Join(parent, "govna", "audit.md")
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("roles.md", path); err != nil {
				t.Fatal(err)
			}
		}, "govna/audit.md is a symbolic link"},
		"unreadable": {func(t *testing.T, parent string) {
			if err := os.Chmod(filepath.Join(parent, "govna", "audit.md"), 0); err != nil {
				t.Fatal(err)
			}
		}, "govna/audit.md cannot be read"},
	} {
		t.Run(name, func(t *testing.T) {
			if name == "unreadable" && os.Geteuid() == 0 {
				t.Skip("root reads every file")
			}
			parent, child := childParentFixture(t, "Go")
			tc.damage(t, parent)
			_, errOut, code := runAt(t, parent, "--child", "../engine")
			if code != 1 || !strings.Contains(errOut, tc.want) || !strings.Contains(errOut, "retry") {
				t.Fatalf("code=%d stderr=%s", code, errOut)
			}
			if _, err := os.Stat(filepath.Join(parent, "govna", "children.txt")); !os.IsNotExist(err) {
				t.Errorf("apply wrote the registry: %v", err)
			}
			if _, err := os.Stat(filepath.Join(child, "AGENTS.md")); !os.IsNotExist(err) {
				t.Errorf("apply wrote the child pointer: %v", err)
			}
			if matches, _ := filepath.Glob(filepath.Join(parent, "govna", "ac*-govna-apply-child.md")); len(matches) != 0 {
				t.Errorf("apply wrote a review AC: %v", matches)
			}
		})
	}
}

func TestApplyChildProfileKeepsPreservedFilesAndLaterChildren(t *testing.T) {
	parent, _ := childParentFixture(t, "Go")
	writeFixture(t, filepath.Join(parent, "govna", "preserve.txt"), []byte("govna-preserve-v1\ngovna/audit.md\n"))
	if _, errOut, code := runAt(t, parent, "--child", "../engine"); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, errOut)
	}
	first, err := os.ReadFile(filepath.Join(parent, "govna", "ac1-govna-apply-child.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(first), "Files left unchanged:\n\n- `govna/audit.md` (listed in `govna/preserve.txt`)\n") || strings.Contains(string(first), "- `govna/audit.md` (update: child rules)") {
		t.Errorf("review AC does not leave the preserved file alone:\n%s", first)
	}
	manifest := childManifests["Go"]
	writeFixture(t, filepath.Join(filepath.Dir(parent), "tools", manifest[0]), []byte("module example.com/tools\n\ngo 1.27.0\n"))
	if _, errOut, code := runAt(t, parent, "--child", "../tools"); code != 0 {
		t.Fatalf("second child code=%d stderr=%s", code, errOut)
	}
	second, err := os.ReadFile(filepath.Join(parent, "govna", "ac2-govna-apply-child.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(second), "Parent Profile Update") {
		t.Error("a later child repeats the parent profile update")
	}
}

func TestApplyFollowsTheRepositoryUtilities(t *testing.T) {
	for name, withUtility := range map[string]bool{"library": false, "utility": true} {
		t.Run(name, func(t *testing.T) {
			d := filepath.Join(t.TempDir(), "widget")
			writeFixture(t, filepath.Join(d, "go.mod"), []byte("module example.com/widget\n\ngo 1.27.0\n"))
			if withUtility {
				writeFixture(t, filepath.Join(d, "cmd", "widget", "main.go"), []byte("package main\n\nfunc main() {}\n"))
			}
			if _, errOut, code := runAt(t, d); code != 0 {
				t.Fatalf("code=%d stderr=%s", code, errOut)
			}
			guidelines, err := os.ReadFile(filepath.Join(d, "govna", "development-guidelines.md"))
			if err != nil {
				t.Fatal(err)
			}
			agents, err := os.ReadFile(filepath.Join(d, "AGENTS.md"))
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(string(guidelines), "\n## CLI Usage Formatting\n"); got != withUtility {
				t.Errorf("command-line section present=%t, want %t", got, withUtility)
			}
			if got := strings.Contains(string(agents), "govna audit --with-utilities"); got == withUtility {
				t.Errorf("audit-request rule present=%t, want %t", got, !withUtility)
			}
		})
	}
}

// TestApplyStopsOnPlanLineItCannotConform checks that a plan.md line that
// conforming cannot fix, here a 124-character heading, stops apply before it
// writes any file and names the line in the original plan.md.
func TestApplyStopsOnPlanLineItCannotConform(t *testing.T) {
	d := filepath.Join(t.TempDir(), "widget")
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	plan := "# Plan\n\n## Product Direction\n\nShip it.\n\n## Ideas To Explore\n\n### " + strings.Repeat("h ", 59) + "hh\n\n- IE1: One.\n"
	writeMode(t, filepath.Join(d, "plan.md"), plan, 0o644)
	out, stderr, code := runAt(t, d, "-f", "code", "-s", "rust")
	if code != 1 || !strings.Contains(stderr, "    plan.md:9: line has 124 characters") || !strings.Contains(stderr, "wrote no file") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, out, stderr)
	}
	entries, err := os.ReadDir(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("apply wrote files: %v", entries)
	}
	if got, err := os.ReadFile(filepath.Join(d, "plan.md")); err != nil || string(got) != plan {
		t.Fatalf("plan.md changed: %q err=%v", got, err)
	}
}

// TestApplyAddsHighestLineToExistingPlan checks that apply adds the Highest IE
// number used line, with the highest IE item number in the file, to an
// existing plan.md whose only defect is the missing line.
func TestApplyAddsHighestLineToExistingPlan(t *testing.T) {
	const top, rest = "# Plan\n\n## Ideas To Explore\n\n", "### Deferred\n\n- IE4: Later.\n\n### Open\n\n- IE1: One.\n"
	for _, tc := range []struct {
		name string
		args []string
	}{{"CODE", []string{"-f", "code", "-s", "rust"}}, {"DOC", []string{"-f", "doc"}}} {
		t.Run(tc.name, func(t *testing.T) {
			d := filepath.Join(t.TempDir(), "widget")
			if err := os.Mkdir(d, 0o755); err != nil {
				t.Fatal(err)
			}
			writeMode(t, filepath.Join(d, "plan.md"), top+rest, 0o600)
			out, stderr, code := runAt(t, d, tc.args...)
			if code != 0 {
				t.Fatal(stderr)
			}
			assertFile(t, filepath.Join(d, "plan.md"), top+"Highest IE number used: 4\n\n"+rest, 0o600)
			if !strings.Contains(out, "conformed plan.md (existing file; canon plan.md layout, every word kept)\n") {
				t.Errorf("stdout omits the conform line: %s", out)
			}
		})
	}
}

// TestApplyStopsOnRepeatedPlanNumber checks that a plan.md with two IE items
// of one number stops apply before it writes any file, and that apply names
// the later item's line in the original plan.md.
func TestApplyStopsOnRepeatedPlanNumber(t *testing.T) {
	for _, line := range []string{"", "Highest IE number used: 3\n\n"} {
		d := filepath.Join(t.TempDir(), "widget")
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
		plan := "# Plan\n\n## Ideas To Explore\n\n" + line + "### Deferred\n\n### Open\n\n- IE3: One.\n\n- IE3: Two.\n"
		want := fmt.Sprintf("    plan.md:%d: IE3 repeats the number of an earlier item; number it one above the Highest IE number used line and raise that line\n", strings.Count(plan, "\n"))
		writeMode(t, filepath.Join(d, "plan.md"), plan, 0o644)
		out, stderr, code := runAt(t, d, "-f", "code", "-s", "rust")
		if code != 1 || !strings.Contains(stderr, want) || !strings.Contains(stderr, "wrote no file") {
			t.Fatalf("code=%d stdout=%q stderr=%q want %q", code, out, stderr, want)
		}
		entries, err := os.ReadDir(d)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 {
			t.Fatalf("apply wrote files: %v", entries)
		}
		if got, err := os.ReadFile(filepath.Join(d, "plan.md")); err != nil || string(got) != plan {
			t.Fatalf("plan.md changed: %q err=%v", got, err)
		}
	}
}

func TestApplyRefusesASuspendedWorktree(t *testing.T) {
	d := t.TempDir()
	if out, err := exec.Command("git", "-C", d, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	state, err := repository.SuspensionDir(d)
	if err != nil || state == "" {
		t.Fatalf("SuspensionDir = %q, %v", state, err)
	}
	if err := os.Mkdir(state, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{}, {"--child", "../child"}} {
		_, stderr, code := runAt(t, d, args...)
		if code != 1 || !strings.Contains(stderr, "run govna resume") {
			t.Fatalf("apply %v code=%d stderr=%q", args, code, stderr)
		}
		if entries, _ := os.ReadDir(d); len(entries) != 1 {
			t.Fatalf("apply %v wrote files: %d entries", args, len(entries))
		}
	}
}
