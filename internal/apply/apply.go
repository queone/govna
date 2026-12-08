package apply

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/queone/govna/internal/canon"
	"github.com/queone/govna/internal/emission"
	"github.com/queone/govna/internal/repository"
)

type Config struct {
	Flavor, Stack, RepoName, ModulePath, Child string
	InitGit                                    bool
}
type Outcome struct{ Path, Label string }

// labelWritten marks a file that apply wrote whole from canon.
const labelWritten = "written"

// labelSpacedIdeas marks an existing plan.md whose IE items apply spaced.
const labelSpacedIdeas = "spaced IE items in existing file"

// labelConformedPlan marks an existing plan.md that apply brought to the canon
// layout: width, ### Deferred and ### Open, and for CODE the direction section
// moved to arch.md.
const labelConformedPlan = "conformed existing file to the canon plan.md layout"

// labelConformedArch marks an arch.md that took the ## Product Direction
// section from an existing plan.md.
const labelConformedArch = "took ## Product Direction from the existing plan.md"

// planConform holds an existing plan.md brought to the canon layout and the
// arch.md that takes its CODE direction section.
type planConform struct {
	original, plan, arch           []byte
	spaced, conformed, archChanged bool
}

// originalPlanLine renumbers a "plan.md:<line>: ..." finding on the conformed
// plan to the same line in the original file, which apply leaves unwritten.
// Conforming leaves every line it cannot fix unchanged, so the text matches.
func originalPlanLine(problem string, original, conformed []byte) string {
	rest, ok := strings.CutPrefix(problem, "plan.md:")
	if !ok {
		return problem
	}
	number, text, ok := strings.Cut(rest, ": ")
	n, err := strconv.Atoi(number)
	conformedLines := strings.Split(strings.ReplaceAll(string(conformed), "\r\n", "\n"), "\n")
	if !ok || err != nil || n < 1 || n > len(conformedLines) {
		return problem
	}
	for i, line := range strings.Split(strings.ReplaceAll(string(original), "\r\n", "\n"), "\n") {
		if line == conformedLines[n-1] {
			return fmt.Sprintf("plan.md:%d: %s", i+1, text)
		}
	}
	return problem
}

// conformPlanFiles conforms an existing plan.md before apply writes any file,
// so arch.md, which renders first, can take the plan's direction section. It
// conforms against the rendered arch.md when the repository has none.
func conformPlanFiles(access *repository.Access, files []canon.File, flavor canon.Flavor) (planConform, error) {
	var result planConform
	if !present(access, "plan.md") {
		return result, nil
	}
	old, err := access.ReadFile("plan.md")
	if err != nil {
		return result, fmt.Errorf("read plan.md: %w", err)
	}
	var arch []byte
	if flavor == canon.Code {
		if present(access, "arch.md") {
			if arch, err = access.ReadFile("arch.md"); err != nil {
				return result, fmt.Errorf("read arch.md: %w", err)
			}
		} else {
			for _, file := range files {
				if file.Path == "arch.md" {
					arch = file.Content
				}
			}
		}
	}
	spaced, spacedChanged := canon.SpaceIdeas(old)
	conformed, newArch, conformedChanged := canon.ConformPlan(flavor, spaced, arch)
	result.original, result.plan, result.arch = old, conformed, newArch
	result.spaced, result.conformed = spacedChanged, conformedChanged
	result.archChanged = arch != nil && string(newArch) != string(arch)
	return result, nil
}

type Command func(string, ...string) ([]byte, error)
type assessment struct {
	shape, risk       string
	code, doc         int
	existingArtifacts []string
}

