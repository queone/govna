// Package suspend takes the Govna contract out of one Git worktree and puts it
// back. Suspend saves AGENTS.md in the worktree's private Git directory and
// leaves only the repository's own ## Project Rules section; resume restores
// the saved file when nothing has changed AGENTS.md in the meantime.
package suspend

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/queone/govna/internal/canon"
	"github.com/queone/govna/internal/help"
	"github.com/queone/govna/internal/repository"
)

const (
	agentsFile   = "AGENTS.md"
	stateFile    = "state"
	stateHeader  = "govna-suspended-v1"
	absent       = "absent"
	tempPrefix   = repository.SuspensionName + ".tmp-"
	retirePrefix = repository.SuspensionName + ".retired-"
	lockName     = repository.SuspensionName + ".lock"
)

// RemoveAll deletes a retired state folder; a test replaces it to make the
// deletion fail after the folder has left its published path.
var RemoveAll = os.RemoveAll

// SuspendPage returns the suspend command's help page.
func SuspendPage(version string) help.Page {
	return help.Utility(version,
		help.Section{Title: "Usage", Rows: []help.Row{{Form: "govna suspend"}}, Note: "Turn Govna off in this Git worktree: save AGENTS.md in the worktree's Git\ndirectory and leave only its ## Project Rules section. Run from the worktree's\ntop level with no arguments. Run govna resume to put AGENTS.md back."},
	)
}

// ResumePage returns the resume command's help page.
func ResumePage(version string) help.Page {
	return help.Utility(version,
		help.Section{Title: "Usage", Rows: []help.Row{{Form: "govna resume"}}, Note: "Put back the AGENTS.md that govna suspend saved in this Git worktree. Run\nfrom the worktree's top level with no arguments. Resume changes nothing when\nAGENTS.md changed since the suspend, and says how to recover."},
	)
}

// record is the suspend-time state that resume compares before restoring.
type record struct {
	head     string // "branch <ref>" or "detached <commit>"
	headItem string // "<mode> <object>" of AGENTS.md in HEAD, or absent
	index    string // "<mode> <object>" of AGENTS.md in the index, or absent
	worktree string // "<sha256> <mode>" of the AGENTS.md suspend left, or absent
}

func (r record) encode() []byte {
	return fmt.Appendf(nil, "%s\nhead = %s\nhead_entry = %s\nindex_entry = %s\nworktree = %s\n", stateHeader, r.head, r.headItem, r.index, r.worktree)
}

func decode(data []byte) (record, error) {
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) != 5 || lines[0] != stateHeader {
		return record{}, errors.New("state file is not in the govna-suspended-v1 format")
	}
	values := map[string]string{}
	for _, line := range lines[1:] {
		key, value, ok := strings.Cut(line, " = ")
		if !ok || value == "" {
			return record{}, fmt.Errorf("state file has a malformed line %q", line)
		}
		values[key] = value
	}
	r := record{head: values["head"], headItem: values["head_entry"], index: values["index_entry"], worktree: values["worktree"]}
	if r.head == "" || r.headItem == "" || r.index == "" || r.worktree == "" {
		return record{}, errors.New("state file is missing a field")
	}
	return r, nil
}

// worktreeState is the record value for content with mode perm.
func worktreeState(content []byte, perm fs.FileMode) string {
	return fmt.Sprintf("%x %04o", sha256.Sum256(content), perm.Perm())
}

// session holds one command's resolved worktree, state paths, and lock.
type session struct {
	name   string
	root   string
	gitDir string
	state  string
	lock   *os.File
	access *repository.Access
}

func (s *session) close() {
	if s.access != nil {
		s.access.Close()
	}
	if s.lock != nil {
		s.lock.Close()
	}
}

