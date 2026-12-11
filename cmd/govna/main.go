package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/queone/govna/internal/apply"
	"github.com/queone/govna/internal/audit"
	"github.com/queone/govna/internal/canon"
	"github.com/queone/govna/internal/help"
	"github.com/queone/govna/internal/remove"
	"github.com/queone/govna/internal/render"
	"github.com/queone/govna/internal/repository"
	"github.com/queone/govna/internal/suspend"
	"github.com/queone/govna/internal/update"
)

const programVersion = "0.103.0"

// canonVersion is the embedded canon version, owned by internal/canon.
const canonVersion = canon.Version

// modulePath is the module the update check asks the proxy about, and
// installPath is the package its upgrade command installs.
const (
	modulePath  = "github.com/queone/govna"
	installPath = modulePath + "/cmd/govna"
)

// availableSequence highlights an available update on a color terminal.
const availableSequence = "\x1b[38;5;220m"

type environment struct {
	stdoutTerminal bool
	stderrTerminal bool
	lookupEnv      func(string) (string, bool)
	checkUpdate    func() (update.Result, error)
	// auditCheck prints the version command's audit recommendation; nil
	// selects auditRecommendation, and a test replaces it to observe calls.
	auditCheck func(root string, stdout, stderr io.Writer)
}

func main() {
	env := environment{stdoutTerminal: isTerminal(os.Stdout), stderrTerminal: isTerminal(os.Stderr), lookupEnv: os.LookupEnv, checkUpdate: checkUpdate, auditCheck: auditRecommendation}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, env))
}

func isTerminal(file *os.File) bool {
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func run(args []string, stdout, stderr io.Writer, env environment) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, topPage().Render(env.stderrColor()))
		return 2
	}

	switch args[0] {
	case "-v", "--version", "ver", "v":
		fmt.Fprintf(stdout, "govna v%s\n", programVersion)
		return 0
	case "version":
		if len(args) > 1 {
			fmt.Fprintf(stderr, "unexpected argument for version: %s\nUsage: govna version\n", args[1])
			return 2
		}
		fmt.Fprintf(stdout, "govna v%s\nEmbedded governance-file version (canon version): v%s\n", programVersion, canonVersion)
		result, err := env.checkUpdate()
		fmt.Fprintf(stdout, "update: %s\n", updateStatus(result, err, env.stdoutColor()))
		cwd, err := os.Getwd()
		if err != nil {
			fmt.Fprintf(stderr, "audit check: get cwd: %v; run govna version from the repository root\n", err)
			return 0
		}
		if suspended, _, err := repository.Suspended(cwd); err == nil && suspended {
			fmt.Fprintln(stdout, "suspended: Govna is suspended in this worktree; run govna resume to restore AGENTS.md")
			return 0
		}
		check := env.auditCheck
		if check == nil {
			check = auditRecommendation
		}
		check(cwd, stdout, stderr)
		return 0
	case "-h", "--help", "-?", "help", "h":
		fmt.Fprint(stdout, topPage().Render(env.stdoutColor()))
		return 0
	case "render", "render-canon":
		if code, done := commandRequest(args, renderPage(), stdout, env); done {
			return code
		}
		cwd, err := os.Getwd()
		if err != nil {
			fmt.Fprintf(stderr, "get cwd: %v\n", err)
			return 1
		}
		return render.Run(args[1:], stdout, stderr, cwd)
	case "audit", "drift-scan":
		if code, done := commandRequest(args, auditPage(), stdout, env); done {
			return code
		}
		cwd, err := os.Getwd()
		if err != nil {
			fmt.Fprintf(stderr, "audit: get cwd: %v\n", err)
			return 1
		}
		return audit.Run(args[1:], stdout, stderr, cwd, programVersion)
	case "apply":
		if code, done := commandRequest(args, applyPage(), stdout, env); done {
			return code
		}
		cwd, err := os.Getwd()
		if err != nil {
			fmt.Fprintf(stderr, "apply: get cwd: %v\n", err)
			return 1
		}
		return apply.Run(args[1:], stdout, stderr, cwd, programVersion, nil)
	case "rm":
		if code, done := commandRequest(args, remove.Page(programVersion), stdout, env); done {
			return code
		}
		cwd, err := os.Getwd()
		if err != nil {
			fmt.Fprintf(stderr, "rm: get cwd: %v\n", err)
			return 1
		}
		return remove.Run(args[1:], stdout, stderr, cwd, programVersion)
	case "suspend", "resume":
		page, runCommand := suspend.SuspendPage(programVersion), suspend.RunSuspend
		if args[0] == "resume" {
			page, runCommand = suspend.ResumePage(programVersion), suspend.RunResume
		}
		if code, done := commandRequest(args, page, stdout, env); done {
			return code
		}
		cwd, err := os.Getwd()
		if err != nil {
			fmt.Fprintf(stderr, "%s: get cwd: %v\n", args[0], err)
			return 1
		}
		return runCommand(args[1:], stdout, stderr, cwd)
	default:
		fmt.Fprintf(stderr, "unknown command: %s\n", args[0])
		fmt.Fprint(stderr, topPage().Render(env.stderrColor()))
		return 2
	}
}

