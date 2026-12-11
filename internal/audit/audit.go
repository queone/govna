package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/queone/govna/internal/canon"
	"github.com/queone/govna/internal/emission"
	"github.com/queone/govna/internal/repository"
	"github.com/queone/govna/internal/usererr"
)

const baselinePath = "govna/canon-baseline.txt"
const preservePath = "govna/preserve.txt"
const repoCheckPath = "govna/repo-check.txt"

type Config struct {
	Flavor, Stack, RepoName string
	JSON                    bool
	Check                   bool
	// Utilities selects the utility profile before the first utility exists.
	Utilities  bool
	DiffLines  int
	invocation string
}

type FileResult struct {
	Path                    string   `json:"relpath"`
	Classification          string   `json:"classification"`
	EffectiveClassification string   `json:"effective_classification,omitempty"`
	Diff                    string   `json:"diff,omitempty"`
	PriorCommits            []string `json:"commits,omitempty"`
	PreserveEntries         []string `json:"preserve_entries,omitempty"`
	LegacyPreserveMarkers   []string `json:"legacy_preserve_markers,omitempty"`
	CanonReference          string   `json:"canon_ref,omitempty"`
	CompareCommand          string   `json:"compare_command,omitempty"`
	Boundary                string   `json:"boundary,omitempty"`
	IdeaSpacing             bool     `json:"ie_spacing,omitempty"`
	// PlanLayout marks a plan.md that fails the build scripts' plan.md check,
	// which the adoption AC brings to the canon layout.
	PlanLayout      bool `json:"plan_layout,omitempty"`
	protectedHash   string
	forceSync       bool
	legacyOnly      bool
	canonPresent    bool
	targetHash      string
	targetPresent   bool
	targetInspected bool
	childEntry      string
	childPath       string
}

type Header struct {
	Invocation   string `json:"invocation"`
	CanonSHA     string `json:"canon_sha"`
	Target       string `json:"target"`
	Flavor       string `json:"flavor"`
	FlavorSource string `json:"flavor_source"`
	RepoName     string `json:"repo_name"`
	CanonVersion string `json:"canon_version"`
	CodeStack    string `json:"code_stack"`
}

type Emitted struct {
	ACStub string `json:"ac_stub"`
	// Replaced lists the superseded adoption ACs that audit deleted after writing ACStub.
	Replaced []string `json:"replaced,omitempty"`
}
type Report struct {
	Header      Header       `json:"header"`
	Files       []FileResult `json:"files"`
	Emitted     *Emitted     `json:"emitted"`
	VersionOnly bool         `json:"version_only"`
	// IdentifierFindings lists bare identifiers only when audit writes an adoption AC.
	IdentifierFindings []IdentifierFinding `json:"identifier_findings,omitempty"`
	// RetiredReferences lists references to a retired canon document only when audit writes an adoption AC.
	RetiredReferences []ReferenceFinding `json:"retired_references,omitempty"`
	// retiredPaths lists each path that the recorded baseline holds and the
	// selected current canon no longer does.
	retiredPaths  []string
	selectedStack string
	repoCheck     string
	// withChildren reports that the repository declares a child, so every
	// render that this report names needs --with-children.
	withChildren bool
	// forcedUtilities reports that --with-utilities selected the utility
	// profile for a repository that has no utility yet.
	forcedUtilities bool
}

type validationOutcomeKind uint8

const (
	validationUnresolved validationOutcomeKind = iota
	validationConfigured
	validationInferred
	validationNotApplicable
)

type validationOutcome struct {
	kind     validationOutcomeKind
	evidence string
	reason   string
}

type baseline struct {
	Version version
	Entries map[string]baselineEntry
}
type baselineEntry struct{ Scope, Hash string }
type version struct{ Major, Minor, Patch uint64 }
type coherenceRule struct {
	Reference string
	Targets   []string
}

type contentCoherenceRule struct {
	Reference string
	Required  []string
	Forbidden []string
}

var coherenceRules = []coherenceRule{{
	Reference: "govna/roles.md",
	Targets:   []string{"govna/build-release.md", "govna/release.md"},
}}

var sharedContentCoherenceRules = []contentCoherenceRule{{
	Reference: "AGENTS.md",
	Required: []string{
		"Ask the Director about the `govna audit` recommendation that `govna version` prints, at the end of the same response, before any final `Awaiting` line.",
		"Report Package with the lines that `./build.sh prep` prints, with `<reason>` replaced by the version reason.",
		"Add a line before `Run below to release:` only for a change after the Package evidence beyond Package's own writes, or for a check that needs the Director.",
		"Add nothing after the release command in a Package report.",
		"Exempt integrated audit adoption, eligible automatic Refine entry, and an eligible bounded completeness correction from a fresh Refine action instruction.",
		"Exempt only an eligible bounded completeness correction and an eligible decision re-entry from a fresh Implement action instruction.",
		"Resume Refine after the Director resolves every blocking finding and decision.",
		"Stop integrated audit adoption before Implement.",
		"Authorize the bounded scratch-review procedure in `govna/audit.md` from the original explicit `govna audit` request.",
		"End scratch-review authority when Audit ends.",
		"Run `./build.sh fit` on one private provisional prefix-plus-summary string for the projected complete pending release batch before another AC enters Implement.",
		"Start another Implement only when the projected complete pending release batch can fit one compliant release message.",
		"Recheck the complete pending release batch and exact release message rigorously before Package runs prep.",
		"Reject an oversized or partial release batch.",
	},
}, {
	Reference: "govna/audit.md",
	Required: []string{
		"Run the ordinary agent-mediated audit without `--json`.",
		"Require the emitted AC marker versions to match the recorded detailed version.",
		"Render the selected canon into that scratch directory once with the resolved executable.",
		"Compare every actionable path through the emitted `### Audit Review` instructions.",
	},
}, {
	// The AGENTS.md Package report rules point to the lines that prep prints.
	Reference: "build.sh",
	Required: []string{
		"_prep_emit_package_report() {",
		"\n  _prep_emit_package_report \"$version\" \"$message\"\n",
	},
}}

var releaseContentCoherenceRule = contentCoherenceRule{
	Forbidden: []string{
		"Present only the release command after prep.",
		"Do not add trailing commentary about wrapper routing or prompts.",
		"Do not add trailing commentary after presenting the command.",
	},
}

var semverRE = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
var shaRE = regexp.MustCompile(`^[0-9a-f]{64}$`)
var nameReferenceRE = regexp.MustCompile(`(?:^|[[:space:]'"])(govna/[A-Za-z0-9._/-]+|AGENTS\.md|CHANGELOG\.md|README\.md|arch\.md|plan\.md)(?:$|[[:space:]'"),.:;])`)

// consumerACRE matches consumer-owned AC documents. plan.md AC-pointers name
// them by design, so a name reference is not evidence that Govna owns them.
var consumerACRE = regexp.MustCompile(`^govna/ac[0-9]+-[^/]+\.md$`)
var adoptionCommitRE = regexp.MustCompile(`(?i)(govna|^govern[a-z]*)`)

// Run executes govna audit for cwd and returns its exit status: 0 for a clean
// result or a written AC, 1 for an audit error, 2 for a usage error, and 3 when
// check mode finds updates or Director choices.
func Run(args []string, stdout, stderr io.Writer, cwd, programVersion string) int {
	cfg, err := parse(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if err := repository.RequireNotSuspended(cwd); err != nil {
		fmt.Fprintf(stderr, "audit: %v\n", err)
		return 1
	}
	report, clean, err := inspect(cfg, cwd)
	if err != nil {
		fmt.Fprintf(stderr, "audit: %v\n", err)
		return 1
	}
	if hints, err := repository.Open(cwd); err == nil {
		hints.WriteAgentHints(stderr)
		hints.Close()
	}
	if !clean && !cfg.Check && !report.VersionOnly {
		path, reused, superseded, err := emission.AuditPath(cwd, "v"+canon.Version, nil)
		if err != nil {
			fmt.Fprintf(stderr, "audit: %v\n", err)
			return 1
		}
		access, err := repository.Open(cwd)
		if err != nil {
			fmt.Fprintf(stderr, "audit: open target %s: %v\n", cwd, err)
			return 1
		}
		defer access.Close()
		if reused {
			old, err := access.ReadFile(path)
			if err != nil || !emission.VerifyAuditBody(old) {
				fmt.Fprintf(stderr, "audit: %s has been edited since last audit emission — to re-run, commit edits and delete the stub to regenerate, or rename the stub off the audit-v%s slug\n", path, canon.Version)
				return 1
			}
		}
		for _, old := range superseded {
			data, err := access.ReadFile(old)
			if err != nil || !emission.VerifyAuditBody(data) {
				fmt.Fprintf(stderr, "audit: %s, an adoption AC for older canon %s, has been edited since its emission — to re-run, commit or move the edits, then delete the file or rename it off the audit slug, and retry\n", old, emission.AuditStubVersion(old))
				return 1
			}
		}
		findings, err := identifierFindings(access, report)
		if err != nil {
			fmt.Fprintf(stderr, "audit: %v\n", err)
			return 1
		}
		report.IdentifierFindings = findings
		references, err := referenceFindings(access, report)
		if err != nil {
			fmt.Fprintf(stderr, "audit: %v\n", err)
			return 1
		}
		report.RetiredReferences = references
		body := emission.AuditBody(programVersion, canon.Version, []byte(buildAC(report, path, validationDisposition(cwd, report))))
		if err := access.WriteFile(path, body, 0o644); err != nil {
			fmt.Fprintf(stderr, "audit: write %s: %v\n", path, err)
			return 1
		}
		for _, old := range superseded {
			if err := access.Remove(old); err != nil {
				fmt.Fprintf(stderr, "audit: wrote %s but could not delete the superseded %s: %v; delete it by hand\n", path, old, err)
				return 1
			}
		}
		report.Emitted = &Emitted{ACStub: path, Replaced: superseded}
	}
	if cfg.JSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(report); err != nil {
			fmt.Fprintf(stderr, "audit: encode JSON report: %v\n", err)
			return 1
		}
	} else if report.VersionOnly {
		fmt.Fprintf(stdout, "Only the canon version changed: canon v%s changes no Govna file in this %s repository (recorded %s). No AC was written.\n", canon.Version, versionOnlyProfile(report), report.Header.CanonVersion)
	} else if clean {
		fmt.Fprintf(stdout, "No Govna updates or Director choices found (%s). No AC was written.\n", plainTally(report.Files))
	} else if cfg.Check {
		fmt.Fprintf(stdout, "Govna updates or Director choices found (%s). Run govna audit without --check to write the review AC.\n", plainTally(report.Files))
	} else {
		fmt.Fprintf(stdout, "Wrote %s for review (%s).\n", report.Emitted.ACStub, plainTally(report.Files))
		for _, old := range report.Emitted.Replaced {
			fmt.Fprintf(stdout, "Replaced %s, which targeted canon %s.\n", old, emission.AuditStubVersion(old))
		}
	}
	if cfg.Check && !clean && !report.VersionOnly {
		return 3
	}
	return 0
}

