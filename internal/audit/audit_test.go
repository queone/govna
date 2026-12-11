package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"syscall"
	"testing"

	"github.com/queone/govna/internal/canon"
	"github.com/queone/govna/internal/emission"
	rendercmd "github.com/queone/govna/internal/render"
	"github.com/queone/govna/internal/repository"
)

// testCanonV is the embedded canon version as tests expect it in output.
var testCanonV = "v" + canon.Version

const testProgramVersion = "9.8.7"

// Stub the Claude Code version probe so no test runs the real program.
func init() { stubAgentVersion("2.1.277 (Claude Code)", nil) }

func stubAgentVersion(output string, err error) {
	repository.AgentVersionHook = func() ([]byte, error) { return []byte(output), err }
}

func inferredBuildOutcome() validationOutcome {
	return validationOutcome{kind: validationInferred, evidence: "`./build.sh` inferred from exact AGENTS.md declarations"}
}

func notApplicableOutcome(evidence, reason string) validationOutcome {
	return validationOutcome{kind: validationNotApplicable, evidence: evidence, reason: reason}
}

func fixture(t *testing.T) string {
	return fixtureFor(t, canon.Code, "Go")
}

func fixtureFor(t *testing.T, flavor canon.Flavor, stack string) string {
	t.Helper()
	root := t.TempDir()
	repoName := "widget"
	modulePath := ""
	if flavor == canon.Doc {
		repoName = "handbook"
	} else if stack == "Go" {
		modulePath = "example.com/widget"
	}
	files, err := canon.Render(canon.Config{Flavor: flavor, RepoName: repoName, Stack: stack, ModulePath: modulePath})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		path := filepath.Join(root, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, file.Content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if flavor == canon.Code {
		manifestPath, manifest := auditProfileManifest(stack)
		if err := os.WriteFile(filepath.Join(root, manifestPath), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, root, "init", "-q")
	git(t, root, "config", "user.email", "fixture@example.invalid")
	git(t, root, "config", "user.name", "Fixture")
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "govna apply")
	return root
}

func auditProfileManifest(stack string) (string, string) {
	switch stack {
	case "Go":
		return "go.mod", "module example.com/widget\n\ngo 1.27.0\n"
	case "Rust":
		return "Cargo.toml", "[package]\nname = \"widget\"\nversion = \"0.1.0\"\n"
	case "Swift":
		return "Package.swift", "// swift-tools-version: 6.0\n"
	case "Terraform":
		return ".terraform.lock.hcl", "# fixture\n"
	default:
		panic("unsupported audit fixture stack: " + stack)
	}
}

func git(t *testing.T, root string, args ...string) {
	t.Helper()
	args = append([]string{"-C", root}, args...)
	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func TestAuditCleanAndJSON(t *testing.T) {
	root := fixture(t)
	var stdout, stderr bytes.Buffer
	if code := Run(nil, &stdout, &stderr, root, testProgramVersion); code != 0 || stderr.Len() != 0 {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	want, err := os.ReadFile("testdata/clean-golden.txt")
	if err != nil {
		t.Fatal(err)
	}
	if stdout.String() != string(want) {
		t.Fatalf("clean output=%q want=%q", stdout.String(), want)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"--json"}, &stdout, &stderr, root, testProgramVersion); code != 0 || stderr.Len() != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	var report Report
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Header.CanonSHA != testCanonV || report.Emitted != nil || strings.Contains(stdout.String(), "no AC emitted") {
		t.Fatalf("bad JSON: %s", stdout.String())
	}
	if strings.Contains(stdout.String(), "canon_reference") || strings.Contains(stdout.String(), "prior_commits") || !strings.Contains(stdout.String(), `"canon_ref"`) || !strings.Contains(stdout.String(), `"compare_command"`) {
		t.Fatalf("incorrect JSON schema: %s", stdout.String())
	}
}

func TestConfiguredRepoCheckEmission(t *testing.T) {
	root := fixture(t)
	baseline := filepath.Join(root, "govna", "canon-baseline.txt")
	data, err := os.ReadFile(baseline)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte("canon_version = "+testCanonV+"\n"), []byte("canon_version = v0.41.0\n"), 1)
	if err := os.WriteFile(baseline, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "govna", "repo-check.txt"), []byte("govna-repo-check-v1\n./build.sh check\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--repo-name", "widget"}, &stdout, &stderr, root, testProgramVersion); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	body, err := os.ReadFile(filepath.Join(root, "govna", "ac1-audit-"+testCanonV+".md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.Contains(text, "Run `./build.sh check` after the selected file updates and before `govna/canon-baseline.txt` installation (configured standing resolution in `govna/repo-check.txt`).") {
		t.Fatalf("emission lacks pre-resolved repository check: %s", text)
	}
	if strings.Contains(text, "Choose the repository check in chat") || strings.Contains(text, "**Repository check**:") {
		t.Fatalf("configured emission retains unresolved repository check: %s", text)
	}
	if strings.Contains(text, "`govna/repo-check.txt` — ") {
		t.Fatalf("control file was classified: %s", text)
	}
}

func TestConfiguredRepoCheckValidation(t *testing.T) {
	for name, content := range map[string]string{
		"wrong header":     "govna-check-v1\n./build.sh\n",
		"missing command":  "govna-repo-check-v1\n",
		"blank command":    "govna-repo-check-v1\n   \n",
		"backtick command": "govna-repo-check-v1\n./build.sh `uname`\n",
		"extra content":    "govna-repo-check-v1\n./build.sh\nextra\n",
		"no final newline": "govna-repo-check-v1\n./build.sh",
	} {
		t.Run(name, func(t *testing.T) {
			root := fixture(t)
			if err := os.WriteFile(filepath.Join(root, "govna", "repo-check.txt"), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			if code := Run(nil, &stdout, &stderr, root, testProgramVersion); code != 1 {
				t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			if !strings.Contains(stderr.String(), "invalid govna/repo-check.txt") || !strings.Contains(stderr.String(), "delete the file to restore") {
				t.Fatalf("error lacks context or recovery: %q", stderr.String())
			}
			if matches, err := filepath.Glob(filepath.Join(root, "govna", "ac*-audit-*.md")); err != nil || len(matches) != 0 {
				t.Fatalf("malformed control file still emitted an AC: %v %v", matches, err)
			}
		})
	}
	root := fixture(t)
	if err := os.WriteFile(filepath.Join(root, "govna", "repo-check.txt"), []byte("govna-repo-check-v1\n  ./build.sh  \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	command, err := ParseRepoCheck(root)
	if err != nil || command != "./build.sh" {
		t.Fatalf("command=%q err=%v", command, err)
	}
}

func TestAuditActionableEmissionAndGuard(t *testing.T) {
	root := fixture(t)
	readme := filepath.Join(root, "README.md")
	if err := os.WriteFile(readme, []byte("consumer edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--repo-name", "widget"}, &stdout, &stderr, root, testProgramVersion); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "Wrote govna/ac1-audit-"+testCanonV+".md for review") {
		t.Fatalf("stdout=%q", stdout.String())
	}
	stub := filepath.Join(root, "govna", "ac1-audit-"+testCanonV+".md")
	body, err := os.ReadFile(stub)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "## Summary") || !strings.Contains(string(body), "`README.md` — `ambiguity`") {
		t.Fatalf("bad stub: %s", body)
	}
	markerPrefix := "<!-- audit: emitted-by govna executable v9.8.7 with embedded canon " + testCanonV + " sha256:"
	if !strings.HasPrefix(string(body), markerPrefix) {
		t.Fatalf("bad marker: %s", body)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(nil, &stdout, &stderr, root, testProgramVersion); code != 0 {
		t.Fatalf("idempotent code=%d stderr=%q", code, stderr.String())
	}
	rerunBody, err := os.ReadFile(stub)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(body, rerunBody) {
		t.Fatal("unchanged audit rerun rewrote body")
	}
	_, rawBody, ok := strings.Cut(string(body), "\n")
	if !ok {
		t.Fatal("guarded body has no marker line")
	}
	legacyBody := strings.Replace(
		rawBody,
		"Verify the final file update installed `govna/canon-baseline.txt` from the same temporary render.",
		"Install and verify `govna/canon-baseline.txt` from the same scratch render as the final adoption step.",
		1,
	)
	if legacyBody == rawBody {
		t.Fatal("failed to construct legacy audit body")
	}
	legacy := legacyGuardedBody(emission.AuditMarkerPrefix, "v"+canon.Version, []byte(legacyBody))
	if err := os.WriteFile(stub, legacy, 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(nil, &stdout, &stderr, root, testProgramVersion); code != 0 {
		t.Fatalf("legacy upgrade code=%d stderr=%q", code, stderr.String())
	}
	upgraded, err := os.ReadFile(stub)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(upgraded), markerPrefix) || bytes.Equal(upgraded, legacy) || strings.Contains(string(upgraded), "Install and verify") {
		t.Fatalf("legacy marker not upgraded: %s", upgraded)
	}
	matches, err := filepath.Glob(filepath.Join(root, "govna", "ac*-audit-"+testCanonV+".md"))
	if err != nil || len(matches) != 1 || matches[0] != stub {
		t.Fatalf("same-canon upgrade changed stub identity: matches=%v err=%v", matches, err)
	}
	if err := os.WriteFile(stub, append(upgraded, []byte("edited\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(nil, &stdout, &stderr, root, testProgramVersion); code != 1 || !strings.Contains(stderr.String(), "has been edited") {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
}

func TestAuditStateAndClassification(t *testing.T) {
	root := fixture(t)
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(preservePath)), []byte("govna-preserve-v1\nREADME.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	preserve, err := ParsePreserve(root)
	if err != nil || !preserve["README.md"] {
		t.Fatalf("preserve=%v err=%v", preserve, err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(preservePath)), []byte("govna-preserve-v1\n../bad\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ParsePreserve(root); err == nil {
		t.Fatal("malformed preserve accepted")
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(baselinePath)))
	if err != nil {
		t.Fatal(err)
	}
	base, err := parseBaseline(data, canon.Code)
	if err != nil || len(base.Entries) == 0 {
		t.Fatalf("baseline=%v err=%v", base, err)
	}
	if _, err := parseBaseline([]byte("bad\n"), canon.Code); err == nil {
		t.Fatal("malformed baseline accepted")
	}
}

func TestAuditFormatForcingAndCoherence(t *testing.T) {
	root := fixture(t)
	agents := filepath.Join(root, "AGENTS.md")
	if err := os.WriteFile(agents, []byte("consumer edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(preservePath)), []byte("govna-preserve-v1\nAGENTS.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	report, clean, err := inspect(Config{DiffLines: 200}, root)
	if err != nil || clean {
		t.Fatalf("clean=%v err=%v", clean, err)
	}
	for _, file := range report.Files {
		if file.Path == "AGENTS.md" && (file.Classification != "preserve" || !file.forceSync || file.EffectiveClassification != "force-sync") {
			t.Fatalf("format classification=%s effective=%s", file.Classification, file.EffectiveClassification)
		}
	}
	var encoded bytes.Buffer
	if err := json.NewEncoder(&encoded).Encode(report); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(encoded.String(), `"classification":"preserve"`) || !strings.Contains(encoded.String(), `"effective_classification":"force-sync"`) {
		t.Fatalf("JSON output omits real Classification or EffectiveClassification: %s", encoded.String())
	}
	body := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", inferredBuildOutcome())
	if !strings.Contains(body, "### Files ready to update\n\n- `AGENTS.md` — `force-sync`: this file's governed structure always syncs to canon, regardless of local edits or the preserve list.") {
		t.Fatalf("force-synced preserve file did not render the force-sync explanation: %s", body)
	}
	if strings.Contains(body, "`preserve`: the preserve list says to keep the repository's version") {
		t.Fatalf("force-synced preserve file still contradicts its own placement: %s", body)
	}
}

func TestFlavorReferenceCoherence(t *testing.T) {
	profiles := []struct {
		name, flavorTarget, absentTarget, stack string
		flavor                                  canon.Flavor
	}{{name: "DOC", flavor: canon.Doc, flavorTarget: "govna/release.md", absentTarget: "govna/build-release.md"}}
	for _, stack := range canon.Stacks() {
		profiles = append(profiles, struct {
			name, flavorTarget, absentTarget, stack string
			flavor                                  canon.Flavor
		}{name: "CODE/" + stack, flavor: canon.Code, flavorTarget: "govna/build-release.md", absentTarget: "govna/release.md", stack: stack})
	}
	for _, tc := range profiles {
		t.Run(tc.name, func(t *testing.T) {
			files, err := canon.Render(canon.Config{Flavor: tc.flavor, RepoName: "widget", Stack: tc.stack, ModulePath: "example.com/widget"})
			if err != nil {
				t.Fatal(err)
			}
			rendered := map[string][]byte{}
			for _, file := range files {
				rendered[file.Path] = file.Content
			}
			if err := checkCoherence(rendered); err != nil {
				t.Fatalf("coherent %s render rejected: %v", tc.name, err)
			}
			roles := string(rendered["govna/roles.md"])
			if !strings.Contains(roles, tc.flavorTarget) || strings.Contains(roles, tc.absentTarget) {
				t.Fatalf("%s roles are not flavor-safe: %s", tc.name, roles)
			}
			delete(rendered, tc.flavorTarget)
			if err := checkCoherence(rendered); err == nil || !strings.Contains(err.Error(), tc.flavorTarget) || !strings.Contains(err.Error(), "report this to the Govna maintainer") {
				t.Fatalf("missing %s coherence err=%v", tc.flavorTarget, err)
			}
		})
	}
}

func TestRenderedContractCoherenceRejectsConsumerVisibleMutations(t *testing.T) {
	files, err := canon.Render(canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: "Go", ModulePath: "example.com/widget"})
	if err != nil {
		t.Fatal(err)
	}
	original := map[string][]byte{}
	for _, file := range files {
		original[file.Path] = file.Content
	}
	if err := checkCoherence(original); err != nil {
		t.Fatalf("unmodified CODE/Go render rejected: %v", err)
	}

	tests := []struct {
		name, path, old, replacement, want string
	}{
		{
			name:        "missing release reference",
			path:        "govna/roles.md",
			old:         "govna/build-release.md",
			replacement: "govna/release.md",
			want:        "must reference govna/build-release.md",
		},
		{
			name:        "command-only Package report",
			path:        "govna/build-release.md",
			old:         "Classify the AC scope rigorously under semver.",
			replacement: "Present only the release command after prep.",
			want:        "retains conflicting instruction",
		},
		{
			name:        "prep does not print the Package report",
			path:        "build.sh",
			old:         `_prep_emit_package_report "$version" "$message"`,
			replacement: `_prep_emit_release_command "$version" "$message"`,
			want:        "must contain exactly one",
		},
		{
			name:        "prep comments out the Package report",
			path:        "build.sh",
			old:         `_prep_emit_package_report "$version" "$message"`,
			replacement: `#  _prep_emit_package_report "$version" "$message"`,
			want:        "must contain exactly one",
		},
		{
			name:        "integrated audit cannot enter Refine",
			path:        "AGENTS.md",
			old:         "Exempt integrated audit adoption, eligible automatic Refine entry, and an eligible bounded completeness correction from a fresh Refine action instruction.",
			replacement: "Exempt only an eligible bounded completeness correction from a fresh Refine action instruction.",
			want:        "must contain exactly one",
		},
		{
			name:        "scratch review lacks original authorization",
			path:        "AGENTS.md",
			old:         "Authorize the bounded scratch-review procedure in `govna/audit.md` from the original explicit `govna audit` request.",
			replacement: "Require separate scratch-review authorization after audit emission.",
			want:        "Authorize the bounded scratch-review procedure",
		},
		{
			name:        "scratch renderer identity is unbound",
			path:        "govna/audit.md",
			old:         "Require the emitted AC marker versions to match the recorded detailed version.",
			replacement: "Allow any available Govna executable to render the review files.",
			want:        "Require the emitted AC marker versions",
		},
		{
			name:        "release-message fit check is skipped",
			path:        "AGENTS.md",
			old:         "Run `./build.sh fit` on one private provisional prefix-plus-summary string for the projected complete pending release batch before another AC enters Implement.",
			replacement: "Estimate the projected release message length before another AC enters Implement.",
			want:        "Run `./build.sh fit`",
		},
		{
			name:        "session audit recommendation is dropped",
			path:        "AGENTS.md",
			old:         "Ask the Director about the `govna audit` recommendation that `govna version` prints, at the end of the same response, before any final `Awaiting` line.",
			replacement: "Ignore the version command's output.",
			want:        "Ask the Director about the `govna audit` recommendation",
		},
		{
			name:        "unfitted AC accumulation is allowed",
			path:        "AGENTS.md",
			old:         "Start another Implement only when the projected complete pending release batch can fit one compliant release message.",
			replacement: "Start another Implement without checking the pending release batch.",
			want:        "Start another Implement only when",
		},
		{
			name:        "Package report ignores the prep lines",
			path:        "AGENTS.md",
			old:         "Report Package with the lines that `./build.sh prep` prints, with `<reason>` replaced by the version reason.",
			replacement: "Report Package with the full self-review.",
			want:        "Report Package with the lines that `./build.sh prep` prints",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mutated := make(map[string][]byte, len(original))
			for path, content := range original {
				mutated[path] = bytes.Clone(content)
			}
			before := string(mutated[tc.path])
			after := strings.Replace(before, tc.old, tc.replacement, 1)
			if after == before {
				t.Fatalf("mutation source missing from %s: %s", tc.path, tc.old)
			}
			mutated[tc.path] = []byte(after)
			err := checkCoherence(mutated)
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "report this to the Govna maintainer") {
				t.Fatalf("coherence error=%v, want %q and maintainer recovery", err, tc.want)
			}
		})
	}
}

func TestConsumerEquivalentAuditProfiles(t *testing.T) {
	profiles := []struct {
		name, stack string
		flavor      canon.Flavor
	}{{name: "DOC", flavor: canon.Doc}}
	for _, stack := range canon.Stacks() {
		profiles = append(profiles, struct {
			name, stack string
			flavor      canon.Flavor
		}{name: "CODE/" + stack, flavor: canon.Code, stack: stack})
	}

	for _, profile := range profiles {
		t.Run(profile.name, func(t *testing.T) {
			root := fixtureFor(t, profile.flavor, profile.stack)
			metadata := filepath.Join(root, "govna", "metadata.txt")
			replaceFileText(t, metadata, "canon_version = v"+canon.Version+"\n", "canon_version = v0.44.0\n")

			args := []string{"--json", "--flavor", strings.ToLower(string(profile.flavor))}
			if profile.flavor == canon.Code {
				args = append(args, "--stack", profile.stack)
			}
			report, body := runAuditFixture(t, root, args)
			if report.Emitted == nil {
				t.Fatal("stale profile emitted no adoption AC")
			}
			for _, required := range []string{
				"# AC1 Adopt Govna Governance Files v" + canon.Version,
				"This AC updates",
				"### Adoption Instructions",
				"`PENDING` — immutable audit emission; workflow state is tracked in the active session.",
			} {
				if !strings.Contains(body, required) {
					t.Errorf("emitted AC omits %q", required)
				}
			}
			if profile.flavor == canon.Doc && strings.Contains(body, "selected CODE render") {
				t.Error("DOC emitted AC contains CODE-only reachability instruction")
			}
			if profile.flavor == canon.Code && !strings.Contains(body, "selected CODE render") {
				t.Error("CODE emitted AC omits rendered-file reachability instruction")
			}

			if strings.Contains(body, "**Repository check**") {
				t.Error("supported profile with bounded repository evidence retained an unresolved repository check")
			}

			firstPath := report.Emitted.ACStub
			second, secondBody := runAuditFixture(t, root, args)
			if second.Emitted == nil || second.Emitted.ACStub != firstPath || secondBody != body {
				t.Fatal("identical consumer audit did not reuse one guarded adoption AC")
			}
			matches, err := filepath.Glob(filepath.Join(root, "govna", "ac*-audit-v"+canon.Version+".md"))
			if err != nil || len(matches) != 1 {
				t.Fatalf("guarded adoption AC count=%d err=%v", len(matches), err)
			}
		})
	}
}

func TestOrdinaryAuditScratchReviewAcrossProfiles(t *testing.T) {
	mixedPaths := []string{
		"AGENTS.md",
		"govna/build-release.md",
		"govna/development-guidelines.md",
		"govna/editing-guidelines.md",
	}
	coveredMixedPath := map[string]bool{}
	// Every CODE stack runs alone and as a parent that declares a child. Every
	// stack that can have a utility also runs with the utility profile.
	type auditProfile struct {
		name, repoName, stack string
		flavor                canon.Flavor
		children, utilities   bool
	}
	profiles := []auditProfile{{name: "DOC", repoName: "handbook", flavor: canon.Doc}}
	for _, stack := range canon.Stacks() {
		profiles = append(profiles,
			auditProfile{name: "CODE/" + stack, repoName: "widget", flavor: canon.Code, stack: stack},
			auditProfile{name: "CODE/" + stack + "/parent", repoName: "widget", flavor: canon.Code, stack: stack, children: true},
		)
		if canon.CanHaveUtilities(stack) {
			profiles = append(profiles, auditProfile{name: "CODE/" + stack + "/utilities", repoName: "widget", flavor: canon.Code, stack: stack, utilities: true})
		}
	}

	for _, profile := range profiles {
		t.Run(profile.name, func(t *testing.T) {
			var root string
			switch {
			case profile.children:
				root, _, _ = childAuditFixtureFor(t, profile.stack)
			case profile.utilities:
				root = utilityAuditFixtureFor(t, profile.stack)
			default:
				root = fixtureFor(t, profile.flavor, profile.stack)
			}
			for _, path := range mixedPaths {
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(path))); err == nil {
					addMixedReviewSentinels(t, root, path)
					coveredMixedPath[path] = true
				} else if !os.IsNotExist(err) {
					t.Fatal(err)
				}
			}
			replaceFileText(t, filepath.Join(root, "govna", "metadata.txt"), "canon_version = v"+canon.Version+"\n", "canon_version = v0.44.0\n")

			args := []string{"--repo-name", profile.repoName, "--flavor", strings.ToLower(string(profile.flavor))}
			if profile.flavor == canon.Code {
				args = append(args, "--stack", profile.stack)
			}
			if profile.utilities {
				args = append(args, "--with-utilities")
			}
			var stdout, stderr bytes.Buffer
			if code := Run(args, &stdout, &stderr, root, testProgramVersion); code != 0 || stderr.Len() != 0 {
				t.Fatalf("ordinary audit code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			if !strings.HasPrefix(stdout.String(), "Wrote govna/ac1-audit-v"+canon.Version+".md for review") || strings.HasPrefix(strings.TrimSpace(stdout.String()), "{") {
				t.Fatalf("ordinary audit output=%q", stdout.String())
			}

			acPath := filepath.Join(root, "govna", "ac1-audit-v"+canon.Version+".md")
			acBefore, err := os.ReadFile(acPath)
			if err != nil {
				t.Fatal(err)
			}
			if !emission.VerifyAuditBody(acBefore) || !strings.Contains(string(acBefore), "### Audit Review\n") {
				t.Fatalf("ordinary audit emitted an invalid review AC: %s", acBefore)
			}
			if got := strings.Contains(string(acBefore), "- Pass `--with-children` to that render"); got != profile.children {
				t.Errorf("emitted review AC names the child render option: got %v, want %v", got, profile.children)
			}
			if got := strings.Contains(string(acBefore), "- Pass `--with-utilities` to that render"); got != profile.utilities {
				t.Errorf("emitted review AC names the utility render option: got %v, want %v", got, profile.utilities)
			}
			for _, forbidden := range []string{"```diff", "companion review artifact", "<scratch>/diff"} {
				if strings.Contains(string(acBefore), forbidden) {
					t.Errorf("emitted review AC contains stored review material %q", forbidden)
				}
			}

			report, clean, err := inspect(Config{Flavor: strings.ToLower(string(profile.flavor)), Stack: profile.stack, RepoName: profile.repoName, Utilities: profile.utilities, DiffLines: 200, invocation: "govna audit"}, root)
			if err != nil || clean {
				t.Fatalf("post-emission inspection clean=%v err=%v", clean, err)
			}
			consumerBefore := snapshotConsumerTree(t, root)
			scratch, err := os.MkdirTemp("", "govna-audit-review-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(scratch)
			rel, err := filepath.Rel(root, scratch)
			if err != nil || rel == "." || !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				t.Fatalf("scratch directory is not outside consumer: root=%s scratch=%s rel=%s err=%v", root, scratch, rel, err)
			}

			renderArgs := []string{"--flavor", strings.ToLower(string(profile.flavor))}
			if profile.flavor == canon.Code {
				renderArgs = append(renderArgs, "--stack", profile.stack)
				if profile.stack == "Go" {
					renderArgs = append(renderArgs, "--module-path", "example.com/widget")
				}
				if profile.children {
					renderArgs = append(renderArgs, "--with-children")
				}
				if profile.utilities {
					renderArgs = append(renderArgs, "--with-utilities")
				}
			}
			renderArgs = append(renderArgs, scratch)
			var renderOut, renderErr bytes.Buffer
			if code := rendercmd.Run(renderArgs, &renderOut, &renderErr, root); code != 0 || renderErr.Len() != 0 {
				t.Fatalf("scratch render code=%d stdout=%q stderr=%q", code, renderOut.String(), renderErr.String())
			}
			baseline, err := os.ReadFile(filepath.Join(scratch, "govna", "canon-baseline.txt"))
			if err != nil {
				t.Fatal(err)
			}
			detailedVersion := []byte(fmt.Sprintf("Govna executable version: v%s\nEmbedded governance-file version (canon version): v%s\n", testProgramVersion, canon.Version))
			if !scratchReviewIdentityMatches(acBefore, detailedVersion, baseline) {
				t.Fatal("matching executable, marker, and rendered baseline identity was rejected")
			}

			reviewed := 0
			for _, file := range report.Files {
				if !auditReviewActionable(file) {
					continue
				}
				reviewed++
				assertAuditReviewPath(t, string(acBefore), root, scratch, file)
			}
			if reviewed == 0 {
				t.Fatal("ordinary audit fixture exposed no actionable review paths")
			}

			if err := os.RemoveAll(scratch); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(scratch); !os.IsNotExist(err) {
				t.Fatalf("scratch directory remains after review: %v", err)
			}
			assertConsumerTree(t, root, consumerBefore)
			acAfter, err := os.ReadFile(acPath)
			if err != nil || !bytes.Equal(acAfter, acBefore) {
				t.Fatalf("scratch review changed immutable AC: err=%v", err)
			}

			stdout.Reset()
			stderr.Reset()
			if code := Run(args, &stdout, &stderr, root, testProgramVersion); code != 0 || stderr.Len() != 0 {
				t.Fatalf("ordinary audit reuse code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			reused, err := os.ReadFile(acPath)
			if err != nil || !bytes.Equal(reused, acBefore) {
				t.Fatalf("ordinary audit did not reuse the immutable AC: err=%v", err)
			}
		})
	}
	for _, path := range mixedPaths {
		if !coveredMixedPath[path] {
			t.Errorf("ordinary audit profiles omitted registered mixed path %s", path)
		}
	}
}

func TestAuditReviewCanonZoneCommand(t *testing.T) {
	root := t.TempDir()
	left := filepath.Join(root, "left.md")
	right := filepath.Join(root, "right.md")
	boundary := "## Project Rules"

	t.Run("boundary line endings do not enter comparison", func(t *testing.T) {
		if err := os.WriteFile(left, []byte("same canon\n"+boundary+"\nleft tail\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(right, []byte("same canon\n"+boundary+"\r\nright tail\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		output, err := exec.Command("bash", "-c", auditReviewCanonZoneCommand(boundary, left, right)).CombinedOutput()
		if err != nil || len(output) != 0 {
			t.Fatalf("boundary-only line-ending difference entered canon comparison: err=%v output=%s", err, output)
		}
	})

	t.Run("canon bytes remain exact", func(t *testing.T) {
		if err := os.WriteFile(left, []byte("left canon\r\n"+boundary+"\nleft tail sentinel\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(right, []byte("right canon\n"+boundary+"\r\nright tail sentinel\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		output, err := exec.Command("bash", "-c", auditReviewCanonZoneCommand(boundary, left, right)).CombinedOutput()
		exitErr, differs := err.(*exec.ExitError)
		if !differs || exitErr.ExitCode() != 1 {
			t.Fatalf("canon difference status=%v output=%s", err, output)
		}
		text := string(output)
		for _, want := range []string{"left canon", "right canon"} {
			if !strings.Contains(text, want) {
				t.Errorf("canon comparison omits %q: %s", want, text)
			}
		}
		for _, forbidden := range []string{boundary, "left tail sentinel", "right tail sentinel"} {
			if strings.Contains(text, forbidden) {
				t.Errorf("canon comparison includes excluded %q: %s", forbidden, text)
			}
		}
	})
}

func TestAuditReviewMixedBoundaryBranches(t *testing.T) {
	for _, tc := range []struct {
		name, boundary string
		wantScoped     bool
	}{
		{name: "exact boundary", boundary: "## Project Rules", wantScoped: true},
		{name: "missing boundary"},
		{name: "altered boundary", boundary: "## Local Rules"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := FileResult{Path: "AGENTS.md", Classification: "ambiguity", Boundary: tc.boundary, canonPresent: true, targetInspected: true, targetPresent: true}
			var body strings.Builder
			writeAuditReview(&body, "Go", false, false, []FileResult{file})
			got := body.String()
			hasScoped := strings.Contains(got, "Compare the canon zone of `AGENTS.md` above exact boundary `## Project Rules`")
			if hasScoped != tc.wantScoped {
				t.Errorf("scoped comparison=%t want=%t: %s", hasScoped, tc.wantScoped, got)
			}
			hasWhole := strings.Contains(got, "Compare `AGENTS.md` with `diff -ru <scratch>/AGENTS.md AGENTS.md`.")
			if hasWhole == tc.wantScoped {
				t.Errorf("whole comparison=%t scoped=%t: %s", hasWhole, tc.wantScoped, got)
			}
		})
	}
}

func TestScratchReviewIdentityRejectsMismatches(t *testing.T) {
	ac := emission.AuditBody(testProgramVersion, canon.Version, []byte("# AC1 Example\n"))
	detailed := []byte(fmt.Sprintf("Govna executable version: v%s\nEmbedded governance-file version (canon version): v%s\n", testProgramVersion, canon.Version))
	baseline := []byte("govna-canon-baseline-v1\ncanon_version = v" + canon.Version + "\n")
	if !scratchReviewIdentityMatches(ac, detailed, baseline) {
		t.Fatal("matching review identity rejected")
	}
	for _, tc := range []struct {
		name                 string
		ac, detail, baseline []byte
	}{
		{name: "resolved executable", ac: ac, detail: bytes.Replace(detailed, []byte("v"+testProgramVersion), []byte("v0.0.0"), 1), baseline: baseline},
		{name: "embedded canon", ac: ac, detail: bytes.Replace(detailed, []byte("v"+canon.Version), []byte("v0.0.0"), 1), baseline: baseline},
		{name: "rendered baseline", ac: ac, detail: detailed, baseline: bytes.Replace(baseline, []byte("v"+canon.Version), []byte("v0.0.0"), 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if scratchReviewIdentityMatches(tc.ac, tc.detail, tc.baseline) {
				t.Fatal("mismatched review identity accepted")
			}
		})
	}
}

func TestAuditRejectsUnsupportedCODEStacks(t *testing.T) {
	for _, stack := range []string{"Java", "Node", "Python"} {
		t.Run(stack+" metadata", func(t *testing.T) {
			root := fixture(t)
			replaceFileText(t, filepath.Join(root, "govna", "metadata.txt"), "code_stack = Go\n", "code_stack = "+stack+"\n")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{"--json"}, &stdout, &stderr, root, testProgramVersion); code != 1 || !strings.Contains(stderr.String(), "use Go, Rust, or Swift") {
				t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
		})
		t.Run(stack+" explicit", func(t *testing.T) {
			root := fixture(t)
			var stdout, stderr bytes.Buffer
			if code := Run([]string{"--json", "--flavor", "code", "--stack", stack}, &stdout, &stderr, root, testProgramVersion); code != 1 || !strings.Contains(stderr.String(), "use Go, Rust, or Swift") {
				t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
		})
	}
}

func TestConsumerEquivalentAuditStateMatrix(t *testing.T) {
	root := fixture(t)
	replaceFileText(t, filepath.Join(root, "govna", "metadata.txt"), "canon_version = v"+canon.Version+"\n", "canon_version = v0.44.0\n")
	replaceFileText(t, filepath.Join(root, "README.md"), "Govna makes", "Consumer wording makes")
	replaceFileText(t, filepath.Join(root, "plan.md"), "# widget Plan", "# Consumer Plan")
	replaceFileText(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md", "# Consumer AGENTS.md")
	if err := os.Remove(filepath.Join(root, "govna", "audit.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "govna", "drift-scan.md"), []byte("retired local guidance\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "govna", "preserve.txt"), []byte("govna-preserve-v1\ngovna/development-cycle.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	replaceFileText(t, filepath.Join(root, "govna", "development-cycle.md"), "# Development Cycle", "# Preserved Development Cycle")
	if err := os.Symlink("AGENTS.md", filepath.Join(root, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	changelog := filepath.Join(root, "CHANGELOG.md")
	data, err := os.ReadFile(changelog)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, []byte("\n## Unreleased\n\npreserve govna/drift-scan.md\npreserve marker.md\n")...)
	if err := os.WriteFile(changelog, data, 0o644); err != nil {
		t.Fatal(err)
	}

	report, body := runAuditFixture(t, root, []string{"--json", "--flavor", "code", "--stack", "Go"})
	seen := map[string]bool{}
	forceSync := false
	for _, file := range report.Files {
		seen[file.Classification] = true
		forceSync = forceSync || file.EffectiveClassification == "force-sync"
	}
	for _, classification := range []string{"match", "expected-divergence", "preserve", "ambiguity", "clear-sync", "missing-in-target", "target-has-no-canon", "retired-link"} {
		if !seen[classification] {
			t.Errorf("consumer state matrix omits classification %s", classification)
		}
	}
	if !forceSync {
		t.Error("consumer state matrix omits force-sync")
	}
	for _, required := range []string{
		"update (sync)",
		"keep local (preserve)",
		"destination named in the response (migrate)",
		"remove (delete)",
		"convert the exact legacy phrase into `govna/preserve.txt`",
		"remove only the phrase",
		"Install `govna/audit.md` before retired-source routing for `govna/drift-scan.md`.",
		"Preserve the protected region in `AGENTS.md`",
		"Verify every applicable resolved-route AT for `govna/drift-scan.md` before legacy-phrase cleanup.",
		"Verify any repository-owned migration destination for `govna/drift-scan.md` matches the Director-stated result.",
		"### Retired Govna link\n\n- `CLAUDE.md` — delete the retired Govna link; Claude Code v2.1.277 or later reads `AGENTS.md` directly.\n",
		"Verify CLAUDE.md no longer exists.",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("consumer state AC omits %q", required)
		}
	}

	migrationRoot := fixture(t)
	if err := os.Remove(filepath.Join(migrationRoot, filepath.FromSlash(baselinePath))); err != nil {
		t.Fatal(err)
	}
	migration, migrationBody := runAuditFixture(t, migrationRoot, []string{"--json", "--flavor", "code", "--stack", "Go"})
	foundMigration := false
	for _, file := range migration.Files {
		foundMigration = foundMigration || file.Classification == "migration-required"
	}
	if !foundMigration || !strings.Contains(migrationBody, "### Required control files") {
		t.Fatal("consumer state matrix omits migration-required emission")
	}

	unresolvedRoot := fixture(t)
	replaceFileText(t, filepath.Join(unresolvedRoot, "govna", "metadata.txt"), "canon_version = v"+canon.Version+"\n", "canon_version = v0.44.0\n")
	if err := os.Remove(filepath.Join(unresolvedRoot, "go.mod")); err != nil {
		t.Fatal(err)
	}
	_, unresolvedBody := runAuditFixture(t, unresolvedRoot, []string{"--json", "--flavor", "code", "--stack", "Go"})
	for _, required := range []string{
		"**Repository check**: Which command should run after the selected file updates",
		"Choose the repository check in chat.",
		"Verify the chosen repository check succeeds before `govna/canon-baseline.txt` installation.",
	} {
		if !strings.Contains(unresolvedBody, required) {
			t.Errorf("consumer state unresolved-check AC omits %q", required)
		}
	}
}

func runAuditFixture(t *testing.T, root string, args []string) (Report, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(args, &stdout, &stderr, root, testProgramVersion); code != 0 || stderr.Len() != 0 {
		t.Fatalf("audit code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	var report Report
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("decode audit report: %v\n%s", err, stdout.String())
	}
	if report.Emitted == nil {
		return report, ""
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(report.Emitted.ACStub)))
	if err != nil {
		t.Fatal(err)
	}
	if !emission.VerifyAuditBody(data) {
		t.Fatal("emitted adoption AC failed its body guard")
	}
	return report, string(data)
}

func TestMissingFormatFileKeepsClassificationAndForcesSync(t *testing.T) {
	root := fixture(t)
	if err := os.Remove(filepath.Join(root, "govna", "ac-template.md")); err != nil {
		t.Fatal(err)
	}
	report, clean, err := inspect(Config{DiffLines: 200, invocation: "govna audit"}, root)
	if err != nil || clean {
		t.Fatalf("clean=%v err=%v", clean, err)
	}
	for _, file := range report.Files {
		if file.Path == "govna/ac-template.md" {
			if file.Classification != "missing-in-target" || !file.forceSync || file.EffectiveClassification != "force-sync" {
				t.Fatalf("file=%+v", file)
			}
			body := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", inferredBuildOutcome())
			if !strings.Contains(body, "### Files ready to update\n\n- `govna/ac-template.md` — `force-sync`: this file's governed structure always syncs to canon, regardless of local edits or the preserve list.") {
				t.Fatalf("routing=%s", body)
			}
			return
		}
	}
	t.Fatal("missing format file absent from report")
}

func TestAuditArgumentsAndPreconditions(t *testing.T) {
	for _, args := range [][]string{{"extra"}, {"--diff-lines", "0"}, {"--flavor", "bad"}, {"--stack", ""}} {
		var out, err bytes.Buffer
		if code := Run(args, &out, &err, t.TempDir(), testProgramVersion); code != 2 {
			t.Fatalf("args=%v code=%d stderr=%q", args, code, err.String())
		}
	}
	root := t.TempDir()
	var out, err bytes.Buffer
	if code := Run(nil, &out, &err, root, testProgramVersion); code != 1 || !strings.Contains(err.String(), "AGENTS.md") {
		t.Fatalf("code=%d stderr=%q", code, err.String())
	}
}

func TestAuditRejectsGovnaSourceCheckout(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module github.com/queone/govna\n\ngo 1.25\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "internal", "canon", "assets", "base"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "internal", "canon", "assets", "base", "AGENTS.md.tmpl"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "cmd", "govna"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "cmd", "govna", "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"ordinary audit", nil, "audit: an audit AC cannot be created inside the Govna source checkout at " + root + "; run this command from the target repository\n"},
		{"check mode", []string{"--check"}, "audit: check mode cannot run inside the Govna source checkout at " + root + "; run this command from the target repository\n"},
	} {
		var out, errBuf bytes.Buffer
		if code := Run(tc.args, &out, &errBuf, root, testProgramVersion); code != 1 || out.Len() != 0 {
			t.Fatalf("%s: code=%d stdout=%q stderr=%q", tc.name, code, out.String(), errBuf.String())
		}
		if errBuf.String() != tc.want {
			t.Fatalf("%s: stderr=%q want=%q", tc.name, errBuf.String(), tc.want)
		}
	}
}

func TestAuditMultipleStubsErrorHasPrefix(t *testing.T) {
	root := fixture(t)
	if err := os.Remove(filepath.Join(root, "govna", "ac-template.md")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ac1-audit-" + testCanonV + ".md", "ac2-audit-" + testCanonV + ".md"} {
		if err := os.WriteFile(filepath.Join(root, "govna", name), []byte("stub\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errBuf bytes.Buffer
	if code := Run(nil, &out, &errBuf, root, testProgramVersion); code != 1 {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	if !strings.HasPrefix(errBuf.String(), "audit: ") || !strings.Contains(errBuf.String(), "Govna found more than one generated audit AC") {
		t.Fatalf("stderr=%q", errBuf.String())
	}
}

func TestAuditDiffTruncationAndCrossFlavor(t *testing.T) {
	diff := diffText([]byte("a\nb\nc\n"), []byte("x\ny\nz\n"), "x", 3)
	if !strings.Contains(diff, "more lines truncated") {
		t.Fatalf("diff=%q", diff)
	}
	root := fixture(t)
	if err := os.WriteFile(filepath.Join(root, "govna", "release.md"), []byte("doc-only\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	files, _ := canon.Render(canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: "Go", ModulePath: "example.com/widget"})
	current := map[string][]byte{}
	for _, f := range files {
		current[f.Path] = f.Content
	}
	access, err := repository.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer access.Close()
	got, err := targetOnly(access, current, nil, canon.Code, "widget")
	if err != nil || got["govna/release.md"] != "present in other flavor canon" {
		t.Fatalf("target-only=%v err=%v", got, err)
	}
}

func TestTargetOnlyPreserveIsDurable(t *testing.T) {
	root := fixture(t)
	target := "govna/release.md"
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(target)), []byte("repository-owned release notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(preservePath)), []byte("govna-preserve-v1\n"+target+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for inspection := 1; inspection <= 2; inspection++ {
		report, clean, err := inspect(Config{DiffLines: 200, invocation: "govna audit"}, root)
		if err != nil || !clean {
			t.Fatalf("inspection %d clean=%v err=%v", inspection, clean, err)
		}
		file := reportFile(t, report, target)
		if file.Classification != "preserve" || actionable(file.Classification) || len(file.PreserveEntries) != 1 || file.PreserveEntries[0] != target {
			t.Fatalf("inspection %d target-only preserve=%+v", inspection, file)
		}
		encoded, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(encoded, []byte(`"relpath":"govna/release.md"`)) || !bytes.Contains(encoded, []byte(`"classification":"preserve"`)) {
			t.Fatalf("inspection %d JSON omits settled target-only file: %s", inspection, encoded)
		}
		body := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", inferredBuildOutcome())
		if strings.Contains(body, "**`govna/release.md`**:") {
			t.Fatalf("inspection %d repeated the settled routing question: %s", inspection, body)
		}
	}
}

func TestReplacementMissingRoutesAfterDirectUpdate(t *testing.T) {
	root := fixture(t)
	if err := os.Remove(filepath.Join(root, "govna", "audit.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "govna", "drift-scan.md"), []byte("retired local content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	report, clean, err := inspect(Config{DiffLines: 200, invocation: "govna audit"}, root)
	if err != nil || clean {
		t.Fatalf("clean=%v err=%v", clean, err)
	}
	if replacement := reportFile(t, report, "govna/audit.md"); replacement.Classification != "missing-in-target" {
		t.Fatalf("replacement=%+v", replacement)
	}
	retired := reportFile(t, report, "govna/drift-scan.md")
	if retired.Classification != "target-has-no-canon" || replacementMissingPath(retired) != "govna/audit.md" {
		t.Fatalf("retired=%+v", retired)
	}
	body := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", inferredBuildOutcome())
	install := "Install `govna/audit.md` before retired-source routing for `govna/drift-scan.md`."
	route := "Which action should Govna record after installing `govna/audit.md`: keep local (preserve), move content to a destination named in the response (migrate), or remove (delete)?"
	orderingAT := "Verify `govna/audit.md` matches its applicable rendered canon region before retired-source routing for `govna/drift-scan.md`."
	for _, want := range []string{"- `govna/audit.md` — `missing-in-target`", install, route, orderingAT} {
		if !strings.Contains(body, want) {
			t.Errorf("replacement route omits %q: %s", want, body)
		}
	}
	if strings.Index(body, install) > strings.Index(body, route) {
		t.Errorf("replacement installation is not ordered before retired-source routing: %s", body)
	}
	if strings.Contains(strings.ToLower(body), "restore") {
		t.Errorf("replacement-missing route still offers restore: %s", body)
	}
}

func TestRoutingCapabilityMatrixAndConditionalATs(t *testing.T) {
	report := Report{
		Header: Header{Flavor: "code", RepoName: "widget"},
		Files: []FileResult{
			{Path: "canon.md", Classification: "ambiguity", CanonReference: "govna @ " + testCanonV + ": canon.md"},
			{Path: "target.md", Classification: "target-has-no-canon", CanonReference: "present in prior canon baseline"},
			{Path: "govna/drift-scan.md", Classification: "target-has-no-canon", CanonReference: "retired canon path; replacement missing: govna/audit.md"},
			{Path: "legacy.md", Classification: "target-has-no-canon", CanonReference: "present in prior canon baseline", LegacyPreserveMarkers: []string{"preserve legacy.md"}},
			{Path: "marker.md", Classification: "ambiguity", LegacyPreserveMarkers: []string{"preserve marker.md"}, PreserveEntries: []string{"marker.md"}, legacyOnly: true, targetPresent: true, targetHash: "abc123"},
		},
	}
	body := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", inferredBuildOutcome())
	if again := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", inferredBuildOutcome()); again != body {
		t.Fatal("identical routing reports produced unstable emitted ATs")
	}
	if !strings.Contains(body, "- `marker.md` — `ambiguity`: the Director must choose whether to convert the exact legacy phrase or remove only that phrase.") {
		t.Errorf("marker-only classification explanation describes a file action: %s", body)
	}

	questions := map[string][]string{
		"canon.md":            {"update (sync)", "keep local (preserve)", "destination named in the response (migrate)", "remove (delete)"},
		"target.md":           {"keep local (preserve)", "destination named in the response (migrate)", "remove (delete)"},
		"govna/drift-scan.md": {"after installing `govna/audit.md`", "keep local (preserve)", "destination named in the response (migrate)", "remove (delete)"},
		"legacy.md":           {"keep local (preserve)", "destination named in the response (migrate)", "remove (delete)"},
		"marker.md":           {"convert the exact legacy phrase into `govna/preserve.txt`", "remove only the phrase"},
	}
	for path, required := range questions {
		line := lineContaining(t, body, "**`"+path+"`**:")
		for _, want := range required {
			if !strings.Contains(line, want) {
				t.Errorf("%s routing question omits %q: %s", path, want, line)
			}
		}
		if path != "canon.md" && strings.Contains(line, "update (sync)") {
			t.Errorf("%s routing question offers impossible sync: %s", path, line)
		}
	}
	if strings.Contains(strings.ToLower(body), "restore") {
		t.Errorf("routing matrix contains restore: %s", body)
	}

	for _, want := range []string{
		"Verify `canon.md` matches its applicable rendered canon region when its resolved action is sync.",
		"Verify `canon.md` is absent from `govna/preserve.txt` when its resolved action is sync.",
		"Verify `target.md` remains present when its resolved action is preserve.",
		"Verify `target.md` occurs exactly once in `govna/preserve.txt` when its resolved action is preserve.",
		"Verify `target.md` is absent when its resolved action is delete.",
		"Verify `target.md` is absent from `govna/preserve.txt` when its resolved action is delete.",
		"Verify the Director response names a migration destination for `target.md` when its resolved action is migrate.",
		"Verify `target.md` is absent unless the Director explicitly preserves it when its resolved action is migrate.",
		"Verify any canon-backed migration destination for `target.md` matches its applicable rendered canon region.",
		"Verify any repository-owned migration destination for `target.md` matches the Director-stated result.",
		"Verify `target.md` is absent from `govna/preserve.txt` when its resolved action is a canon-backed migration.",
		"Verify `govna/audit.md` matches its applicable rendered canon region before retired-source routing for `govna/drift-scan.md`.",
		"Convert `preserve legacy.md` into `govna/preserve.txt` for a preserve choice on `legacy.md`.",
		"Verify legacy-phrase cleanup for `legacy.md` starts only after every applicable target-state and registry-state AT passes.",
		"Verify the Unreleased CHANGELOG Summary changes only through exact removal of `preserve legacy.md` for `legacy.md`.",
		"Verify every CHANGELOG line outside the Unreleased Summary remains byte-identical for `legacy.md`.",
		"Verify every exact legacy phrase in `preserve legacy.md` is absent from the Unreleased CHANGELOG Summary after the resolved action for `legacy.md`.",
		"Verify `marker.md` remains byte-identical with SHA-256 `abc123` for every marker-only choice.",
		"Verify `marker.md` occurs exactly once in `govna/preserve.txt` when its marker-only action is convert.",
		"Verify `marker.md` remains in `govna/preserve.txt` when its marker-only action is remove.",
		"Verify every exact legacy phrase in `preserve marker.md` is absent from the Unreleased CHANGELOG Summary after the marker-only choice for `marker.md`.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("conditional routing ATs omit %q", want)
		}
	}
	if strings.Contains(body, "Verify `target.md` matches its applicable rendered canon region when its resolved action is sync.") {
		t.Errorf("target-only ATs include impossible sync: %s", body)
	}

	wantNumber := 1
	for line := range strings.SplitSeq(body, "\n") {
		if !strings.HasPrefix(line, "**AT") {
			continue
		}
		wantPrefix := fmt.Sprintf("**AT%d** ", wantNumber)
		if !strings.HasPrefix(line, wantPrefix) {
			t.Fatalf("unstable AT numbering at %q, want prefix %q", line, wantPrefix)
		}
		wantNumber++
	}
	if wantNumber == 2 {
		t.Fatal("routing report emitted no conditional ATs")
	}
}

func TestMarkerOnlyRoutingStateVariants(t *testing.T) {
	for _, tc := range []struct {
		name           string
		file           FileResult
		wantTargetAT   string
		wantRegistryAT string
	}{
		{
			name:           "absent target and registry",
			file:           FileResult{Path: "ghost.md", Classification: "ambiguity", LegacyPreserveMarkers: []string{"preserve ghost.md"}, legacyOnly: true},
			wantTargetAT:   "Verify `ghost.md` remains absent for every marker-only choice.",
			wantRegistryAT: "Verify `ghost.md` remains absent from `govna/preserve.txt` when its marker-only action is remove.",
		},
		{
			name:           "present target and registry",
			file:           FileResult{Path: "local.md", Classification: "ambiguity", LegacyPreserveMarkers: []string{"local.md: keep local"}, PreserveEntries: []string{"local.md"}, legacyOnly: true, targetPresent: true, targetHash: "abc123"},
			wantTargetAT:   "Verify `local.md` remains byte-identical with SHA-256 `abc123` for every marker-only choice.",
			wantRegistryAT: "Verify `local.md` remains in `govna/preserve.txt` when its marker-only action is remove.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := buildAC(Report{Header: Header{Flavor: "doc", RepoName: "handbook"}, Files: []FileResult{tc.file}}, "govna/ac1-audit-"+testCanonV+".md", notApplicableOutcome("`Not applicable`", "DOC fixture"))
			for _, want := range []string{tc.wantTargetAT, tc.wantRegistryAT, "occurs exactly once in `govna/preserve.txt` when its marker-only action is convert", "legacy-phrase cleanup for `" + tc.file.Path + "` starts only after every applicable target-state and registry-state AT passes", "Unreleased CHANGELOG Summary changes only through exact removal", "CHANGELOG line outside the Unreleased Summary remains byte-identical", "is absent from the Unreleased CHANGELOG Summary after the marker-only choice"} {
				if !strings.Contains(body, want) {
					t.Errorf("marker-only route omits %q: %s", want, body)
				}
			}
		})
	}
}

func TestMarkerOnlyClassificationUsesIndependentFileAction(t *testing.T) {
	writeLegacy := func(t *testing.T, root, phrase string) {
		t.Helper()
		content := "# Changelog\n\n## Unreleased\n\n- " + phrase + "\n"
		if err := os.WriteFile(filepath.Join(root, "CHANGELOG.md"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("matching canon target", func(t *testing.T) {
		root := fixture(t)
		writeLegacy(t, root, "preserve README.md")
		report, clean, err := inspect(Config{DiffLines: 200, invocation: "govna audit"}, root)
		if err != nil || clean {
			t.Fatalf("clean=%v err=%v", clean, err)
		}
		file := reportFile(t, report, "README.md")
		if !markerOnly(file) || !file.targetPresent || file.targetHash == "" || file.Classification != "ambiguity" {
			t.Fatalf("matching canon marker=%+v", file)
		}
		body := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", inferredBuildOutcome())
		line := lineContaining(t, body, "**`README.md`**:")
		if !strings.Contains(line, "convert the exact legacy phrase") || strings.Contains(line, "update (sync)") || strings.Contains(line, "migrate") {
			t.Fatalf("matching canon marker route=%s", line)
		}
	})

	t.Run("independently actionable target", func(t *testing.T) {
		root := fixture(t)
		if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("repository edit\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		writeLegacy(t, root, "preserve README.md")
		report, clean, err := inspect(Config{DiffLines: 200, invocation: "govna audit"}, root)
		if err != nil || clean {
			t.Fatalf("clean=%v err=%v", clean, err)
		}
		file := reportFile(t, report, "README.md")
		if markerOnly(file) || file.Classification != "ambiguity" {
			t.Fatalf("actionable canon marker=%+v", file)
		}
		body := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", inferredBuildOutcome())
		line := lineContaining(t, body, "**`README.md`**:")
		for _, want := range []string{"update (sync)", "keep local (preserve)", "destination named in the response (migrate)", "remove (delete)"} {
			if !strings.Contains(line, want) {
				t.Errorf("actionable marker route omits %q: %s", want, line)
			}
		}
		if !strings.Contains(body, "Convert `preserve README.md` into `govna/preserve.txt` for a preserve choice on `README.md`.") {
			t.Errorf("actionable marker omits preserve conversion: %s", body)
		}
	})

	t.Run("missing actionable target", func(t *testing.T) {
		root := fixture(t)
		if err := os.Remove(filepath.Join(root, "README.md")); err != nil {
			t.Fatal(err)
		}
		writeLegacy(t, root, "preserve README.md")
		report, clean, err := inspect(Config{DiffLines: 200, invocation: "govna audit"}, root)
		if err != nil || clean {
			t.Fatalf("clean=%v err=%v", clean, err)
		}
		file := reportFile(t, report, "README.md")
		if markerOnly(file) || file.Classification != "ambiguity" || file.targetPresent || !file.targetInspected {
			t.Fatalf("missing actionable marker=%+v", file)
		}
		body := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", inferredBuildOutcome())
		if !strings.Contains(body, "- Compare `README.md` with `diff -u /dev/null <scratch>/README.md`.") || strings.Contains(body, "diff -ru <scratch>/README.md README.md") {
			t.Fatalf("missing target has invalid Audit Review command: %s", body)
		}
	})

	t.Run("settled target-only preserve", func(t *testing.T) {
		root := fixture(t)
		target := "govna/release.md"
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(target)), []byte("repository-owned release notes\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(preservePath)), []byte("govna-preserve-v1\n"+target+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		originalChangeLog, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
		if err != nil {
			t.Fatal(err)
		}
		writeLegacy(t, root, "preserve "+target)
		report, clean, err := inspect(Config{DiffLines: 200, invocation: "govna audit"}, root)
		if err != nil || clean {
			t.Fatalf("clean=%v err=%v", clean, err)
		}
		file := reportFile(t, report, target)
		if !markerOnly(file) || len(file.PreserveEntries) != 1 || file.PreserveEntries[0] != target {
			t.Fatalf("settled target-only marker=%+v", file)
		}
		body := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", inferredBuildOutcome())
		line := lineContaining(t, body, "**`"+target+"`**:")
		if !strings.Contains(line, "convert the exact legacy phrase") || strings.Contains(line, "migrate") {
			t.Fatalf("settled target-only marker route=%s", line)
		}
		if err := os.WriteFile(filepath.Join(root, "CHANGELOG.md"), originalChangeLog, 0o644); err != nil {
			t.Fatal(err)
		}
		second, settled, err := inspect(Config{DiffLines: 200, invocation: "govna audit"}, root)
		if err != nil || !settled {
			t.Fatalf("second inspection settled=%v err=%v", settled, err)
		}
		if got := reportFile(t, second, target); got.Classification != "preserve" || actionable(got.Classification) {
			t.Fatalf("second inspection target=%+v", got)
		}
	})
}

func TestDocDotfileAuditRegression(t *testing.T) {
	root := renderedFixture(t, canon.Doc, "")
	git(t, root, "init", "-q")
	git(t, root, "config", "user.email", "fixture@example.invalid")
	git(t, root, "config", "user.name", "Fixture")
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "govna apply")

	intended, err := os.ReadFile(filepath.Join("..", "canon", "assets", "overlays", "doc", "files", ".gitignore.tmpl"))
	if err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actual, intended) {
		t.Fatalf("DOC fixture .gitignore differs from intended source\ngot:\n%s\nwant:\n%s", actual, intended)
	}
	baselineData, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(baselinePath)))
	if err != nil {
		t.Fatal(err)
	}
	prior, err := parseBaseline(baselineData, canon.Doc)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := prior.Entries[".gitignore"]; !ok {
		t.Fatal("DOC prior baseline omits .gitignore")
	}
	report, clean, err := inspect(Config{RepoName: "widget", DiffLines: 200, invocation: "govna audit --repo-name widget"}, root)
	if err != nil || !clean {
		t.Fatalf("DOC inspect clean=%v err=%v report=%+v", clean, err, report)
	}
	ignore := reportFile(t, report, ".gitignore")
	if ignore.Classification != "match" || ignore.CanonReference == "" {
		t.Fatalf("DOC .gitignore classification=%+v", ignore)
	}
	body := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", notApplicableOutcome("`Not applicable`", "DOC fixture"))
	if strings.Contains(body, "**`.gitignore`**:") || strings.Contains(body, "unresolved rendered reference") {
		t.Fatalf("DOC .gitignore produced impossible routing: %s", body)
	}
}

func TestAuditGoldens(t *testing.T) {
	report := Report{
		Header: Header{Invocation: "govna audit --repo-name widget", CanonSHA: testCanonV, Target: "<TARGET>", Flavor: "code", FlavorSource: "explicit", RepoName: "widget", CanonVersion: "v0.28.0", CodeStack: "Go"},
		Files: []FileResult{
			{Path: "README.md", Classification: "clear-sync", PriorCommits: []string{"abc123"}, CanonReference: "govna @ " + testCanonV + ": README.md", CompareCommand: "compare the embedded Govna file with the repository file: README.md"},
			{Path: "govna/canon-baseline.txt", Classification: "clear-sync", CanonReference: "generated baseline manifest", CompareCommand: "compare generated baseline with target govna/canon-baseline.txt"},
			{Path: "local.md", Classification: "target-has-no-canon", CanonReference: "name-referenced from divergent governed file", CompareCommand: "review local.md because it is not in the selected embedded Govna files"},
			{Path: "plan.md", Classification: "expected-divergence"},
		},
		Emitted: &Emitted{ACStub: "govna/ac7-audit-" + testCanonV + ".md"},
	}
	markdown, err := os.ReadFile("testdata/actionable-golden.md")
	markdown = bytes.ReplaceAll(markdown, []byte("{{CANON_VERSION}}"), []byte(testCanonV))
	if err != nil {
		t.Fatal(err)
	}
	if got := buildAC(report, report.Emitted.ACStub, inferredBuildOutcome()); got != string(markdown) {
		t.Fatalf("markdown golden mismatch\n%s", got)
	}
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(report); err != nil {
		t.Fatal(err)
	}
	jsonGolden, err := os.ReadFile("testdata/actionable-golden.json")
	jsonGolden = bytes.ReplaceAll(jsonGolden, []byte("{{CANON_VERSION}}"), []byte(testCanonV))
	if err != nil {
		t.Fatal(err)
	}
	if encoded.String() != string(jsonGolden) {
		t.Fatalf("JSON golden mismatch\n%s", encoded.String())
	}
}

func TestExistingAndMissingBaselineClassification(t *testing.T) {
	t.Run("existing stale baseline is sync", func(t *testing.T) {
		root := fixture(t)
		path := filepath.Join(root, filepath.FromSlash(baselinePath))
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		data = bytes.Replace(data, []byte("canon_version = "+testCanonV+"\n"), []byte("canon_version = v0.41.0\n"), 1)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		report, clean, err := inspect(Config{DiffLines: 200, invocation: "govna audit"}, root)
		if err != nil || clean {
			t.Fatalf("clean=%v err=%v", clean, err)
		}
		baseline := reportFile(t, report, baselinePath)
		if baseline.Classification != "clear-sync" {
			t.Fatalf("baseline=%+v", baseline)
		}
		disposition := validationDisposition(root, report)
		if disposition.kind != validationInferred || !strings.Contains(disposition.evidence, "`./build.sh`") {
			t.Fatalf("validation disposition=%+v", disposition)
		}
		body := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", disposition)
		if !strings.Contains(body, "### Files ready to update\n\n- `govna/canon-baseline.txt` — `clear-sync`: the file still matches the previously installed Govna version and is safe to update.") || !strings.Contains(body, "## Migration findings\n\n- None.") {
			t.Fatalf("body=%s", body)
		}
	})
	t.Run("missing baseline is migration", func(t *testing.T) {
		root := fixture(t)
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(baselinePath))); err != nil {
			t.Fatal(err)
		}
		report, clean, err := inspect(Config{DiffLines: 200, invocation: "govna audit"}, root)
		if err != nil || clean {
			t.Fatalf("clean=%v err=%v", clean, err)
		}
		baseline := reportFile(t, report, baselinePath)
		if baseline.Classification != "migration-required" {
			t.Fatalf("baseline=%+v", baseline)
		}
		body := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", inferredBuildOutcome())
		want := "- Write `govna/canon-baseline.txt` from the scratch render only after every other applicable acceptance test and routing outcome passes and the resolved repository check succeeds or its `Not applicable` evidence holds."
		if !strings.Contains(body, want) {
			t.Fatalf("body=%s", body)
		}
	})
}

func TestValidationManifestReachability(t *testing.T) {
	for _, tc := range []struct {
		name, stack, manifest string
	}{
		{"go", "Go", "go.mod"},
		{"rust", "Rust", "Cargo.toml"},
		{"swift", "Swift", "Package.swift"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, tc.manifest), []byte("fixture\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if !stackManifestReachable(root, tc.stack) {
				t.Fatalf("%s manifest %s is not reachable", tc.stack, tc.manifest)
			}
		})
	}

	for _, tc := range []struct {
		name, stack, manifest string
		directory             bool
	}{
		{"missing", "Go", "", false},
		{"directory", "Go", "go.mod", true},
		{"other stack only", "Go", "Cargo.toml", false},
		{"terraform directory", "Terraform", "main.tf", true},
		{"retired terraform lock", "Terraform", ".terraform.lock.hcl", false},
		{"retired terraform source", "Terraform", "main.tf", false},
		{"unsupported Node", "Node", "package.json", false},
		{"unsupported Python", "Python", "pyproject.toml", false},
		{"unsupported Java", "Java", "pom.xml", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.manifest != "" {
				path := filepath.Join(root, tc.manifest)
				var err error
				if tc.directory {
					err = os.Mkdir(path, 0o755)
				} else {
					err = os.WriteFile(path, []byte("fixture\n"), 0o644)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			if stackManifestReachable(root, tc.stack) {
				t.Fatalf("%s accepted invalid manifest evidence %q", tc.stack, tc.manifest)
			}
		})
	}
}

func TestValidationStackSelectionSources(t *testing.T) {
	for _, tc := range []struct {
		name       string
		configure  func(*testing.T, string) Config
		wantHeader string
	}{
		{
			name: "explicit",
			configure: func(t *testing.T, root string) Config {
				replaceFileText(t, filepath.Join(root, "govna", "metadata.txt"), "code_stack = Go\n", "code_stack = Rust\n")
				return Config{Flavor: "code", Stack: "Go", RepoName: "widget", DiffLines: 200, invocation: "govna audit --flavor code --stack Go"}
			},
			wantHeader: "Rust",
		},
		{
			name: "metadata",
			configure: func(_ *testing.T, _ string) Config {
				return Config{DiffLines: 200, invocation: "govna audit"}
			},
			wantHeader: "Go",
		},
		{
			name: "manifest",
			configure: func(t *testing.T, root string) Config {
				if err := os.Remove(filepath.Join(root, "govna", "metadata.txt")); err != nil {
					t.Fatal(err)
				}
				return Config{Flavor: "code", RepoName: "widget", DiffLines: 200, invocation: "govna audit --flavor code"}
			},
			wantHeader: "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t)
			makeBaselineStale(t, root)
			cfg := tc.configure(t, root)
			report, clean, err := inspect(cfg, root)
			if err != nil || clean {
				t.Fatalf("clean=%v err=%v", clean, err)
			}
			if report.Header.CodeStack != tc.wantHeader {
				t.Fatalf("public code_stack=%q want=%q", report.Header.CodeStack, tc.wantHeader)
			}
			outcome := validationDisposition(root, report)
			if outcome.kind != validationInferred || outcome.evidence != inferredBuildOutcome().evidence {
				t.Fatalf("validation outcome=%+v", outcome)
			}
			encoded, err := json.Marshal(report)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(encoded, []byte("selectedStack")) || bytes.Contains(encoded, []byte("selected_stack")) {
				t.Fatalf("private selected stack leaked into JSON: %s", encoded)
			}
		})
	}
}

func TestValidationEvidenceOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*testing.T, string)
	}{
		{
			name: "missing selected manifest",
			mutate: func(t *testing.T, root string) {
				if err := os.Remove(filepath.Join(root, "go.mod")); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "directory selected manifest",
			mutate: func(t *testing.T, root string) {
				if err := os.Remove(filepath.Join(root, "go.mod")); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(filepath.Join(root, "go.mod"), 0o755); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "other stack only",
			mutate: func(t *testing.T, root string) {
				if err := os.Remove(filepath.Join(root, "go.mod")); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, "Cargo.toml"), []byte("[package]\nname = \"widget\"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t)
			makeBaselineStale(t, root)
			tc.mutate(t, root)
			report, clean, err := inspect(Config{Flavor: "code", Stack: "Go", RepoName: "widget", DiffLines: 200, invocation: "govna audit --flavor code --stack Go"}, root)
			if err != nil || clean {
				t.Fatalf("clean=%v err=%v", clean, err)
			}
			if outcome := validationDisposition(root, report); outcome.kind != validationUnresolved {
				t.Fatalf("validation outcome=%+v", outcome)
			}
		})
	}

	t.Run("exact declarations", func(t *testing.T) {
		root := fixture(t)
		makeBaselineStale(t, root)
		report, _, err := inspect(Config{DiffLines: 200, invocation: "govna audit"}, root)
		if err != nil {
			t.Fatal(err)
		}
		replaceFileText(t, filepath.Join(root, "AGENTS.md"), "- Run `./build.sh` as the first validation command", "- Run `make` as the first validation command")
		if outcome := validationDisposition(root, report); outcome.kind != validationUnresolved {
			t.Fatalf("validation outcome=%+v", outcome)
		}
	})

	t.Run("regular build file", func(t *testing.T) {
		root := fixture(t)
		makeBaselineStale(t, root)
		report, _, err := inspect(Config{DiffLines: 200, invocation: "govna audit"}, root)
		if err != nil {
			t.Fatal(err)
		}
		build := filepath.Join(root, "build.sh")
		if err := os.Remove(build); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(build, 0o755); err != nil {
			t.Fatal(err)
		}
		if outcome := validationDisposition(root, report); outcome.kind != validationUnresolved {
			t.Fatalf("validation outcome=%+v", outcome)
		}
	})

	t.Run("no baseline update", func(t *testing.T) {
		outcome := validationDisposition(t.TempDir(), Report{Header: Header{Flavor: "code"}, selectedStack: "Go"})
		if outcome.kind != validationNotApplicable || outcome.evidence != "`Not applicable` because no baseline migration is present" || outcome.reason != "no baseline migration is present" {
			t.Fatalf("validation outcome=%+v", outcome)
		}
	})

	t.Run("doc evidence", func(t *testing.T) {
		root := renderedFixture(t, canon.Doc, "")
		report := Report{Header: Header{Flavor: "doc"}, Files: []FileResult{{Path: baselinePath, Classification: "clear-sync"}}}
		outcome := validationDisposition(root, report)
		if outcome.kind != validationNotApplicable || outcome.evidence != "`Not applicable` inferred from exact DOC governance evidence" || outcome.reason != "inferred from exact DOC governance evidence" {
			t.Fatalf("validation outcome=%+v", outcome)
		}
		replaceFileText(t, filepath.Join(root, "govna", "release.md"), "define no automated content-validation command.", "define repository content validation locally.")
		if outcome := validationDisposition(root, report); outcome.kind != validationUnresolved {
			t.Fatalf("validation outcome=%+v", outcome)
		}
	})
}

func TestUnresolvedValidationGolden(t *testing.T) {
	root := fixture(t)
	makeBaselineStale(t, root)
	if err := os.Remove(filepath.Join(root, "go.mod")); err != nil {
		t.Fatal(err)
	}
	inspected, _, err := inspect(Config{Flavor: "code", Stack: "Go", RepoName: "widget", DiffLines: 200, invocation: "govna audit --flavor code --stack Go"}, root)
	if err != nil {
		t.Fatal(err)
	}
	outcome := validationDisposition(root, inspected)
	if outcome.kind != validationUnresolved {
		t.Fatalf("validation outcome=%+v", outcome)
	}
	report := Report{
		Header: Header{Flavor: "code", RepoName: "widget"},
		Files: []FileResult{
			{Path: "AGENTS.md", Classification: "clear-sync", Boundary: "## Project Rules", protectedHash: "abc123"},
			{Path: baselinePath, Classification: "clear-sync"},
			{Path: "local.md", Classification: "ambiguity"},
			{Path: "plan.md", Classification: "preserve"},
		},
	}
	body := buildAC(report, "govna/ac7-audit-"+testCanonV+".md", outcome)
	want, err := os.ReadFile("testdata/unresolved-validation-golden.md")
	want = bytes.ReplaceAll(want, []byte("{{CANON_VERSION}}"), []byte(testCanonV))
	if err != nil {
		t.Fatal(err)
	}
	if body != string(want) {
		t.Fatalf("unresolved validation golden mismatch\n%s", body)
	}
	ordered := []string{
		"1. **`local.md`**: Which action should Govna record: update (sync), keep local (preserve), move content to a destination named in the response (migrate), or remove (delete)?",
		"2. **Repository check**: Which command should run after the selected file updates, or what repository evidence shows that no command applies?",
		"Preserve the protected region in `AGENTS.md` from `## Project Rules` through EOF with SHA-256 `abc123` for any update choice.",
		"Choose the repository check in chat.",
		"Verify the chosen repository check succeeds before `govna/canon-baseline.txt` installation.",
		"Verify the final file update installed `govna/canon-baseline.txt` from the same temporary render.",
	}
	position := -1
	for _, text := range ordered {
		next := strings.Index(body, text)
		if next <= position {
			t.Fatalf("unresolved instruction %q is missing or out of order: %s", text, body)
		}
		position = next
	}
	if strings.Contains(body, "Repository check**: `./build.sh`") {
		t.Fatalf("unresolved validation was hard-coded: %s", body)
	}
}

func TestInferredValidationOmitsManualRouting(t *testing.T) {
	report := Report{Header: Header{Flavor: "code", RepoName: "widget"}, Files: []FileResult{{Path: baselinePath, Classification: "clear-sync"}}}
	code := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", inferredBuildOutcome())
	for _, absent := range []string{"**Repository check**:", "Choose the repository check in chat."} {
		if strings.Contains(code, absent) {
			t.Fatalf("inferred CODE emission contains %q: %s", absent, code)
		}
	}
	report.Header.Flavor = "doc"
	doc := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", notApplicableOutcome("`Not applicable` inferred from exact DOC governance evidence", "inferred from exact DOC governance evidence"))
	for _, absent := range []string{"**Repository check**:", "Choose the repository check in chat."} {
		if strings.Contains(doc, absent) {
			t.Fatalf("inferred DOC emission contains %q: %s", absent, doc)
		}
	}
}

func TestEmittedSummaryAndFlavorInstructions(t *testing.T) {
	report := Report{Header: Header{Flavor: "code", RepoName: "widget"}, Files: []FileResult{{Path: "README.md", Classification: "clear-sync"}, {Path: "local.md", Classification: "ambiguity"}, {Path: "plan.md", Classification: "preserve"}}}
	body := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", inferredBuildOutcome())
	wantPrefix := "# AC1 Adopt Govna Governance Files " + testCanonV + "\n\n## Summary\n\nThis AC updates `widget` to Govna's embedded governance files (canon " + testCanonV + "). The result label (classification) beside each path explains why Govna can update it, must leave it unchanged, or needs a Director choice. Installing the selected updates is the adoption step.\n\nGovna found 1 file ready to update, 0 required control files to add, 1 file needing a Director decision, and 1 file that will stay unchanged.\n\n## In Scope"
	if !strings.HasPrefix(body, wantPrefix) {
		t.Fatalf("summary=%s", body)
	}
	if strings.Contains(body, "Review Govna File Updates") {
		t.Fatalf("emitted title is not adoption-specific: %s", body)
	}
	reachability := "Confirm each file selected for update exists in the selected CODE render."
	if !strings.Contains(body, reachability) {
		t.Fatalf("CODE instruction missing: %s", body)
	}
	report.Header.Flavor = "doc"
	doc := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", notApplicableOutcome("`Not applicable`", ""))
	if !strings.HasPrefix(doc, wantPrefix) {
		t.Fatalf("DOC summary=%s", doc)
	}
	if strings.Contains(doc, reachability) {
		t.Fatalf("DOC contains CODE instruction: %s", doc)
	}
	if strings.Contains(doc, "installation ().") || !strings.Contains(doc, "installation (no reason recorded).") {
		t.Fatalf("empty NotApplicable reason did not render the fallback phrase: %s", doc)
	}

	pluralReport := Report{
		Header: Header{Flavor: "code", RepoName: "widget"},
		Files: []FileResult{
			{Path: "README.md", Classification: "clear-sync"},
			{Path: baselinePath, Classification: "clear-sync"},
			{Path: "govna/metadata.txt", Classification: "migration-required"},
			{Path: "local.md", Classification: "preserve"},
			{Path: "plan.md", Classification: "expected-divergence"},
		},
	}
	plural := buildAC(pluralReport, "govna/ac2-audit-"+testCanonV+".md", inferredBuildOutcome())
	wantCounts := "Govna found 2 files ready to update, 1 required control file to add, 0 files needing a Director decision, and 2 files that will stay unchanged.\n\n## In Scope"
	if !strings.Contains(plural, wantCounts) {
		t.Fatalf("plural summary=%s", plural)
	}
}

func TestGeneratedInstructionBranches(t *testing.T) {
	report := Report{
		Header: Header{Flavor: "code", RepoName: "widget"},
		Files: []FileResult{
			{Path: "AGENTS.md", Classification: "ambiguity", Boundary: "## Project Rules", protectedHash: "abc123", forceSync: true, CanonReference: "govna @ " + testCanonV + ": AGENTS.md", LegacyPreserveMarkers: []string{"do not sync AGENTS.md"}},
			{Path: baselinePath, Classification: "migration-required"},
			{Path: "govna/metadata.txt", Classification: "migration-required"},
			{Path: "govna/other.md", Classification: "migration-required"},
			{Path: "local.md", Classification: "ambiguity", CanonReference: "govna @ " + testCanonV + ": local.md", LegacyPreserveMarkers: []string{"preserve local.md"}},
		},
	}
	body := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", inferredBuildOutcome())
	for _, want := range []string{
		"- Confirm each file selected for update exists in the selected CODE render.",
		"- Apply each Director choice only to its authorized file region.",
		"- Verify every applicable direct-update AT for `AGENTS.md` before legacy-phrase cleanup.",
		"- Remove `do not sync AGENTS.md` from `CHANGELOG.md` after resolved-state verification for `AGENTS.md`.",
		"- Convert `preserve local.md` into `govna/preserve.txt` for a preserve choice on `local.md`.",
		"- Verify every applicable resolved-route AT for `local.md` before legacy-phrase cleanup.",
		"- Remove `preserve local.md` from `CHANGELOG.md` after resolved-state verification for `local.md`.",
		"- Write `govna/canon-baseline.txt` from the final temporary render as the last file update.",
		"- Create `govna/metadata.txt` from the selected temporary render before `govna/canon-baseline.txt` installation.",
		"- Create `govna/other.md` from the selected temporary render.",
		"Preserve the protected region in `AGENTS.md` from `## Project Rules` through EOF with SHA-256 `abc123` for any update choice.",
		"Verify `AGENTS.md` matches its applicable rendered canon region when its resolved action is sync.",
		"Verify `AGENTS.md` is absent from `govna/preserve.txt` when its resolved action is sync.",
		"Verify legacy-phrase cleanup for `AGENTS.md` starts only after every applicable target-state and registry-state AT passes.",
		"Verify the Unreleased CHANGELOG Summary changes only through exact removal of `do not sync AGENTS.md` for `AGENTS.md`.",
		"Verify every CHANGELOG line outside the Unreleased Summary remains byte-identical for `AGENTS.md`.",
		"Verify every exact legacy phrase in `do not sync AGENTS.md` is absent from the Unreleased CHANGELOG Summary after the resolved action for `AGENTS.md`.",
		"Verify the final file update installed `govna/canon-baseline.txt` from the same temporary render.",
		"`PENDING` — immutable audit emission; workflow state is tracked in the active session.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("audit body omits %q", want)
		}
	}
	legacyIndex := strings.Index(body, "Convert `preserve local.md`")
	routingIndex := strings.Index(body, "### Routing Decisions")
	if legacyIndex < 0 || routingIndex < 0 || legacyIndex > routingIndex {
		t.Errorf("legacy instruction is not under Adoption Instructions before routing: %s", body)
	}
	for _, invalid := range []string{"When `AGENTS.md` is synced", "Install and verify", "Resolve the legacy preserve phrase", "before applying changes", "restore"} {
		if strings.Contains(body, invalid) {
			t.Errorf("audit body retains invalid text %q", invalid)
		}
	}
	report.Header.Flavor = "doc"
	if doc := buildAC(report, "govna/ac1-audit-"+testCanonV+".md", notApplicableOutcome("`Not applicable`", "")); strings.Contains(doc, "selected CODE render") {
		t.Errorf("DOC body contains CODE reachability instruction: %s", doc)
	}
}

func TestClassificationExplanationsAndPlainTallies(t *testing.T) {
	meanings := map[string]string{
		"match":               "the file already needs no Govna update",
		"missing-in-target":   "a file from current Govna rules is missing from the repository",
		"expected-divergence": "the repository is expected to keep its own version of this file",
		"preserve":            "the preserve list says to keep the repository's version",
		"clear-sync":          "the file still matches the previously installed Govna version and is safe to update",
		"ambiguity":           "Govna cannot safely choose between updating and keeping the file",
		"target-has-no-canon": "the file is absent from the selected current canon but specific repository evidence connects it to Govna",
		"migration-required":  "a required Govna control file is missing and must be added through the AC",
		"retired-link":        "a Govna link that Claude Code no longer needs and the AC deletes",
	}
	if got, want := classificationMeaning("force-sync"), "this file's governed structure always syncs to canon, regardless of local edits or the preserve list"; got != want {
		t.Errorf("force-sync meaning=%q want=%q", got, want)
	}
	var files []FileResult
	for classification, meaning := range meanings {
		if got := classificationMeaning(classification); got != meaning {
			t.Errorf("%s meaning=%q want=%q", classification, got, meaning)
		}
		files = append(files, FileResult{Classification: classification})
	}
	// A force-synced file must tally under "force-sync" regardless of its underlying Classification.
	files = append(files, FileResult{Classification: "preserve", forceSync: true})
	tally := plainTally(files)
	for _, label := range []string{
		"1 file needs no update",
		"1 expected local difference",
		"1 file kept by Director choice",
		"1 file needs a Director choice",
		"1 file is safe to update",
		"1 missing Govna file",
		"1 Govna-linked extra file",
		"1 missing required control file",
		"1 retired Govna link",
		"1 file always synced regardless of local edits",
	} {
		if !strings.Contains(tally, label) {
			t.Errorf("plain tally %q omits %q", tally, label)
		}
	}
}

func TestComparisonDescriptionsExplainTheFileState(t *testing.T) {
	for _, tc := range []struct {
		classification string
		want           string
	}{
		{"match", "matches the embedded Govna file: README.md"},
		{"missing-in-target", "repository is missing README.md; compare it with the embedded Govna file"},
		{"target-has-no-canon", "review README.md because it is not in the selected embedded Govna files"},
		{"ambiguity", "compare the embedded Govna file with the repository file: README.md"},
	} {
		if got := comparisonDescription(FileResult{Classification: tc.classification}, "README.md"); got != tc.want {
			t.Errorf("%s description=%q want=%q", tc.classification, got, tc.want)
		}
	}
}

func reportFile(t *testing.T, report Report, path string) FileResult {
	t.Helper()
	for _, file := range report.Files {
		if file.Path == path {
			return file
		}
	}
	t.Fatalf("report omits %s", path)
	return FileResult{}
}

func lineContaining(t *testing.T, body, needle string) string {
	t.Helper()
	for line := range strings.SplitSeq(body, "\n") {
		if strings.Contains(line, needle) {
			return line
		}
	}
	t.Fatalf("body omits line containing %q", needle)
	return ""
}

func makeBaselineStale(t *testing.T, root string) {
	t.Helper()
	replaceFileText(t, filepath.Join(root, filepath.FromSlash(baselinePath)), "canon_version = v"+canon.Version+"\n", "canon_version = v0.1.0\n")
}

func replaceFileText(t *testing.T, path, old, replacement string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(data), old, replacement, 1)
	if updated == string(data) {
		t.Fatalf("%s omits replacement source %q", path, old)
	}
	if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}
}

func addMixedReviewSentinels(t *testing.T, root, path string) {
	t.Helper()
	filePath := filepath.Join(root, filepath.FromSlash(path))
	content, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, valid := canon.ComparisonRegion(path, content); !valid {
		t.Fatalf("%s lacks its registered boundary", path)
	}
	updated := append([]byte("canon-zone-sentinel:"+path+"\n"), content...)
	if len(updated) > 0 && updated[len(updated)-1] != '\n' {
		updated = append(updated, '\n')
	}
	updated = append(updated, []byte("repository-owned-tail-sentinel:"+path+"\n")...)
	if err := os.WriteFile(filePath, updated, 0o644); err != nil {
		t.Fatal(err)
	}
}

func renderedFixture(t *testing.T, flavor canon.Flavor, stack string) string {
	t.Helper()
	root := t.TempDir()
	files, err := canon.Render(canon.Config{Flavor: flavor, RepoName: "widget", Stack: stack})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		path := filepath.Join(root, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, file.Content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func auditReviewActionable(file FileResult) bool {
	if file.forceSync {
		return true
	}
	switch file.Classification {
	case "clear-sync", "missing-in-target", "migration-required", "ambiguity", "target-has-no-canon":
		return true
	default:
		return false
	}
}

func assertAuditReviewPath(t *testing.T, body, root, scratch string, file FileResult) {
	t.Helper()
	var instruction string
	var command *exec.Cmd
	canonZoneOnly := false
	switch {
	case !auditReviewCanonPresent(file):
		instruction = fmt.Sprintf("- Verify `%s` is absent from the selected scratch render with `test ! -e <scratch>/%s`.", file.Path, file.Path)
		if _, err := os.Lstat(filepath.Join(scratch, filepath.FromSlash(file.Path))); !os.IsNotExist(err) {
			t.Fatalf("target-only path %s unexpectedly exists in scratch render: %v", file.Path, err)
		}
	case !auditReviewTargetPresent(file):
		instruction = fmt.Sprintf("- Compare `%s` with `diff -u /dev/null <scratch>/%s`.", file.Path, file.Path)
		command = exec.Command("diff", "-u", "/dev/null", filepath.Join(scratch, filepath.FromSlash(file.Path)))
	case auditReviewHasExactBoundary(file):
		placeholderCommand := auditReviewCanonZoneCommand(file.Boundary, "<scratch>/"+file.Path, file.Path)
		instruction = fmt.Sprintf("- Compare the canon zone of `%s` above exact boundary `%s` with `%s`.", file.Path, file.Boundary, placeholderCommand)
		actualCommand := auditReviewCanonZoneCommand(
			file.Boundary,
			filepath.Join(scratch, filepath.FromSlash(file.Path)),
			filepath.Join(root, filepath.FromSlash(file.Path)),
		)
		command = exec.Command("bash", "-c", actualCommand)
		canonZoneOnly = true
	default:
		instruction = fmt.Sprintf("- Compare `%s` with `diff -ru <scratch>/%s %s`.", file.Path, file.Path, file.Path)
		command = exec.Command("diff", "-ru", filepath.Join(scratch, filepath.FromSlash(file.Path)), filepath.Join(root, filepath.FromSlash(file.Path)))
	}
	if strings.Count(body, instruction) != 1 {
		t.Fatalf("Audit Review instruction count for %s is not one: %s", file.Path, instruction)
	}
	if command == nil {
		return
	}
	output, err := command.CombinedOutput()
	if canonZoneOnly {
		if !strings.Contains(string(output), "canon-zone-sentinel:"+file.Path) {
			t.Errorf("canon-zone comparison for %s omits canon sentinel: %s", file.Path, output)
		}
		if strings.Contains(string(output), "repository-owned-tail-sentinel:"+file.Path) {
			t.Errorf("canon-zone comparison for %s includes repository tail: %s", file.Path, output)
		}
	}
	if err == nil {
		return
	}
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 1 {
		t.Fatalf("Audit Review comparison for %s is not executable: %v: %s", file.Path, err, output)
	}
}

func scratchReviewIdentityMatches(ac, detailedVersion, baseline []byte) bool {
	marker, _, ok := strings.Cut(string(ac), "\n")
	if !ok || !emission.VerifyAuditBody(ac) {
		return false
	}
	detailLines := strings.Split(strings.TrimSuffix(string(detailedVersion), "\n"), "\n")
	if len(detailLines) != 2 {
		return false
	}
	executableVersion, ok := strings.CutPrefix(detailLines[0], "Govna executable version: ")
	if !ok {
		return false
	}
	canonVersion, ok := strings.CutPrefix(detailLines[1], "Embedded governance-file version (canon version): ")
	if !ok {
		return false
	}
	wantMarker := emission.AuditMarkerPrefix + "executable " + executableVersion + " with embedded canon " + canonVersion + " sha256:"
	if !strings.HasPrefix(marker, wantMarker) {
		return false
	}
	baselineLines := strings.Split(strings.TrimSuffix(string(baseline), "\n"), "\n")
	return len(baselineLines) >= 2 && baselineLines[0] == "govna-canon-baseline-v1" && baselineLines[1] == "canon_version = "+canonVersion
}

func snapshotConsumerTree(t *testing.T, root string) map[string]string {
	t.Helper()
	snapshot := map[string]string{}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == ".git" && info.IsDir() {
			return filepath.SkipDir
		}
		if rel == "." || info.IsDir() {
			return nil
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			snapshot[filepath.ToSlash(rel)] = "symlink:" + target
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		hash := sha256.Sum256(content)
		snapshot[filepath.ToSlash(rel)] = fmt.Sprintf("file:%x", hash)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func assertConsumerTree(t *testing.T, root string, want map[string]string) {
	t.Helper()
	got := snapshotConsumerTree(t, root)
	if len(got) != len(want) {
		t.Fatalf("consumer file count changed during scratch review: got=%d want=%d", len(got), len(want))
	}
	for path, wantState := range want {
		if got[path] != wantState {
			t.Errorf("consumer path changed during scratch review: %s", path)
		}
	}
}

func legacyGuardedBody(prefix, version string, body []byte) []byte {
	hash := sha256.Sum256(body)
	return []byte(fmt.Sprintf("%s%s sha256:%x -->\n%s", prefix, version, hash, body))
}

func TestAuditInvocationPreservesOptionOrder(t *testing.T) {
	cfg, err := parse([]string{"--repo-name", "widget", "--json", "--diff-lines", "12", "--flavor", "code"})
	if err != nil {
		t.Fatal(err)
	}
	want := "govna audit --repo-name widget --json --diff-lines 12 --flavor code"
	if cfg.invocation != want {
		t.Fatalf("invocation=%q want=%q", cfg.invocation, want)
	}
}

func TestAuditIgnoresNameReferencedConsumerACDocuments(t *testing.T) {
	root := fixture(t)
	plan := filepath.Join(root, "plan.md")
	data, err := os.ReadFile(plan)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, []byte("- IE-1: login mode → govna/ac4-x.md\n- IE-2: keep govna/ac-notes.md and govna/local.md\n")...)
	if err := os.WriteFile(plan, data, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ac4-x.md", "ac-notes.md", "local.md"} {
		if err := os.WriteFile(filepath.Join(root, "govna", name), []byte("consumer-owned\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := parse([]string{"--repo-name", "widget"})
	if err != nil {
		t.Fatal(err)
	}
	report, _, err := inspect(cfg, root)
	if err != nil {
		t.Fatal(err)
	}
	results := map[string]FileResult{}
	for _, file := range report.Files {
		results[file.Path] = file
	}
	if flagged, ok := results["govna/ac4-x.md"]; ok {
		t.Fatalf("drafted AC document flagged as Govna-linked: %+v", flagged)
	}
	for _, path := range []string{"govna/ac-notes.md", "govna/local.md"} {
		file, ok := results[path]
		if !ok || file.Classification != "target-has-no-canon" || file.CanonReference != "name-referenced from divergent governed file" {
			t.Fatalf("%s: got %+v, want name-referenced target-has-no-canon", path, file)
		}
	}
}

func auditSentinel(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sentinel.md")
	if err := os.WriteFile(path, []byte("sentinel content\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertAuditSentinel(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "sentinel content\n" {
		t.Fatalf("sentinel changed: %q err=%v", data, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("sentinel mode changed: %v err=%v", info.Mode(), err)
	}
}

func runAuditExpectingFailure(t *testing.T, root string, args []string, want string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(args, &stdout, &stderr, root, testProgramVersion)
	if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), want) {
		t.Fatalf("args=%v code=%d stdout=%q stderr=%q want %q", args, code, stdout.String(), stderr.String(), want)
	}
}

func auditStubs(t *testing.T, root string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(root, "govna", "ac*-audit-*.md"))
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

func failReads(t *testing.T, rel string) {
	t.Helper()
	original := repository.ReadHook
	t.Cleanup(func() { repository.ReadHook = original })
	repository.ReadHook = func(r *os.Root, name string) ([]byte, error) {
		if name == rel {
			return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
		}
		return original(r, name)
	}
}

func TestBaselineRejectsMalformedPathsBeforeInspection(t *testing.T) {
	hash := strings.Repeat("0", 64)
	for _, tc := range []struct{ name, entry, want string }{
		{"absolute", "/etc/passwd", `entry "/etc/passwd" is an absolute path`},
		{"backslash", `govna\audit.md`, "contains a backslash"},
		{"control character", "govna/a\x01b.md", "contains a control character"},
		{"empty component", "govna//audit.md", "contains an empty path component"},
		{"trailing slash", "govna/audit.md/", "contains an empty path component"},
		{"dot component", "./README.md", `contains a "." component`},
		{"traversal", "../secret.md", `contains a ".." component`},
	} {
		for _, args := range [][]string{nil, {"--json"}} {
			t.Run(tc.name+fmt.Sprint(args), func(t *testing.T) {
				root := fixture(t)
				content := "govna-canon-baseline-v1\ncanon_version = v" + canon.Version + "\n" + tc.entry + "\tfull\t" + hash + "\n"
				if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(baselinePath)), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
				runAuditExpectingFailure(t, root, args, "audit: invalid govna/canon-baseline.txt: entry")
				runAuditExpectingFailure(t, root, args, tc.want)
				runAuditExpectingFailure(t, root, args, "correct the entry to a normalized repository-relative path before retrying")
				if stubs := auditStubs(t, root); len(stubs) != 0 {
					t.Fatalf("AC emitted after invalid baseline: %v", stubs)
				}
			})
		}
	}
}

func TestEscapingEvidenceAndLinkedInputsDoNotDiscloseContent(t *testing.T) {
	t.Run("escaping references and phrases are not evidence", func(t *testing.T) {
		root := fixture(t)
		sentinel := filepath.Join(filepath.Dir(root), "sentinel.md")
		if err := os.WriteFile(sentinel, []byte("sentinel content\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		replaceFileText(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md", "# AGENTS.md\n\nSee govna/../../sentinel.md and govna/../sentinel.md.")
		replaceFileText(t, filepath.Join(root, "CHANGELOG.md"), "| Unreleased | |", "| Unreleased | preserve ../sentinel.md |")
		data, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "CHANGELOG.md"), append(data, []byte("\n## Unreleased\n\ndo not sync ../sentinel.md\n")...), 0o644); err != nil {
			t.Fatal(err)
		}
		report, body := runAuditFixture(t, root, []string{"--json"})
		encoded, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range report.Files {
			if strings.Contains(file.Path, "sentinel") {
				t.Fatalf("escaping path became evidence: %+v", file)
			}
		}
		if strings.Contains(string(encoded), "sentinel content") || strings.Contains(body, "sentinel") {
			t.Fatalf("external content disclosed\n%s\n%s", encoded, body)
		}
		assertAuditSentinel(t, sentinel)
	})
	t.Run("linked governed input", func(t *testing.T) {
		root := fixture(t)
		sentinel := auditSentinel(t)
		if err := os.Remove(filepath.Join(root, "README.md")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(sentinel, filepath.Join(root, "README.md")); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{nil, {"--json"}} {
			runAuditExpectingFailure(t, root, args, "audit: inspect README.md: README.md is a symbolic link; replace the link with a regular file and retry")
		}
		if stubs := auditStubs(t, root); len(stubs) != 0 {
			t.Fatalf("AC emitted after linked input: %v", stubs)
		}
		assertAuditSentinel(t, sentinel)
	})
	t.Run("linked target-only candidate", func(t *testing.T) {
		root := fixture(t)
		sentinel := auditSentinel(t)
		if err := os.Symlink(sentinel, filepath.Join(root, "govna", "release.md")); err != nil {
			t.Fatal(err)
		}
		runAuditExpectingFailure(t, root, nil, "audit: inspect govna/release.md: govna/release.md is a symbolic link; replace the link with a regular file and retry")
		assertAuditSentinel(t, sentinel)
	})
	t.Run("linked control registry", func(t *testing.T) {
		root := fixture(t)
		sentinel := auditSentinel(t)
		if err := os.Symlink(sentinel, filepath.Join(root, filepath.FromSlash(preservePath))); err != nil {
			t.Fatal(err)
		}
		runAuditExpectingFailure(t, root, nil, "audit: inspect govna/preserve.txt: govna/preserve.txt is a symbolic link; replace the link with a regular file and retry")
		assertAuditSentinel(t, sentinel)
	})
}

func TestInspectionFailuresStopAuditBeforeEmission(t *testing.T) {
	t.Run("permission failure keeps the existing emitted AC", func(t *testing.T) {
		root := fixture(t)
		if err := os.Remove(filepath.Join(root, "govna", "roles.md")); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		if code := Run(nil, &stdout, &stderr, root, testProgramVersion); code != 0 {
			t.Fatalf("code=%d stderr=%s", code, stderr.String())
		}
		stubs := auditStubs(t, root)
		if len(stubs) != 1 {
			t.Fatalf("stubs=%v", stubs)
		}
		before, err := os.ReadFile(stubs[0])
		if err != nil {
			t.Fatal(err)
		}
		failReads(t, "README.md")
		for _, args := range [][]string{nil, {"--json"}} {
			runAuditExpectingFailure(t, root, args, "audit: inspect README.md: open README.md: permission denied; fix the file's permissions or type and re-run audit")
		}
		after, err := os.ReadFile(stubs[0])
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("emitted AC changed after failed audit: err=%v", err)
		}
		if again := auditStubs(t, root); len(again) != 1 {
			t.Fatalf("stubs after failure=%v", again)
		}
	})
	t.Run("preserved unreadable file still fails", func(t *testing.T) {
		root := fixture(t)
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(preservePath)), []byte("govna-preserve-v1\nREADME.md\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		failReads(t, "README.md")
		runAuditExpectingFailure(t, root, nil, "audit: inspect README.md: open README.md: permission denied")
	})
	t.Run("absent preserved file remains match", func(t *testing.T) {
		root := fixture(t)
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(preservePath)), []byte("govna-preserve-v1\nREADME.md\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(root, "README.md")); err != nil {
			t.Fatal(err)
		}
		report, clean, err := inspect(Config{DiffLines: 200, invocation: "govna audit"}, root)
		if err != nil || !clean {
			t.Fatalf("clean=%v err=%v", clean, err)
		}
		if file := reportFile(t, report, "README.md"); file.Classification != "match" || file.targetPresent {
			t.Fatalf("absent preserved file=%+v", file)
		}
	})
	t.Run("directory at governed path", func(t *testing.T) {
		root := fixture(t)
		if err := os.Remove(filepath.Join(root, "govna", "roles.md")); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(root, "govna", "roles.md"), 0o755); err != nil {
			t.Fatal(err)
		}
		runAuditExpectingFailure(t, root, []string{"--json"}, "audit: inspect govna/roles.md: govna/roles.md is a directory, not a regular file; move the directory aside and retry")
		if stubs := auditStubs(t, root); len(stubs) != 0 {
			t.Fatalf("AC emitted after directory failure: %v", stubs)
		}
	})
	t.Run("special file at governed path fails before reading", func(t *testing.T) {
		root := fixture(t)
		if err := os.Remove(filepath.Join(root, "README.md")); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Mkfifo(filepath.Join(root, "README.md"), 0o600); err != nil {
			t.Fatal(err)
		}
		runAuditExpectingFailure(t, root, nil, "audit: inspect README.md: README.md is not a regular file; remove the special file and retry")
	})
	t.Run("unreadable legacy phrase target", func(t *testing.T) {
		root := fixture(t)
		if err := os.WriteFile(filepath.Join(root, "marker.md"), []byte("local marker\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		replaceFileText(t, filepath.Join(root, "CHANGELOG.md"), "| Unreleased | |", "| Unreleased | preserve marker.md |")
		failReads(t, "marker.md")
		runAuditExpectingFailure(t, root, nil, "audit: inspect marker.md: open marker.md: permission denied")
	})
	t.Run("valid older baseline still classifies", func(t *testing.T) {
		root := fixture(t)
		replaceFileText(t, filepath.Join(root, filepath.FromSlash(baselinePath)), "canon_version = v"+canon.Version+"\n", "canon_version = v0.41.0\n")
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(baselinePath)))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		entries := append(lines[2:], "govna/retired-canon.md\tfull\t"+strings.Repeat("a", 64))
		sort.Strings(entries)
		sorted := strings.Join(append(lines[:2], entries...), "\n") + "\n"
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(baselinePath)), []byte(sorted), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "govna", "retired-canon.md"), []byte("retired\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		report, clean, err := inspect(Config{DiffLines: 200, invocation: "govna audit"}, root)
		if err != nil || clean {
			t.Fatalf("clean=%v err=%v", clean, err)
		}
		if file := reportFile(t, report, "govna/retired-canon.md"); file.Classification != "target-has-no-canon" || file.CanonReference != "present in prior canon baseline" {
			t.Fatalf("retired entry=%+v", file)
		}
	})
}

func TestLegacyPhrasesInUnreleasedTableRow(t *testing.T) {
	markers := func(t *testing.T, changelog string) map[string][]string {
		t.Helper()
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "CHANGELOG.md"), []byte(changelog), 0o644); err != nil {
			t.Fatal(err)
		}
		access, err := repository.Open(root)
		if err != nil {
			t.Fatal(err)
		}
		defer access.Close()
		got, err := legacyMarkers(access)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	want := map[string][]string{
		"README.md":  {"preserve README.md"},
		"plan.md":    {"do not sync plan.md"},
		"govna/x.md": {"intentional divergence: govna/x.md"},
		"govna/y.md": {"govna/y.md: keep local"},
	}
	for _, tc := range []struct{ name, eol string }{{"lf", "\n"}, {"crlf", "\r\n"}} {
		t.Run(tc.name, func(t *testing.T) {
			changelog := strings.Join([]string{
				"# Changelog",
				"",
				"| Version | Summary |",
				"|---------|---------|",
				`| Unreleased | escaped \| pipe; preserve README.md; do not sync plan.md; intentional divergence: govna/x.md; govna/y.md: keep local |`,
				"| 1.0.0 | preserve CHANGELOG.md |",
				"",
				"## Notes",
				"",
				"preserve arch.md",
				"",
			}, tc.eol)
			if got := markers(t, changelog); !reflect.DeepEqual(got, want) {
				t.Fatalf("markers=%v want %v", got, want)
			}
		})
	}
	t.Run("combined sources deduplicate", func(t *testing.T) {
		got := markers(t, "# Changelog\n\n| Version | Summary |\n|---|---|\n| Unreleased | preserve README.md |\n\n## Unreleased\n\npreserve README.md\ndo not sync plan.md\n")
		if !reflect.DeepEqual(got, map[string][]string{"README.md": {"preserve README.md"}, "plan.md": {"do not sync plan.md"}}) {
			t.Fatalf("combined markers=%v", got)
		}
	})
	t.Run("summary cell parsing", func(t *testing.T) {
		for _, tc := range []struct{ line, cell string }{
			{"| Unreleased | |", " "},
			{"| Unreleased | plain summary |", " plain summary "},
			{`| Unreleased | a \| b |`, " a | b "},
			{`| Unreleased | edge \\| case |`, ` edge \| case `},
			{"| Unreleased | unterminated", " unterminated"},
		} {
			cell, ok := unreleasedSummaryCell("# Changelog\n\n| Version | Summary |\n|---|---|\n" + tc.line + "\n| 1.0.0 | old |\n")
			if !ok || cell != tc.cell {
				t.Errorf("%q cell=%q ok=%v want %q", tc.line, cell, ok, tc.cell)
			}
		}
		if _, ok := unreleasedSummaryCell("# Changelog\n\n| 1.0.0 | old |\n"); ok {
			t.Error("missing Unreleased row produced a cell")
		}
	})
	t.Run("end to end matches across modes", func(t *testing.T) {
		var bodies []string
		for _, args := range [][]string{nil, {"--json"}} {
			root := fixture(t)
			replaceFileText(t, filepath.Join(root, "CHANGELOG.md"), "| Unreleased | |", "| Unreleased | preserve README.md |")
			changelogBefore, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
			if err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			if code := Run(args, &stdout, &stderr, root, testProgramVersion); code != 0 || stderr.Len() != 0 {
				t.Fatalf("args=%v code=%d stderr=%s", args, code, stderr.String())
			}
			stubs := auditStubs(t, root)
			if len(stubs) != 1 {
				t.Fatalf("stubs=%v", stubs)
			}
			body, err := os.ReadFile(stubs[0])
			if err != nil {
				t.Fatal(err)
			}
			bodies = append(bodies, string(body))
			line := lineContaining(t, string(body), "**`README.md`**:")
			if !strings.Contains(line, "convert the exact legacy phrase") {
				t.Fatalf("table-row phrase not routed: %s", line)
			}
			changelogAfter, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
			if err != nil || !bytes.Equal(changelogBefore, changelogAfter) {
				t.Fatalf("changelog changed during audit: err=%v", err)
			}
			if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(preservePath))); err == nil {
				t.Fatal("preserve registry created during audit")
			}
			if len(args) > 0 {
				var report Report
				if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
					t.Fatal(err)
				}
				if file := reportFile(t, report, "README.md"); !reflect.DeepEqual(file.LegacyPreserveMarkers, []string{"preserve README.md"}) {
					t.Fatalf("JSON markers=%v", file.LegacyPreserveMarkers)
				}
			}
		}
		if bodies[0] != bodies[1] {
			t.Fatalf("ordinary and JSON emissions differ\n%s\n%s", bodies[0], bodies[1])
		}
	})
}

func TestAuditRoutesRetiredLinkToDeletion(t *testing.T) {
	root := fixture(t)
	if err := os.Symlink("AGENTS.md", filepath.Join(root, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	report, body := runAuditFixture(t, root, []string{"--json"})
	var link *FileResult
	for i := range report.Files {
		if report.Files[i].Path == "CLAUDE.md" {
			link = &report.Files[i]
		}
	}
	if link == nil || link.Classification != "retired-link" {
		t.Fatalf("CLAUDE.md report entry=%+v", link)
	}
	if report.Emitted == nil || body == "" {
		t.Fatal("retired link emitted no AC")
	}
	for _, want := range []string{
		"Govna also found 1 retired Govna link that this AC deletes.\n",
		"### Retired Govna link\n\n- `CLAUDE.md` — delete the retired Govna link; Claude Code v2.1.277 or later reads `AGENTS.md` directly.\n",
		"[Automated] [Pre-release gate] — Verify CLAUDE.md no longer exists.\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("emitted AC omits %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "### Routing Decisions") {
		t.Errorf("retired link asks for a Director choice:\n%s", body)
	}
	if got, err := os.Readlink(filepath.Join(root, "CLAUDE.md")); err != nil || got != "AGENTS.md" {
		t.Fatalf("audit changed the link: %q err=%v", got, err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run(nil, &stdout, &stderr, root, testProgramVersion); code != 0 || stderr.Len() != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "1 retired Govna link") {
		t.Fatalf("plain summary omits the retired link: %q", stdout.String())
	}
}

func TestAuditHintsForOwnedAgentFile(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, root string)
	}{
		{"regular file", func(t *testing.T, root string) {
			if err := os.WriteFile(filepath.Join(root, "CLAUDE.md"), []byte("mine\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		{"foreign link", func(t *testing.T, root string) {
			if err := os.Symlink("elsewhere.md", filepath.Join(root, "CLAUDE.md")); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t)
			tc.setup(t, root)
			var stdout, stderr bytes.Buffer
			if code := Run([]string{"--json"}, &stdout, &stderr, root, testProgramVersion); code != 0 {
				t.Fatalf("code=%d stderr=%q", code, stderr.String())
			}
			if stderr.String() != repository.DeletableHint+"\n" {
				t.Fatalf("stderr=%q", stderr.String())
			}
			var report Report
			if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			for _, file := range report.Files {
				if file.Path == "CLAUDE.md" {
					t.Fatalf("repository-owned CLAUDE.md reported: %+v", file)
				}
			}
			if report.Emitted != nil || len(auditStubs(t, root)) != 0 {
				t.Fatalf("repository-owned CLAUDE.md emitted an AC: %+v", report.Emitted)
			}
		})
	}
}

func TestAuditUpgradeHint(t *testing.T) {
	defer stubAgentVersion("2.1.277 (Claude Code)", nil)
	root := fixture(t)
	clean, err := os.ReadFile("testdata/clean-golden.txt")
	if err != nil {
		t.Fatal(err)
	}
	const hint = `hint: Claude Code 2.1.276 cannot read AGENTS.md; upgrade to v2.1.277 or later with "claude update"` + "\n"
	for _, tc := range []struct {
		name, output string
		err          error
		want         string
	}{
		{"one patch below", "2.1.276 (Claude Code)", nil, hint},
		{"old major", "1.0.0 (Claude Code)", nil, strings.Replace(hint, "2.1.276", "1.0.0", 1)},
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
			var stdout, stderr bytes.Buffer
			if code := Run(nil, &stdout, &stderr, root, testProgramVersion); code != 0 {
				t.Fatalf("code=%d stderr=%q", code, stderr.String())
			}
			if stderr.String() != tc.want {
				t.Fatalf("stderr=%q want %q", stderr.String(), tc.want)
			}
			if stdout.String() != string(clean) {
				t.Fatalf("stdout=%q want %q", stdout.String(), clean)
			}
		})
	}
}

func TestAuditCheckModeReportsWithoutWriting(t *testing.T) {
	const found = "Govna updates or Director choices found ("
	const guidance = "). Run govna audit without --check to write the review AC.\n"
	actionable := func(t *testing.T) string {
		t.Helper()
		root := fixture(t)
		if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("consumer edit\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return root
	}
	run := func(t *testing.T, root string, args ...string) (int, string, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Run(append(args, "--repo-name", "widget"), &stdout, &stderr, root, testProgramVersion)
		return code, stdout.String(), stderr.String()
	}

	t.Run("actionable result exits 3 with the ordinary tally", func(t *testing.T) {
		root := actionable(t)
		before := snapshotConsumerTree(t, root)
		code, stdout, stderr := run(t, root, "--check")
		if code != 3 || stderr != "" || !strings.HasPrefix(stdout, found) || !strings.HasSuffix(stdout, guidance) {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		assertConsumerTree(t, root, before)
		if len(auditStubs(t, root)) != 0 {
			t.Fatal("check mode wrote an audit AC")
		}
		prefix := "Wrote govna/ac1-audit-" + testCanonV + ".md for review ("
		code, wrote, stderr := run(t, root)
		if code != 0 || stderr != "" || !strings.HasPrefix(wrote, prefix) || !strings.HasSuffix(wrote, ").\n") {
			t.Fatalf("ordinary audit code=%d stdout=%q stderr=%q", code, wrote, stderr)
		}
		tally := strings.TrimSuffix(strings.TrimPrefix(wrote, prefix), ").\n")
		if stdout != found+tally+guidance {
			t.Fatalf("check stdout=%q want %q", stdout, found+tally+guidance)
		}
	})

	t.Run("short and long forms match", func(t *testing.T) {
		root := actionable(t)
		before := snapshotConsumerTree(t, root)
		shortCode, shortOut, shortErr := run(t, root, "-c")
		longCode, longOut, longErr := run(t, root, "--check")
		if shortCode != 3 || longCode != 3 || shortOut != longOut || shortErr != longErr {
			t.Fatalf("-c: code=%d stdout=%q stderr=%q; --check: code=%d stdout=%q stderr=%q", shortCode, shortOut, shortErr, longCode, longOut, longErr)
		}
		assertConsumerTree(t, root, before)
	})

	t.Run("clean result exits 0 with the clean line", func(t *testing.T) {
		root := fixture(t)
		before := snapshotConsumerTree(t, root)
		clean, err := os.ReadFile("testdata/clean-golden.txt")
		if err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := run(t, root, "--check")
		if code != 0 || stderr != "" || stdout != string(clean) {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		assertConsumerTree(t, root, before)
	})

	t.Run("json report has null emitted and no prose", func(t *testing.T) {
		root := actionable(t)
		before := snapshotConsumerTree(t, root)
		code, stdout, stderr := run(t, root, "--check", "--json")
		if code != 3 || stderr != "" {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		var report Report
		if err := json.Unmarshal([]byte(stdout), &report); err != nil {
			t.Fatalf("stdout is not one JSON report: %v\n%s", err, stdout)
		}
		if report.Emitted != nil || !strings.Contains(stdout, "\"emitted\": null") || strings.Contains(stdout, found) {
			t.Fatalf("bad JSON: %s", stdout)
		}
		if !strings.HasPrefix(stdout, "{\n") || !strings.HasSuffix(stdout, "}\n") {
			t.Fatalf("JSON report carries extra stdout prose: %q", stdout)
		}
		assertConsumerTree(t, root, before)
	})

	t.Run("edited audit AC is neither read nor rewritten", func(t *testing.T) {
		root := actionable(t)
		if code, _, stderr := run(t, root); code != 0 {
			t.Fatalf("ordinary audit code=%d stderr=%q", code, stderr)
		}
		stub := filepath.Join(root, "govna", "ac1-audit-"+testCanonV+".md")
		body, err := os.ReadFile(stub)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(stub, append(body, []byte("edited\n")...), 0o644); err != nil {
			t.Fatal(err)
		}
		before := snapshotConsumerTree(t, root)
		code, stdout, stderr := run(t, root, "--check")
		if code != 3 || stderr != "" || !strings.HasPrefix(stdout, found) {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		assertConsumerTree(t, root, before)
		if code, _, stderr := run(t, root); code != 1 || !strings.Contains(stderr, "has been edited") {
			t.Fatalf("ordinary audit code=%d stderr=%q", code, stderr)
		}
	})

	t.Run("agent hints stay on stderr", func(t *testing.T) {
		root := actionable(t)
		if err := os.WriteFile(filepath.Join(root, "CLAUDE.md"), []byte("mine\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		before := snapshotConsumerTree(t, root)
		code, _, stderr := run(t, root, "--check")
		if code != 3 || stderr != repository.DeletableHint+"\n" {
			t.Fatalf("code=%d stderr=%q", code, stderr)
		}
		assertConsumerTree(t, root, before)
	})
}

// TestPreviousCanonUpgradeNeedsGovernanceUpdates renders every profile with
// the govna of the latest release tag, audits that render against the current
// canon, and expects exactly the files whose bytes differ to be safe updates.
// A canon version bump therefore rotates no committed fixture.
// movedPlanRules lists the plan.md IE rules that the cycle document's ## Notes
// delivers to repositories that already use Govna.
var movedPlanRules = []string{
	"- Separate `plan.md` IE items with one blank line.\n",
	"- Start each IE item with `- IE<N>: `.\n",
	"- Write one `Highest IE number used: <N>` line in `## Ideas To Explore`, above `### Deferred`.\n",
	"- Number each new IE item one above the `Highest IE number used` number.\n",
	"- Raise the `Highest IE number used` number to each new IE item's number.\n",
	"- Keep the `Highest IE number used` number when an IE item leaves `plan.md`.\n",
	"- Write an idea IE as `- IE<N>: <text>`.\n",
	"- Hold an idea IE for Director discussion and the AC-ceremony evaluation in `AGENTS.md` `### AC-First Workflow`.\n",
	"- Write an AC-pointer IE as `- IE<N>: <text> → govna/ac<N>-<slug>.md`, ending the item with its pointer.\n",
	"- Convert an idea IE to an AC-pointer IE when the Director sends it to Draft.\n",
	"- Keep the IE number through that conversion.\n",
}

func TestPreviousCanonUpgradeNeedsGovernanceUpdates(t *testing.T) {
	top, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("find repository root: %v", err)
	}
	repo := strings.TrimSpace(string(top))
	tag, err := latestReleaseTag(repo)
	if err != nil {
		t.Fatal(err)
	}
	prior := buildReleaseExecutable(t, repo, tag)

	profiles := []struct {
		name, stack string
		flavor      canon.Flavor
	}{
		{"CODE/Go", "Go", canon.Code},
		{"CODE/Rust", "Rust", canon.Code},
		{"CODE/Swift", "Swift", canon.Code},
		{"DOC", "", canon.Doc},
	}
	for _, profile := range profiles {
		t.Run(profile.name, func(t *testing.T) {
			name, modulePath := "widget", ""
			args := []string{"render", "--flavor", strings.ToLower(string(profile.flavor))}
			if profile.flavor == canon.Doc {
				name = "handbook"
			} else {
				args = append(args, "--stack", profile.stack)
				if profile.stack == "Go" {
					modulePath = "example.com/widget"
					args = append(args, "--module-path", modulePath)
				}
			}
			cwd := filepath.Join(t.TempDir(), name)
			if err := os.Mkdir(cwd, 0o755); err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			render := exec.Command(prior, append(args, root)...)
			render.Dir = cwd
			if out, err := render.CombinedOutput(); err != nil {
				t.Fatalf("%s render: %v: %s", tag, err, out)
			}
			if profile.flavor == canon.Code {
				manifestPath, manifest := auditProfileManifest(profile.stack)
				if err := os.WriteFile(filepath.Join(root, manifestPath), []byte(manifest), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			git(t, root, "init", "-q")
			git(t, root, "config", "user.email", "fixture@example.invalid")
			git(t, root, "config", "user.name", "Fixture")
			git(t, root, "add", ".")
			git(t, root, "commit", "-qm", "govna apply "+tag)

			files, err := canon.Render(canon.Config{Flavor: profile.flavor, RepoName: name, Stack: profile.stack, ModulePath: modulePath})
			if err != nil {
				t.Fatal(err)
			}
			var update, match []string
			versionOnly := true
			for _, file := range files {
				got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file.Path)))
				switch {
				case err == nil && bytes.Equal(got, file.Content):
					match = append(match, file.Path)
				case file.Path == "plan.md" || file.Path == "arch.md":
				default:
					update = append(update, file.Path)
					if file.Path != "govna/metadata.txt" && file.Path != "govna/canon-baseline.txt" {
						versionOnly = false
					}
				}
			}

			report, body := runAuditFixture(t, root, []string{"--json", "--flavor", strings.ToLower(string(profile.flavor)), "--repo-name", name})
			wantEmitted := len(update) > 0 && !versionOnly
			if wantEmitted && strings.Contains(body, "### Routing Decisions") {
				t.Errorf("a clean %s adoption asks the Director a routing question", tag)
			}
			if (report.Emitted != nil) != wantEmitted {
				t.Fatalf("emitted=%v, want %v for updates %v", report.Emitted != nil, wantEmitted, update)
			}
			results := map[string]FileResult{}
			for _, file := range report.Files {
				results[file.Path] = file
			}
			for _, path := range update {
				file := results[path]
				if file.Classification != "clear-sync" && file.Classification != "missing-in-target" && file.EffectiveClassification != "force-sync" {
					t.Errorf("%s classification=%q effective=%q, want a safe update", path, file.Classification, file.EffectiveClassification)
				}
				if wantEmitted && !strings.Contains(body, "`"+path+"`") {
					t.Errorf("emitted AC omits %s", path)
				}
			}
			for _, path := range match {
				// Audit reports the baseline only when it is missing or differs.
				if path == baselinePath {
					continue
				}
				if file := results[path]; file.Classification != "match" {
					t.Errorf("%s classification=%q, want match", path, file.Classification)
				}
			}
			for _, file := range report.Files {
				switch file.Classification {
				case "retired-file":
					// A document that left the canon after the tag, and that the
					// repository never edited, is deleted with no Director choice.
					if wantEmitted && !strings.Contains(body, "- `"+file.Path+"` — `retired-file`: ") {
						t.Errorf("emitted AC omits the retired file %s", file.Path)
					}
				case "target-has-no-canon", "ambiguity", "migration-required":
					t.Errorf("%s needs a Director choice after a clean %s adoption: %s", file.Path, tag, file.Classification)
				}
			}
			cycle := "govna/development-cycle.md"
			if profile.flavor == canon.Doc {
				cycle = "govna/editing-cycle.md"
			}
			prior, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(cycle)))
			if err != nil {
				t.Fatal(err)
			}
			var current string
			for _, file := range files {
				if file.Path == cycle {
					current = string(file.Content)
				}
			}
			for _, rule := range movedPlanRules {
				if !strings.Contains(current, rule) {
					t.Errorf("current %s omits %q", cycle, rule)
				}
				if strings.Contains(string(prior), rule) {
					continue
				}
				if file := results[cycle]; file.Classification != "clear-sync" {
					t.Errorf("%s lacks %q but audit classifies it %q, want clear-sync", cycle, rule, file.Classification)
				}
				if !strings.Contains(body, "`"+cycle+"`") {
					t.Errorf("emitted AC omits %s, which lacks %q", cycle, rule)
				}
			}
		})
	}
}

// latestReleaseTag names the newest v* tag reachable from HEAD in repo.
func latestReleaseTag(repo string) (string, error) {
	out, err := exec.Command("git", "-C", repo, "describe", "--tags", "--abbrev=0", "--match", "v*").Output()
	tag := strings.TrimSpace(string(out))
	if err != nil || tag == "" {
		return "", fmt.Errorf("no release tag is reachable from HEAD in %s; run git fetch --tags so the upgrade test can build the prior canon", repo)
	}
	return tag, nil
}

// buildReleaseExecutable builds the govna command from tag's tree and returns
// its path.
func buildReleaseExecutable(t *testing.T, repo, tag string) string {
	t.Helper()
	dir := t.TempDir()
	archive := filepath.Join(dir, "release.tar")
	if out, err := exec.Command("git", "-C", repo, "archive", "-o", archive, tag).CombinedOutput(); err != nil {
		t.Fatalf("archive %s: %v: %s", tag, err, out)
	}
	tree := filepath.Join(dir, "tree")
	if err := os.Mkdir(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("tar", "-xf", archive, "-C", tree).CombinedOutput(); err != nil {
		t.Fatalf("extract %s: %v: %s", tag, err, out)
	}
	bin := filepath.Join(dir, "govna")
	build := exec.Command("go", "build", "-o", bin, "./cmd/govna")
	build.Dir = tree
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build %s govna: %v: %s", tag, err, out)
	}
	return bin
}

// TestLatestReleaseTagNeedsFetchedTags checks the hint a clone without tags gets.
func TestLatestReleaseTagNeedsFetchedTags(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init", "-q")
	git(t, root, "config", "user.email", "fixture@example.invalid")
	git(t, root, "config", "user.name", "Fixture")
	git(t, root, "commit", "-q", "--allow-empty", "-m", "untagged")
	if _, err := latestReleaseTag(root); err == nil || !strings.Contains(err.Error(), "run git fetch --tags") {
		t.Fatalf("untagged clone error=%v, want the fetch-tags hint", err)
	}
	git(t, root, "tag", "v1.2.3")
	if tag, err := latestReleaseTag(root); err != nil || tag != "v1.2.3" {
		t.Fatalf("tag=%q err=%v", tag, err)
	}
}

func TestAuditDocExplainsEveryEmittedClassification(t *testing.T) {
	want := map[string]string{}
	for key, info := range classificationInfos {
		want[key] = strings.ToUpper(info.meaning[:1]) + info.meaning[1:] + "."
	}
	configs := map[string]canon.Config{"DOC": {Flavor: canon.Doc, RepoName: "handbook"}}
	for _, stack := range canon.Stacks() {
		// Only a parent that declares a child can receive manual-fix, so the
		// row renders with the child profile.
		config := canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: stack, Children: true}
		if stack == "Go" {
			config.ModulePath = "example.com/widget"
		}
		configs["CODE/"+stack] = config
	}
	for name, config := range configs {
		t.Run(name, func(t *testing.T) {
			files, err := canon.Render(config)
			if err != nil {
				t.Fatal(err)
			}
			var doc string
			for _, file := range files {
				if file.Path == "govna/audit.md" {
					doc = string(file.Content)
				}
			}
			_, table, ok := strings.Cut(doc, "Every emitted audit AC uses these shared explanations:\n\n")
			if !ok {
				t.Fatal("govna/audit.md omits the shared-explanation table")
			}
			table, _, _ = strings.Cut(table, "\n\n")
			rows := strings.Split(table, "\n")
			if len(rows) < 2 || rows[0] != "| Classification | Explanation |" {
				t.Fatalf("shared-explanation table header=%q", rows[0])
			}
			got := map[string]string{}
			for _, row := range rows[2:] {
				cells := strings.Split(strings.Trim(row, "| "), " | ")
				if len(cells) != 2 {
					t.Fatalf("malformed shared-explanation row %q", row)
				}
				key := strings.Trim(cells[0], "`")
				if _, seen := got[key]; seen {
					t.Errorf("shared-explanation table repeats %s", key)
				}
				got[key] = cells[1]
			}
			expected := want
			if name == "DOC" {
				// A DOC audit rejects a child registry, so it never emits manual-fix.
				expected = map[string]string{}
				for key, value := range want {
					if key != "manual-fix" {
						expected[key] = value
					}
				}
			}
			if !reflect.DeepEqual(got, expected) {
				t.Errorf("shared-explanation table=%v\nwant emitted explanations=%v", got, expected)
			}
		})
	}
}

// childAuditFixture adds one declared Go child beside a clean Go parent and
// returns the parent root, the child directory, and the registry entry.
func childAuditFixture(t *testing.T) (string, string, string) {
	t.Helper()
	return childAuditFixtureFor(t, "Go")
}

// childAuditFixtureFor adds one declared child beside a clean parent on stack
// and returns the parent root, the child directory, and the registry entry.
func childAuditFixtureFor(t *testing.T, stack string) (string, string, string) {
	t.Helper()
	root := fixtureFor(t, canon.Code, stack)
	child := filepath.Join(t.TempDir(), "engine")
	files, err := canon.RenderChild(stack)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		writeAuditFile(t, filepath.Join(child, filepath.FromSlash(file.Path)), file.Content)
	}
	manifestPath, manifest := auditProfileManifest(stack)
	modulePath := ""
	if stack == "Go" {
		manifest = "module example.com/engine\n\ngo 1.27.0\n"
		modulePath = "example.com/widget"
	}
	writeAuditFile(t, filepath.Join(child, manifestPath), []byte(manifest))
	parent, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(child)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := repository.ChildEntry(parent, resolved)
	if err != nil {
		t.Fatal(err)
	}
	writeAuditFile(t, filepath.Join(root, "govna", "children.txt"), repository.FormatChildren([]string{entry}))
	// A parent that declares a child carries the child profile text.
	withChildren, err := canon.Render(canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: stack, ModulePath: modulePath, Children: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range withChildren {
		writeAuditFile(t, filepath.Join(root, filepath.FromSlash(file.Path)), file.Content)
	}
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "declare child")
	return root, child, entry
}

// utilityAuditFixtureFor returns a clean repository on stack that carries the
// command-line rules before its first utility exists.
func utilityAuditFixtureFor(t *testing.T, stack string) string {
	t.Helper()
	root := fixtureFor(t, canon.Code, stack)
	modulePath := ""
	if stack == "Go" {
		modulePath = "example.com/widget"
	}
	files, err := canon.Render(canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: stack, ModulePath: modulePath, Utilities: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		writeAuditFile(t, filepath.Join(root, filepath.FromSlash(file.Path)), file.Content)
	}
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "command-line rules")
	return root
}

func writeAuditFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAuditChecksDeclaredChildren(t *testing.T) {
	root, child, entry := childAuditFixture(t)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--check"}, &stdout, &stderr, root, testProgramVersion); code != 0 || !strings.HasPrefix(stdout.String(), "No Govna updates or Director choices found") {
		t.Fatalf("matching child code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	appendTo := func(rel, text string) {
		path := filepath.Join(child, rel)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		writeAuditFile(t, path, append(data, []byte(text)...))
	}
	appendTo("build.sh", "# local edit\n")
	appendTo(".gitignore", "local-output/\n")
	writeAuditFile(t, filepath.Join(child, "CHANGELOG.md"), []byte("# Changes\n"))
	stdout.Reset()
	if code := Run([]string{"--check"}, &stdout, &stderr, root, testProgramVersion); code != 3 {
		t.Fatalf("outdated child --check code=%d stdout=%s", code, stdout.String())
	}
	report, body := runAuditFixture(t, root, []string{"--json"})
	results := map[string]FileResult{}
	for _, file := range report.Files {
		results[file.Path] = file
	}
	for path, want := range map[string][2]string{
		entry + "/AGENTS.md":    {"match", ""},
		entry + "/build.sh":     {"ambiguity", "force-sync"},
		entry + "/.gitignore":   {"ambiguity", ""},
		entry + "/CHANGELOG.md": {"manual-fix", ""},
	} {
		got, ok := results[path]
		if !ok || got.Classification != want[0] || got.EffectiveClassification != want[1] {
			t.Errorf("%s classification=%q effective=%q, want %v", path, got.Classification, got.EffectiveClassification, want)
		}
	}
	encoded, err := json.Marshal(results[entry+"/build.sh"])
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	for field := range fields {
		switch field {
		case "relpath", "classification", "effective_classification", "diff", "canon_ref", "compare_command":
		default:
			t.Errorf("child JSON result adds field %q", field)
		}
	}
	for _, want := range []string{
		"- Render the child files once into a second scratch directory with `govna render --child --stack Go <child-scratch>`.\n",
		"- Compare `" + entry + "/build.sh` with `diff -u <child-scratch>/build.sh " + entry + "/build.sh`.\n",
		"- `" + entry + "/build.sh` — `force-sync`: ",
		"### Files needing a manual fix\n\n- `" + entry + "/CHANGELOG.md` — `manual-fix`: ",
		"**`" + entry + "/.gitignore`**: Which action should Govna record: update (sync), keep local (preserve), move content to a destination named in the response (migrate), or remove (delete)?",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("emitted AC omits %q:\n%s", want, body)
		}
	}
	writeAuditFile(t, filepath.Join(root, "govna", "children.txt"), []byte("govna-children-v1\n../b\n../a\n"))
	stdout.Reset()
	stderr.Reset()
	if code := Run(nil, &stdout, &stderr, root, testProgramVersion); code != 1 || !strings.Contains(stderr.String(), "invalid govna/children.txt: entries must be unique and byte-sorted") {
		t.Fatalf("malformed registry code=%d stderr=%s", code, stderr.String())
	}
	if matches, _ := filepath.Glob(filepath.Join(root, "govna", "ac*-audit-*.md")); len(matches) != 1 {
		t.Fatalf("malformed registry changed the emitted ACs: %v", matches)
	}
}

func TestAuditChildPreserveEntries(t *testing.T) {
	root, child, entry := childAuditFixture(t)
	data, err := os.ReadFile(filepath.Join(child, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	writeAuditFile(t, filepath.Join(child, ".gitignore"), append(data, []byte("local-output/\n")...))
	writeAuditFile(t, filepath.Join(root, "govna", "preserve.txt"), []byte("govna-preserve-v1\n"+entry+"/.gitignore\n"))
	report, _ := runAuditFixture(t, root, []string{"--json"})
	for _, file := range report.Files {
		if file.Path == entry+"/.gitignore" && file.Classification != "preserve" {
			t.Fatalf("preserved child .gitignore classification=%q", file.Classification)
		}
	}
	for preserve, want := range map[string]string{
		entry + "/build.sh":        "cannot be preserved because a child's pointer and build tooling always update; preserve only " + entry + "/.gitignore or remove the entry",
		entry + "/AGENTS.md":       "cannot be preserved because a child's pointer and build tooling always update",
		"../undeclared/.gitignore": "../undeclared/.gitignore is not under a child declared in govna/children.txt; remove the entry or add the child with govna apply --child",
	} {
		writeAuditFile(t, filepath.Join(root, "govna", "preserve.txt"), []byte("govna-preserve-v1\n"+preserve+"\n"))
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"--check"}, &stdout, &stderr, root, testProgramVersion); code != 1 || !strings.Contains(stderr.String(), want) {
			t.Errorf("preserve %s code=%d stderr=%s", preserve, code, stderr.String())
		}
	}
}

func TestAuditRejectsChildRegistryInDocRepository(t *testing.T) {
	root := fixtureFor(t, canon.Doc, "")
	writeAuditFile(t, filepath.Join(root, "govna", "children.txt"), []byte("govna-children-v1\n"))
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--check"}, &stdout, &stderr, root, testProgramVersion); code != 1 || !strings.Contains(stderr.String(), "govna/children.txt is present in a DOC repository, and DOC repositories have no child repositories; delete govna/children.txt and re-run audit") {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
}

func TestAuditChildGolden(t *testing.T) {
	child := func(path, classification string, present bool) FileResult {
		return FileResult{Path: "../engine/" + path, Classification: classification, CanonReference: "govna @ " + testCanonV + ": child " + path, canonPresent: true, targetPresent: present, targetInspected: true, childEntry: "../engine", childPath: path}
	}
	agents := child("AGENTS.md", "missing-in-target", false)
	build := child("build.sh", "ambiguity", true)
	build.forceSync = true
	build.EffectiveClassification = "force-sync"
	changelog := child("CHANGELOG.md", "manual-fix", true)
	changelog.CanonReference = "canonical CHANGELOG heading and two-column table shape"
	report := Report{
		Header:        Header{Invocation: "govna audit", CanonSHA: testCanonV, Target: "<TARGET>", Flavor: "code", FlavorSource: "metadata", RepoName: "widget", CanonVersion: testCanonV, CodeStack: "Go"},
		Files:         []FileResult{child(".gitignore", "ambiguity", true), agents, changelog, build},
		selectedStack: "Go",
	}
	want, err := os.ReadFile("testdata/child-golden.md")
	want = bytes.ReplaceAll(want, []byte("{{CANON_VERSION}}"), []byte(testCanonV))
	if err != nil {
		t.Fatal(err)
	}
	if got := buildAC(report, "govna/ac7-audit-"+testCanonV+".md", inferredBuildOutcome()); got != string(want) {
		t.Fatalf("child audit golden mismatch\n%s", got)
	}
}

// ageStamps rewrites a fixture's version stamps to an older canon version, as
// if the repository had adopted that version and nothing else had changed, and
// commits the result.
func ageStamps(t *testing.T, root, version string) {
	t.Helper()
	metaPath := filepath.Join(root, "govna", "metadata.txt")
	meta, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	aged := strings.Replace(string(meta), "canon_version = v"+canon.Version, "canon_version = "+version, 1)
	if aged == string(meta) {
		t.Fatal("metadata does not record the current canon version")
	}
	writeAuditFile(t, metaPath, []byte(aged))
	basePath := filepath.Join(root, filepath.FromSlash(baselinePath))
	base, err := os.ReadFile(basePath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(base), "\n")
	lines[1] = "canon_version = " + version
	for i, line := range lines {
		if fields := strings.Split(line, "\t"); len(fields) == 3 && fields[0] == "govna/metadata.txt" {
			lines[i] = fmt.Sprintf("%s\t%s\t%x", fields[0], fields[1], sha256.Sum256([]byte(aged)))
		}
	}
	writeAuditFile(t, basePath, []byte(strings.Join(lines, "\n")))
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "older canon stamps")
}

func versionOnlyProfiles() map[string]struct {
	flavor canon.Flavor
	stack  string
	label  string
} {
	profiles := map[string]struct {
		flavor canon.Flavor
		stack  string
		label  string
	}{"DOC": {canon.Doc, "", "DOC"}}
	// The fixture renders as handbook or widget; audit names the repository
	// after its directory unless --repo-name says otherwise.
	for _, stack := range canon.Stacks() {
		profiles["CODE/"+stack] = struct {
			flavor canon.Flavor
			stack  string
			label  string
		}{canon.Code, stack, stack}
	}
	return profiles
}

func TestAuditVersionOnlyUpdateStaysQuiet(t *testing.T) {
	for name, profile := range versionOnlyProfiles() {
		t.Run(name, func(t *testing.T) {
			root := fixtureFor(t, profile.flavor, profile.stack)
			ageStamps(t, root, "v0.1.0")
			want := fmt.Sprintf("Only the canon version changed: canon v%s changes no Govna file in this %s repository (recorded v0.1.0). No AC was written.\n", canon.Version, profile.label)
			name := "widget"
			if profile.flavor == canon.Doc {
				name = "handbook"
			}
			for _, args := range [][]string{{"--check", "--repo-name", name}, {"--repo-name", name}} {
				var stdout, stderr bytes.Buffer
				if code := Run(args, &stdout, &stderr, root, testProgramVersion); code != 0 || stdout.String() != want {
					var detail bytes.Buffer
					Run([]string{"--check", "--json", "--repo-name", name}, &detail, &bytes.Buffer{}, root, testProgramVersion)
					var report Report
					_ = json.Unmarshal(detail.Bytes(), &report)
					var work []string
					for _, file := range report.Files {
						if file.Classification != "match" {
							work = append(work, file.Path+"="+file.Classification)
						}
					}
					t.Fatalf("audit %v code=%d stdout=%q stderr=%q non-match=%v", args, code, stdout.String(), stderr.String(), work)
				}
			}
			out, err := exec.Command("git", "-C", root, "status", "--porcelain", "--untracked-files=all").CombinedOutput()
			if err != nil || len(out) != 0 {
				t.Fatalf("version-only audit wrote files: err=%v status=%s", err, out)
			}
			report, _ := runAuditFixture(t, root, []string{"--json", "--repo-name", name})
			if !report.VersionOnly || report.Emitted != nil {
				t.Fatalf("JSON version_only=%v emitted=%v", report.VersionOnly, report.Emitted)
			}
		})
	}
}

func TestAuditVersionOnlyNeedsOnlyStampChanges(t *testing.T) {
	versionOnlyResult := func(t *testing.T, root string) (bool, int) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Run([]string{"--check", "--json"}, &stdout, &stderr, root, testProgramVersion)
		var report Report
		if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
			t.Fatalf("decode: %v\n%s\n%s", err, stdout.String(), stderr.String())
		}
		return report.VersionOnly, code
	}
	t.Run("clean", func(t *testing.T) {
		root := fixtureFor(t, canon.Code, "Go")
		if only, code := versionOnlyResult(t, root); only || code != 0 {
			t.Fatalf("clean repository version_only=%v code=%d", only, code)
		}
	})
	t.Run("preserved file", func(t *testing.T) {
		root := fixtureFor(t, canon.Code, "Go")
		writeAuditFile(t, filepath.Join(root, "README.md"), []byte("# widget\n\nLocal readme.\n"))
		writeAuditFile(t, filepath.Join(root, "govna", "preserve.txt"), []byte("govna-preserve-v1\nREADME.md\n"))
		git(t, root, "add", ".")
		git(t, root, "commit", "-qm", "preserve readme")
		ageStamps(t, root, "v0.1.0")
		if only, code := versionOnlyResult(t, root); !only || code != 0 {
			t.Fatalf("preserved repository version_only=%v code=%d", only, code)
		}
	})
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, root string)
	}{
		{"other governed file", func(t *testing.T, root string) {
			path := filepath.Join(root, "govna", "roles.md")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			writeAuditFile(t, path, append(data, []byte("\nLocal note.\n")...))
		}},
		{"metadata beyond canon_version", func(t *testing.T, root string) {
			path := filepath.Join(root, "govna", "metadata.txt")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			writeAuditFile(t, path, append(data, []byte("extra = 1\n")...))
		}},
		{"baseline beyond its stamps", func(t *testing.T, root string) {
			path := filepath.Join(root, filepath.FromSlash(baselinePath))
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(string(data), "\n")
			for i, line := range lines {
				if fields := strings.Split(line, "\t"); len(fields) == 3 && fields[0] == "govna/roles.md" {
					lines[i] = fmt.Sprintf("%s\t%s\t%x", fields[0], fields[1], sha256.Sum256([]byte("older roles")))
				}
			}
			writeAuditFile(t, path, []byte(strings.Join(lines, "\n")))
		}},
		{"baseline at the current version", func(t *testing.T, root string) {
			path := filepath.Join(root, filepath.FromSlash(baselinePath))
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(string(data), "\n")
			lines[1] = "canon_version = v" + canon.Version
			writeAuditFile(t, path, []byte(strings.Join(lines, "\n")))
		}},
		{"missing baseline", func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, filepath.FromSlash(baselinePath))); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixtureFor(t, canon.Code, "Go")
			ageStamps(t, root, "v0.1.0")
			tc.change(t, root)
			if only, code := versionOnlyResult(t, root); only || code != 3 {
				t.Fatalf("%s: version_only=%v code=%d, want an ordinary actionable result", tc.name, only, code)
			}
		})
	}
}

