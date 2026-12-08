package render

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/queone/govna/internal/apply"
	"github.com/queone/govna/internal/audit"
	"github.com/queone/govna/internal/canon"
	"github.com/queone/govna/internal/remove"
)

// testCanonV is the embedded canon version as tests expect it in output.
var testCanonV = "v" + canon.Version

func TestRunCodeAndAlias(t *testing.T) {
	for _, command := range []string{"render", "render-canon"} {
		t.Run(command, func(t *testing.T) {
			cwd := t.TempDir()
			if err := os.WriteFile(filepath.Join(cwd, "go.mod"), []byte("module example.com/widget\n\ngo 1.27.0\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			target := filepath.Join(cwd, "out")
			if code := Run([]string{"--flavor", "code", target}, &stdout, &stderr, cwd); code != 0 {
				t.Fatalf("code=%d stderr=%s", code, stderr.String())
			}
			if stdout.String() != target+"\n" || stderr.Len() != 0 {
				t.Fatalf("stdout=%q stderr=%q", stdout.String(), stderr.String())
			}
			if _, err := os.Lstat(filepath.Join(target, "CLAUDE.md")); !os.IsNotExist(err) {
				t.Fatalf("render created CLAUDE.md: %v", err)
			}
			if runtime.GOOS != "windows" {
				info, _ := os.Stat(filepath.Join(target, "build.sh"))
				if info.Mode().Perm() != 0o755 {
					t.Fatalf("build mode %o", info.Mode().Perm())
				}
			}
		})
	}
}

func TestRunDocPreservesUnrelated(t *testing.T) {
	cwd := t.TempDir()
	target := filepath.Join(cwd, "out")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "keep.txt"), []byte("keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "CLAUDE.md"), []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--flavor", "doc", "out"}, &stdout, &stderr, cwd); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if got, _ := os.ReadFile(filepath.Join(target, "keep.txt")); string(got) != "keep\n" {
		t.Fatalf("unrelated=%q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(target, "CLAUDE.md")); string(got) != "old\n" {
		t.Fatalf("CLAUDE.md=%q", got)
	}
	if cycle, _ := os.ReadFile(filepath.Join(target, "govna", "editing-cycle.md")); strings.Contains(string(cycle), "reconciliation path") {
		t.Fatal("DOC editing cycle contains CODE vocabulary")
	}
}

func TestRunErrors(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		setup func(string)
		want  string
		code  int
	}{
		{"missing target", nil, nil, "render requires a positional <target> argument\n", 2},
		{"missing flavor", []string{"--flavor"}, nil, "--flavor requires a value\n", 2},
		{"missing stack", []string{"--stack"}, nil, "--stack requires a value\n", 2},
		{"missing module path", []string{"--module-path"}, nil, "--module-path requires a value\n", 2},
		{"invalid flavor", []string{"--flavor", "CODE", "out"}, nil, "invalid --flavor: \"CODE\"", 2},
		{"blank stack", []string{"--stack", " ", "out"}, nil, "--stack requires a non-empty value\n", 2},
		{"duplicate target", []string{"one", "two"}, nil, "unexpected argument: two", 2},
		{"doc stack", []string{"--flavor", "doc", "--stack", "Rust", "out"}, nil, "applies only to CODE canon", 1},
		{"doc module", []string{"--flavor", "doc", "--module-path", "x/y", "out"}, nil, "applies only to Go CODE canon", 1},
		{"non-go module", []string{"--flavor", "code", "--stack", "Rust", "--module-path", "x/y", "out"}, nil, "applies only to Go CODE canon", 1},
		{"unsupported stack", []string{"--flavor", "code", "--stack", "Ruby", "out"}, nil, "unsupported CODE stack", 1},
		{"unsupported Java", []string{"--flavor", "code", "--stack", "Java", "out"}, nil, "use Go, Rust, or Swift", 1},
		{"unsupported Node", []string{"--flavor", "code", "--stack", "Node", "out"}, nil, "use Go, Rust, or Swift", 1},
		{"unsupported Python", []string{"--flavor", "code", "--stack", "Python", "out"}, nil, "use Go, Rust, or Swift", 1},
		{"missing go module", []string{"--flavor", "code", "--stack", "Go", "out"}, nil, "could not read module path", 1},
		{"absent flavor", []string{"out"}, nil, "Govna could not determine whether this is a CODE or DOC repository; add govna/metadata.txt, pass --flavor code|doc, or add a recognized project manifest", 1},
		{"conflict", []string{"out"}, func(cwd string) {
			os.WriteFile(filepath.Join(cwd, "go.mod"), []byte("module x\n"), 0o644)
			os.WriteFile(filepath.Join(cwd, "_config.yml"), []byte("x\n"), 0o644)
		}, "Govna found both CODE and DOC evidence: the repository has _config.yml and a CODE project manifest; pass --flavor code or --flavor doc", 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cwd := t.TempDir()
			if tc.setup != nil {
				tc.setup(cwd)
			}
			var out, err bytes.Buffer
			code := Run(tc.args, &out, &err, cwd)
			if code != tc.code || !strings.Contains(err.String(), tc.want) || out.Len() != 0 {
				t.Fatalf("code=%d out=%q err=%q", code, out.String(), err.String())
			}
		})
	}
}