// versionOnlyProfile names the repository's profile in the version-only line:
// its CODE stack, or DOC.
func versionOnlyProfile(report Report) string {
	if report.Header.Flavor == "doc" {
		return "DOC"
	}
	if report.selectedStack != "" {
		return report.selectedStack
	}
	return "CODE"
}

// versionOnly reports whether the only actionable results are the two version
// stamps: both record the same older canon version, govna/metadata.txt differs
// only in canon_version, and the recorded baseline differs from the rendered one
// only in its version line and the govna/metadata.txt hash.
func versionOnly(files []FileResult, recordedVersion string, recorded, rendered []byte, recordedPresent bool) bool {
	if !recordedPresent || recordedVersion == "v"+canon.Version {
		return false
	}
	if lines := strings.SplitN(string(recorded), "\n", 3); len(lines) < 2 || lines[1] != "canon_version = "+recordedVersion {
		return false
	}
	stamps := 0
	for _, file := range files {
		if file.IdeaSpacing || file.PlanLayout {
			return false
		}
		if !actionable(file.Classification) && !file.forceSync {
			continue
		}
		if file.forceSync || file.Classification != "clear-sync" || file.childEntry != "" || (file.Path != "govna/metadata.txt" && file.Path != baselinePath) {
			return false
		}
		stamps++
	}
	if stamps == 0 {
		return false
	}
	return baselineWithoutStamps(recorded) == baselineWithoutStamps(rendered)
}

// baselineWithoutStamps drops a baseline's canon_version line and its
// govna/metadata.txt entry, the two parts that change with every canon version.
func baselineWithoutStamps(data []byte) string {
	var kept []string
	for i, line := range strings.Split(string(data), "\n") {
		if i == 1 || strings.HasPrefix(line, "govna/metadata.txt\t") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

func parse(args []string) (Config, error) {
	c := Config{DiffLines: 200, invocation: strings.Join(append([]string{"govna", "audit"}, args...), " ")}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-f", "--flavor":
			i++
			if i >= len(args) {
				return c, fmt.Errorf("audit: -f, --flavor <code|doc> requires a value")
			}
			c.Flavor = args[i]
		case "-s", "--stack":
			i++
			if i >= len(args) {
				return c, fmt.Errorf("audit: -s, --stack <name> requires a value")
			}
			c.Stack = strings.TrimSpace(args[i])
			if c.Stack == "" {
				return c, fmt.Errorf("audit: -s, --stack <name> requires a non-empty value")
			}
		case "-j", "--json":
			c.JSON = true
		case "-c", "--check":
			c.Check = true
		case "-u", "--with-utilities":
			c.Utilities = true
		case "-l", "--diff-lines":
			i++
			if i >= len(args) {
				return c, fmt.Errorf("audit: -l, --diff-lines <N> requires a value")
			}
			n, err := strconv.Atoi(args[i])
			if err != nil || n <= 0 {
				return c, fmt.Errorf("audit: --diff-lines must be a positive integer, got %q", args[i])
			}
			c.DiffLines = n
		case "-n", "--repo-name":
			i++
			if i >= len(args) {
				return c, fmt.Errorf("audit: -n, --repo-name <name> requires a value")
			}
			c.RepoName = args[i]
		default:
			return c, fmt.Errorf("audit: no positional arguments accepted; run from the target repo root (got: [%s])", args[i])
		}
	}
	if c.Flavor != "" && c.Flavor != "code" && c.Flavor != "doc" {
		return c, fmt.Errorf("audit: --flavor must be code or doc, got %q", c.Flavor)
	}
	return c, nil
}