// writeSupersededStub writes an adoption AC that an earlier audit generated
// for canon v0.94.0, edited or not, and returns its bytes.
func writeSupersededStub(t *testing.T, root, name string, edited bool) []byte {
	t.Helper()
	body := emission.AuditBody(testProgramVersion, "0.94.0", []byte("# Adopt Govna Governance Files v0.94.0\n"))
	if edited {
		body = append(body, "edited\n"...)
	}
	writeAuditFile(t, filepath.Join(root, "govna", name), body)
	return body
}

// actionableFixture returns a fixture with one missing canon file to adopt.
func actionableFixture(t *testing.T) string {
	t.Helper()
	root := fixture(t)
	if err := os.Remove(filepath.Join(root, "govna", "ac-template.md")); err != nil {
		t.Fatal(err)
	}
	return root
}

func stubExists(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

func TestAuditReplacesSupersededStub(t *testing.T) {
	old := "govna/ac7-audit-v0.94.0.md"
	current := "govna/ac7-audit-v" + canon.Version + ".md"
	replaced := "Replaced " + old + ", which targeted canon v0.94.0.\n"

	t.Run("unedited stub is replaced under its number", func(t *testing.T) {
		root := actionableFixture(t)
		writeSupersededStub(t, root, "ac7-audit-v0.94.0.md", false)
		var stdout, stderr bytes.Buffer
		if code := Run(nil, &stdout, &stderr, root, testProgramVersion); code != 0 || !strings.HasPrefix(stdout.String(), "Wrote "+current+" for review") || !strings.Contains(stdout.String(), replaced) {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		if stubExists(root, old) || !stubExists(root, current) {
			t.Fatalf("old present=%v new present=%v", stubExists(root, old), stubExists(root, current))
		}
	})

	t.Run("JSON names the replaced stub", func(t *testing.T) {
		root := actionableFixture(t)
		writeSupersededStub(t, root, "ac7-audit-v0.94.0.md", false)
		report, _ := runAuditFixture(t, root, []string{"--json"})
		if report.Emitted == nil || report.Emitted.ACStub != current || strings.Join(report.Emitted.Replaced, ",") != old {
			t.Fatalf("emitted=%+v", report.Emitted)
		}
	})

	t.Run("edited stub stops audit", func(t *testing.T) {
		root := actionableFixture(t)
		before := writeSupersededStub(t, root, "ac7-audit-v0.94.0.md", true)
		var stdout, stderr bytes.Buffer
		if code := Run(nil, &stdout, &stderr, root, testProgramVersion); code != 1 || !strings.Contains(stderr.String(), old+", an adoption AC for older canon v0.94.0, has been edited") {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		if stubExists(root, current) || !bytes.Equal(mustReadAudit(t, root, old), before) {
			t.Fatal("edited superseded stub was changed or a new AC was written")
		}
	})

	t.Run("several superseded stubs stop audit", func(t *testing.T) {
		root := actionableFixture(t)
		writeSupersededStub(t, root, "ac7-audit-v0.94.0.md", false)
		writeSupersededStub(t, root, "ac8-audit-v0.93.0.md", false)
		var stdout, stderr bytes.Buffer
		if code := Run(nil, &stdout, &stderr, root, testProgramVersion); code != 1 || !strings.Contains(stderr.String(), "govna/ac7-audit-v0.94.0.md govna/ac8-audit-v0.93.0.md") {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		if stubExists(root, current) || !stubExists(root, old) || !stubExists(root, "govna/ac8-audit-v0.93.0.md") {
			t.Fatal("audit wrote or deleted a stub after stopping")
		}
	})

	t.Run("current stub keeps its number", func(t *testing.T) {
		root := actionableFixture(t)
		writeSupersededStub(t, root, "ac7-audit-v0.94.0.md", false)
		currentStub := "govna/ac9-audit-v" + canon.Version + ".md"
		writeAuditFile(t, filepath.Join(root, filepath.FromSlash(currentStub)), emission.AuditBody(testProgramVersion, canon.Version, []byte("# Adopt\n")))
		var stdout, stderr bytes.Buffer
		if code := Run(nil, &stdout, &stderr, root, testProgramVersion); code != 0 || !strings.HasPrefix(stdout.String(), "Wrote "+currentStub+" for review") || !strings.Contains(stdout.String(), replaced) {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		if stubExists(root, old) || stubExists(root, current) {
			t.Fatal("audit kept the superseded stub or wrote under its number")
		}
	})

	t.Run("committed stub is replaced too", func(t *testing.T) {
		root := actionableFixture(t)
		writeSupersededStub(t, root, "ac7-audit-v0.94.0.md", false)
		git(t, root, "add", ".")
		git(t, root, "commit", "-qm", "adoption AC")
		var stdout, stderr bytes.Buffer
		if code := Run(nil, &stdout, &stderr, root, testProgramVersion); code != 0 {
			t.Fatalf("code=%d stderr=%q", code, stderr.String())
		}
		status, err := exec.Command("git", "-C", root, "status", "--porcelain").CombinedOutput()
		if err != nil || !strings.Contains(string(status), " D "+old+"\n") || !strings.Contains(string(status), "?? "+current+"\n") {
			t.Fatalf("git status=%q err=%v", status, err)
		}
	})

	for _, tc := range []struct {
		name, prefix string
		args         []string
		code         int
		setup        func(t *testing.T) string
	}{
		{name: "check mode", prefix: "Govna updates or Director choices found", args: []string{"--check"}, code: 3, setup: actionableFixture},
		{name: "clean result", prefix: "No Govna updates or Director choices found", code: 0, setup: fixture},
		{name: "version-only update", prefix: "Only the canon version changed", code: 0, setup: func(t *testing.T) string {
			root := fixture(t)
			ageStamps(t, root, "v0.1.0")
			return root
		}},
	} {
		t.Run(tc.name+" leaves the stub alone", func(t *testing.T) {
			root := tc.setup(t)
			before := writeSupersededStub(t, root, "ac7-audit-v0.94.0.md", false)
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, &stdout, &stderr, root, testProgramVersion); code != tc.code || !strings.HasPrefix(stdout.String(), tc.prefix) || strings.Contains(stdout.String(), "Replaced") {
				t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			if !bytes.Equal(mustReadAudit(t, root, old), before) {
				t.Fatal("audit changed the superseded stub")
			}
		})
	}
}

func mustReadAudit(t *testing.T, root, rel string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestAuditFlagsCompactPlanIdeas checks that a compact plan.md IE list makes
// audit report work on its own or beside other work, that the emitted AC lists
// the spacing with a check that passes only after spacing, and that an
// already-spaced list keeps the result clean.
func TestAuditFlagsCompactPlanIdeas(t *testing.T) {
	const head = "# widget Plan\n\n## Ideas To Explore\n\nIdeas captured for future reference.\n\nHighest IE number used: 5\n\n### Deferred\n\n### Open\n\n"
	const compact = head + "- IE1: One.\n- IE2: Two.\n- IE3: Three.\n- IE4: Four.\n- IE5: Five.\n"
	const spaced = head + "- IE1: One.\n\n- IE2: Two.\n\n- IE3: Three.\n\n- IE4: Four.\n\n- IE5: Five.\n"
	setup := func(t *testing.T, plan string, stale bool) string {
		root := fixture(t)
		writeAuditFile(t, filepath.Join(root, "plan.md"), []byte(plan))
		git(t, root, "add", "plan.md")
		git(t, root, "commit", "-qm", "plan")
		if stale {
			makeBaselineStale(t, root)
		}
		return root
	}
	t.Run("spaced list stays clean", func(t *testing.T) {
		root := setup(t, spaced, false)
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"--check"}, &stdout, &stderr, root, testProgramVersion); code != 0 || !strings.HasPrefix(stdout.String(), "No Govna updates or Director choices found") {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})
	for _, tc := range []struct {
		name  string
		stale bool
	}{{"compact list alone", false}, {"compact list with other work", true}} {
		t.Run(tc.name, func(t *testing.T) {
			root := setup(t, compact, tc.stale)
			var stdout, stderr bytes.Buffer
			if code := Run([]string{"--check"}, &stdout, &stderr, root, testProgramVersion); code != 3 || !strings.Contains(stdout.String(), "IE items to space in plan.md") {
				t.Fatalf("check code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			report, ac := runAuditFixture(t, root, []string{"--json"})
			plan := reportFile(t, report, "plan.md")
			if !plan.IdeaSpacing || plan.Classification != "expected-divergence" {
				t.Fatalf("plan.md result = %+v", plan)
			}
			if ac == "" {
				t.Fatal("audit wrote no adoption AC")
			}
			for _, want := range []string{
				"Govna also found IE items to space in `plan.md`.\n",
				"### IE items to space\n\n- `plan.md` — put exactly one blank line between each pair of adjacent IE items",
				"- Space the IE items in `plan.md` as listed under `### IE items to space`.\n",
			} {
				if !strings.Contains(ac, want) {
					t.Errorf("adoption AC omits %q:\n%s", want, ac)
				}
			}
			outOfScope, _, _ := strings.Cut(ac[strings.Index(ac, "## Out Of Scope"):], "## Migration findings")
			if strings.Contains(outOfScope, "`plan.md`") {
				t.Errorf("Out Of Scope still lists plan.md:\n%s", outOfScope)
			}
			if tc.stale && !strings.Contains(ac, "- `govna/canon-baseline.txt` — `clear-sync`") {
				t.Errorf("adoption AC omits the other work:\n%s", ac)
			}
			at := lineContaining(t, ac, "has exactly one blank line between each pair of adjacent IE items")
			_, rest, _ := strings.Cut(at, "(`")
			keep, rest, _ := strings.Cut(rest, "` prints nothing)")
			_, rest, _ = strings.Cut(rest, "(`")
			spacing, _, _ := strings.Cut(rest, "` exits `0`)")
			check := func(command string) error {
				cmd := exec.Command("bash", "-c", command)
				cmd.Dir = root
				out, err := cmd.CombinedOutput()
				if err == nil && len(out) > 0 {
					return fmt.Errorf("printed %q", out)
				}
				return err
			}
			if check(spacing) == nil {
				t.Fatalf("spacing check passes on the compact list: %s", spacing)
			}
			got, changed := canon.SpaceIdeas([]byte(compact))
			if !changed || string(got) != spaced {
				t.Fatalf("SpaceIdeas = %q, %v", got, changed)
			}
			writeAuditFile(t, filepath.Join(root, "plan.md"), got)
			if err := check(keep); err != nil {
				t.Errorf("line-order check fails after spacing: %v: %s", err, keep)
			}
			if err := check(spacing); err != nil {
				t.Errorf("spacing check fails after spacing: %v: %s", err, spacing)
			}
			// No line in fenced code is an IE item, for the check and for spacing.
			fenced := spaced + "\n```\n- IE8: Sample.\n- IE9: Sample.\n```\n\n~~~~\n```\n- IE8: Sample.\n- IE9: Sample.\n~~~~\n"
			if kept, changed := canon.SpaceIdeas([]byte(fenced)); changed || string(kept) != fenced {
				t.Fatalf("SpaceIdeas changed IE-shaped lines in fenced code: %q", kept)
			}
			writeAuditFile(t, filepath.Join(root, "plan.md"), []byte(fenced))
			if err := check(spacing); err != nil {
				t.Errorf("spacing check fails on IE-shaped lines in fenced code: %v: %s", err, spacing)
			}
			writeAuditFile(t, filepath.Join(root, "plan.md"), []byte(fenced+"\n- IE6: Six.\n- IE7: Seven.\n"))
			if check(spacing) == nil {
				t.Errorf("spacing check passes on compact items after fenced code: %s", spacing)
			}
		})
	}
}

func TestAuditReportsChildRulesForAParentRenderedWithoutThem(t *testing.T) {
	root, _, _ := childAuditFixture(t)
	plain, err := canon.Render(canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: "Go", ModulePath: "example.com/widget"})
	if err != nil {
		t.Fatal(err)
	}
	profile := map[string]bool{"govna/canon-baseline.txt": true}
	for _, path := range canon.ChildProfilePaths() {
		profile[path] = true
	}
	for _, file := range plain {
		if profile[file.Path] {
			writeAuditFile(t, filepath.Join(root, filepath.FromSlash(file.Path)), file.Content)
		}
	}
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "parent without child rules")
	report, body := runAuditFixture(t, root, []string{"--json", "--repo-name", "widget"})
	if report.Emitted == nil {
		t.Fatal("audit wrote no AC for a parent that lacks its child rules")
	}
	results := map[string]FileResult{}
	for _, file := range report.Files {
		results[file.Path] = file
	}
	for _, path := range canon.ChildProfilePaths() {
		file := results[path]
		if file.Classification != "clear-sync" && file.EffectiveClassification != "force-sync" {
			t.Errorf("%s classification=%q effective=%q, want a safe update", path, file.Classification, file.EffectiveClassification)
		}
		if !strings.Contains(body, "`"+path+"`") {
			t.Errorf("adoption AC omits %s", path)
		}
	}
	for _, want := range []string{
		"- Pass `--with-children` to that render, because this repository declares a child repository.\n",
		"- Create a temporary copy of the embedded Govna files with `govna render --with-children`.\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("adoption AC omits %q", want)
		}
	}

	childless := fixture(t)
	if err := os.Remove(filepath.Join(childless, "govna", "roles.md")); err != nil {
		t.Fatal(err)
	}
	if _, body := runAuditFixture(t, childless, []string{"--json", "--repo-name", "widget"}); body == "" || strings.Contains(body, "--with-children") {
		t.Errorf("a repository without children is told to render with children:\n%s", body)
	}
}

func TestAdoptionInstructionsCarryTheMovedRules(t *testing.T) {
	root := fixture(t)
	if err := os.Remove(filepath.Join(root, "govna", "roles.md")); err != nil {
		t.Fatal(err)
	}
	_, body := runAuditFixture(t, root, []string{"--json", "--repo-name", "widget"})
	_, instructions, ok := strings.Cut(body, "\n### Adoption Instructions\n")
	if !ok {
		t.Fatalf("adoption AC omits ### Adoption Instructions:\n%s", body)
	}
	instructions, _, _ = strings.Cut(instructions, "\n### ")
	for _, rule := range []string{
		"- Apply each resolved routing action while leaving the emitted AC stub unchanged.\n",
		"- Preserve the boundary heading and every line below it as repo-owned content.\n",
		"- Resolve an unresolved emitted repository check in chat.\n",
		"- Cite repository evidence when choosing `Not applicable` for the repository check.\n",
		"- Do not re-run `govna audit` as an implementation gate for the emitted AC.\n",
		"- Write `govna/canon-baseline.txt` from the scratch render only after every other applicable acceptance test and routing outcome passes and the resolved repository check succeeds or its `Not applicable` evidence holds.\n",
	} {
		if strings.Count(body, rule) != 1 || !strings.Contains(instructions, rule) {
			t.Errorf("adoption AC needs %q once under ### Adoption Instructions", rule)
		}
	}
	for _, weak := range []string{"only after all other work is complete and the repository check succeeds", "as the final file update"} {
		if strings.Contains(body, weak) {
			t.Errorf("adoption AC keeps the weaker baseline wording %q", weak)
		}
	}
}

func TestAuditOffersCommandLineRulesBeforeTheFirstUtility(t *testing.T) {
	root := fixture(t)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--check"}, &stdout, &stderr, root, testProgramVersion); code != 0 {
		t.Fatalf("a repository without a utility is not clean: code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	report, body := runAuditFixture(t, root, []string{"--json", "--repo-name", "widget", "--with-utilities"})
	if report.Emitted == nil {
		t.Fatal("--with-utilities wrote no AC for a repository that lacks the command-line rules")
	}
	results := map[string]FileResult{}
	for _, file := range report.Files {
		results[file.Path] = file
	}
	for _, path := range []string{"AGENTS.md", "govna/build-release.md", "govna/development-guidelines.md"} {
		file := results[path]
		if file.Classification != "clear-sync" && file.EffectiveClassification != "force-sync" {
			t.Errorf("%s classification=%q effective=%q, want a safe update", path, file.Classification, file.EffectiveClassification)
		}
	}
	for _, want := range []string{
		"- Pass `--with-utilities` to that render, because this audit selected the command-line rules before the first utility exists.\n",
		"- Create a temporary copy of the embedded Govna files with `govna render --with-utilities`.\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("adoption AC omits %q", want)
		}
	}
	// Adopt the offered files, add the first utility, and audit without the flag.
	with, err := canon.Render(canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: "Go", ModulePath: "example.com/widget", Utilities: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range with {
		writeAuditFile(t, filepath.Join(root, filepath.FromSlash(file.Path)), file.Content)
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(report.Emitted.ACStub))); err != nil {
		t.Fatal(err)
	}
	writeAuditFile(t, filepath.Join(root, "cmd", "widget", "main.go"), []byte("package main\n\nfunc main() {}\n"))
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "command-line rules and first utility")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"--check"}, &stdout, &stderr, root, testProgramVersion); code != 0 {
		t.Fatalf("a repository with its first utility is not clean: code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}

}

func TestRetiredConsumerKeepsHistoricalBuildTooling(t *testing.T) {
	const pin = "d363088e75a195ca9e459997197134b0f627118e"
	top, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatal(err)
	}
	prior := buildReleaseExecutable(t, strings.TrimSpace(string(top)), pin)
	root := t.TempDir()
	cmd := exec.Command(prior, "render", "--flavor", "code", "--stack", "Terraform", root)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pinned render: %v %s", err, out)
	}
	if err := os.WriteFile(filepath.Join(root, "main.tf"), []byte("terraform {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, root, "init", "-q")
	before := snapshotConsumerTree(t, root)
	var out, errOut bytes.Buffer
	if code := Run([]string{"--check"}, &out, &errOut, root, testProgramVersion); code != 1 || !strings.Contains(errOut.String(), "Terraform support is retired") {
		t.Fatalf("code=%d stderr=%s", code, errOut.String())
	}
	after := snapshotConsumerTree(t, root)
	if fmt.Sprint(before) != fmt.Sprint(after) {
		t.Fatal("refusal changed installed tooling")
	}
	fake := t.TempDir()
	log := filepath.Join(t.TempDir(), "terraform-calls")
	if err := os.WriteFile(filepath.Join(fake, "terraform"), []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$TERRAFORM_CALL_LOG\"\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("bash", "./build.sh")
	build.Dir = root
	build.Env = append(os.Environ(), "PATH="+fake+string(os.PathListSeparator)+os.Getenv("PATH"), "TERRAFORM_CALL_LOG="+log)
	if data, err := build.CombinedOutput(); err != nil {
		t.Fatalf("installed build: %v %s", err, data)
	}
	calls, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"fmt -check -recursive", "init -backend=false -input=false", "validate"} {
		if !strings.Contains(string(calls), want) {
			t.Errorf("installed build omitted %s: %s", want, calls)
		}
	}
	removal := exec.Command(prior, "rm")
	removal.Dir = root
	if data, err := removal.CombinedOutput(); err != nil {
		t.Fatalf("pinned executable cannot prepare guarded removal: %v %s", err, data)
	}
	// Follow the emitted comparison recipe with the same pinned executable.
	plans, err := filepath.Glob(filepath.Join(root, "govna/ac*-govna-rm-*.md"))
	if err != nil || len(plans) != 1 {
		t.Fatalf("removal plans=%v err=%v", plans, err)
	}
	body, err := os.ReadFile(plans[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "govna render --flavor code --stack Terraform") {
		t.Fatalf("missing Terraform comparison recipe: %s", body)
	}
	for _, mode := range []string{"comparison", "orphan"} {
		target := filepath.Join(t.TempDir(), mode)
		args := []string{"render", "--flavor", "code", "--stack", "Terraform", target}
		if mode == "orphan" {
			args = []string{"render", "--orphan", target}
		}
		followup := exec.Command(prior, args...)
		followup.Dir = root
		if data, err := followup.CombinedOutput(); err != nil {
			t.Fatalf("pinned %s render: %v %s", mode, err, data)
		}
		name := "build.sh"
		if mode == "orphan" {
			name = "AGENTS.md"
		}
		if _, err := os.Stat(filepath.Join(target, name)); err != nil {
			t.Fatalf("pinned %s render omitted %s: %v", mode, name, err)
		}
	}

	if _, err := os.Stat(filepath.Join(root, "build.sh")); err != nil {
		t.Fatalf("guarded removal preparation removed consumer build tooling: %v", err)
	}

}

func TestAuditRefusesASuspendedWorktree(t *testing.T) {
	root := fixture(t)
	state, err := repository.SuspensionDir(root)
	if err != nil || state == "" {
		t.Fatalf("SuspensionDir = %q, %v", state, err)
	}
	if err := os.Mkdir(state, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{}, {"--check"}} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, &stdout, &stderr, root, testProgramVersion); code != 1 || !strings.Contains(stderr.String(), "run govna resume") {
			t.Fatalf("audit %v code=%d stderr=%q", args, code, stderr.String())
		}
		if out, _ := exec.Command("git", "-C", root, "status", "--porcelain", "--ignored").Output(); len(out) != 0 {
			t.Fatalf("audit %v wrote files: %s", args, out)
		}
	}
}
