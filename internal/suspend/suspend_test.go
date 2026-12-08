package suspend

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/queone/govna/internal/canon"
	"github.com/queone/govna/internal/repository"
)

const localRule = "- Keep the widget API stable.\n"

// fixture renders CODE Govna files into a new Git repository. rules is
// appended under ## Project Rules; commit controls whether the files are
// committed.
func fixture(t *testing.T, rules string, mode fs.FileMode, commit bool) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root = filepath.Join(root, "widget")
	files, err := canon.Render(canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: "Go", ModulePath: "example.com/widget"})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		path := filepath.Join(root, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		content := file.Content
		if file.Path == agentsFile {
			content = append(append([]byte{}, content...), rules...)
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/widget\n\ngo 1.27.0\n", 0o644)
	chmod(t, filepath.Join(root, agentsFile), mode)
	git(t, root, "init", "-q")
	git(t, root, "config", "user.email", "fixture@example.invalid")
	git(t, root, "config", "user.name", "Fixture")
	if commit {
		git(t, root, "add", ".")
		git(t, root, "commit", "-qm", "adopt")
	}
	return root
}

func git(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

func gitInput(t *testing.T, root, input string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, path, content string, mode fs.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	chmod(t, path, mode)
}

func chmod(t *testing.T, path string, mode fs.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func modeOf(t *testing.T, path string) fs.FileMode {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func runSuspend(dir string, args ...string) (string, string, int) {
	var stdout, stderr bytes.Buffer
	code := RunSuspend(args, &stdout, &stderr, dir)
	return stdout.String(), stderr.String(), code
}

func runResume(dir string, args ...string) (string, string, int) {
	var stdout, stderr bytes.Buffer
	code := RunResume(args, &stdout, &stderr, dir)
	return stdout.String(), stderr.String(), code
}

func stateDir(t *testing.T, root string) string {
	t.Helper()
	dir, err := repository.SuspensionDir(root)
	if err != nil || dir == "" {
		t.Fatalf("SuspensionDir(%s) = %q, %v", root, dir, err)
	}
	return dir
}

func mustSuspend(t *testing.T, root string) {
	t.Helper()
	if stdout, stderr, code := runSuspend(root); code != 0 {
		t.Fatalf("suspend code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

// snapshot records every worktree file outside .git and every suspension
// entry in the Git directory except the lock file, with content and mode.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	add := func(base, prefix string) {
		filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() && entry.Name() == ".git" {
				return filepath.SkipDir
			}
			rel, _ := filepath.Rel(base, path)
			if prefix != "" && !strings.HasPrefix(rel, repository.SuspensionName) {
				if entry.IsDir() && rel != "." {
					return filepath.SkipDir
				}
				return nil
			}
			if rel == lockName {
				return nil
			}
			info, _ := os.Lstat(path)
			value := info.Mode().String()
			if info.Mode().IsRegular() {
				data, _ := os.ReadFile(path)
				value += " " + string(data)
			} else if info.Mode()&fs.ModeSymlink != 0 {
				target, _ := os.Readlink(path)
				value += " -> " + target
			}
			files[prefix+rel] = value
			return nil
		})
	}
	add(root, "")
	add(filepath.Dir(stateDir(t, root)), "git:")
	return files
}

func assertUnchanged(t *testing.T, before, after map[string]string) {
	t.Helper()
	for key, value := range before {
		if after[key] != value {
			t.Errorf("%s changed", key)
		}
	}
	for key := range after {
		if _, ok := before[key]; !ok {
			t.Errorf("%s was created", key)
		}
	}
}

func TestSuspendKeepsProjectRulesAndLeavesTheIndex(t *testing.T) {
	root := fixture(t, localRule, 0o644, true)
	agents := filepath.Join(root, agentsFile)
	writeFile(t, agents, string(read(t, agents))+"- Staged rule.\n", 0o644)
	git(t, root, "add", agentsFile)
	edited := string(read(t, agents)) + "- Worktree rule.\n"
	writeFile(t, agents, edited, 0o640)
	indexBefore := git(t, root, "ls-files", "-s", agentsFile)

	stdout, stderr, code := runSuspend(root)
	if code != 0 || stderr != "" {
		t.Fatalf("suspend code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	saved := filepath.Join(stateDir(t, root), agentsFile)
	for _, want := range []string{"saved AGENTS.md to " + saved, "AGENTS.md now holds only ## Project Rules", "start a fresh agent session", "do not commit the AGENTS.md change while suspended"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}
	region, ok := canon.ProtectedRegion(agentsFile, []byte(edited))
	if !ok {
		t.Fatal("fixture has no ## Project Rules region")
	}
	if got, want := string(read(t, agents)), "# AGENTS.md\n\n"+string(region); got != want {
		t.Fatalf("AGENTS.md = %q, want %q", got, want)
	}
	if !strings.Contains(string(region), "- Worktree rule.") {
		t.Fatal("region does not come from the edited worktree copy")
	}
	if got := modeOf(t, agents); got != 0o640 {
		t.Fatalf("AGENTS.md mode = %o, want 640", got)
	}
	if string(read(t, saved)) != edited || modeOf(t, saved) != 0o640 {
		t.Fatalf("saved copy differs from the edited AGENTS.md: mode %o", modeOf(t, saved))
	}
	if got := git(t, root, "ls-files", "-s", agentsFile); got != indexBefore {
		t.Fatalf("index changed: %q, want %q", got, indexBefore)
	}
}

func TestSuspendRemovesAnEmptyRulesFileAndResumeRestoresIt(t *testing.T) {
	root := fixture(t, "", 0o755, true)
	agents := filepath.Join(root, agentsFile)
	original := read(t, agents)
	stdout, _, code := runSuspend(root)
	if code != 0 || !strings.Contains(stdout, "removed AGENTS.md") {
		t.Fatalf("suspend code=%d stdout=%q", code, stdout)
	}
	if exists(agents) {
		t.Fatal("AGENTS.md still exists")
	}
	stdout, stderr, code := runResume(root)
	if code != 0 || !strings.Contains(stdout, "resumed Govna: restored AGENTS.md") {
		t.Fatalf("resume code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !bytes.Equal(read(t, agents), original) || modeOf(t, agents) != 0o755 {
		t.Fatalf("AGENTS.md not restored: mode %o", modeOf(t, agents))
	}
	if exists(stateDir(t, root)) {
		t.Fatal("state folder remains")
	}
}

func TestResumeAfterAnUnrelatedCommit(t *testing.T) {
	root := fixture(t, localRule, 0o644, true)
	original := read(t, filepath.Join(root, agentsFile))
	mustSuspend(t, root)
	writeFile(t, filepath.Join(root, "notes.txt"), "work\n", 0o644)
	git(t, root, "add", "notes.txt")
	git(t, root, "commit", "-qm", "work")
	if _, stderr, code := runResume(root); code != 0 {
		t.Fatalf("resume code=%d stderr=%q", code, stderr)
	}
	if !bytes.Equal(read(t, filepath.Join(root, agentsFile)), original) {
		t.Fatal("AGENTS.md not restored")
	}
}

func TestResumeRefusesEachChangedInput(t *testing.T) {
	entry := func(t *testing.T, root string) (string, string) {
		fields := strings.Fields(git(t, root, "ls-files", "-s", agentsFile))
		return fields[0], fields[1]
	}
	cases := []struct {
		name   string
		rules  string
		change func(t *testing.T, root string)
	}{
		{"branch", localRule, func(t *testing.T, root string) { git(t, root, "switch", "-q", "-c", "other") }},
		{"HEAD blob", localRule, func(t *testing.T, root string) {
			agents := filepath.Join(root, agentsFile)
			suspended := read(t, agents)
			mode, oid := entry(t, root)
			writeFile(t, agents, "changed\n", 0o644)
			git(t, root, "add", agentsFile)
			git(t, root, "commit", "-qm", "change")
			git(t, root, "update-index", "--cacheinfo", mode+","+oid+","+agentsFile)
			writeFile(t, agents, string(suspended), 0o644)
		}},
		{"staged blob", localRule, func(t *testing.T, root string) {
			oid := gitInput(t, root, "staged\n", "hash-object", "-w", "--stdin")
			git(t, root, "update-index", "--cacheinfo", "100644,"+oid+","+agentsFile)
		}},
		{"staged executable bit", localRule, func(t *testing.T, root string) {
			_, oid := entry(t, root)
			git(t, root, "update-index", "--cacheinfo", "100755,"+oid+","+agentsFile)
		}},
		{"worktree bytes", localRule, func(t *testing.T, root string) {
			agents := filepath.Join(root, agentsFile)
			writeFile(t, agents, string(read(t, agents))+"- Edited.\n", 0o644)
		}},
		{"worktree mode", localRule, func(t *testing.T, root string) { chmod(t, filepath.Join(root, agentsFile), 0o600) }},
		{"new file after removal", "", func(t *testing.T, root string) {
			writeFile(t, filepath.Join(root, agentsFile), "new\n", 0o644)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t, tc.rules, 0o644, true)
			original := read(t, filepath.Join(root, agentsFile))
			mustSuspend(t, root)
			tc.change(t, root)
			before := snapshot(t, root)
			_, stderr, code := runResume(root)
			saved := filepath.Join(stateDir(t, root), agentsFile)
			if code != 1 || !strings.Contains(stderr, "copy "+saved+" to AGENTS.md") {
				t.Fatalf("resume code=%d stderr=%q", code, stderr)
			}
			assertUnchanged(t, before, snapshot(t, root))
			if tc.name != "branch" {
				return
			}
			writeFile(t, filepath.Join(root, agentsFile), string(original), 0o600)
			if stdout, stderr, code := runResume(root); code != 0 || !strings.Contains(stdout, "already matched the saved copy") {
				t.Fatalf("resume after copy-back code=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			if modeOf(t, filepath.Join(root, agentsFile)) != 0o644 || exists(stateDir(t, root)) {
				t.Fatal("copy-back resume did not set the saved mode or remove the state")
			}
		})
	}
}

func TestInterruptedRunsRecover(t *testing.T) {
	lockOf := func(t *testing.T, root string) string {
		return filepath.Join(filepath.Dir(stateDir(t, root)), lockName)
	}
	t.Run("suspend stopped before its replace", func(t *testing.T) {
		root := fixture(t, localRule, 0o644, true)
		agents := filepath.Join(root, agentsFile)
		original := read(t, agents)
		mustSuspend(t, root)
		writeFile(t, agents, string(original), 0o644)
		if !exists(lockOf(t, root)) {
			t.Fatal("the lock file is missing")
		}
		if stdout, stderr, code := runResume(root); code != 0 || !strings.Contains(stdout, "already matched") {
			t.Fatalf("resume code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		if !bytes.Equal(read(t, agents), original) || exists(stateDir(t, root)) {
			t.Fatal("resume changed AGENTS.md or kept the state")
		}
	})
	for _, prefix := range []string{tempPrefix, retirePrefix} {
		t.Run("leftover "+prefix, func(t *testing.T) {
			for _, command := range []string{"suspend", "resume"} {
				root := fixture(t, localRule, 0o644, true)
				gitDir := filepath.Dir(stateDir(t, root))
				writeFile(t, filepath.Join(gitDir, lockName), "", 0o644)
				leftover := filepath.Join(gitDir, prefix+"x")
				if err := os.MkdirAll(leftover, 0o755); err != nil {
					t.Fatal(err)
				}
				writeFile(t, filepath.Join(leftover, agentsFile), "partial\n", 0o644)
				if command == "suspend" {
					mustSuspend(t, root)
				} else if _, stderr, code := runResume(root); code != 1 || !strings.Contains(stderr, "not suspended") {
					t.Fatalf("resume code=%d stderr=%q", code, stderr)
				}
				if exists(leftover) {
					t.Fatalf("%s left %s", command, leftover)
				}
			}
		})
	}
	for _, target := range []string{"saved", "suspended"} {
		t.Run("symbolic link to the "+target+" bytes", func(t *testing.T) {
			root := fixture(t, localRule, 0o644, true)
			agents := filepath.Join(root, agentsFile)
			original := read(t, agents)
			mustSuspend(t, root)
			content := read(t, agents)
			if target == "saved" {
				content = original
			}
			writeFile(t, filepath.Join(root, "target.md"), string(content), 0o600)
			if err := os.Remove(agents); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("target.md", agents); err != nil {
				t.Fatal(err)
			}
			before := snapshot(t, root)
			_, stderr, code := runResume(root)
			if code != 1 || !strings.Contains(stderr, "move the AGENTS.md entry aside, then copy") {
				t.Fatalf("resume code=%d stderr=%q", code, stderr)
			}
			assertUnchanged(t, before, snapshot(t, root))
			if !exists(stateDir(t, root)) {
				t.Fatal("state removed")
			}
		})
	}
	t.Run("deletion fails after retirement", func(t *testing.T) {
		root := fixture(t, localRule, 0o644, true)
		original := read(t, filepath.Join(root, agentsFile))
		mustSuspend(t, root)
		state := stateDir(t, root)
		RemoveAll = func(string) error { return errors.New("injected failure") }
		_, stderr, code := runResume(root)
		RemoveAll = os.RemoveAll
		if code != 0 || !strings.Contains(stderr, "warning: could not delete ") {
			t.Fatalf("resume code=%d stderr=%q", code, stderr)
		}
		if exists(state) || !bytes.Equal(read(t, filepath.Join(root, agentsFile)), original) {
			t.Fatal("published state remains or AGENTS.md is not restored")
		}
		retired := strings.Fields(strings.TrimPrefix(stderr, "warning: could not delete "))[0]
		if !strings.HasPrefix(filepath.Base(retired), retirePrefix) || strings.Contains(strings.ReplaceAll(stderr, retired, ""), state) {
			t.Fatalf("warning must name only the retired folder: %q", stderr)
		}
		if _, stderr, code := runResume(root); code != 1 || !strings.Contains(stderr, "not suspended") || exists(retired) {
			t.Fatalf("next resume code=%d stderr=%q retired kept=%v", code, stderr, exists(retired))
		}
	})
}

func TestSuspendAndResumeWithoutCommits(t *testing.T) {
	root := fixture(t, localRule, 0o640, false)
	agents := filepath.Join(root, agentsFile)
	original := read(t, agents)
	mustSuspend(t, root)
	if _, stderr, code := runResume(root); code != 0 {
		t.Fatalf("resume code=%d stderr=%q", code, stderr)
	}
	if !bytes.Equal(read(t, agents), original) || modeOf(t, agents) != 0o640 {
		t.Fatal("AGENTS.md not restored")
	}
}

func TestLinkedWorktreeKeepsItsOwnState(t *testing.T) {
	root := fixture(t, localRule, 0o644, true)
	linked := filepath.Join(filepath.Dir(root), "linked")
	git(t, root, "worktree", "add", "-q", linked)
	mustSuspend(t, linked)
	state := stateDir(t, linked)
	if !strings.Contains(filepath.ToSlash(state), "/.git/worktrees/linked/") || !exists(state) {
		t.Fatalf("linked state at %s", state)
	}
	if exists(stateDir(t, root)) {
		t.Fatal("main worktree has state")
	}
	if _, stderr, code := runResume(root); code != 1 || !strings.Contains(stderr, "not suspended") {
		t.Fatalf("main resume code=%d stderr=%q", code, stderr)
	}
	if !exists(state) {
		t.Fatal("main resume touched the linked state")
	}
}

func TestRefusalsWriteNothing(t *testing.T) {
	type outcome struct {
		stderr     string
		noCopyBack bool
	}
	cases := []struct {
		name    string
		resume  bool
		suspend bool // suspend first
		setup   func(t *testing.T, root string) string
		want    outcome
	}{
		{"second suspend", false, true, nil, outcome{stderr: "already suspended"}},
		{"missing AGENTS.md", false, false, func(t *testing.T, root string) string {
			os.Remove(filepath.Join(root, agentsFile))
			return root
		}, outcome{stderr: "AGENTS.md"}},
		{"linked AGENTS.md", false, false, func(t *testing.T, root string) string {
			agents := filepath.Join(root, agentsFile)
			os.Rename(agents, filepath.Join(root, "real.md"))
			os.Symlink("real.md", agents)
			return root
		}, outcome{stderr: "AGENTS.md"}},
		{"no Project Rules heading", false, false, func(t *testing.T, root string) string {
			agents := filepath.Join(root, agentsFile)
			writeFile(t, agents, strings.Replace(string(read(t, agents)), "\n## Project Rules\n", "\n## Local\n", 1), 0o644)
			return root
		}, outcome{stderr: "no ## Project Rules heading"}},
		{"unmerged index", false, false, func(t *testing.T, root string) string {
			oid := strings.Fields(git(t, root, "ls-files", "-s", agentsFile))[1]
			zero := strings.Repeat("0", len(oid))
			gitInput(t, root, "0 "+zero+"\t"+agentsFile+"\n100644 "+oid+" 1\t"+agentsFile+"\n100644 "+oid+" 2\t"+agentsFile+"\n100644 "+oid+" 3\t"+agentsFile+"\n", "update-index", "--index-info")
			return root
		}, outcome{stderr: "unresolved merge conflict"}},
		{"subfolder suspend", false, false, func(t *testing.T, root string) string { return filepath.Join(root, "govna") }, outcome{stderr: "not the worktree's top level"}},
		{"subfolder resume", true, true, func(t *testing.T, root string) string { return filepath.Join(root, "govna") }, outcome{stderr: "not the worktree's top level"}},
		{"argument suspend", false, false, nil, outcome{stderr: "no arguments accepted"}},
		{"argument resume", true, true, nil, outcome{stderr: "no arguments accepted"}},
		{"locked suspend", false, false, nil, outcome{stderr: "another govna command is running"}},
		{"locked resume", true, true, nil, outcome{stderr: "another govna command is running"}},
		{"malformed state", true, true, func(t *testing.T, root string) string {
			writeFile(t, filepath.Join(stateDir(t, root), stateFile), "garbage\n", 0o644)
			return root
		}, outcome{stderr: "cannot read the suspension state in", noCopyBack: true}},
		{"unreadable state", true, true, func(t *testing.T, root string) string {
			chmod(t, filepath.Join(stateDir(t, root), stateFile), 0o000)
			return root
		}, outcome{stderr: "cannot read the suspension state in", noCopyBack: true}},
		{"no state", true, false, nil, outcome{stderr: "not suspended", noCopyBack: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t, localRule, 0o644, true)
			if tc.suspend {
				mustSuspend(t, root)
			}
			dir := root
			if tc.setup != nil {
				dir = tc.setup(t, root)
			}
			var args []string
			if strings.HasPrefix(tc.name, "argument") {
				args = []string{"extra"}
			}
			if strings.HasPrefix(tc.name, "locked") {
				lock, err := os.OpenFile(filepath.Join(filepath.Dir(stateDir(t, root)), lockName), os.O_RDWR|os.O_CREATE, 0o644)
				if err != nil {
					t.Fatal(err)
				}
				defer lock.Close()
				if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
					t.Fatal(err)
				}
			}
			before := snapshot(t, root)
			run := runSuspend
			if tc.resume {
				run = runResume
			}
			_, stderr, code := run(dir, args...)
			wantCode := 1
			if args != nil {
				wantCode = 2
			}
			if code != wantCode || !strings.Contains(stderr, tc.want.stderr) {
				t.Fatalf("code=%d stderr=%q, want %d and %q", code, stderr, wantCode, tc.want.stderr)
			}
			if tc.want.noCopyBack && strings.Contains(stderr, "copy ") {
				t.Fatalf("stderr gives a copy-back instruction: %q", stderr)
			}
			if strings.Contains(tc.want.stderr, "suspension state") && !strings.Contains(stderr, stateDir(t, root)) {
				t.Fatalf("stderr does not name the state folder: %q", stderr)
			}
			assertUnchanged(t, before, snapshot(t, root))
		})
	}
	t.Run("outside a Git worktree", func(t *testing.T) {
		dir := t.TempDir()
		for _, run := range []func(string, ...string) (string, string, int){runSuspend, runResume} {
			if _, stderr, code := run(dir); code != 1 || !strings.Contains(stderr, "not a git worktree") {
				t.Fatalf("code=%d stderr=%q", code, stderr)
			}
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Fatalf("wrote %d entries", len(entries))
		}
	})
}

func TestSuspendWarnsAboutGovnaReferencesAndChildren(t *testing.T) {
	root := fixture(t, "- Read govna/local.md before releases.\n", 0o644, true)
	children := filepath.Join(root, repository.ChildRegistryPath)
	registry := string(repository.FormatChildren([]string{"../child"}))
	writeFile(t, children, registry, 0o644)
	stdout, stderr, code := runSuspend(root)
	if code != 0 {
		t.Fatalf("suspend code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	lines := strings.Split(string(read(t, filepath.Join(root, agentsFile))), "\n")
	number := 0
	for i, line := range lines {
		if strings.Contains(line, "govna/local.md") {
			number = i + 1
		}
	}
	if number == 0 || !strings.Contains(stderr, "warning: AGENTS.md line "+strconv.Itoa(number)+" names govna/") {
		t.Fatalf("missing govna/ warning for line %d: %q", number, stderr)
	}
	if !strings.Contains(stderr, "govna/children.txt declares child repositories") {
		t.Fatalf("missing children warning: %q", stderr)
	}
	if string(read(t, children)) != registry {
		t.Fatal("children registry changed")
	}
}