func inspect(cfg Config, root string) (Report, bool, error) {
	var report Report
	if repository.IsSource(root) {
		if cfg.Check {
			return report, false, fmt.Errorf("check mode cannot run inside the Govna source checkout at %s; run this command from the target repository", root)
		}
		return report, false, fmt.Errorf("an audit AC cannot be created inside the Govna source checkout at %s; run this command from the target repository", root)
	}
	if err := repository.RequireAdopted(root); err != nil {
		return report, false, err
	}
	if err := repository.RequireGitWorktree(root); err != nil {
		return report, false, err
	}
	access, err := repository.Open(root)
	if err != nil {
		return report, false, fmt.Errorf("open target %s: %w", root, err)
	}
	defer access.Close()
	metadata, metadataPresent, err := readMetadata(access)
	if err != nil {
		return report, false, err
	}
	if err := repository.CheckRetiredStack(root, cfg.Stack); err != nil {
		return report, false, err
	}
	flavorSource := "explicit"
	flavor, err := repository.Flavor(root, cfg.Flavor)
	if err != nil {
		return report, false, err
	}
	if cfg.Flavor == "" {
		if metadataPresent {
			flavorSource = "metadata"
		} else {
			flavorSource = "manifest"
		}
	}
	stack := cfg.Stack
	if flavor == canon.Code {
		if stack == "" {
			stack = metadata["code_stack"]
		}
		if stack == "" {
			stack = repository.Stack(root)
		}
		canonical, ok := canon.CanonicalStack(stack)
		if !ok {
			return report, false, canon.StackError(stack)
		}
		stack = canonical
	} else if stack != "" {
		return report, false, fmt.Errorf("CODE-only option used with DOC canon")
	}
	report.selectedStack = stack
	module := ""
	if stack == "Go" {
		module = repository.ModulePath(root)
	}
	name := repository.Name(root, module, cfg.RepoName)
	children, childrenPresent, err := access.ReadChildren()
	if err != nil {
		return report, false, err
	}
	if childrenPresent && flavor == canon.Doc {
		return report, false, usererr.Errorf("%s is present in a DOC repository, and DOC repositories have no child repositories; delete %s and re-run audit", repository.ChildRegistryPath, repository.ChildRegistryPath)
	}
	report.withChildren = len(children) > 0
	if cfg.Utilities && !canon.CanHaveUtilities(stack) {
		return report, false, usererr.Errorf("--with-utilities applies only to a Go, Rust, or Swift repository, because no other repository has an installable utility; remove --with-utilities")
	}
	detected := repository.HasUtility(root, stack)
	report.forcedUtilities = cfg.Utilities && !detected
	files, err := canon.Render(canon.Config{Flavor: flavor, RepoName: name, Stack: stack, ModulePath: module, Children: report.withChildren, Utilities: detected || cfg.Utilities})
	if err != nil {
		return report, false, err
	}
	canonMap := map[string][]byte{}
	for _, file := range files {
		canonMap[file.Path] = file.Content
	}
	if err := checkCoherence(canonMap); err != nil {
		return report, false, err
	}
	preserve, err := parsePreserve(access.ReadOptional(preservePath))
	if err != nil {
		return report, false, err
	}
	if err := checkChildPreserve(preserve, children); err != nil {
		return report, false, err
	}
	repoCheck, err := parseRepoCheck(access.ReadOptional(repoCheckPath))
	if err != nil {
		return report, false, err
	}
	report.repoCheck = repoCheck
	baseBytes, basePresent, err := access.ReadOptional(baselinePath)
	if err != nil {
		return report, false, inspectError(baselinePath, err)
	}
	var prior *baseline
	if basePresent {
		p, err := parseBaseline(baseBytes, flavor)
		if err != nil {
			return report, false, err
		}
		prior = &p
	}
	report.Header = Header{Invocation: cfg.invocation, CanonSHA: "v" + canon.Version, Target: root, Flavor: strings.ToLower(string(flavor)), FlavorSource: flavorSource, RepoName: name, CanonVersion: metadata["canon_version"], CodeStack: metadata["code_stack"]}
	legacy, err := legacyMarkers(access)
	if err != nil {
		return report, false, err
	}
	paths := make([]string, 0, len(canonMap))
	for path := range canonMap {
		if path != baselinePath {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	for _, path := range paths {
		fr, err := classify(access, path, canonMap[path], prior, preserve, cfg.DiffLines)
		if err != nil {
			return report, false, err
		}
		if path == "govna/metadata.txt" {
			if !metadataPresent {
				fr.Classification = "migration-required"
				fr.CanonReference = "metadata absent"
			} else if metadata["canon_version"] != "v"+canon.Version {
				target, _ := access.ReadFile(path)
				replaced := strings.Replace(string(target), "canon_version = "+metadata["canon_version"], "canon_version = v"+canon.Version, 1)
				if replaced == string(canonMap[path]) {
					fr.Classification = "clear-sync"
					fr.PreserveEntries = nil
				} else {
					fr.Classification = "ambiguity"
				}
			}
		}
		if path == "plan.md" && fr.Classification == "expected-divergence" {
			plan, err := access.ReadFile(path)
			if err != nil {
				return report, false, inspectError(path, err)
			}
			_, fr.IdeaSpacing = canon.SpaceIdeas(plan)
			fr.PlanLayout = len(canon.PlanProblems(flavor, plan)) > 0
			// Conforming the layout also spaces the IE items, so one step owns both.
			fr.IdeaSpacing = fr.IdeaSpacing && !fr.PlanLayout
		}
		formatNeedsSync := (path == "AGENTS.md" || path == "govna/ac-template.md") && fr.Classification != "match" && fr.Classification != "expected-divergence"
		if markers := legacy[path]; len(markers) > 0 {
			fr.LegacyPreserveMarkers = markers
			fr.legacyOnly = !actionable(fr.Classification) && !formatNeedsSync
			fr.Classification = "ambiguity"
			if fr.legacyOnly {
				if err := captureTargetState(access, path, &fr); err != nil {
					return report, false, err
				}
			}
			delete(legacy, path)
		}
		if formatNeedsSync {
			fr.PreserveEntries = nil
			fr.forceSync = true
			fr.EffectiveClassification = "force-sync"
		}
		if fr.legacyOnly {
			fr.CompareCommand = "review exact legacy preserve phrase for " + path
		} else {
			fr.CompareCommand = comparisonDescription(fr, path)
		}
		report.Files = append(report.Files, fr)
	}
	if !basePresent {
		report.Files = append(report.Files, FileResult{Path: baselinePath, Classification: "migration-required", CanonReference: "generated baseline manifest", CompareCommand: "compare generated baseline with target govna/canon-baseline.txt", canonPresent: true, targetInspected: true})
	} else if !bytes.Equal(baseBytes, canonMap[baselinePath]) {
		report.Files = append(report.Files, FileResult{Path: baselinePath, Classification: "clear-sync", CanonReference: "generated baseline manifest", CompareCommand: "compare generated baseline with target govna/canon-baseline.txt", canonPresent: true, targetPresent: true, targetInspected: true})
	}
	extra, err := targetOnly(access, canonMap, prior, flavor, name)
	if err != nil {
		return report, false, err
	}
	if prior != nil {
		for path := range prior.Entries {
			if _, current := canonMap[path]; !current {
				report.retiredPaths = append(report.retiredPaths, path)
			}
		}
		sort.Strings(report.retiredPaths)
	}
	for path, evidence := range extra {
		classification := "target-has-no-canon"
		if preserve[path] {
			classification = "preserve"
		}
		fr := FileResult{Path: path, Classification: classification, CanonReference: evidence, CompareCommand: "review " + path + " because it is not in the selected embedded Govna files", targetPresent: true, targetInspected: true}
		if preserve[path] {
			fr.PreserveEntries = []string{path}
		}
		data, err := access.ReadFile(path)
		if err != nil {
			return report, false, inspectError(path, err)
		}
		fr.Diff = diffText(nil, data, path, cfg.DiffLines)
		if fr.Classification == "target-has-no-canon" && len(legacy[path]) == 0 && unmodifiedRetired(prior, path, data) {
			// The repository never edited this retired document, so no local
			// text is lost and the AC deletes it without a Director choice.
			fr.Classification = "retired-file"
			fr.Diff = ""
			fr.CompareCommand = "confirm " + path + " still matches its saved baseline hash"
		}
		if markers := legacy[path]; len(markers) > 0 {
			fr.LegacyPreserveMarkers = markers
			if preserve[path] {
				fr.Classification = "ambiguity"
				fr.legacyOnly = true
				if err := captureTargetState(access, path, &fr); err != nil {
					return report, false, err
				}
			} else {
				fr.Classification = "target-has-no-canon"
			}
			delete(legacy, path)
		}
		report.Files = append(report.Files, fr)
	}
	for path, markers := range legacy {
		fr := FileResult{Path: path, Classification: "ambiguity", LegacyPreserveMarkers: markers, legacyOnly: true, targetInspected: true}
		if preserve[path] {
			fr.PreserveEntries = []string{path}
		}
		data, present, err := access.ReadOptional(path)
		if err != nil {
			return report, false, inspectError(path, err)
		}
		fr.targetPresent = present
		if present {
			hash := sha256.Sum256(data)
			fr.targetHash = fmt.Sprintf("%x", hash)
		}
		report.Files = append(report.Files, fr)
	}
	childFiles, err := childResults(access.Dir(), children, stack, preserve, cfg.DiffLines)
	if err != nil {
		return report, false, err
	}
	report.Files = append(report.Files, childFiles...)
	agentFile, err := access.AgentFile()
	if err != nil {
		return report, false, inspectError(repository.AgentFilePath, err)
	}
	if agentFile == repository.AgentFileRetiredLink {
		report.Files = append(report.Files, FileResult{Path: repository.AgentFilePath, Classification: "retired-link", CanonReference: "retired Govna link to AGENTS.md", CompareCommand: "confirm " + repository.AgentFilePath + " is a symbolic link to AGENTS.md", targetPresent: true, targetInspected: true})
	}
	sort.Slice(report.Files, func(i, j int) bool { return report.Files[i].Path < report.Files[j].Path })
	clean := true
	for _, file := range report.Files {
		if actionable(file.Classification) || file.forceSync || file.IdeaSpacing || file.PlanLayout {
			clean = false
		}
	}
	report.VersionOnly = !clean && versionOnly(report.Files, metadata["canon_version"], baseBytes, canonMap[baselinePath], basePresent)
	return report, clean, nil
}

// unmodifiedRetired reports whether data is a whole file that the recorded
// baseline installed and that the repository left unchanged.
func unmodifiedRetired(prior *baseline, path string, data []byte) bool {
	if prior == nil {
		return false
	}
	entry, ok := prior.Entries[path]
	if !ok || entry.Scope != "full" {
		return false
	}
	hash := sha256.Sum256(data)
	return fmt.Sprintf("%x", hash) == entry.Hash
}

func readMetadata(access *repository.Access) (map[string]string, bool, error) {
	data, present, err := access.ReadOptional("govna/metadata.txt")
	if err != nil {
		return nil, false, inspectError("govna/metadata.txt", err)
	}
	if !present {
		return map[string]string{}, false, nil
	}
	if len(data) == 0 || data[len(data)-1] != '\n' {
		return nil, true, fmt.Errorf("invalid govna/metadata.txt: require a final newline")
	}
	values := map[string]string{}
	for line := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
		key, value, ok := strings.Cut(line, " = ")
		if !ok || key == "" || value == "" {
			return nil, true, fmt.Errorf("invalid govna/metadata.txt: each line must use `key = value`")
		}
		if _, found := values[key]; found {
			return nil, true, fmt.Errorf("invalid govna/metadata.txt: duplicate key %s", key)
		}
		values[key] = value
	}
	if values["repo_type"] != "CODE" && values["repo_type"] != "DOC" {
		return nil, true, fmt.Errorf("invalid govna/metadata.txt: repo_type must be CODE or DOC")
	}
	if values["canon_version"] == "" {
		return nil, true, fmt.Errorf("invalid govna/metadata.txt: missing canon_version")
	}
	if values["repo_type"] == "CODE" && values["code_stack"] == "" {
		return nil, true, fmt.Errorf("invalid govna/metadata.txt: missing code_stack")
	}
	if raw := values["canon_version"]; raw != "" {
		v, err := parseVersion(raw)
		if err != nil {
			return nil, true, fmt.Errorf("invalid target canon_version %q", raw)
		}
		embedded, _ := parseVersion("v" + canon.Version)
		if less(embedded, v) {
			return nil, true, fmt.Errorf("target canon_version %s is newer than embedded canon v%s; upgrade govna before auditing", raw, canon.Version)
		}
	}
	return values, true, nil
}

func parseVersion(raw string) (version, error) {
	m := semverRE.FindStringSubmatch(raw)
	if m == nil {
		return version{}, fmt.Errorf("strict vMAJOR.MINOR.PATCH required")
	}
	a, _ := strconv.ParseUint(m[1], 10, 64)
	b, _ := strconv.ParseUint(m[2], 10, 64)
	c, _ := strconv.ParseUint(m[3], 10, 64)
	return version{a, b, c}, nil
}
func less(a, b version) bool {
	if a.Major != b.Major {
		return a.Major < b.Major
	}
	if a.Minor != b.Minor {
		return a.Minor < b.Minor
	}
	return a.Patch < b.Patch
}

func checkCoherence(files map[string][]byte) error {
	releasePath := ""
	for _, rule := range coherenceRules {
		content, ok := files[rule.Reference]
		if !ok {
			return usererr.Errorf("embedded Govna files disagree with each other: %s is missing; report this to the Govna maintainer", rule.Reference)
		}
		present := ""
		for _, target := range rule.Targets {
			_, exists := files[target]
			referenced := bytes.Contains(content, []byte(target))
			if exists {
				if present != "" {
					return usererr.Errorf("embedded Govna files disagree with each other: %s has more than one release document; report this to the Govna maintainer", rule.Reference)
				}
				present = target
				if !referenced {
					return usererr.Errorf("embedded Govna files disagree with each other: %s must reference %s; report this to the Govna maintainer", rule.Reference, target)
				}
			} else if referenced {
				return usererr.Errorf("embedded Govna files disagree with each other: %s references missing %s; report this to the Govna maintainer", rule.Reference, target)
			}
		}
		if present == "" {
			return usererr.Errorf("embedded Govna files disagree with each other: %s has no release document; report this to the Govna maintainer", rule.Reference)
		}
		releasePath = present
	}
	for _, rule := range sharedContentCoherenceRules {
		if err := checkContentCoherence(files, rule); err != nil {
			return err
		}
	}
	if releasePath != "" {
		rule := releaseContentCoherenceRule
		rule.Reference = releasePath
		if err := checkContentCoherence(files, rule); err != nil {
			return err
		}
	}
	return nil
}

func checkContentCoherence(files map[string][]byte, rule contentCoherenceRule) error {
	content, ok := files[rule.Reference]
	if !ok {
		return usererr.Errorf("embedded Govna files disagree with each other: %s is missing; report this to the Govna maintainer", rule.Reference)
	}
	for _, required := range rule.Required {
		if count := bytes.Count(content, []byte(required)); count != 1 {
			return usererr.Errorf("embedded Govna files disagree with each other: %s must contain exactly one %q instruction; report this to the Govna maintainer", rule.Reference, required)
		}
	}
	for _, forbidden := range rule.Forbidden {
		if bytes.Contains(content, []byte(forbidden)) {
			return usererr.Errorf("embedded Govna files disagree with each other: %s retains conflicting instruction %q; report this to the Govna maintainer", rule.Reference, forbidden)
		}
	}
	return nil
}

func parseBaseline(data []byte, flavor canon.Flavor) (baseline, error) {
	bad := func(s string) (baseline, error) { return baseline{}, fmt.Errorf("invalid %s: %s", baselinePath, s) }
	if len(data) == 0 || data[len(data)-1] != '\n' {
		return bad("require a final newline")
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) < 2 || lines[0] != "govna-canon-baseline-v1" {
		return bad("first line must be govna-canon-baseline-v1")
	}
	raw, ok := strings.CutPrefix(lines[1], "canon_version = ")
	if !ok {
		return bad("second line must be canon_version = vMAJOR.MINOR.PATCH")
	}
	v, err := parseVersion(raw)
	if err != nil {
		return bad(err.Error())
	}
	embedded, _ := parseVersion("v" + canon.Version)
	if less(embedded, v) {
		return bad("baseline version is newer than embedded canon")
	}
	b := baseline{Version: v, Entries: map[string]baselineEntry{}}
	previous := ""
	for _, line := range lines[2:] {
		fields := strings.Split(line, "\t")
		if len(fields) != 3 || fields[0] == "" || fields[1] == "" || !shaRE.MatchString(fields[2]) {
			return bad("each entry must be <path><TAB><scope><TAB><sha256>")
		}
		p, scope := fields[0], fields[1]
		if p <= previous {
			return bad("paths must be unique and byte-sorted")
		}
		previous = p
		if p == baselinePath || p == preservePath {
			return bad("manifest contains excluded control path")
		}
		if err := repository.ValidatePath(p); err != nil {
			return bad(fmt.Sprintf("entry %q %v; correct the entry to a normalized repository-relative path before retrying", p, err))
		}
		boundary, mixed := canon.Boundary(p)
		valid := !mixed && scope == "full" || mixed && scope == "before:"+boundary || flavor == canon.Code && p == "govna/build-release.md" && scope == "full" && less(v, version{0, 11, 0})
		if !valid {
			return bad("invalid scope for " + p)
		}
		b.Entries[p] = baselineEntry{scope, fields[2]}
	}
	return b, nil
}

// ParsePreserve validates and returns the optional durable preserve registry.
func ParsePreserve(root string) (map[string]bool, error) {
	return parsePreserve(readOptional(filepath.Join(root, filepath.FromSlash(preservePath))))
}

func parsePreserve(data []byte, present bool, err error) (map[string]bool, error) {
	if err != nil {
		return nil, inspectError(preservePath, err)
	}
	if !present {
		return map[string]bool{}, nil
	}
	bad := func(s string) (map[string]bool, error) { return nil, fmt.Errorf("invalid %s: %s", preservePath, s) }
	if len(data) == 0 || data[len(data)-1] != '\n' {
		return bad("require a final newline")
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if lines[0] != "govna-preserve-v1" {
		return bad("first line must be govna-preserve-v1")
	}
	out := map[string]bool{}
	previous := ""
	for _, p := range lines[1:] {
		if p == "" || p <= previous || p == preservePath || strings.ContainsAny(p, "\\\t") || filepath.IsAbs(p) || strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") {
			return bad("entries must be nonempty, normalized, unique, and byte-sorted")
		}
		if strings.HasPrefix(p, "../") {
			dir, file := path.Split(p)
			dir = strings.TrimSuffix(dir, "/")
			if repository.ValidateChildEntry(dir) != nil || file == "" || file == "." || file == ".." {
				return bad("entries contain invalid path components")
			}
			if file != ".gitignore" {
				return bad(p + " cannot be preserved because a child's pointer and build tooling always update; preserve only " + dir + "/.gitignore or remove the entry")
			}
			previous = p
			out[p] = true
			continue
		}
		for part := range strings.SplitSeq(p, "/") {
			if part == "." || part == ".." || part == "" {
				return bad("entries contain invalid path components")
			}
		}
		previous = p
		out[p] = true
	}
	return out, nil
}

// ParseRepoCheck validates and returns the optional configured repository check.
func ParseRepoCheck(root string) (string, error) {
	return parseRepoCheck(readOptional(filepath.Join(root, filepath.FromSlash(repoCheckPath))))
}

func parseRepoCheck(data []byte, present bool, err error) (string, error) {
	if err != nil {
		return "", inspectError(repoCheckPath, err)
	}
	if !present {
		return "", nil
	}
	bad := func(s string) (string, error) {
		return "", fmt.Errorf("invalid %s: %s; set the first line to govna-repo-check-v1 and the second line to one command, or delete the file to restore the unresolved repository-check question", repoCheckPath, s)
	}
	if len(data) == 0 || data[len(data)-1] != '\n' {
		return bad("require a final newline")
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if lines[0] != "govna-repo-check-v1" {
		return bad("first line must be govna-repo-check-v1")
	}
	if len(lines) != 2 {
		return bad("require exactly one command line after the header")
	}
	command := strings.TrimSpace(lines[1])
	if command == "" {
		return bad("require one non-empty command")
	}
	if strings.Contains(command, "`") {
		return bad("command cannot contain a backtick")
	}
	return command, nil
}

func classify(access *repository.Access, path string, want []byte, base *baseline, preserve map[string]bool, limit int) (FileResult, error) {
	fr := FileResult{Path: path, CanonReference: "govna @ v" + canon.Version + ": " + path, canonPresent: true, targetInspected: true}
	if preserve[path] {
		fr.PreserveEntries = []string{path}
	}
	got, present, err := access.ReadOptional(path)
	if err != nil {
		return fr, inspectError(path, err)
	}
	fr.targetPresent = present
	if !present {
		if preserve[path] {
			fr.Classification = "match"
		} else {
			fr.Classification = "missing-in-target"
			fr.Diff = diffText(want, nil, path, limit)
		}
		return fr, nil
	}
	if bytes.Equal(got, want) {
		fr.Classification = "match"
		return fr, nil
	}
	if boundary, mixed := canon.Boundary(path); mixed {
		wr, wok := canon.ComparisonRegion(path, want)
		gr, gok := canon.ComparisonRegion(path, got)
		if wok && gok {
			fr.Boundary = boundary
			protected, _ := canon.ProtectedRegion(path, got)
			hash := sha256.Sum256(protected)
			fr.protectedHash = fmt.Sprintf("%x", hash)
			if bytes.Equal(wr, gr) {
				fr.Classification = "match"
				return fr, nil
			}
		}
		if path == "govna/build-release.md" && !gok {
			fr.Classification = "ambiguity"
			fr.Diff = diffText(want, got, path, limit)
			return fr, nil
		}
	}
	if path == "plan.md" || path == "arch.md" {
		fr.Classification = "expected-divergence"
		return fr, nil
	}
	fr.Diff = diffText(want, got, path, limit)
	if preserve[path] {
		fr.Classification = "preserve"
		return fr, nil
	}
	if base != nil {
		if entry, ok := base.Entries[path]; ok {
			region, valid := canon.ComparisonRegion(path, got)
			if valid {
				hash := sha256.Sum256(region)
				if fmt.Sprintf("%x", hash) == entry.Hash {
					fr.Classification = "clear-sync"
					return fr, nil
				}
			}
		}
		fr.Classification = "ambiguity"
		return fr, nil
	}
	fr.PriorCommits = gitLog(access.Dir(), path)
	if len(fr.PriorCommits) == 0 {
		fr.Classification = "clear-sync"
	} else {
		fr.Classification = "ambiguity"
	}
	return fr, nil
}

// inspectError names the failed inspection and keeps the path's recovery action.
func inspectError(path string, err error) error {
	if _, ok := errors.AsType[*repository.PathError](err); ok {
		return fmt.Errorf("inspect %s: %w", path, err)
	}
	return fmt.Errorf("inspect %s: %w; fix the file's permissions or type and re-run audit", path, err)
}

func gitLog(root, path string) []string {
	out, err := exec.Command("git", "-C", root, "log", "-n5", "--follow", "--pretty=oneline", "--", path).Output()
	if err != nil {
		return nil
	}
	var lines []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		subject := line
		if i := strings.IndexByte(line, ' '); i >= 0 {
			subject = line[i+1:]
		}
		if adoptionCommitRE.MatchString(subject) {
			line += " (adoption)"
		}
		lines = append(lines, line)
	}
	return lines
}

func targetOnly(access *repository.Access, current map[string][]byte, base *baseline, flavor canon.Flavor, name string) (map[string]string, error) {
	out := map[string]string{}
	var failure error
	add := func(path, evidence string) {
		if failure != nil || path == preservePath || path == repoCheckPath || path == repository.ChildRegistryPath {
			return
		}
		if _, ok := current[path]; ok {
			return
		}
		if repository.ValidatePath(path) != nil {
			return
		}
		info, err := access.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return
		}
		if err != nil {
			failure = inspectError(path, err)
			return
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			failure = inspectError(path, &repository.PathError{Path: path, Problem: "is a symbolic link", Recovery: "replace the link with a regular file and retry"})
			return
		}
		if !info.Mode().IsRegular() {
			return
		}
		if _, exists := out[path]; !exists {
			out[path] = evidence
		}
	}
	if base != nil {
		for path := range base.Entries {
			add(path, "present in prior canon baseline")
		}
	}
	if present, err := access.Regular("govna/audit.md"); err != nil {
		return nil, inspectError("govna/audit.md", err)
	} else if present {
		add("govna/drift-scan.md", "retired canon path; replacement present: govna/audit.md")
	} else {
		add("govna/drift-scan.md", "retired canon path; replacement missing: govna/audit.md")
	}
	other := map[string]bool{}
	if flavor == canon.Code {
		files, _ := canon.Render(canon.Config{Flavor: canon.Doc, RepoName: name})
		for _, f := range files {
			other[f.Path] = true
		}
	} else {
		for _, stack := range canon.Stacks() {
			files, _ := canon.Render(canon.Config{Flavor: canon.Code, RepoName: name, Stack: stack, ModulePath: name})
			for _, f := range files {
				other[f.Path] = true
			}
		}
	}
	for path := range other {
		add(path, "present in other flavor canon")
	}
	for path := range current {
		data, present, err := access.ReadOptional(path)
		if err != nil {
			return nil, inspectError(path, err)
		}
		if !present || bytes.Equal(data, current[path]) {
			continue
		}
		for _, m := range nameReferenceRE.FindAllStringSubmatch(string(data), -1) {
			referenced := strings.TrimRight(m[1], ".,:;)]}")
			if consumerACRE.MatchString(referenced) {
				continue
			}
			add(referenced, "name-referenced from divergent governed file")
		}
	}
	if failure != nil {
		return nil, failure
	}
	return out, nil
}

var legacyPhrasePatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?m)preserve ([A-Za-z0-9._/-]+)`),
	regexp.MustCompile(`(?m)do not sync ([A-Za-z0-9._/-]+)`),
	regexp.MustCompile(`(?m)intentional divergence: ([A-Za-z0-9._/-]+)`),
	regexp.MustCompile(`(?m)([A-Za-z0-9._/-]+): keep local`),
}

// legacyMarkers collects exact preserve phrases from the canonical Unreleased table row
// and from a legacy `## Unreleased` section, in that order, without duplicate phrase-and-path pairs.
func legacyMarkers(access *repository.Access) (map[string][]string, error) {
	out := map[string][]string{}
	data, present, err := access.ReadOptional("CHANGELOG.md")
	if err != nil {
		return nil, inspectError("CHANGELOG.md", err)
	}
	if !present {
		return out, nil
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	var sections []string
	if cell, ok := unreleasedSummaryCell(text); ok {
		sections = append(sections, cell)
	}
	if _, after, ok := strings.Cut(text, "## Unreleased"); ok {
		section := after
		if end := strings.Index(section, "\n## "); end >= 0 {
			section = section[:end]
		}
		sections = append(sections, section)
	}
	seen := map[string]bool{}
	for _, section := range sections {
		for _, re := range legacyPhrasePatterns {
			for _, m := range re.FindAllStringSubmatch(section, -1) {
				if repository.ValidatePath(m[1]) != nil {
					continue
				}
				key := m[1] + "\x00" + m[0]
				if seen[key] {
					continue
				}
				seen[key] = true
				out[m[1]] = append(out[m[1]], m[0])
			}
		}
	}
	return out, nil
}

// unreleasedSummaryCell returns the Summary cell of the canonical `| Unreleased | ... |` row,
// treating each `\|` pair as one escaped pipe.
func unreleasedSummaryCell(text string) (string, bool) {
	const prefix = "| Unreleased |"
	for line := range strings.SplitSeq(text, "\n") {
		rest, ok := strings.CutPrefix(line, prefix)
		if !ok {
			continue
		}
		var cell strings.Builder
		for i := 0; i < len(rest); i++ {
			switch {
			case rest[i] == '\\' && i+1 < len(rest) && rest[i+1] == '|':
				cell.WriteByte('|')
				i++
			case rest[i] == '|':
				return cell.String(), true
			default:
				cell.WriteByte(rest[i])
			}
		}
		return cell.String(), true
	}
	return "", false
}

func diffText(want, got []byte, path string, limit int) string {
	a, err := os.CreateTemp("", "govna-canon-*")
	if err != nil {
		return "[diff unavailable]"
	}
	defer os.Remove(a.Name())
	defer a.Close()
	b, err := os.CreateTemp("", "govna-target-*")
	if err != nil {
		return "[diff unavailable]"
	}
	defer os.Remove(b.Name())
	defer b.Close()
	a.Write(want)
	b.Write(got)
	out, _ := exec.Command("diff", "-u", "-L", "canon/"+path, "-L", "target/"+path, a.Name(), b.Name()).CombinedOutput()
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) > limit {
		extra := len(lines) - limit
		lines = lines[:limit]
		lines = append(lines, fmt.Sprintf("[... %d more lines truncated ...]", extra))
	}
	return strings.Join(lines, "\n")
}
func readOptional(path string) ([]byte, bool, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	return data, err == nil, err
}