// open validates the arguments and the worktree, takes the lock, and removes
// leftover temporary and retired folders. It returns a nil session and the
// exit code when the command cannot go on.
func open(name string, args []string, stderr io.Writer, cwd string) (*session, int) {
	if len(args) > 0 {
		fmt.Fprintf(stderr, "%s: no arguments accepted (got: [%s]); run govna %s from the worktree's top level\n", name, args[0], name)
		return nil, 2
	}
	if err := repository.RequireGitWorktree(cwd); err != nil {
		fmt.Fprintf(stderr, "%s: %v; run govna %s from the top level of a Git worktree\n", name, err, name)
		return nil, 1
	}
	out, err := exec.Command("git", "-C", cwd, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		fmt.Fprintf(stderr, "%s: find the worktree's top level: %v; run govna %s from the top level of a Git worktree\n", name, err, name)
		return nil, 1
	}
	top, err1 := filepath.EvalSymlinks(strings.TrimSpace(string(out)))
	here, err2 := filepath.EvalSymlinks(cwd)
	if err1 != nil || err2 != nil || top != here {
		fmt.Fprintf(stderr, "%s: %s is not the worktree's top level; run govna %s from %s\n", name, cwd, name, strings.TrimSpace(string(out)))
		return nil, 1
	}
	state, err := repository.SuspensionDir(cwd)
	if err != nil || state == "" {
		fmt.Fprintf(stderr, "%s: find the worktree's Git directory: %v; run govna %s from a readable Git worktree\n", name, err, name)
		return nil, 1
	}
	s := &session{name: name, root: here, gitDir: filepath.Dir(state), state: state}
	lock, err := os.OpenFile(filepath.Join(s.gitDir, lockName), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		fmt.Fprintf(stderr, "%s: open the lock file: %v; check that the Git directory %s is writable\n", name, err, s.gitDir)
		return nil, 1
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			fmt.Fprintf(stderr, "%s: another govna command is running in this worktree; wait for it to finish, then retry\n", name)
		} else {
			fmt.Fprintf(stderr, "%s: lock %s: %v; retry\n", name, lock.Name(), err)
		}
		return nil, 1
	}
	s.lock = lock
	if err := removeLeftovers(s.gitDir); err != nil {
		s.close()
		fmt.Fprintf(stderr, "%s: remove a leftover suspension folder: %v; delete it by hand, then retry\n", name, err)
		return nil, 1
	}
	access, err := repository.Open(here)
	if err != nil {
		s.close()
		fmt.Fprintf(stderr, "%s: open %s: %v\n", name, here, err)
		return nil, 1
	}
	s.access = access
	return s, 0
}