// checkUpdate asks the module proxy, at most once a day, whether a newer govna
// release exists.
func checkUpdate() (update.Result, error) {
	current := "v" + programVersion
	cacheFile, err := update.CacheFile("govna")
	if err != nil {
		return update.Result{Current: current}, err
	}
	return update.Check(update.Options{Module: modulePath, Current: current, CacheFile: cacheFile})
}

// strictVersion matches a strict vMAJOR.MINOR.PATCH canon version.
var strictVersion = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// auditRecommendation prints the session-entry govna audit recommendation when
// the repository at root records an older canon version than the embedded one
// and the audit check finds updates or Director choices. It compares the
// versions before running any audit code, reports a failure in one stderr
// line, and never changes the version command's exit code.
func auditRecommendation(root string, stdout, stderr io.Writer) {
	fail := func(format string, args ...any) {
		fmt.Fprintf(stderr, "audit check: "+format+"\n", args...)
	}
	access, err := repository.Open(root)
	if err != nil {
		fail("open %s: %v; run govna version from the repository root", root, err)
		return
	}
	defer access.Close()
	data, present, err := access.ReadOptional("govna/metadata.txt")
	if err != nil {
		fail("read govna/metadata.txt: %v; make it a readable regular file", err)
		return
	}
	if !present {
		return
	}
	recorded := ""
	for line := range strings.SplitSeq(string(data), "\n") {
		if value, ok := strings.CutPrefix(strings.TrimSuffix(line, "\r"), "canon_version = "); ok {
			recorded = value
		}
	}
	repoVersion, ok := parseCanonVersion(recorded)
	if !ok {
		fail("govna/metadata.txt has no strict vMAJOR.MINOR.PATCH canon_version (%q); run govna audit for details", recorded)
		return
	}
	embedded, _ := parseCanonVersion("v" + canonVersion)
	if !versionLess(repoVersion, embedded) {
		return
	}
	var report, problems bytes.Buffer
	switch code := audit.Run([]string{"--check"}, &report, &problems, root, programVersion); code {
	case 0:
	case 3:
		fmt.Fprintf(stdout, "recommend: run govna audit (repository canon %s, installed v%s)\n", recorded, canonVersion)
	default:
		detail := strings.Join(strings.Fields(problems.String()), " ")
		if detail == "" {
			detail = fmt.Sprintf("exit %d", code)
		}
		fail("govna audit --check failed: %s; run govna audit --check for details", detail)
	}
}

// parseCanonVersion parses a strict vMAJOR.MINOR.PATCH version.
func parseCanonVersion(raw string) ([3]uint64, bool) {
	m := strictVersion.FindStringSubmatch(raw)
	if m == nil {
		return [3]uint64{}, false
	}
	var v [3]uint64
	for i := range v {
		n, err := strconv.ParseUint(m[i+1], 10, 64)
		if err != nil {
			return [3]uint64{}, false
		}
		v[i] = n
	}
	return v, true
}

// versionLess reports whether a sorts before b.
func versionLess(a, b [3]uint64) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// updateStatus renders the value of the version command's update line. An
// available release is highlighted when color is enabled, an error stays on
// one line, and only a release equal to the running version is named as the
// latest.
func updateStatus(r update.Result, err error, color bool) string {
	checked := r.CheckedAt.Local().Format(time.DateTime)
	switch {
	case err != nil:
		return "unknown (" + strings.ReplaceAll(err.Error(), "\n", "; ") + ")"
	case r.Skipped == update.SkippedRecentFailure && r.Latest == "":
		return "unknown (" + r.Skipped + ")"
	case r.Skipped != "" && r.Skipped != update.SkippedRecentFailure:
		return "skipped (" + r.Skipped + ")"
	case r.Available:
		notice := fmt.Sprintf("%s available; run go install %s@%s", r.Latest, installPath, r.Latest)
		if color {
			return availableSequence + notice + "\x1b[0m"
		}
		return notice
	case r.Latest != r.Current:
		return "none (checked " + checked + ")"
	default:
		return fmt.Sprintf("none (%s is the latest, checked %s)", r.Latest, checked)
	}
}

func isHelp(arg string) bool {
	return arg == "-h" || arg == "--help" || arg == "-?"
}

func isVersion(arg string) bool {
	return arg == "-v" || arg == "--version"
}