func captureTargetState(access *repository.Access, path string, file *FileResult) error {
	data, present, err := access.ReadOptional(path)
	if err != nil {
		return inspectError(path, err)
	}
	file.targetPresent = present
	if present {
		hash := sha256.Sum256(data)
		file.targetHash = fmt.Sprintf("%x", hash)
	}
	return nil
}

func comparisonDescription(f FileResult, path string) string {
	switch f.Classification {
	case "match":
		return "matches the embedded Govna file: " + path
	case "missing-in-target":
		return "repository is missing " + path + "; compare it with the embedded Govna file"
	case "target-has-no-canon":
		return "review " + path + " because it is not in the selected embedded Govna files"
	default:
		return "compare the embedded Govna file with the repository file: " + path
	}
}
func actionable(c string) bool {
	return c == "clear-sync" || c == "missing-in-target" || c == "migration-required" || c == "ambiguity" || c == "target-has-no-canon" || c == "retired-link" || c == "retired-file" || c == "manual-fix"
}

type classificationInfo struct{ singular, plural, meaning string }

// classificationOrder fixes the rendering order for plainTally; classificationInfos is the
// single source of truth for plainTally and classificationMeaning, plus the synthetic
// "force-sync" entry used for a file whose Classification is overridden by forceSync.
var classificationOrder = []string{"match", "expected-divergence", "preserve", "ambiguity", "clear-sync", "missing-in-target", "target-has-no-canon", "migration-required", "manual-fix", "retired-link", "retired-file", "force-sync"}

var classificationInfos = map[string]classificationInfo{
	"match":               {"file needs no update", "files need no update", "the file already needs no Govna update"},
	"expected-divergence": {"expected local difference", "expected local differences", "the repository is expected to keep its own version of this file"},
	"preserve":            {"file kept by Director choice", "files kept by Director choice", "the preserve list says to keep the repository's version"},
	"ambiguity":           {"file needs a Director choice", "files need a Director choice", "Govna cannot safely choose between updating and keeping the file"},
	"clear-sync":          {"file is safe to update", "files are safe to update", "the file still matches the previously installed Govna version and is safe to update"},
	"missing-in-target":   {"missing Govna file", "missing Govna files", "a file from current Govna rules is missing from the repository"},
	"target-has-no-canon": {"Govna-linked extra file", "Govna-linked extra files", "the file is absent from the selected current canon but specific repository evidence connects it to Govna"},
	"migration-required":  {"missing required control file", "missing required control files", "a required Govna control file is missing and must be added through the AC"},
	"manual-fix":          {"child file needs a manual fix", "child files need a manual fix", "the child's CHANGELOG.md breaks the canonical table shape, and only a manual edit that keeps every row can restore it"},
	"retired-link":        {"retired Govna link", "retired Govna links", "a Govna link that Claude Code no longer needs and the AC deletes"},
	"retired-file":        {"retired Govna file", "retired Govna files", "a document that left the Govna files, that the repository never edited, and that the AC deletes"},
	"force-sync":          {"file always synced regardless of local edits", "files always synced regardless of local edits", "this file's governed structure always syncs to canon, regardless of local edits or the preserve list"},
}

// tallyKey resolves the classificationInfos key for a file, overriding Classification with the
// synthetic "force-sync" entry whenever forceSync is set so a governance-critical file can never
// render as its underlying (possibly stale) Classification in generated text or the CLI summary.
func tallyKey(f FileResult) string {
	if f.forceSync {
		return "force-sync"
	}
	return f.Classification
}

func plainTally(files []FileResult) string {
	count := map[string]int{}
	for _, file := range files {
		count[tallyKey(file)]++
	}
	var parts []string
	for _, classification := range classificationOrder {
		value := count[classification]
		if value == 0 {
			continue
		}
		info := classificationInfos[classification]
		label := info.plural
		if value == 1 {
			label = info.singular
		}
		parts = append(parts, fmt.Sprintf("%d %s", value, label))
	}
	for _, file := range files {
		if file.IdeaSpacing {
			parts = append(parts, "IE items to space in "+file.Path)
		}
		if file.PlanLayout {
			parts = append(parts, file.Path+" to conform to the canon layout")
		}
	}
	if len(parts) == 0 {
		return "0 files"
	}
	return strings.Join(parts, ", ")
}

func classificationMeaning(classification string) string {
	return classificationInfos[classification].meaning
}

func replacementMissingPath(file FileResult) string {
	const marker = "replacement missing: "
	_, replacement, ok := strings.Cut(file.CanonReference, marker)
	if !ok {
		return ""
	}
	return strings.TrimSpace(replacement)
}

func markerOnly(file FileResult) bool {
	return len(file.LegacyPreserveMarkers) > 0 && file.legacyOnly
}

func quotedList(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, value := range values {
		quoted = append(quoted, "`"+value+"`")
	}
	switch len(quoted) {
	case 0:
		return ""
	case 1:
		return quoted[0]
	case 2:
		return quoted[0] + " and " + quoted[1]
	default:
		return strings.Join(quoted[:len(quoted)-1], ", ") + ", and " + quoted[len(quoted)-1]
	}
}

func writeAT(b *strings.Builder, number *int, format string, args ...any) {
	fmt.Fprintf(b, "**AT%d** [Automated] [Pre-release gate] — ", *number)
	fmt.Fprintf(b, format, args...)
	b.WriteString("\n\n")
	(*number)++
}

func writeLegacyOrderingAT(b *strings.Builder, number *int, path string) {
	writeAT(b, number, "Verify legacy-phrase cleanup for `%s` starts only after every applicable target-state and registry-state AT passes.", path)
}

func writeLegacyPreservationATs(b *strings.Builder, number *int, path, phrases string) {
	writeAT(b, number, "Verify the Unreleased CHANGELOG Summary changes only through exact removal of %s for `%s`.", phrases, path)
	writeAT(b, number, "Verify every CHANGELOG line outside the Unreleased Summary remains byte-identical for `%s`.", path)
}

func writeRouteATs(b *strings.Builder, number *int, file FileResult) {
	path := file.Path
	phrases := quotedList(file.LegacyPreserveMarkers)
	if replacement := replacementMissingPath(file); replacement != "" {
		writeAT(b, number, "Verify `%s` matches its applicable rendered canon region before retired-source routing for `%s`.", replacement, path)
	}
	if markerOnly(file) {
		if file.targetPresent {
			writeAT(b, number, "Verify `%s` remains byte-identical with SHA-256 `%s` for every marker-only choice.", path, file.targetHash)
		} else {
			writeAT(b, number, "Verify `%s` remains absent for every marker-only choice.", path)
		}
		writeAT(b, number, "Verify `%s` occurs exactly once in `govna/preserve.txt` when its marker-only action is convert.", path)
		if len(file.PreserveEntries) > 0 {
			writeAT(b, number, "Verify `%s` remains in `govna/preserve.txt` when its marker-only action is remove.", path)
		} else {
			writeAT(b, number, "Verify `%s` remains absent from `govna/preserve.txt` when its marker-only action is remove.", path)
		}
		writeLegacyOrderingAT(b, number, path)
		writeLegacyPreservationATs(b, number, path, phrases)
		writeAT(b, number, "Verify every exact legacy phrase in %s is absent from the Unreleased CHANGELOG Summary after the marker-only choice for `%s`.", phrases, path)
		return
	}

	if file.Classification == "ambiguity" {
		writeAT(b, number, "Verify `%s` matches its applicable rendered canon region when its resolved action is sync.", path)
		writeAT(b, number, "Verify `%s` is absent from `govna/preserve.txt` when its resolved action is sync.", path)
	}
	writeAT(b, number, "Verify `%s` remains present when its resolved action is preserve.", path)
	writeAT(b, number, "Verify `%s` occurs exactly once in `govna/preserve.txt` when its resolved action is preserve.", path)
	writeAT(b, number, "Verify `%s` is absent when its resolved action is delete.", path)
	writeAT(b, number, "Verify `%s` is absent from `govna/preserve.txt` when its resolved action is delete.", path)
	writeAT(b, number, "Verify the Director response names a migration destination for `%s` when its resolved action is migrate.", path)
	writeAT(b, number, "Verify `%s` is absent unless the Director explicitly preserves it when its resolved action is migrate.", path)
	writeAT(b, number, "Verify any canon-backed migration destination for `%s` matches its applicable rendered canon region.", path)
	writeAT(b, number, "Verify any repository-owned migration destination for `%s` matches the Director-stated result.", path)
	writeAT(b, number, "Verify `%s` is absent from `govna/preserve.txt` when its resolved action is a canon-backed migration.", path)
	if len(file.LegacyPreserveMarkers) > 0 {
		writeLegacyOrderingAT(b, number, path)
		writeLegacyPreservationATs(b, number, path, phrases)
		writeAT(b, number, "Verify every exact legacy phrase in %s is absent from the Unreleased CHANGELOG Summary after the resolved action for `%s`.", phrases, path)
	}
}