func TestFlavorAndStackInference(t *testing.T) {
	for _, tc := range []struct{ name, manifest, stack string }{{"Go", "go.mod", "Go"}, {"Terraform lock", ".terraform.lock.hcl", "Terraform"}, {"Rust", "Cargo.toml", "Rust"}, {"Swift", "Package.swift", "Swift"}, {"Terraform glob", "main.tf", "Terraform"}} {
		t.Run(tc.name, func(t *testing.T) {
			cwd := t.TempDir()
			os.WriteFile(filepath.Join(cwd, tc.manifest), []byte("module example.com/x\n"), 0o644)
			if tc.stack == "Go" {
				os.WriteFile(filepath.Join(cwd, "go.mod"), []byte("module example.com/x\n"), 0o644)
			}
			if got := inferStack(cwd); got != tc.stack {
				t.Fatalf("got %s", got)
			}
		})
	}
	for _, tc := range []struct{ name, manifest string }{{"Node", "package.json"}, {"Python", "pyproject.toml"}, {"Java pom", "pom.xml"}, {"Java gradle", "build.gradle"}} {
		t.Run("unsupported "+tc.name, func(t *testing.T) {
			cwd := t.TempDir()
			if err := os.WriteFile(filepath.Join(cwd, tc.manifest), []byte("fixture\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if got := inferStack(cwd); got != "" {
				t.Fatalf("unsupported manifest inferred %q", got)
			}
			var stdout, stderr bytes.Buffer
			if code := Run([]string{"--flavor", "code", "out"}, &stdout, &stderr, cwd); code != 1 || !strings.Contains(stderr.String(), "Go, Rust, or Swift") {
				t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
		})
	}
	for _, manifest := range []string{"go.mod", "Cargo.toml", "Package.swift", ".terraform.lock.hcl", "main.tf", "package.json", "pyproject.toml", "pom.xml", "build.gradle"} {
		t.Run("directory "+manifest, func(t *testing.T) {
			cwd := t.TempDir()
			if err := os.Mkdir(filepath.Join(cwd, manifest), 0o755); err != nil {
				t.Fatal(err)
			}
			if got := inferStack(cwd); got != "" {
				t.Fatalf("manifest directory inferred %q", got)
			}
		})
	}
}

func TestMetadataPrecedence(t *testing.T) {
	cwd := t.TempDir()
	os.Mkdir(filepath.Join(cwd, "govna"), 0o755)
	os.WriteFile(filepath.Join(cwd, "govna", "metadata.txt"), []byte("schema_version = 1\ncanon_version = v0.29.0\nrepo_type = DOC\n"), 0o644)
	os.WriteFile(filepath.Join(cwd, "go.mod"), []byte("module x\n"), 0o644)
	got, err := resolveFlavor(cwd, "")
	if err != nil || got != "DOC" {
		t.Fatalf("got=%s err=%v", got, err)
	}
}

func TestInvalidMetadata(t *testing.T) {
	for name, tc := range map[string]struct{ content, want string }{
		"missing newline":   {"repo_type = DOC", "require a final newline"},
		"malformed line":    {"repo_type DOC\n", "each line must use `key = value`"},
		"missing repo type": {"schema_version = 1\n", "missing repo_type"},
		"unknown repo type": {"repo_type = OTHER\n", "unknown repo_type \"OTHER\""},
	} {
		t.Run(name, func(t *testing.T) {
			cwd := t.TempDir()
			if err := os.Mkdir(filepath.Join(cwd, "govna"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(cwd, "govna", "metadata.txt"), []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := resolveFlavor(cwd, ""); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("invalid metadata error=%v want fragment=%q", err, tc.want)
			}
		})
	}
}

func TestRenderGoldenManifest(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "canon", "testdata", "render-golden.txt"))
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]string{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 4 {
			t.Fatalf("invalid golden line: %q", line)
		}
		expected[fields[0]+"\t"+fields[1]] = fields[2] + "\t" + fields[3]
	}
	seen := map[string]bool{}
	for _, variant := range []string{"doc", "go", "go+children", "go+utilities", "rust", "swift"} {
		cwd := filepath.Join(t.TempDir(), "widget")
		if err := os.Mkdir(cwd, 0o755); err != nil {
			t.Fatal(err)
		}
		target := t.TempDir()
		args := []string{"--flavor", "doc", target}
		if variant != "doc" {
			stack, children, _ := strings.Cut(variant, "+")
			args = []string{"--flavor", "code", "--stack", stack}
			if stack == "go" {
				args = append(args, "--module-path", "example.com/widget")
			}
			if children != "" {
				args = append(args, "--with-"+children)
			}
			args = append(args, target)
		}
		var stdout, stderr bytes.Buffer
		if code := Run(args, &stdout, &stderr, cwd); code != 0 {
			t.Fatalf("%s: %s", variant, stderr.String())
		}
		err := filepath.Walk(target, func(filePath string, info os.FileInfo, err error) error {
			if err != nil || !info.Mode().IsRegular() {
				return err
			}
			rel, _ := filepath.Rel(target, filePath)
			content, readErr := os.ReadFile(filePath)
			if readErr != nil {
				return readErr
			}
			hash := sha256.Sum256(content)
			key := variant + "\t" + filepath.ToSlash(rel)
			got := fmt.Sprintf("%o\t%x", info.Mode().Perm(), hash)
			if expected[key] != got {
				t.Errorf("%s: got %s, want %s", key, got, expected[key])
			}
			seen[key] = true
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for key := range expected {
		if !seen[key] {
			t.Errorf("golden entry not rendered: %s", key)
		}
	}
}

func writeRenderFixture(t *testing.T, path, content string, mode os.FileMode) {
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

func assertRenderFixture(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != content {
		t.Fatalf("%s content=%q err=%v", path, data, err)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != mode {
		t.Fatalf("%s mode=%v err=%v", path, info.Mode(), err)
	}
}

func TestRenderRejectsUnsafeDestinationsBeforeWriting(t *testing.T) {
	sentinel := filepath.Join(t.TempDir(), "sentinel.md")
	writeRenderFixture(t, sentinel, "sentinel\n", 0o600)
	outside := filepath.Dir(sentinel)
	link := func(target, name string) func(string) {
		return func(dir string) {
			if err := os.Symlink(target, filepath.Join(dir, filepath.FromSlash(name))); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, tc := range []struct {
		name  string
		setup func(string)
		path  string
		want  string
	}{
		{"escaping leaf link", link(sentinel, "plan.md"), "plan.md", "plan.md is a symbolic link; replace the link with a regular file and retry"},
		{"linked intermediate directory", link(outside, "govna"), "govna/README.md", "govna is a symbolic link; replace the link with a real directory and retry"},
		{"dangling link", link("missing.md", "plan.md"), "plan.md", "plan.md is a symbolic link; replace the link with a regular file and retry"},
		{"multi-hop link", func(dir string) { link("hop.md", "plan.md")(dir); link(sentinel, "hop.md")(dir) }, "plan.md", "plan.md is a symbolic link; replace the link with a regular file and retry"},
		{"in-repository link", func(dir string) {
			writeRenderFixture(t, filepath.Join(dir, "docs", "plan.md"), "docs plan\n", 0o644)
			link("docs/plan.md", "plan.md")(dir)
		}, "plan.md", "plan.md is a symbolic link; replace the link with a regular file and retry"},
		{"directory at file path", func(dir string) {
			if err := os.Mkdir(filepath.Join(dir, "plan.md"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, "plan.md", "plan.md is a directory, not a regular file; move the directory aside and retry"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cwd := t.TempDir()
			target := filepath.Join(cwd, "out")
			if err := os.Mkdir(target, 0o755); err != nil {
				t.Fatal(err)
			}
			writeRenderFixture(t, filepath.Join(target, "README.md"), "existing\n", 0o600)
			tc.setup(target)
			var stdout, stderr bytes.Buffer
			code := Run([]string{"--flavor", "doc", "out"}, &stdout, &stderr, cwd)
			want := "check destination " + filepath.Join(target, filepath.FromSlash(tc.path)) + ": " + tc.want + "\n"
			if tc.path == "govna/README.md" {
				want = "render destination: read govna/metadata.txt: " + tc.want + "\n"
			}
			if code != 1 || stdout.Len() != 0 || stderr.String() != want {
				t.Fatalf("code=%d stdout=%q stderr=%q want %q", code, stdout.String(), stderr.String(), want)
			}
			assertRenderFixture(t, filepath.Join(target, "README.md"), "existing\n", 0o600)
			if _, err := os.Lstat(filepath.Join(target, ".gitignore")); err == nil {
				t.Fatal(".gitignore written before validation finished")
			}
			if _, err := os.Lstat(filepath.Join(target, "CLAUDE.md")); err == nil {
				t.Fatal("CLAUDE.md created")
			}
			assertRenderFixture(t, sentinel, "sentinel\n", 0o600)
			if entries, err := os.ReadDir(outside); err != nil || len(entries) != 1 {
				t.Fatalf("sentinel directory gained entries: %v err=%v", entries, err)
			}
		})
	}
}

func TestRenderReplacesRegularFilesAndAcceptsRootAlias(t *testing.T) {
	cwd := t.TempDir()
	real := filepath.Join(cwd, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(cwd, "alias")
	if err := os.Symlink(real, alias); err != nil {
		t.Fatal(err)
	}
	writeRenderFixture(t, filepath.Join(real, "CLAUDE.md"), "old\n", 0o644)
	writeRenderFixture(t, filepath.Join(real, "AGENTS.md"), "old\n", 0o600)
	writeRenderFixture(t, filepath.Join(real, "keep.txt"), "keep\n", 0o600)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--flavor", "doc", "alias"}, &stdout, &stderr, cwd); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if stdout.String() != alias+"\n" {
		t.Fatalf("stdout=%q", stdout.String())
	}
	assertRenderFixture(t, filepath.Join(real, "CLAUDE.md"), "old\n", 0o644)
	agents, err := os.ReadFile(filepath.Join(real, "AGENTS.md"))
	if err != nil || string(agents) == "old\n" {
		t.Fatalf("AGENTS.md not replaced: err=%v", err)
	}
	if info, err := os.Lstat(filepath.Join(real, "AGENTS.md")); err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("AGENTS.md mode=%v err=%v", info.Mode(), err)
	}
	assertRenderFixture(t, filepath.Join(real, "keep.txt"), "keep\n", 0o600)
	if _, err := os.Lstat(filepath.Join(real, "govna", "metadata.txt")); err != nil {
		t.Fatalf("nested render missing: %v", err)
	}
}

func TestRenderChildFilesAndOrphanNote(t *testing.T) {
	for _, stack := range canon.Stacks() {
		t.Run(stack, func(t *testing.T) {
			cwd := t.TempDir()
			target := filepath.Join(cwd, "child")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{"--child", "--stack", stack, target}, &stdout, &stderr, cwd); code != 0 {
				t.Fatalf("code=%d stderr=%s", code, stderr.String())
			}
			want, err := canon.RenderChild(stack)
			if err != nil {
				t.Fatal(err)
			}
			assertRenderedExactly(t, target, want)
			for _, file := range want {
				if file.Path == "tests/build_cli.sh" {
					t.Fatalf("child render for %s ships the retired tests/build_cli.sh", stack)
				}
			}
		})
	}
	cwd := t.TempDir()
	target := filepath.Join(cwd, "orphan")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"-o", target}, &stdout, &stderr, cwd); code != 0 {
		t.Fatalf("orphan code=%d stderr=%s", code, stderr.String())
	}
	orphan, err := canon.RenderOrphan()
	if err != nil {
		t.Fatal(err)
	}
	assertRenderedExactly(t, target, orphan)
	for _, args := range [][]string{{"--child", "--flavor", "doc", "x"}, {"--orphan", "--flavor", "doc", "x"}} {
		stderr.Reset()
		if code := Run(args, &stdout, &stderr, cwd); code != 1 || !strings.Contains(stderr.String(), "applies only to CODE canon because DOC repositories have no child repositories") {
			t.Fatalf("%v code=%d stderr=%s", args, code, stderr.String())
		}
	}
	docCwd := t.TempDir()
	if err := os.MkdirAll(filepath.Join(docCwd, "govna"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docCwd, "govna", "metadata.txt"), []byte("schema_version = 1\ncanon_version = "+testCanonV+"\nrepo_type = DOC\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	if code := Run([]string{"--child", "--stack", "Go", "x"}, &stdout, &stderr, docCwd); code != 1 || !strings.Contains(stderr.String(), "run it from a CODE repository or pass --flavor code") {
		t.Fatalf("DOC cwd code=%d stderr=%s", code, stderr.String())
	}
	stderr.Reset()
	if code := Run([]string{"--child", "--orphan", "x"}, &stdout, &stderr, cwd); code != 2 || !strings.Contains(stderr.String(), "--child and --orphan cannot be combined") {
		t.Fatalf("combined modes code=%d stderr=%s", code, stderr.String())
	}
}

func assertRenderedExactly(t *testing.T, target string, want []canon.File) {
	t.Helper()
	got := map[string][]byte{}
	if err := filepath.WalkDir(target, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(target, path)
		data, err := os.ReadFile(path)
		got[filepath.ToSlash(rel)] = data
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("rendered %d files, want %d: %v", len(got), len(want), got)
	}
	for _, file := range want {
		if !bytes.Equal(got[file.Path], file.Content) {
			t.Fatalf("%s differs from the canon render", file.Path)
		}
	}
}

func TestRenderWithChildrenAddsTheChildRules(t *testing.T) {
	cwd := t.TempDir()
	render := func(args ...string) (string, string, int) {
		var stdout, stderr bytes.Buffer
		target := filepath.Join(t.TempDir(), "out")
		code := Run(append(args, target), &stdout, &stderr, cwd)
		agents, _ := os.ReadFile(filepath.Join(target, "AGENTS.md"))
		return string(agents), stderr.String(), code
	}
	for _, flag := range []string{"-k", "--with-children"} {
		agents, errOut, code := render("--flavor", "code", "--stack", "go", "--module-path", "example.com/widget", flag)
		if code != 0 || !strings.Contains(agents, "\n### Child Repositories\n") {
			t.Errorf("%s code=%d stderr=%s; AGENTS.md omits the child rules", flag, code, errOut)
		}
	}
	if agents, errOut, code := render("--flavor", "code", "--stack", "go", "--module-path", "example.com/widget"); code != 0 || strings.Contains(agents, "### Child Repositories") {
		t.Errorf("plain render code=%d stderr=%s; AGENTS.md holds the child rules", code, errOut)
	}
	if _, errOut, code := render("--flavor", "doc", "--with-children"); code != 1 || !strings.Contains(errOut, "--with-children applies only to CODE canon") {
		t.Errorf("DOC code=%d stderr=%s", code, errOut)
	}
	for _, mode := range []string{"--child", "--orphan"} {
		if _, errOut, code := render("--with-children", mode); code != 1 || !strings.Contains(errOut, "--with-children does not apply to "+mode) {
			t.Errorf("%s code=%d stderr=%s", mode, code, errOut)
		}
	}
}

func TestRenderFollowsTheRepositoryProfile(t *testing.T) {
	render := func(cwd string, args ...string) (map[string]string, string, int) {
		var stdout, stderr bytes.Buffer
		target := filepath.Join(t.TempDir(), "out")
		code := Run(append(args, target), &stdout, &stderr, cwd)
		out := map[string]string{}
		for _, path := range []string{"AGENTS.md", "govna/development-guidelines.md", "govna/build-release.md"} {
			data, _ := os.ReadFile(filepath.Join(target, filepath.FromSlash(path)))
			out[path] = string(data)
		}
		return out, stderr.String(), code
	}
	base := []string{"--flavor", "code", "--stack", "go", "--module-path", "example.com/widget"}
	plain := t.TempDir()
	files, errOut, code := render(plain, base...)
	if code != 0 || strings.Contains(files["govna/development-guidelines.md"], "## CLI Usage Formatting") || !strings.Contains(files["AGENTS.md"], "govna audit --with-utilities") {
		t.Errorf("render without a utility code=%d stderr=%s", code, errOut)
	}
	for _, flag := range []string{"-u", "--with-utilities"} {
		files, errOut, code = render(plain, append(base, flag)...)
		if code != 0 || !strings.Contains(files["govna/development-guidelines.md"], "\n## CLI Usage Formatting\n") || !strings.Contains(files["govna/build-release.md"], "\n## Independent Utility Versions\n") || strings.Contains(files["AGENTS.md"], "govna audit --with-utilities") {
			t.Errorf("%s code=%d stderr=%s; the command-line rules are missing", flag, code, errOut)
		}
	}
	// A render from a repository follows that repository's own profile.
	repo := t.TempDir()
	for path, content := range map[string]string{
		"cmd/widget/main.go": "package main\n",
		"govna/children.txt": "govna-children-v1\n../engine\n",
	} {
		full := filepath.Join(repo, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files, errOut, code = render(repo, base...)
	if code != 0 || !strings.Contains(files["govna/development-guidelines.md"], "\n## CLI Usage Formatting\n") || !strings.Contains(files["AGENTS.md"], "\n### Child Repositories\n") {
		t.Errorf("render from a parent with a utility code=%d stderr=%s", code, errOut)
	}
	if _, errOut, code = render(plain, "--flavor", "code", "--stack", "terraform", "--with-utilities"); code != 1 || !strings.Contains(errOut, "Terraform support is retired") {
		t.Errorf("Terraform code=%d stderr=%s", code, errOut)
	}
	if _, errOut, code = render(plain, "--flavor", "doc", "--with-utilities"); code != 1 || !strings.Contains(errOut, "--with-utilities applies only to CODE canon") {
		t.Errorf("DOC code=%d stderr=%s", code, errOut)
	}
	if _, errOut, code = render(plain, "--with-utilities", "--child"); code != 1 || !strings.Contains(errOut, "--with-utilities does not apply to --child") {
		t.Errorf("--child code=%d stderr=%s", code, errOut)
	}
}

// TestRetiredConsumersRefuseEveryWriter exercises authoritative metadata before
// overrides, orphan rendering, child dispatch, and generated AC emission.
func TestRetiredConsumersRefuseEveryWriter(t *testing.T) {
	for _, version := range []string{"v0.128.0", "v0.41.0"} {
		for _, state := range []string{"plain", "children", "preserved", "linked", "unsafe"} {
			t.Run(version+"/"+state, func(t *testing.T) {
				root := t.TempDir()
				write := func(name, text string) {
					t.Helper()
					path := filepath.Join(root, name)
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				write("AGENTS.md", "local governance\n")
				write("govna/metadata.txt", "schema_version = 1\ncanon_version = "+version+"\nrepo_type = CODE\ncode_stack = Terraform\n")
				write("govna/canon-baseline.txt", "saved baseline\n")
				write("govna/ac1-existing.md", "existing review\n")
				write("govna/ac-template.md", "adoption evidence\n")
				write("govna/repo-check.txt", "govna-repo-check-v1\n./build.sh\n")
				write("build.sh", "#!/bin/sh\nexit 0\n")
				write("main.tf", "terraform {}\n")
				write("go.mod", "module example.com/override\n")
				write("state.tfstate", "untouched state\n")
				write("local.tfvars", "untouched variables\n")
				switch state {
				case "children":
					write("govna/children.txt", "govna-children-v1\n../child\n")
				case "preserved":
					write("govna/preserve.txt", "govna-preserve-v1\nAGENTS.md\n")
				case "linked":
					if err := os.Symlink("../outside", filepath.Join(root, "govna/children.txt")); err != nil {
						t.Fatal(err)
					}
				case "unsafe":
					write("govna/children.txt", "govna-children-v1\n../../outside\n")
				}
				cmd := exec.Command("git", "init", "-q", root)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("git init: %v %s", err, out)
				}
				commands := []struct {
					name string
					run  func([]string, *bytes.Buffer, *bytes.Buffer) int
					args [][]string
				}{
					{"apply", func(a []string, o, e *bytes.Buffer) int { return apply.Run(a, o, e, root, "0.91.0", nil) }, [][]string{nil, {"--init-git"}, {"--flavor", "doc"}, {"--flavor", "code", "--stack", "Go"}, {"--child", "../child"}}},
					{"audit", func(a []string, o, e *bytes.Buffer) int { return audit.Run(a, o, e, root, "0.91.0") }, [][]string{nil, {"--check"}, {"--json"}, {"--flavor", "doc"}, {"--flavor", "code", "--stack", "Go"}}},
					{"rm", func(a []string, o, e *bytes.Buffer) int { return remove.Run(a, o, e, root, "0.91.0") }, [][]string{nil, {"--flavor", "doc"}, {"--flavor", "code", "--stack", "Go"}, {"--child", "../child"}}},
					{"render", func(a []string, o, e *bytes.Buffer) int { return Run(a, o, e, root) }, [][]string{{"out"}, {"--flavor", "doc", "out"}, {"--flavor", "code", "--stack", "Go", "--module-path", "example.com/override", "out"}, {"--child", "out"}, {"--orphan", "."}, {"--orphan", "out"}, {"--orphan", "--flavor", "code", "."}, {"--orphan", "--flavor", "code", "out"}}},
				}
				for _, command := range commands {
					for _, args := range command.args {
						before := retiredTreeSnapshot(t, root)
						var out, errOut bytes.Buffer
						code := command.run(args, &out, &errOut)
						if code != 1 || !strings.Contains(errOut.String(), "Terraform support is retired") || !strings.Contains(errOut.String(), "d363088e75a195ca9e459997197134b0f627118e") || !strings.Contains(errOut.String(), "arch.md") {
							t.Errorf("%s %v: code=%d stderr=%s", command.name, args, code, errOut.String())
						}
						if after := retiredTreeSnapshot(t, root); before != after {
							t.Fatalf("%s %v changed consumer or Git files", command.name, args)
						}
					}
				}
			})
		}
	}
}

func retiredTreeSnapshot(t *testing.T, root string) string {
	t.Helper()
	var out strings.Builder
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		fmt.Fprintf(&out, "%s %v ", rel, info.Mode())
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			out.WriteString(target)
		} else if info.Mode().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(&out, "%x", sha256.Sum256(data))
		}
		out.WriteByte('\n')
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestRetiredSelectionRefusesBeforeNewAdoptionAndRendering(t *testing.T) {
	for _, manifest := range []string{"", ".terraform.lock.hcl", "main.tf"} {
		for _, selection := range []string{"inferred", "explicit", "child"} {
			if manifest == "" && selection != "explicit" {
				continue
			}
			t.Run(manifest+"/"+selection, func(t *testing.T) {
				root := t.TempDir()
				if manifest != "" {
					if err := os.WriteFile(filepath.Join(root, manifest), []byte("terraform {}\n"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				var args []string
				if selection == "explicit" {
					args = append(args, "--stack", "tErRaFoRm")
				}
				if selection == "child" {
					args = append(args, "--child")
				}
				before := retiredTreeSnapshot(t, root)
				var out, errOut bytes.Buffer
				if code := Run(append(args, "out"), &out, &errOut, root); code != 1 || !strings.Contains(errOut.String(), "Terraform support is retired") {
					t.Fatalf("render code=%d stderr=%s", code, errOut.String())
				}
				if retiredTreeSnapshot(t, root) != before {
					t.Fatal("render wrote before refusal")
				}
				if selection == "child" {
					return
				}
				out.Reset()
				errOut.Reset()
				if code := apply.Run(append(args, "--init-git"), &out, &errOut, root, "0.91.0", nil); code != 1 || !strings.Contains(errOut.String(), "Terraform support is retired") {
					t.Fatalf("apply code=%d stderr=%s", code, errOut.String())
				}
				if retiredTreeSnapshot(t, root) != before {
					t.Fatal("adoption wrote before refusal")
				}
			})
		}
	}
}

func TestRetiredEvidencePreservesPrecedenceAndDocAmbiguity(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"go.mod", "main.tf", ".terraform.lock.hcl"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("module example.com/widget\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	if code := Run([]string{"out"}, &out, &errOut, root); code != 0 {
		t.Fatalf("Go precedence code=%d stderr=%s", code, errOut.String())
	}
	if err := os.Remove(filepath.Join(root, "go.mod")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "_config.yml"), []byte("title: Docs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	if code := Run([]string{"ambiguous"}, &out, &errOut, root); code != 1 || !strings.Contains(errOut.String(), "both CODE and DOC") {
		t.Fatalf("ambiguity code=%d stderr=%s", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := Run([]string{"--flavor", "doc", "docs"}, &out, &errOut, root); code != 0 {
		t.Fatalf("unrelated DOC code=%d stderr=%s", code, errOut.String())
	}
}

func TestRetiredRenderDestinationRefusesFromUnrelatedDirectory(t *testing.T) {
	cwd := t.TempDir()
	target := t.TempDir()
	if err := os.Mkdir(filepath.Join(target, "govna"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{
		"govna/metadata.txt": "schema_version = 1\ncanon_version = v0.128.0\nrepo_type = CODE\ncode_stack = Terraform\n",
		"AGENTS.md":          "local Terraform governance\n",
		"build.sh":           "#!/bin/sh\nexit 0\n",
		"main.tf":            "terraform {}\n",
	} {
		if err := os.WriteFile(filepath.Join(target, path), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("git", "init", "-q", target).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	for _, args := range [][]string{
		{"--flavor", "doc"},
		{"--flavor", "code", "--stack", "Go", "--module-path", "example.com/replacement"},
		{"--flavor", "code", "--stack", "Rust"},
		{"--flavor", "code", "--stack", "Swift"},
		{"--child", "--stack", "Go"},
		{"--orphan"},
		{"--orphan", "--flavor", "code"},
	} {
		before := retiredTreeSnapshot(t, target)
		var out, errOut bytes.Buffer
		if code := Run(append(args, target), &out, &errOut, cwd); code != 1 || !strings.Contains(errOut.String(), "Terraform support is retired") {
			t.Errorf("%v code=%d stderr=%s", args, code, errOut.String())
		}
		if after := retiredTreeSnapshot(t, target); after != before {
			t.Fatalf("%v changed destination consumer or Git files", args)
		}
	}
}