func Run(args []string, stdout, stderr io.Writer, cwd, programVersion string, command Command) int {
	cfg, err := parse(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if err := repository.RequireNotSuspended(cwd); err != nil {
		fmt.Fprintf(stderr, "apply: %v\n", err)
		return 1
	}
	if err := repository.CheckRetiredStack(cwd, cfg.Stack); err != nil {
		fmt.Fprintf(stderr, "apply: %v\n", err)
		return 1
	}
	if repository.IsSource(cwd) {
		fmt.Fprintf(stderr, "apply: Govna files cannot be added inside the Govna source checkout at %s; run this command from the target repository\n", cwd)
		return 1
	}
	if cfg.Child != "" {
		return runChild(cfg.Child, stdout, stderr, cwd, programVersion)
	}
	access, err := repository.Open(cwd)
	if err != nil {
		fmt.Fprintf(stderr, "apply: open target %s: %v\n", cwd, err)
		return 1
	}
	defer access.Close()
	a, err := assess(cwd, access)
	if err != nil {
		fmt.Fprintf(stderr, "apply: scan target repo: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, "mode: apply")
	fmt.Fprintf(stdout, "target: %s\n", cwd)
	fmt.Fprintf(stdout, "repository type: %s\n", a.shape)
	fmt.Fprintf(stdout, "type evidence: CODE score=%d DOC score=%d\n", a.code, a.doc)
	existing := "none"
	if len(a.existingArtifacts) > 0 {
		existing = strings.Join(a.existingArtifacts, ", ")
	}
	fmt.Fprintf(stdout, "existing files: %s\n", existing)
	fmt.Fprintf(stdout, "risk of replacing content: %s\n", a.risk)
	flavor, err := repository.Flavor(cwd, cfg.Flavor)
	if err != nil {
		fmt.Fprintf(stderr, "apply: %v\n", err)
		return 1
	}
	stack := cfg.Stack
	module := cfg.ModulePath
	if flavor == canon.Doc && (stack != "" || module != "") {
		fmt.Fprintln(stderr, "apply: --stack and --module-path cannot be used for a DOC repository")
		return 2
	}
	if flavor == canon.Code {
		if stack == "" {
			stack = repository.Stack(cwd)
		}
		if stack == "" {
			fmt.Fprintf(stderr, "apply: could not infer a supported CODE stack from cwd=%s; use %s with --stack\n", cwd, canon.SupportedStackChoices)
			return 1
		}
		canonical, ok := canon.CanonicalStack(stack)
		if !ok {
			fmt.Fprintf(stderr, "apply: %v\n", canon.StackError(stack))
			return 1
		}
		stack = canonical
		if stack == "Go" && module == "" {
			module = repository.ModulePath(cwd)
		}
		if stack != "Go" && module != "" {
			fmt.Fprintln(stderr, "apply: --module-path applies only to Go CODE canon")
			return 2
		}
	}
	if present(access, "AGENTS.md") || present(access, "CLAUDE.md") {
		fmt.Fprintln(stderr, "existing governance files detected; Govna will report whether each file is written, merged, or preserved")
	}
	name := repository.Name(cwd, module, cfg.RepoName)
	// A registry that cannot be read is reported by the destination checks below.
	declared, _, _ := access.ReadChildren()
	files, err := canon.Render(canon.Config{Flavor: flavor, RepoName: name, Stack: stack, ModulePath: module, Children: flavor == canon.Code && len(declared) > 0, Utilities: repository.HasUtility(cwd, stack)})
	if err != nil {
		fmt.Fprintf(stderr, "apply: %v\n", err)
		return 1
	}
	for _, file := range files {
		if err := access.Preflight(file.Path); err != nil {
			fmt.Fprintf(stderr, "apply: check destination %s: %v\n", file.Path, err)
			return 1
		}
	}
	plan, err := conformPlanFiles(access, files, flavor)
	if err != nil {
		fmt.Fprintf(stderr, "apply: %v\n", err)
		return 1
	}
	// A line conforming cannot fix, such as a long heading or table row,
	// stops apply before it writes any file.
	if plan.plan != nil {
		if problems := canon.PlanProblems(flavor, plan.plan); len(problems) > 0 {
			fmt.Fprintf(stderr, "apply: plan.md has %d line(s) that Govna cannot bring to the canon plan.md layout; wrote no file:\n", len(problems))
			for _, problem := range problems {
				fmt.Fprintf(stderr, "    %s\n", originalPlanLine(problem, plan.original, plan.plan))
			}
			fmt.Fprintln(stderr, "Fix each line in plan.md, then rerun govna apply.")
			return 1
		}
	}
	outcomes := []Outcome{}
	for _, file := range files {
		label := labelWritten
		if file.Path == "arch.md" && plan.archChanged {
			file.Content = plan.arch
		}
		if present(access, file.Path) {
			if file.Path == "arch.md" && plan.archChanged {
				info, err := access.Lstat(file.Path)
				if err != nil {
					fmt.Fprintf(stderr, "apply: inspect %s: %v\n", file.Path, err)
					return 1
				}
				if err := access.WriteFile(file.Path, plan.arch, info.Mode().Perm()); err != nil {
					fmt.Fprintf(stderr, "apply: write %s: %v\n", file.Path, err)
					return 1
				}
				fmt.Fprintf(stdout, "conformed %s (existing file; took ## Product Direction from plan.md, every word kept)\n", file.Path)
				outcomes = append(outcomes, Outcome{file.Path, labelConformedArch})
				continue
			}
			if file.Path == "AGENTS.md" {
				old, e := access.ReadFile(file.Path)
				if e != nil {
					fmt.Fprintf(stderr, "apply: read %s: %v\n", file.Path, e)
					return 1
				}
				if canon.IsChildAgentFile(old) {
					if err := access.WriteFile(file.Path, file.Content, 0o644); err != nil {
						fmt.Fprintf(stderr, "apply: write %s: %v\n", file.Path, err)
						return 1
					}
					fmt.Fprintf(stdout, "replaced %s (child pointer or orphan note)\n", file.Path)
					outcomes = append(outcomes, Outcome{file.Path, "replaced the child pointer or orphan note with the full Govna file"})
					continue
				}
			}
			if file.Path == "plan.md" && (plan.spaced || plan.conformed) {
				info, err := access.Lstat(file.Path)
				if err != nil {
					fmt.Fprintf(stderr, "apply: inspect %s: %v\n", file.Path, err)
					return 1
				}
				if err := access.WriteFile(file.Path, plan.plan, info.Mode().Perm()); err != nil {
					fmt.Fprintf(stderr, "apply: write %s: %v\n", file.Path, err)
					return 1
				}
				if !plan.conformed {
					fmt.Fprintf(stdout, "spaced %s (existing file; one blank line between IE items)\n", file.Path)
					outcomes = append(outcomes, Outcome{file.Path, labelSpacedIdeas})
					continue
				}
				fmt.Fprintf(stdout, "conformed %s (existing file; canon plan.md layout, every word kept)\n", file.Path)
				outcomes = append(outcomes, Outcome{file.Path, labelConformedPlan})
				continue
			}
			switch file.Path {
			case "README.md", "CHANGELOG.md", "arch.md", "plan.md":
				label = "kept existing file"
				fmt.Fprintf(stdout, "kept %s (existing file)\n", file.Path)
				outcomes = append(outcomes, Outcome{file.Path, label})
				continue
			}
			if boundary, mixed := canon.Boundary(file.Path); mixed {
				old, e := access.ReadFile(file.Path)
				if e != nil {
					fmt.Fprintf(stderr, "apply: read %s: %v\n", file.Path, e)
					return 1
				}
				merged, ok := merge(old, file.Content, file.Path)
				if ok {
					file.Content = merged
					label = "updated Govna-managed section; kept repository-owned section"
				} else if file.Path == "govna/build-release.md" {
					label = "kept existing file; add the missing Govna/local boundary and merge the Govna-managed section manually"
					fmt.Fprintf(stderr, "warning: %s has no `%s` boundary; kept the existing file; add the named boundary and merge the Govna-managed section manually\n", file.Path, boundary)
					outcomes = append(outcomes, Outcome{file.Path, label})
					continue
				} else {
					label = "replaced whole file because the Govna/local boundary was missing"
					fmt.Fprintf(stderr, "warning: %s has no `%s` boundary; replacing the whole file because the named Govna/local boundary is missing\n", file.Path, boundary)
				}
			}
		}
		perm := os.FileMode(0o644)
		if path.Ext(file.Path) == ".sh" {
			perm = 0o755
		}
		if err := access.WriteFile(file.Path, file.Content, perm); err != nil {
			fmt.Fprintf(stderr, "apply: write %s: %v\n", file.Path, err)
			return 1
		}
		fmt.Fprintf(stdout, "wrote %s (Govna-managed file)\n", file.Path)
		outcomes = append(outcomes, Outcome{file.Path, label})
	}
	agentFile, err := access.AgentFile()
	if err != nil {
		fmt.Fprintf(stderr, "apply: inspect %s: %v\n", repository.AgentFilePath, err)
		return 1
	}
	if agentFile == repository.AgentFileRetiredLink {
		if err := access.Remove(repository.AgentFilePath); err != nil {
			fmt.Fprintf(stderr, "apply: remove %s: %v\n", repository.AgentFilePath, err)
			return 1
		}
		fmt.Fprintf(stdout, "removed %s (retired Govna link)\n", repository.AgentFilePath)
	}
	access.WriteAgentHints(stderr)
	n, err := emission.Next(cwd, nil)
	if err != nil {
		return fail(stderr, err)
	}
	rel := fmt.Sprintf("govna/ac%d-govna-apply.md", n)
	body := adoption(n, name, string(flavor), programVersion, outcomes, agentFile)
	if err := access.WriteFile(rel, []byte(body), 0o644); err != nil {
		fmt.Fprintf(stderr, "apply: write %s: %v\n", rel, err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote %s (review AC)\n", rel)
	if cfg.InitGit {
		if exists(filepath.Join(cwd, ".git")) {
			fmt.Fprintln(stdout, "skip git init (git repo already present)")
		} else {
			if command == nil {
				command = func(name string, args ...string) ([]byte, error) { return exec.Command(name, args...).CombinedOutput() }
			}
			fmt.Fprintf(stdout, "exec git init -b main %s\n", cwd)
			if out, err := command("git", "init", "-b", "main", cwd); err != nil {
				fmt.Fprintf(stderr, "apply: git init %s: %s\n", cwd, strings.TrimSpace(string(out)))
				return 1
			}
		}
	}
	return 0
}

func assess(root string, access *repository.Access) (assessment, error) {
	a := assessment{shape: "empty", risk: "low"}
	hasSource, hasManifest, hasLayout, hasDocMarker := false, false, false, false
	files := []string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		files = append(files, rel)
		ext := strings.ToLower(filepath.Ext(rel))
		base := filepath.Base(rel)
		switch ext {
		case ".go", ".py", ".js", ".ts", ".tsx", ".jsx", ".rs", ".java", ".kt", ".swift", ".c", ".cc", ".cpp", ".cs":
			a.code++
			hasSource = true
		case ".md", ".mdx":
			a.doc++
		}
		switch base {
		case "go.mod", "package.json", "pyproject.toml", "Cargo.toml", "pom.xml", "build.gradle", "Makefile", "Dockerfile":
			a.code += 3
			hasManifest = true
		case "mkdocs.yml", "mkdocs.yaml":
			a.doc += 3
			hasDocMarker = true
		case "README.md", "AGENTS.md", "CLAUDE.md", "arch.md", "plan.md":
			a.doc++
		}
		top, _, _ := strings.Cut(rel, "/")
		if top == "cmd" || top == "internal" || top == "pkg" || top == "src" {
			hasLayout = true
		}
		return nil
	})
	if err != nil {
		return a, err
	}
	if len(files) > 0 {
		switch {
		case (hasManifest || hasLayout) && hasSource:
			a.shape = "likely CODE"
		case hasDocMarker && !hasSource && !hasManifest:
			a.shape = "likely DOC"
		case a.code > a.doc && a.code > 0:
			a.shape = "likely CODE"
		case a.doc > a.code && a.doc > 0:
			a.shape = "likely DOC"
		case a.code > 0 && a.doc > 0:
			a.shape = "mixed"
		default:
			a.shape = "unclear"
		}
	}
	expected := []string{"AGENTS.md", "CLAUDE.md"}
	if a.shape == "likely CODE" {
		expected = append(expected, "README.md", "arch.md", "plan.md", "CHANGELOG.md", "govna/README.md", "govna/development-cycle.md", "govna/ac-template.md", "govna/build-release.md", "govna/metadata.txt")
	}
	if a.shape == "likely DOC" {
		expected = append(expected, "plan.md", "govna/metadata.txt")
	}
	nonempty := 0
	for _, rel := range expected {
		info, err := access.Lstat(rel)
		if err != nil {
			continue
		}
		a.existingArtifacts = append(a.existingArtifacts, rel)
		if info.Mode().IsRegular() && info.Size() > 0 {
			nonempty++
		}
	}
	if nonempty >= 3 {
		a.risk = "high"
	} else if nonempty > 0 {
		a.risk = "medium"
	}
	return a, nil
}

func parse(args []string) (Config, error) {
	var c Config
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-f", "--flavor":
			if i++; i >= len(args) {
				return c, fmt.Errorf("apply: -f, --flavor <code|doc> requires a value")
			}
			c.Flavor = args[i]
		case "-s", "--stack":
			if i++; i >= len(args) {
				return c, fmt.Errorf("apply: -s, --stack <name> requires a value")
			}
			c.Stack = strings.TrimSpace(args[i])
			if c.Stack == "" {
				return c, fmt.Errorf("apply: -s, --stack <name> requires a non-empty value")
			}
		case "-n", "--repo-name":
			if i++; i >= len(args) {
				return c, fmt.Errorf("apply: -n, --repo-name <name> requires a value")
			}
			c.RepoName = args[i]
		case "-m", "--module-path":
			if i++; i >= len(args) {
				return c, fmt.Errorf("apply: -m, --module-path <path> requires a value")
			}
			c.ModulePath = args[i]
		case "-g", "--init-git":
			c.InitGit = true
		case "-c", "--child":
			if i++; i >= len(args) {
				return c, fmt.Errorf("apply: -c, --child <path> requires a value")
			}
			c.Child = strings.TrimSpace(args[i])
			if c.Child == "" {
				return c, fmt.Errorf("apply: -c, --child <path> requires a non-empty value")
			}
		default:
			return c, fmt.Errorf("apply: no positional arguments accepted; run from the target repo root (got: [%s])", args[i])
		}
	}
	if c.Flavor != "" && c.Flavor != "code" && c.Flavor != "doc" {
		return c, fmt.Errorf("apply: --flavor must be code or doc, got %q", c.Flavor)
	}
	if c.Child != "" && (c.Flavor != "" || c.Stack != "" || c.RepoName != "" || c.ModulePath != "" || c.InitGit) {
		return c, fmt.Errorf("apply: --child takes its flavor and stack from the parent; remove the other options")
	}
	return c, nil
}

// runChild adds the child repository at arg to the adopted CODE parent at cwd: it
// writes the child files into the child, records the child in the parent's
// registry, and writes a review AC in the parent.
func runChild(arg string, stdout, stderr io.Writer, cwd, programVersion string) int {
	parent, err := repository.Open(cwd)
	if err != nil {
		fmt.Fprintf(stderr, "apply: open parent %s: %v\n", cwd, err)
		return 1
	}
	defer parent.Close()
	metadata, adopted, err := parent.ReadOptional("govna/metadata.txt")
	if err != nil {
		fmt.Fprintf(stderr, "apply: read govna/metadata.txt: %v\n", err)
		return 1
	}
	if !adopted {
		fmt.Fprintf(stderr, "apply: --child needs an adopted CODE parent, and %s has no govna/metadata.txt; run govna apply here first\n", cwd)
		return 1
	}
	values := metadataValues(metadata)
	if values["repo_type"] != "CODE" {
		fmt.Fprintln(stderr, "apply: --child applies only to a CODE parent; a DOC repository has no child repositories")
		return 1
	}
	stack, ok := canon.CanonicalStack(values["code_stack"])
	if !ok {
		fmt.Fprintf(stderr, "apply: govna/metadata.txt names unsupported CODE stack %q; use %s\n", values["code_stack"], canon.SupportedStackChoices)
		return 1
	}
	entries, _, err := parent.ReadChildren()
	if err != nil {
		fmt.Fprintf(stderr, "apply: %v\n", err)
		return 1
	}
	childDir, err := repository.ResolveChild(parent.Dir(), arg)
	if err != nil {
		fmt.Fprintf(stderr, "apply: child %v\n", err)
		return 1
	}
	entry, err := repository.ChildEntry(parent.Dir(), childDir)
	if err != nil {
		fmt.Fprintf(stderr, "apply: child %v\n", err)
		return 1
	}
	child, err := repository.Open(childDir)
	if err != nil {
		fmt.Fprintf(stderr, "apply: open child %s: %v\n", entry, err)
		return 1
	}
	defer child.Close()
	if present(child, "govna/metadata.txt") {
		fmt.Fprintf(stderr, "apply: child %s has already adopted Govna (govna/metadata.txt exists); run govna rm there and remove its Govna files before adding it as a child\n", entry)
		return 1
	}
	childStack := repository.Stack(childDir)
	if childStack == "" {
		fmt.Fprintf(stderr, "apply: could not infer a CODE stack in child %s; add its %s manifest first\n", entry, stack)
		return 1
	}
	if childStack != stack {
		fmt.Fprintf(stderr, "apply: child %s uses the %s stack but the parent uses %s; a child must use its parent's stack\n", entry, childStack, stack)
		return 1
	}
	files, err := canon.RenderChild(stack)
	if err != nil {
		fmt.Fprintf(stderr, "apply: %v\n", err)
		return 1
	}
	for _, file := range files {
		if err := child.Preflight(file.Path); err != nil {
			fmt.Fprintf(stderr, "apply: check destination %s/%s: %v\n", entry, file.Path, err)
			return 1
		}
	}
	if err := parent.Preflight(repository.ChildRegistryPath); err != nil {
		fmt.Fprintf(stderr, "apply: check destination %s: %v\n", repository.ChildRegistryPath, err)
		return 1
	}
	// The first child changes the parent's profile. The review AC carries that
	// update, so check it can be applied before anything is written.
	var profile *emission.ParentProfile
	if len(entries) == 0 {
		module := ""
		if stack == "Go" {
			module = repository.ModulePath(cwd)
		}
		current, err := canon.Render(canon.Config{Flavor: canon.Code, RepoName: repository.Name(cwd, module, ""), Stack: stack, ModulePath: module, Utilities: repository.HasUtility(cwd, stack)})
		if err != nil {
			fmt.Fprintf(stderr, "apply: %v\n", err)
			return 1
		}
		update, kept, err := parent.ChildProfileFiles(current)
		if err != nil {
			fmt.Fprintf(stderr, "apply: %v\n", err)
			return 1
		}
		p := emission.NewParentProfile(true, update, kept)
		profile = &p
	}
	fmt.Fprintln(stdout, "mode: apply child")
	fmt.Fprintf(stdout, "parent: %s\n", cwd)
	fmt.Fprintf(stdout, "child: %s\n", entry)
	outcomes := []Outcome{}
	replacedRules := false
	for _, file := range files {
		rel := entry + "/" + file.Path
		label := labelWritten
		if present(child, file.Path) {
			if file.Path == "CHANGELOG.md" {
				fmt.Fprintf(stdout, "kept %s (existing file)\n", rel)
				outcomes = append(outcomes, Outcome{rel, "kept existing file"})
				continue
			}
			label = "replaced existing file"
			if file.Path == "AGENTS.md" {
				if old, e := child.ReadFile(file.Path); e == nil && !canon.IsChildAgentFile(old) {
					replacedRules = true
					fmt.Fprintf(stderr, "warning: replaced the existing %s with the child pointer; move its rules into this parent's AGENTS.md ## Project Rules under ### %s, recovering the old content from Git\n", rel, path.Base(entry))
				}
			}
		}
		perm := os.FileMode(0o644)
		if path.Ext(file.Path) == ".sh" {
			perm = 0o755
		}
		if err := child.WriteFile(file.Path, file.Content, perm); err != nil {
			fmt.Fprintf(stderr, "apply: write %s: %v\n", rel, err)
			return 1
		}
		fmt.Fprintf(stdout, "wrote %s (Govna child file)\n", rel)
		outcomes = append(outcomes, Outcome{rel, label})
	}
	if err := parent.WriteFile(repository.ChildRegistryPath, repository.FormatChildren(append(entries, entry)), 0o644); err != nil {
		fmt.Fprintf(stderr, "apply: write %s: %v\n", repository.ChildRegistryPath, err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote %s (child registry)\n", repository.ChildRegistryPath)
	n, err := emission.Next(cwd, nil)
	if err != nil {
		return fail(stderr, err)
	}
	rel := fmt.Sprintf("govna/ac%d-govna-apply-child.md", n)
	if err := parent.WriteFile(rel, []byte(childAdoption(n, entry, stack, programVersion, outcomes, replacedRules, profile)), 0o644); err != nil {
		fmt.Fprintf(stderr, "apply: write %s: %v\n", rel, err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote %s (review AC)\n", rel)
	fmt.Fprintf(stdout, "note: the parent's full ./build.sh builds %s first and fails until %s/build.sh passes; run ./build.sh in %s before the parent's next full build\n", entry, entry, entry)
	return 0
}

func metadataValues(data []byte) map[string]string {
	values := map[string]string{}
	for line := range strings.SplitSeq(string(data), "\n") {
		if key, value, ok := strings.Cut(line, " = "); ok {
			values[key] = strings.TrimSpace(value)
		}
	}
	return values
}

// childAdoption renders the review AC for govna apply --child. replacedRules
// reports that apply replaced a child AGENTS.md that held the child's own rules.
func childAdoption(n int, entry, stack, programVersion string, out []Outcome, replacedRules bool, profile *emission.ParentProfile) string {
	var b strings.Builder
	name := path.Base(entry)
	fmt.Fprintf(&b, "# AC%d Review Child Repository %s\n\n## Summary\n\nGovna executable v%s added its embedded child files (canon v%s) for the %s child repository `%s` and listed it in `%s`. The list below records whether each file was written, replaced, or kept. The parent's full `./build.sh` builds `%s` first and fails until the child's own `./build.sh` passes.\n\n## In Scope\n\nFiles Govna processed:\n\n", n, entry, programVersion, canon.Version, stack, entry, repository.ChildRegistryPath, entry)
	for _, o := range out {
		fmt.Fprintf(&b, "- `%s` (%s)\n", o.Path, o.Label)
	}
	fmt.Fprintf(&b, "- `%s` (lists `%s`)\n", repository.ChildRegistryPath, entry)
	if profile != nil {
		b.WriteString("\nFiles this AC updates in the parent:\n\n")
		for _, path := range profile.Paths {
			fmt.Fprintf(&b, "- `%s` (update: child rules)\n", path)
		}
		b.WriteString("\n")
		b.WriteString(strings.TrimRight(profile.Instructions, "\n"))
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "\n### Follow-up\n\n- Run `./build.sh` in `%s` before the parent's next full build.\n- Plan follow-up child work as a second AC in the same release batch as this AC.\n", entry)
	if replacedRules {
		fmt.Fprintf(&b, "- Move the replaced child `AGENTS.md` rules into this parent's `AGENTS.md` `## Project Rules` under `### %s`.\n", name)
	}
	b.WriteString("\n## Out Of Scope\n\n- Files not listed above.\n\n## Migration findings\n\n- None.\n\n## Acceptance Tests\n\n")
	fmt.Fprintf(&b, "**AT1** [Automated] [Pre-release gate] — Verify every written child file matches `govna render --child` for the %s stack.\n\n", stack)
	fmt.Fprintf(&b, "**AT2** [Automated] [Pre-release gate] — Verify `./build.sh` runs the build of `%s` before its own steps.\n\n", entry)
	if replacedRules {
		fmt.Fprintf(&b, "**AT3** [Manual] [Pre-release gate] — Verify each rule from the replaced `%s/AGENTS.md` is in this parent's `## Project Rules` under `### %s` or was dropped on purpose.\n\n", entry, name)
	}
	if profile != nil {
		first := 3
		if replacedRules {
			first = 4
		}
		b.WriteString(profile.Tests(first))
	}
	b.WriteString("## Status\n\n`PENDING` — apply emission; awaiting explicit Director Audit.\n")
	return b.String()
}

// merge joins the rendered canon zone above the registered boundary of path with the
// existing file's boundary line and every byte after it, in either line-ending style.
func merge(old, fresh []byte, path string) ([]byte, bool) {
	head, ok := canon.ComparisonRegion(path, fresh)
	if !ok {
		return nil, false
	}
	tail, ok := canon.ProtectedRegion(path, old)
	if !ok {
		return nil, false
	}
	return append(append([]byte{}, head...), tail...), true
}
func adoption(n int, name, flavor, programVersion string, out []Outcome, agentFile repository.AgentFileState) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# AC%d Review Files Added by Govna\n\nGovna executable v%s added its embedded governance files (canon v%s) for the %s repository %s.\n\n## Summary\n\nGovna executable v%s added its embedded governance files (canon v%s). The list below records whether each file was written, merged, or preserved.\n\n## In Scope\n\nFiles Govna processed:\n\n", n, programVersion, canon.Version, flavor, name, programVersion, canon.Version)
	for _, o := range out {
		fmt.Fprintf(&b, "- `%s` (%s)\n", o.Path, o.Label)
	}
	switch agentFile {
	case repository.AgentFileRetiredLink:
		b.WriteString("- `CLAUDE.md` (retired Govna link removed)\n")
	case repository.AgentFileOwned:
		b.WriteString("- `CLAUDE.md` (existing file kept — Claude Code reads it instead of AGENTS.md; see the apply hint)\n")
	}
	b.WriteString("\n## Out Of Scope\n\n- Files not listed above.\n\n## Migration findings\n\n- None.\n\n## Acceptance Tests\n\n")
	at := 1
	fmt.Fprintf(&b, "**AT%d** [Automated] [Pre-release gate] — Verify AGENTS.md and govna/roles.md match their hashes in govna/canon-baseline.txt.\n\n", at)
	if holdsExistingContent(out) {
		at++
		fmt.Fprintf(&b, "**AT%d** [Manual] [Pre-release gate] — Verify each repository-owned section still holds this repository's own rules.\n\n", at)
	}
	switch agentFile {
	case repository.AgentFileRetiredLink:
		fmt.Fprintf(&b, "**AT%d** [Automated] [Pre-release gate] — Verify CLAUDE.md no longer exists.\n\n", at+1)
	case repository.AgentFileOwned:
		fmt.Fprintf(&b, "**AT%d** [Manual] [Pre-release gate] — Verify CLAUDE.md is deleted or deliberately kept.\n\n", at+1)
	}
	b.WriteString("## Status\n\n`PENDING` — apply emission; awaiting explicit Director Audit.\n")
	return b.String()
}

// holdsExistingContent reports whether apply kept, merged, or replaced existing
// content in a file that carries a repository-owned section.
func holdsExistingContent(out []Outcome) bool {
	for _, o := range out {
		if _, mixed := canon.Boundary(o.Path); mixed && o.Label != labelWritten {
			return true
		}
	}
	return false
}
func exists(p string) bool                               { _, e := os.Lstat(p); return e == nil }
func present(access *repository.Access, rel string) bool { _, e := access.Lstat(rel); return e == nil }
func fail(w io.Writer, e error) int                      { fmt.Fprintf(w, "apply: %v\n", e); return 1 }