// removeLeftovers deletes temporary and retired folders that an interrupted
// suspend or resume left beside the state folder.
func removeLeftovers(gitDir string) error {
	entries, err := os.ReadDir(gitDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), tempPrefix) || strings.HasPrefix(entry.Name(), retirePrefix) {
			if err := os.RemoveAll(filepath.Join(gitDir, entry.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// git runs one read-only Git command in the worktree.
func (s *session) git(args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", s.root}, args...)...).Output()
	return string(out), err
}

// gitRecord reads the branch, HEAD entry, and index entry of AGENTS.md. It
// reports an unmerged index entry as an error.
func (s *session) gitRecord() (record, error) {
	var r record
	if ref, err := s.git("symbolic-ref", "-q", "HEAD"); err == nil {
		r.head = "branch " + strings.TrimSpace(ref)
	} else if commit, err := s.git("rev-parse", "--verify", "-q", "HEAD"); err == nil {
		r.head = "detached " + strings.TrimSpace(commit)
	} else {
		return r, errors.New("cannot read HEAD")
	}
	r.headItem = absent
	if _, err := s.git("rev-parse", "--verify", "-q", "HEAD"); err == nil {
		out, err := s.git("ls-tree", "HEAD", "--", agentsFile)
		if err != nil {
			return r, fmt.Errorf("read AGENTS.md in HEAD: %w", err)
		}
		if fields := strings.Fields(out); len(fields) >= 3 {
			r.headItem = fields[0] + " " + fields[2]
		}
	}
	out, err := s.git("ls-files", "-s", "--", agentsFile)
	if err != nil {
		return r, fmt.Errorf("read AGENTS.md in the index: %w", err)
	}
	r.index = absent
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		if fields[2] != "0" {
			return r, errUnmerged
		}
		r.index = fields[0] + " " + fields[1]
	}
	return r, nil
}

var errUnmerged = errors.New("AGENTS.md has an unresolved merge conflict in the index")

// RunSuspend saves AGENTS.md and leaves only its ## Project Rules section.
func RunSuspend(args []string, stdout, stderr io.Writer, cwd string) int {
	s, code := open("suspend", args, stderr, cwd)
	if s == nil {
		return code
	}
	defer s.close()
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "suspend: "+format+"\n", a...)
		return 1
	}
	if err := repository.RequireAdopted(s.root); err != nil {
		return fail("%v", err)
	}
	if _, err := os.Lstat(s.state); err == nil {
		return fail("Govna is already suspended in this worktree; run govna resume first")
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fail("inspect %s: %v", s.state, err)
	}
	info, err := s.access.Lstat(agentsFile)
	if err != nil || !info.Mode().IsRegular() {
		return fail("AGENTS.md must be a regular file; restore it, then retry")
	}
	perm := info.Mode().Perm()
	original, err := s.access.ReadFile(agentsFile)
	if err != nil {
		return fail("read AGENTS.md: %v", err)
	}
	boundary, _ := canon.Boundary(agentsFile)
	region, ok := canon.ProtectedRegion(agentsFile, original)
	if !ok {
		return fail("AGENTS.md has no %s heading, so suspend cannot tell the repository's own rules apart; add the heading, then retry", boundary)
	}
	rec, err := s.gitRecord()
	if errors.Is(err, errUnmerged) {
		return fail("%v; resolve it, then retry", err)
	} else if err != nil {
		return fail("%v", err)
	}
	reduced := append([]byte("# AGENTS.md\n\n"), region...)
	hasRules := false
	for i, line := range strings.Split(string(region), "\n") {
		if i > 0 && strings.TrimSpace(line) != "" {
			hasRules = true
		}
	}
	if hasRules {
		rec.worktree = worktreeState(reduced, perm)
	} else {
		reduced = nil
		rec.worktree = absent
	}
	if err := s.publish(original, perm, rec); err != nil {
		return fail("save AGENTS.md: %v; nothing changed in the worktree", err)
	}
	saved := filepath.Join(s.state, agentsFile)
	if hasRules {
		err = s.access.ReplaceFile(agentsFile, reduced, perm)
	} else {
		err = s.access.Remove(agentsFile)
	}
	if err != nil {
		return fail("replace AGENTS.md: %v; the saved copy is at %s; run govna resume to clear the suspension", err, saved)
	}
	fmt.Fprintf(stdout, "suspended Govna: saved AGENTS.md to %s\n", saved)
	if hasRules {
		fmt.Fprintf(stdout, "AGENTS.md now holds only %s\n", boundary)
	} else {
		fmt.Fprintf(stdout, "removed AGENTS.md (its %s section was empty)\n", boundary)
	}
	fmt.Fprintln(stdout, "start a fresh agent session so it no longer reads the Govna contract")
	fmt.Fprintln(stdout, "do not commit the AGENTS.md change while suspended; run govna resume to put AGENTS.md back")
	if hasRules {
		for i, line := range strings.Split(string(reduced), "\n") {
			if strings.Contains(line, "govna/") {
				fmt.Fprintf(stderr, "warning: AGENTS.md line %d names govna/, which still exists but no longer loads through AGENTS.md\n", i+1)
			}
		}
	}
	if children, present, err := s.access.ReadChildren(); err == nil && present && len(children) > 0 {
		fmt.Fprintln(stderr, "warning: govna/children.txt declares child repositories; their AGENTS.md pointers still name this parent's suspended contract, and suspend changed none of them")
	}
	return 0
}

// publish writes the saved copy and the state file to a new temporary folder,
// syncs both, and renames the folder to the state path.
func (s *session) publish(original []byte, perm fs.FileMode, rec record) error {
	tmp, err := os.MkdirTemp(s.gitDir, tempPrefix)
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(tmp)
		}
	}()
	if err := writeSynced(filepath.Join(tmp, agentsFile), original, perm); err != nil {
		return err
	}
	if err := writeSynced(filepath.Join(tmp, stateFile), rec.encode(), 0o644); err != nil {
		return err
	}
	if err := syncDir(tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.state); err != nil {
		return err
	}
	keep = true
	return syncDir(s.gitDir)
}