func buildAC(report Report, path string, validation validationOutcome) string {
	base := filepath.Base(path)
	number := ""
	if m := regexp.MustCompile(`^ac([0-9]+)-`).FindStringSubmatch(base); m != nil {
		number = m[1]
	}
	var sync, migrate, preserve, review, retired, retiredFiles, manual, spacing, layout []FileResult
	for _, f := range report.Files {
		if f.IdeaSpacing {
			spacing = append(spacing, f)
			continue
		}
		if f.PlanLayout {
			layout = append(layout, f)
			continue
		}
		if f.forceSync {
			sync = append(sync, f)
			continue
		}
		switch f.Classification {
		case "clear-sync", "missing-in-target":
			sync = append(sync, f)
		case "migration-required":
			migrate = append(migrate, f)
		case "preserve", "expected-divergence":
			preserve = append(preserve, f)
		case "ambiguity", "target-has-no-canon":
			review = append(review, f)
		case "retired-link":
			retired = append(retired, f)
		case "retired-file":
			retiredFiles = append(retiredFiles, f)
		case "manual-fix":
			manual = append(manual, f)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# AC%s Adopt Govna Governance Files v%s\n\n## Summary\n\n", number, canon.Version)
	fmt.Fprintf(&b, "This AC updates `%s` to Govna's embedded governance files (canon v%s). The result label (classification) beside each path explains why Govna can update it, must leave it unchanged, or needs a Director choice. Installing the selected updates is the adoption step.\n\n", report.Header.RepoName, canon.Version)
	fmt.Fprintf(&b, "Govna found %s, %s, %s, and %s.\n\n", countPhrase(len(sync), "file ready to update", "files ready to update"), countPhrase(len(migrate), "required control file to add", "required control files to add"), countPhrase(len(review), "file needing a Director decision", "files needing a Director decision"), countPhrase(len(preserve), "file that will stay unchanged", "files that will stay unchanged"))
	if len(retired) > 0 {
		b.WriteString("Govna also found 1 retired Govna link that this AC deletes.\n\n")
	}
	if len(retiredFiles) > 0 {
		fmt.Fprintf(&b, "Govna also found %s that this AC deletes.\n\n", countPhrase(len(retiredFiles), "retired Govna file", "retired Govna files"))
	}
	if len(report.RetiredReferences) > 0 {
		fmt.Fprintf(&b, "Govna also found %s.\n\n", countPhrase(len(report.RetiredReferences), "file with references to retired files", "files with references to retired files"))
	}
	if len(manual) > 0 {
		fmt.Fprintf(&b, "Govna also found %s.\n\n", countPhrase(len(manual), "child file needing a manual fix", "child files needing a manual fix"))
	}
	if len(report.IdentifierFindings) > 0 {
		fmt.Fprintf(&b, "Govna also found %s.\n\n", countPhrase(len(report.IdentifierFindings), "file with bare identifiers to fix", "files with bare identifiers to fix"))
	}
	for _, f := range spacing {
		fmt.Fprintf(&b, "Govna also found IE items to space in `%s`.\n\n", f.Path)
	}
	for _, f := range layout {
		fmt.Fprintf(&b, "Govna also found `%s` to conform to the canon plan.md layout.\n\n", f.Path)
	}
	b.WriteString("## In Scope\n\n")
	writeGroup := func(title string, files []FileResult) {
		fmt.Fprintf(&b, "### %s\n\n", title)
		if len(files) == 0 {
			b.WriteString("- None.\n\n")
			return
		}
		for _, f := range files {
			key := tallyKey(f)
			meaning := classificationMeaning(key)
			if markerOnly(f) {
				meaning = "the Director must choose whether to convert the exact legacy phrase or remove only that phrase"
			}
			fmt.Fprintf(&b, "- `%s` — `%s`: %s.\n", f.Path, key, meaning)
		}
		b.WriteString("\n")
	}
	writeGroup("Files ready to update", sync)
	writeGroup("Required control files", migrate)
	writeGroup("Files needing a Director choice", review)
	if len(manual) > 0 {
		writeGroup("Files needing a manual fix", manual)
	}
	if len(retired) > 0 {
		b.WriteString("### Retired Govna link\n\n- `CLAUDE.md` — delete the retired Govna link; Claude Code v2.1.277 or later reads `AGENTS.md` directly.\n\n")
	}
	if len(retiredFiles) > 0 {
		writeGroup("Retired Govna files", retiredFiles)
	}
	if len(report.RetiredReferences) > 0 {
		b.WriteString("### References to retired files\n\nRemove or repoint each reference below. Each pre-adoption line number locates the reference in the file as it is before this AC's file updates.\n\n")
		for _, f := range report.RetiredReferences {
			fmt.Fprintf(&b, "- `%s` — %s", f.Path, referenceLines(f.References))
			if f.Conditional {
				b.WriteString("; fix each reference to a file that needs a Director choice only when the resolved action removes that file")
			}
			b.WriteString(".\n")
		}
		b.WriteString("\n")
	}
	if len(report.IdentifierFindings) > 0 {
		b.WriteString("### Bare identifiers to fix\n\nRewrite each bare identifier below in plain words or a placeholder such as `AC<N>`. Each pre-adoption line number locates the identifier in the file as it is before this AC's file updates.\n\n")
		for _, f := range report.IdentifierFindings {
			fmt.Fprintf(&b, "- `%s` — %s", f.Path, identifierLines(f.Identifiers))
			if f.Conditional {
				b.WriteString("; fix these only when the resolved action keeps this file's current text in place")
			}
			b.WriteString(".\n")
		}
		b.WriteString("\n")
	}
	if len(spacing) > 0 {
		b.WriteString("### IE items to space\n\n")
		for _, f := range spacing {
			fmt.Fprintf(&b, "- `%s` — put exactly one blank line between each pair of adjacent IE items; keep every other line, each item's text, and their order. The file otherwise stays the repository's own (`%s`).\n", f.Path, f.Classification)
		}
		b.WriteString("\n")
	}
	if len(layout) > 0 {
		b.WriteString("### plan.md layout to conform\n\n")
		for _, f := range layout {
			fmt.Fprintf(&b, "- `%s` — bring it to the layout in the cycle document's `## Notes`: lines within 110 characters, one `Highest IE number used` line above `### Deferred`, IE items under `### Deferred` or `### Open`, one blank line between items%s; keep every word and each item's order, apart from an added line and a renumbered label. Set an added line's number to the highest IE number in the file or in `git log --all -m -p -- %s`. Give the later item of each duplicate IE number a new number, one above that line's number, and raise the line to it. The file otherwise stays the repository's own (`%s`).\n", f.Path, layoutDirection(report), f.Path, f.Classification)
		}
		b.WriteString("\n")
	}
	writeAuditReview(&b, report.selectedStack, report.withChildren, report.forcedUtilities, sync, migrate, review, retiredFiles)
	renderCommand := "govna render"
	if report.withChildren {
		renderCommand += " --with-children"
	}
	if report.forcedUtilities {
		renderCommand += " --with-utilities"
	}
	fmt.Fprintf(&b, "### Adoption Instructions\n\n- Resolve every Director choice in chat.\n- Leave this generated AC unchanged.\n- Create a temporary copy of the embedded Govna files with `%s`.\n", renderCommand)
	if hasChildFile(sync, review) {
		b.WriteString("- Create a temporary copy of the child files with `govna render --child`.\n")
	}
	if report.Header.Flavor == "code" && hasChildFile(sync, review) {
		b.WriteString("- Confirm each parent file selected for update exists in the selected CODE render.\n")
		b.WriteString("- Confirm each child file selected for update exists in the child render.\n")
	} else if report.Header.Flavor == "code" {
		b.WriteString("- Confirm each file selected for update exists in the selected CODE render.\n")
	}
	b.WriteString("- Apply each Director choice only to its authorized file region.\n")
	// These instructions travel with the AC instead of every contract: an
	// agent always holds the AC when they apply.
	b.WriteString("- Apply each resolved routing action while leaving the emitted AC stub unchanged.\n")
	b.WriteString("- Preserve the boundary heading and every line below it as repo-owned content.\n")
	b.WriteString("- Resolve an unresolved emitted repository check in chat.\n")
	b.WriteString("- Cite repository evidence when choosing `Not applicable` for the repository check.\n")
	b.WriteString("- Do not re-run `govna audit` as an implementation gate for the emitted AC.\n")
	for _, f := range spacing {
		fmt.Fprintf(&b, "- Space the IE items in `%s` as listed under `### IE items to space`.\n", f.Path)
	}
	for _, f := range layout {
		fmt.Fprintf(&b, "- Conform `%s` as listed under `### plan.md layout to conform`, after syncing `build.sh`.\n", f.Path)
	}
	for _, f := range review {
		if boundaryless(report, f) {
			fmt.Fprintf(&b, "- Place the reviewed repository-specific release mechanics of `%s` below a new `## Project Practices` heading for an update choice.\n", f.Path)
			fmt.Fprintf(&b, "- Replace the text of `%s` above that heading with the rendered canon region for an update choice.\n", f.Path)
		}
	}
	for _, f := range retiredFiles {
		fmt.Fprintf(&b, "- Delete `%s`, as listed under `### Retired Govna files`.\n", f.Path)
	}
	if len(report.RetiredReferences) > 0 {
		b.WriteString("- Remove or repoint each reference listed under `### References to retired files`.\n")
	}
	b.WriteString("- Write `govna/canon-baseline.txt` from the scratch render only after every other applicable acceptance test and routing outcome passes and the resolved repository check succeeds or its `Not applicable` evidence holds.\n")
	for _, f := range sync {
		if len(f.LegacyPreserveMarkers) == 0 {
			continue
		}
		phrases := quotedList(f.LegacyPreserveMarkers)
		fmt.Fprintf(&b, "- Verify every applicable direct-update AT for `%s` before legacy-phrase cleanup.\n", f.Path)
		fmt.Fprintf(&b, "- Remove %s from `CHANGELOG.md` after resolved-state verification for `%s`.\n", phrases, f.Path)
	}
	for _, f := range review {
		if replacement := replacementMissingPath(f); replacement != "" {
			fmt.Fprintf(&b, "- Install `%s` before retired-source routing for `%s`.\n", replacement, f.Path)
		}
		if len(f.LegacyPreserveMarkers) == 0 {
			continue
		}
		phrases := quotedList(f.LegacyPreserveMarkers)
		if markerOnly(f) {
			fmt.Fprintf(&b, "- Convert %s into `govna/preserve.txt` for a conversion choice on `%s`.\n", phrases, f.Path)
			fmt.Fprintf(&b, "- Verify every applicable marker-only AT for `%s` before legacy-phrase cleanup.\n", f.Path)
			fmt.Fprintf(&b, "- Remove %s from `CHANGELOG.md` after marker-only verification for `%s`.\n", phrases, f.Path)
			continue
		}
		fmt.Fprintf(&b, "- Convert %s into `govna/preserve.txt` for a preserve choice on `%s`.\n", phrases, f.Path)
		fmt.Fprintf(&b, "- Verify every applicable resolved-route AT for `%s` before legacy-phrase cleanup.\n", f.Path)
		fmt.Fprintf(&b, "- Remove %s from `CHANGELOG.md` after resolved-state verification for `%s`.\n", phrases, f.Path)
	}
	b.WriteString("\n")
	if len(review) > 0 || validation.kind == validationUnresolved {
		b.WriteString("### Routing Decisions\n\n")
		for i, f := range review {
			switch {
			case markerOnly(f):
				fmt.Fprintf(&b, "%d. **`%s`**: Which action should Govna record for %s: convert the exact legacy phrase into `govna/preserve.txt`, or remove only the phrase?\n", i+1, f.Path, quotedList(f.LegacyPreserveMarkers))
			case replacementMissingPath(f) != "":
				fmt.Fprintf(&b, "%d. **`%s`**: Which action should Govna record after installing `%s`: keep local (preserve), move content to a destination named in the response (migrate), or remove (delete)?\n", i+1, f.Path, replacementMissingPath(f))
			case f.Classification == "target-has-no-canon":
				fmt.Fprintf(&b, "%d. **`%s`**: Which action should Govna record: keep local (preserve), move content to a destination named in the response (migrate), or remove (delete)?\n", i+1, f.Path)
			default:
				fmt.Fprintf(&b, "%d. **`%s`**: Which action should Govna record: update (sync), keep local (preserve), move content to a destination named in the response (migrate), or remove (delete)?\n", i+1, f.Path)
			}
		}
		if validation.kind == validationUnresolved {
			fmt.Fprintf(&b, "%d. **Repository check**: Which command should run after the selected file updates, or what repository evidence shows that no command applies?\n", len(review)+1)
		}
		b.WriteString("\n")
	}
	b.WriteString("## Out Of Scope\n\n")
	if len(preserve) == 0 {
		b.WriteString("- No preserved or expected-divergence entries.\n\n")
	} else {
		for _, f := range preserve {
			fmt.Fprintf(&b, "- `%s` — `%s`: %s.\n", f.Path, f.Classification, classificationMeaning(f.Classification))
		}
		b.WriteString("\n")
	}
	b.WriteString("## Migration findings\n\n")
	if len(migrate) == 0 {
		b.WriteString("- None.\n\n")
	} else {
		for _, f := range migrate {
			switch f.Path {
			case baselinePath:
				b.WriteString("- Write `govna/canon-baseline.txt` from the final temporary render as the last file update.\n")
			case "govna/metadata.txt":
				b.WriteString("- Create `govna/metadata.txt` from the selected temporary render before `govna/canon-baseline.txt` installation.\n")
			default:
				fmt.Fprintf(&b, "- Create `%s` from the selected temporary render.\n", f.Path)
			}
		}
		b.WriteString("\n")
	}
	b.WriteString("## Acceptance Tests\n\n**AT1** [Automated] [Pre-release gate] — Verify every file selected for update except `govna/canon-baseline.txt` against the rendered Govna files and every preserved file against `govna/preserve.txt`.\n\n")
	at := 2
	for _, f := range append(sync, review...) {
		if f.protectedHash != "" {
			fmt.Fprintf(&b, "**AT%d** [Automated] [Pre-release gate] — Preserve the protected region in `%s` from `%s` through EOF with SHA-256 `%s` for any update choice.\n\n", at, f.Path, f.Boundary, f.protectedHash)
			at++
		}
	}
	for _, f := range sync {
		if len(f.LegacyPreserveMarkers) == 0 {
			continue
		}
		writeAT(&b, &at, "Verify `%s` matches its applicable rendered canon region when its resolved action is sync.", f.Path)
		writeAT(&b, &at, "Verify `%s` is absent from `govna/preserve.txt` when its resolved action is sync.", f.Path)
		writeLegacyOrderingAT(&b, &at, f.Path)
		writeLegacyPreservationATs(&b, &at, f.Path, quotedList(f.LegacyPreserveMarkers))
		writeAT(&b, &at, "Verify every exact legacy phrase in %s is absent from the Unreleased CHANGELOG Summary after the resolved action for `%s`.", quotedList(f.LegacyPreserveMarkers), f.Path)
	}
	for _, f := range review {
		writeRouteATs(&b, &at, f)
	}
	for _, f := range manual {
		writeAT(&b, &at, "Verify `%s` keeps every row and passes the canonical CHANGELOG heading and two-column table shape.", f.Path)
	}
	for _, f := range report.IdentifierFindings {
		if f.Conditional {
			writeAT(&b, &at, "Verify `%s` holds no bare AC, AT, or IE identifier that the Markdown identifier scan rejects when its resolved action keeps its current text in place.", f.Path)
			continue
		}
		writeAT(&b, &at, "Verify `%s`, if it remains, holds no bare AC, AT, or IE identifier that the Markdown identifier scan rejects.", f.Path)
	}
	for _, f := range spacing {
		writeAT(&b, &at, "Verify `%s` keeps every non-blank line in order (`diff <(git show HEAD:%s | tr -d '\\r' | grep -v '^$') <(tr -d '\\r' <%s | grep -v '^$')` prints nothing) and has exactly one blank line between each pair of adjacent IE items (`%s %s` exits `0`).", f.Path, f.Path, f.Path, ideaSpacingCheck, f.Path)
	}
	for _, f := range layout {
		writeAT(&b, &at, "Verify `%s` keeps every word of `git show HEAD:%s` in order%s, apart from an added `Highest IE number used` line and each renumbered duplicate IE label, passes the plan.md check (the repository command's `==> Check plan.md line width and layout` step prints `plan.md lines fit and its IE items sit under ### Deferred or ### Open.`), and has exactly one blank line between each pair of adjacent IE items (`%s %s` exits `0`).", f.Path, f.Path, layoutWordsNote(report), ideaSpacingCheck, f.Path)
	}
	for _, f := range retiredFiles {
		writeAT(&b, &at, "Verify `%s` no longer exists.", f.Path)
	}
	for _, f := range report.RetiredReferences {
		if f.Conditional {
			writeAT(&b, &at, "Verify `%s`, if it remains, names no retired file that this AC or a resolved action removes: %s.", f.Path, quotedList(f.retired()))
			continue
		}
		writeAT(&b, &at, "Verify `%s`, if it remains, no longer names %s.", f.Path, quotedList(f.retired()))
	}
	if len(retired) > 0 {
		writeAT(&b, &at, "Verify CLAUDE.md no longer exists.")
	}
	if validation.kind == validationUnresolved {
		fmt.Fprintf(&b, "**AT%d** [Manual] [Pre-release gate] — Choose the repository check in chat.\n\n", at)
		at++
		fmt.Fprintf(&b, "**AT%d** [Automated] [Pre-release gate] — Verify the chosen repository check succeeds before `govna/canon-baseline.txt` installation.\n\n", at)
		at++
	} else if validation.kind == validationConfigured {
		fmt.Fprintf(&b, "**AT%d** [Automated] [Pre-release gate] — Run `%s` after the selected file updates and before `govna/canon-baseline.txt` installation (configured standing resolution in `govna/repo-check.txt`).\n\n", at, validation.reason)
		at++
	} else if validation.kind == validationInferred {
		fmt.Fprintf(&b, "**AT%d** [Automated] [Pre-release gate] — Run `./build.sh` after the selected file updates and before `govna/canon-baseline.txt` installation (selected from exact AGENTS.md declarations).\n\n", at)
		at++
	} else {
		reason := validation.reason
		if reason == "" {
			reason = "no reason recorded"
		}
		fmt.Fprintf(&b, "**AT%d** [Automated] [Pre-release gate] — Verify the `Not applicable` evidence still holds after the selected file updates and before `govna/canon-baseline.txt` installation (%s).\n\n", at, reason)
		at++
	}
	fmt.Fprintf(&b, "**AT%d** [Automated] [Pre-release gate] — Verify the final file update installed `govna/canon-baseline.txt` from the same temporary render.\n\n## Status\n\n`PENDING` — immutable audit emission; workflow state is tracked in the active session.\n", at)
	return b.String()
}

// boundaryless reports whether f is a CODE build guide that still lacks its
// registered boundary, which the adoption AC migrates as a reviewed update.
func boundaryless(report Report, f FileResult) bool {
	return report.Header.Flavor == "code" && f.Path == "govna/build-release.md" && f.Classification == "ambiguity" && f.targetPresent && f.Boundary == "" && !f.legacyOnly
}

// layoutDirection names the CODE direction move in the layout listing.
func layoutDirection(report Report) string {
	if report.Header.Flavor == "code" {
		return ", and `## Product Direction` moved to the end of that section in `arch.md`, created right before `## Conventions` when absent, in place of its stub line"
	}
	return ""
}

// layoutWordsNote names where a CODE plan's direction words go.
func layoutWordsNote(report Report) string {
	if report.Header.Flavor == "code" {
		return ", the `## Product Direction` words now in `arch.md`"
	}
	return ""
}

// ideaSpacingCheck is the awk program that exits 0 only when exactly one
// blank line separates each pair of adjacent plan.md IE items. No line in
// fenced code is an IE item: a fence line is a run of three or more backticks
// or tildes, and only a bare run of the same mark, as long or longer, closes
// its block. The program writes a backtick as \140, so the command stays
// inside one Markdown code span.
const ideaSpacingCheck = `awk 'function fence(s,   c, n, r) { sub(/^[ \t]*/, "", s); c = substr(s, 1, 1); if (c != "\140" && c != "~") return 0; n = 0; while (substr(s, n + 1, 1) == c) n++; if (n < 3) return 0; r = substr(s, n + 1); sub(/[ \t]+$/, "", r); if (c == "\140" && index(r, "\140")) return 0; fc = c; fn = n; fi = (r != ""); return 1 } { sub(/\r$/, "") } fence($0) { if (oc == "") { oc = fc; on = fn } else if (fc == oc && fn >= on && !fi) oc = ""; item = 0; blanks = 0; next } oc != "" { next } /^- IE[0-9]+: / { if (item && blanks != 1) bad = 1; item = 1; blanks = 0; next } /^$/ { if (item) blanks++; next } /^[ \t]/ { if (item && !blanks) next } { item = 0; blanks = 0 } END { exit bad }'`

func writeAuditReview(b *strings.Builder, stack string, withChildren, forcedUtilities bool, groups ...[]FileResult) {
	b.WriteString("### Audit Review\n\n")
	b.WriteString("- Use the same resolved Govna executable that emitted this AC.\n")
	b.WriteString("- Verify its detailed version output matches this AC's guarded marker.\n")
	b.WriteString("- Create one unique system-temporary scratch directory outside this repository.\n")
	b.WriteString("- Render the selected canon into that directory once with the resolved executable.\n")
	if withChildren {
		b.WriteString("- Pass `--with-children` to that render, because this repository declares a child repository.\n")
	}
	if forcedUtilities {
		b.WriteString("- Pass `--with-utilities` to that render, because this audit selected the command-line rules before the first utility exists.\n")
	}
	b.WriteString("- Verify the rendered `govna/canon-baseline.txt` canon version matches this AC's guarded marker.\n")
	if hasChildFile(groups...) {
		fmt.Fprintf(b, "- Render the child files once into a second scratch directory with `govna render --child --stack %s <child-scratch>`.\n", stack)
	}
	for _, files := range groups {
		for _, file := range files {
			switch {
			case file.childEntry != "" && !auditReviewTargetPresent(file):
				fmt.Fprintf(b, "- Compare `%s` with `diff -u /dev/null <child-scratch>/%s`.\n", file.Path, file.childPath)
			case file.childEntry != "":
				fmt.Fprintf(b, "- Compare `%s` with `diff -u <child-scratch>/%s %s`.\n", file.Path, file.childPath, file.Path)
			case !auditReviewCanonPresent(file):
				fmt.Fprintf(b, "- Verify `%s` is absent from the selected scratch render with `test ! -e <scratch>/%s`.\n", file.Path, file.Path)
			case !auditReviewTargetPresent(file):
				fmt.Fprintf(b, "- Compare `%s` with `diff -u /dev/null <scratch>/%s`.\n", file.Path, file.Path)
			case auditReviewHasExactBoundary(file):
				command := auditReviewCanonZoneCommand(file.Boundary, "<scratch>/"+file.Path, file.Path)
				fmt.Fprintf(b, "- Compare the canon zone of `%s` above exact boundary `%s` with `%s`.\n", file.Path, file.Boundary, command)
			default:
				fmt.Fprintf(b, "- Compare `%s` with `diff -ru <scratch>/%s %s`.\n", file.Path, file.Path, file.Path)
			}
		}
	}
	b.WriteString("- Review the exact proposed rules.\n")
	b.WriteString("- Check rule overlap and placement.\n")
	b.WriteString("- Resolve every candidate reference.\n")
	b.WriteString("- Verify target-side acceptance evidence.\n")
	b.WriteString("- Keep this emitted AC and every consumer file unchanged.\n")
	b.WriteString("- Remove the exact scratch directory before reporting Audit completion or a blocker.\n")
	b.WriteString("- Use no JSON diff field as required review evidence.\n")
	b.WriteString("\n")
}

func hasChildFile(groups ...[]FileResult) bool {
	for _, files := range groups {
		for _, file := range files {
			if file.childEntry != "" {
				return true
			}
		}
	}
	return false
}

// checkChildPreserve requires every preserve entry outside the repository to sit
// under a declared child. parsePreserve already limits such entries to a child's
// .gitignore, because a child's pointer and build tooling always update.
func checkChildPreserve(preserve map[string]bool, children []string) error {
	declared := map[string]bool{}
	for _, entry := range children {
		declared[entry] = true
	}
	entries := make([]string, 0, len(preserve))
	for entry := range preserve {
		entries = append(entries, entry)
	}
	sort.Strings(entries)
	for _, entry := range entries {
		if !strings.HasPrefix(entry, "../") {
			continue
		}
		if dir := path.Dir(entry); !declared[dir] {
			return usererr.Errorf("invalid %s: %s is not under a child declared in %s; remove the entry or add the child with govna apply --child", preservePath, entry, repository.ChildRegistryPath)
		}
	}
	return nil
}

var changelogRowRE = regexp.MustCompile(`^\| [^|]+ \|(\\\||[^|])*\|$`)

// changelogShape mirrors the canonical build scripts' CHANGELOG heading and
// two-column table check.
func changelogShape(data []byte) bool {
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	want := []string{"# Changelog", "", "| Version | Summary |", "|---------|---------|", "| Unreleased | |"}
	if len(lines) < len(want) {
		return false
	}
	for i, line := range want {
		if lines[i] != line {
			return false
		}
	}
	for _, line := range lines[len(want)-1:] {
		if !changelogRowRE.MatchString(line) {
			return false
		}
	}
	return true
}

// childResults classifies each declared child's files against the child render
// for stack. A child's pointer and build tooling always update, its .gitignore
// takes the ordinary choices, and its CHANGELOG.md gets a shape check only.
func childResults(parentDir string, entries []string, stack string, preserve map[string]bool, limit int) ([]FileResult, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	files, err := canon.RenderChild(stack)
	if err != nil {
		return nil, err
	}
	tooling, err := canon.ChildTooling(stack)
	if err != nil {
		return nil, err
	}
	forced := map[string]bool{"AGENTS.md": true}
	for _, p := range tooling {
		forced[p] = true
	}
	var out []FileResult
	for _, entry := range entries {
		dir, err := repository.ResolveChild(parentDir, entry)
		if err != nil {
			return nil, fmt.Errorf("inspect child %w; fix %s or restore the child repository", err, repository.ChildRegistryPath)
		}
		child, err := repository.Open(dir)
		if err != nil {
			return nil, fmt.Errorf("open child %s: %w", entry, err)
		}
		for _, file := range files {
			rel := entry + "/" + file.Path
			fr := FileResult{Path: rel, CanonReference: "govna @ v" + canon.Version + ": child " + file.Path, canonPresent: true, targetInspected: true, childEntry: entry, childPath: file.Path}
			got, present, err := child.ReadOptional(file.Path)
			if err != nil {
				child.Close()
				return nil, inspectError(rel, err)
			}
			fr.targetPresent = present
			switch {
			case file.Path == "CHANGELOG.md" && present:
				fr.Classification = "match"
				if !changelogShape(got) {
					fr.Classification = "manual-fix"
					fr.CanonReference = "canonical CHANGELOG heading and two-column table shape"
				}
			case !present && preserve[rel]:
				fr.Classification = "match"
				fr.PreserveEntries = []string{rel}
			case !present:
				fr.Classification = "missing-in-target"
				fr.Diff = diffText(file.Content, nil, rel, limit)
			case bytes.Equal(got, file.Content):
				fr.Classification = "match"
			case forced[file.Path]:
				fr.Classification = "ambiguity"
				fr.forceSync = true
				fr.EffectiveClassification = "force-sync"
				fr.Diff = diffText(file.Content, got, rel, limit)
			case preserve[rel]:
				fr.Classification = "preserve"
				fr.PreserveEntries = []string{rel}
				fr.Diff = diffText(file.Content, got, rel, limit)
			default:
				fr.Classification = "ambiguity"
				fr.Diff = diffText(file.Content, got, rel, limit)
			}
			fr.CompareCommand = comparisonDescription(fr, rel)
			out = append(out, fr)
		}
		child.Close()
	}
	return out, nil
}

func auditReviewCanonPresent(file FileResult) bool {
	if file.canonPresent {
		return true
	}
	if file.Classification == "target-has-no-canon" || file.Classification == "retired-file" {
		return false
	}
	return !file.legacyOnly || file.CanonReference != ""
}

func auditReviewTargetPresent(file FileResult) bool {
	if file.targetInspected {
		return file.targetPresent
	}
	if file.targetPresent {
		return true
	}
	return file.Classification != "missing-in-target" && file.Classification != "migration-required"
}

func auditReviewHasExactBoundary(file FileResult) bool {
	boundary, mixed := canon.Boundary(file.Path)
	return mixed && file.Boundary == boundary
}

func auditReviewCanonZoneCommand(boundary, scratchPath, targetPath string) string {
	project := func(filePath string) string {
		return fmt.Sprintf(
			"awk -v boundary=%s '{ line = $0; sub(/\\r$/, \"\", line); if (line == boundary) exit; print }' %s",
			shellSingleQuote(boundary),
			shellSingleQuote(filePath),
		)
	}
	return fmt.Sprintf(
		"diff -u --label %s --label %s <(%s) <(%s)",
		shellSingleQuote(scratchPath),
		shellSingleQuote(targetPath),
		project(scratchPath),
		project(targetPath),
	)
}

func shellSingleQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func countPhrase(count int, singular, plural string) string {
	if count == 1 {
		return "1 " + singular
	}
	return fmt.Sprintf("%d %s", count, plural)
}

func validationDisposition(root string, report Report) validationOutcome {
	baselineUpdate := false
	for _, file := range report.Files {
		if file.Path == baselinePath && (file.Classification == "migration-required" || file.Classification == "clear-sync") {
			baselineUpdate = true
		}
	}
	if !baselineUpdate {
		return validationOutcome{kind: validationNotApplicable, evidence: "`Not applicable` because no baseline migration is present", reason: "no baseline migration is present"}
	}
	if report.repoCheck != "" {
		return validationOutcome{kind: validationConfigured, evidence: "`" + report.repoCheck + "` configured standing resolution in `govna/repo-check.txt`", reason: report.repoCheck}
	}
	agents := readRepositoryFile(root, "AGENTS.md")
	first := regexp.MustCompile(`(?m)^- Run `+"`"+`([^`+"`"+`\n]+)`+"`"+` as the first validation command(?:\s|\.|$)[^\n]*$`).FindAllSubmatch(agents, -1)
	wide := regexp.MustCompile(`(?m)^- Use `+"`"+`([^`+"`"+`\n]+)`+"`"+` for repository-wide [^\n]*validation[^\n]*$`).FindAllSubmatch(agents, -1)
	if report.Header.Flavor == "code" && len(first) == 1 && len(wide) == 1 && string(first[0][1]) == "./build.sh" && string(wide[0][1]) == "./build.sh" {
		if info, err := os.Stat(filepath.Join(root, "build.sh")); err == nil && info.Mode().IsRegular() {
			if stackManifestReachable(root, report.selectedStack) {
				return validationOutcome{kind: validationInferred, evidence: "`./build.sh` inferred from exact AGENTS.md declarations"}
			}
		}
	}
	if report.Header.Flavor == "doc" && len(first) == 0 && len(wide) == 0 {
		release := readRepositoryFile(root, "govna/release.md")
		const declaration = "DOC repositories do not need a compiler toolchain for release preparation or release orchestration and define no automated content-validation command."
		if bytes.Contains(release, []byte(declaration)) {
			return validationOutcome{kind: validationNotApplicable, evidence: "`Not applicable` inferred from exact DOC governance evidence", reason: "inferred from exact DOC governance evidence"}
		}
	}
	return validationOutcome{kind: validationUnresolved}
}

func stackManifestReachable(root, stack string) bool {
	manifests := map[string][]string{
		"Go":    {"go.mod"},
		"Rust":  {"Cargo.toml"},
		"Swift": {"Package.swift"},
	}
	for _, manifest := range manifests[stack] {
		if regularFile(filepath.Join(root, manifest)) {
			return true
		}
	}
	return false
}

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func readRepositoryFile(root, rel string) []byte {
	access, err := repository.Open(root)
	if err != nil {
		return nil
	}
	defer access.Close()
	data, _ := access.ReadFile(rel)
	return data
}