// commandRequest answers a command's help or version request when that request
// is the command's only argument; done reports whether it answered.
func commandRequest(args []string, page help.Page, stdout io.Writer, env environment) (code int, done bool) {
	if len(args) != 2 {
		return 0, false
	}
	switch {
	case isHelp(args[1]):
		fmt.Fprint(stdout, page.Render(env.stdoutColor()))
		return 0, true
	case isVersion(args[1]):
		fmt.Fprintf(stdout, "govna v%s\n", programVersion)
		return 0, true
	}
	return 0, false
}

func (env environment) stdoutColor() bool { return help.Enabled(env.stdoutTerminal, env.lookupEnv) }

func (env environment) stderrColor() bool { return help.Enabled(env.stderrTerminal, env.lookupEnv) }

func topPage() help.Page {
	return help.Utility(programVersion,
		help.Section{Title: "Usage", Rows: []help.Row{{Form: "govna COMMAND [options]"}}},
		help.Section{Title: "Commands", Rows: []help.Row{
			{Form: "apply", Meaning: "add Govna governance files to a repository"},
			{Form: "audit", Meaning: "check a repository with Govna for updates and local changes"},
			{Form: "rm", Meaning: "write a reviewable AC for removing Govna files"},
			{Form: "suspend", Meaning: "turn Govna off in this worktree until resume"},
			{Form: "resume", Meaning: "put back the AGENTS.md that suspend saved"},
			{Form: "render", Meaning: "write the selected built-in Govna files to a directory"},
			{Form: "version", Meaning: "print versions and whether an update or audit is due"},
			{Form: "help", Meaning: "show this help"},
		}, Note: "Run 'govna COMMAND -h' for command-specific options."},
	)
}

func renderPage() help.Page {
	return help.Utility(programVersion,
		help.Section{Title: "Usage", Rows: []help.Row{{Form: "govna render [options] TARGET"}}, Note: "Write the selected built-in Govna files to TARGET/ using repository-relative\npaths. This command does not add an adoption AC. Existing target files remain\nunless render replaces them; empty the directory first when you need only the\nrendered files."},
		help.Section{Title: "Options", Rows: []help.Row{
			{Form: "-f, --flavor code|doc", Meaning: "select Govna file set: CODE or DOC (default: inferred from cwd)"},
			{Form: "-s, --stack NAME", Meaning: "select CODE stack (default: inferred from cwd manifests)"},
			{Form: "-m, --module-path PATH", Meaning: "module path for Go CODE files (default: read from cwd's go.mod)"},
			{Form: "-k, --with-children", Meaning: "include the rules for a CODE parent that declares a child repository"},
			{Form: "-u, --with-utilities", Meaning: "include the command-line rules before the first utility exists"},
			{Form: "-c, --child", Meaning: "write only the child repository files for the CODE stack"},
			{Form: "-o, --orphan", Meaning: "write only the orphan note for a dropped child repository"},
		}},
	)
}

func auditPage() help.Page {
	return help.Utility(programVersion,
		help.Section{Title: "Usage", Rows: []help.Row{{Form: "govna audit [options]"}}, Note: "Compare a repository's Govna files with the files built into this executable.\nRun from the repository root with no positional arguments. Writes a reviewable\nAC under govna/ when updates or Director choices are needed.\nUse --check to report the result without writing anything."},
		help.Section{Title: "Options", Rows: []help.Row{
			{Form: "-f, --flavor code|doc", Meaning: "Govna file set (CODE or DOC; default: auto-detect)"},
			{Form: "-s, --stack NAME", Meaning: "CODE stack (default: inferred from manifests)"},
			{Form: "-u, --with-utilities", Meaning: "compare against the command-line rules before the first utility exists"},
			{Form: "-c, --check", Meaning: "report updates without writing an AC (exit 3 when found)"},
			{Form: "-j, --json", Meaning: "emit JSON report alongside markdown emission"},
			{Form: "-l, --diff-lines N", Meaning: "diff truncation limit (default: 200)"},
			{Form: "-n, --repo-name NAME", Meaning: "override repo name (default: basename of cwd)"},
		}},
	)
}

func applyPage() help.Page {
	return help.Utility(programVersion,
		help.Section{Title: "Usage", Rows: []help.Row{{Form: "govna apply [options]"}}, Note: "Add Govna governance files to the current directory. Govna identifies the\nrepository type, reports any required option it cannot determine, and writes an\nAC for review."},
		help.Section{Title: "Options", Rows: []help.Row{
			{Form: "-f, --flavor code|doc", Meaning: "Govna file set (CODE or DOC; default: auto-detect)"},
			{Form: "-s, --stack NAME", Meaning: "CODE stack (default: inferred from manifests)"},
			{Form: "-n, --repo-name NAME", Meaning: "repo name (default: basename of cwd)"},
			{Form: "-m, --module-path PATH", Meaning: "module path for Go CODE files (default: read from go.mod)"},
			{Form: "-g, --init-git", Meaning: "initialize git if the target is not a repo"},
			{Form: "-c, --child PATH", Meaning: "add the repository at PATH as a child of this CODE parent"},
		}},
	)
}