func writeSynced(name string, data []byte, perm fs.FileMode) error {
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Chmod(perm); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

func syncDir(dir string) error {
	handle, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer handle.Close()
	return handle.Sync()
}

// RunResume restores the saved AGENTS.md when nothing has changed it since
// the suspend.
func RunResume(args []string, stdout, stderr io.Writer, cwd string) int {
	s, code := open("resume", args, stderr, cwd)
	if s == nil {
		return code
	}
	defer s.close()
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "resume: "+format+"\n", a...)
		return 1
	}
	if _, err := os.Lstat(s.state); errors.Is(err, fs.ErrNotExist) {
		return fail("Govna is not suspended in this worktree")
	} else if err != nil {
		return fail("inspect %s: %v; check that folder", s.state, err)
	}
	unreadable := func(err error) int {
		return fail("cannot read the suspension state in %s: %v; inspect that folder by hand", s.state, err)
	}
	data, err := os.ReadFile(filepath.Join(s.state, stateFile))
	if err != nil {
		return unreadable(err)
	}
	rec, err := decode(data)
	if err != nil {
		return unreadable(err)
	}
	saved := filepath.Join(s.state, agentsFile)
	savedInfo, err := os.Lstat(saved)
	if err != nil || !savedInfo.Mode().IsRegular() {
		if err == nil {
			err = errors.New("the saved AGENTS.md is not a regular file")
		}
		return unreadable(err)
	}
	original, err := os.ReadFile(saved)
	if err != nil {
		return unreadable(err)
	}
	perm := savedInfo.Mode().Perm()
	copyBack := func(reason string, moveAside bool) int {
		step := ""
		if moveAside {
			step = "move the AGENTS.md entry aside, then "
		}
		return fail("%s; nothing changed. To restore Govna, %scopy %s to AGENTS.md, keeping any version you want elsewhere, and run govna resume again", reason, step, saved)
	}
	current := absent
	info, err := s.access.Lstat(agentsFile)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return fail("inspect AGENTS.md: %v", err)
	case !info.Mode().IsRegular():
		return copyBack("AGENTS.md is not a regular file", true)
	default:
		content, err := s.access.ReadFile(agentsFile)
		if err != nil {
			return fail("read AGENTS.md: %v", err)
		}
		if bytes.Equal(content, original) {
			if err := s.access.ReplaceFile(agentsFile, original, perm); err != nil {
				return fail("set the AGENTS.md mode: %v; run govna resume again", err)
			}
			return s.retire(stdout, stderr, "AGENTS.md already matched the saved copy")
		}
		current = worktreeState(content, info.Mode().Perm())
	}
	now, err := s.gitRecord()
	switch {
	case errors.Is(err, errUnmerged):
		return copyBack("AGENTS.md has an unresolved merge conflict in the index", false)
	case err != nil:
		return fail("%v", err)
	case now.head != rec.head:
		return copyBack(fmt.Sprintf("HEAD changed from %s to %s since the suspend", rec.head, now.head), false)
	case now.headItem != rec.headItem:
		return copyBack("AGENTS.md in HEAD changed since the suspend", false)
	case now.index != rec.index:
		return copyBack("AGENTS.md in the index changed since the suspend", false)
	case current != rec.worktree:
		return copyBack("AGENTS.md in the worktree changed since the suspend", false)
	}
	if err := s.access.ReplaceFile(agentsFile, original, perm); err != nil {
		return fail("restore AGENTS.md: %v; the saved copy is still at %s", err, saved)
	}
	return s.retire(stdout, stderr, "restored AGENTS.md")
}

// retire moves the state folder off its published path and then deletes it.
// A deletion failure after the move still ends the resume successfully.
func (s *session) retire(stdout, stderr io.Writer, done string) int {
	retired, err := os.MkdirTemp(s.gitDir, retirePrefix)
	if err == nil {
		err = os.Remove(retired)
	}
	if err == nil {
		err = os.Rename(s.state, retired)
	}
	if err != nil {
		fmt.Fprintf(stderr, "resume: AGENTS.md is restored, but the suspension state could not be cleared: %v; run govna resume again\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "resumed Govna: %s\n", done)
	fmt.Fprintln(stdout, "start a fresh agent session so it reads the Govna contract again")
	if err := RemoveAll(retired); err != nil {
		fmt.Fprintf(stderr, "warning: could not delete %s (%s); delete it by hand\n", retired, strings.ReplaceAll(err.Error(), retired, "the folder"))
	}
	return 0
}
