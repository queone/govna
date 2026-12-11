package buildtest

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/queone/govna/internal/canon"
	"github.com/queone/govna/internal/repository"
)

// TestMain hides global and system Git config from every test, so a release
// sees default settings such as an unset push.autoSetupRemote. The tests run
// in parallel, so each cannot set this for itself.
// It also drops an outer CODEX_SANDBOX, so a test run inside the Codex sandbox
// builds each fixture as an ordinary build unless a case sets the marker.
// bash5 is the first Bash on PATH, which must be version 5 or later because
// every build script stops on an older Bash.
var bash5 string

// insideSandbox records that the test run itself started inside the Codex
// macOS sandbox, which blocks some real toolchain commands.
var insideSandbox bool

func TestMain(m *testing.M) {
	if path, err := exec.LookPath("bash"); err == nil {
		if out, err := exec.Command(path, "-c", `printf '%s' "${BASH_VERSINFO[0]}"`).Output(); err == nil {
			if major, err := strconv.Atoi(string(out)); err == nil && major >= 5 {
				bash5 = path
			}
		}
	}
	if bash5 == "" {
		fmt.Fprintln(os.Stderr, "buildtest: the build scripts need Bash 5.0 or later first on PATH; install one, such as with brew install bash, and rerun")
		os.Exit(1)
	}
	for name, value := range map[string]string{"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1"} {
		if err := os.Setenv(name, value); err != nil {
			fmt.Fprintf(os.Stderr, "buildtest: set %s: %v\n", name, err)
			os.Exit(1)
		}
	}
	insideSandbox = os.Getenv(sandboxMarker) == "seatbelt"
	if err := os.Unsetenv(sandboxMarker); err != nil {
		fmt.Fprintf(os.Stderr, "buildtest: unset %s: %v\n", sandboxMarker, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func run(t *testing.T, dir string, input string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(bash5, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(input)
	cmd.Env = append(environWithout(sandboxMarker), "NO_COLOR=1", "TERM=dumb")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestSupportedProfileCommandParity(t *testing.T) {
	t.Parallel()
	type binding struct {
		claim, implementation, regression string
		shellRegression                   bool
		claimsPath                        string
	}
	profiles := []struct {
		name, claimsPath string
		config           canon.Config
		bindings         []binding
	}{
		{
			name: "DOC", claimsPath: "govna/release.md",
			config: canon.Config{Flavor: canon.Doc, RepoName: "handbook"},
			bindings: []binding{
				{claim: "`build.sh` is self-contained Bash 5.0+ tooling.", implementation: bashGateLine, regression: "TestBuildScriptsStopOnOldBash"},
				{claim: "Reject a release whose tag, message, or CHANGELOG row prep did not prepare in the current repository before the approval prompt.", implementation: "_release_validate_prepared", regression: "TestNonGoReleaseRefusesUnpreparedTagAndMessage"},
				{claim: "Append `--yes` or `-y` to skip that prompt only for an agent-run release under `AGENTS.md` `### Agent Release`.", implementation: "-y | --yes) _rel_assume_yes=1", regression: "TestNonGoReleaseYesSkipsOnlyThePrompt"},
				{claim: "Refuse a release from a detached `HEAD` before the approval prompt.", implementation: "_rel_refuse_detached_head || return 1", regression: "TestDetachedHeadReleaseIsRefused"},
				{claim: "Push the branch with `git push -u origin HEAD` when it has no upstream.", implementation: "_rel_push_branch_args=(push -u origin HEAD)", regression: "TestFirstReleaseWithoutCommitsSetsUpstream"},
			},
		},
		{
			name: "Go", claimsPath: "govna/canon-spec.md",
			config: canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: "Go", ModulePath: "example.com/widget", Utilities: true},
			bindings: []binding{
				{claim: "Run each declared child's `build.sh` before the parent's own build steps during a full build.", implementation: "_build_children \"$child_scoped\" build.sh", regression: "TestChildBuildHelperRunsMatchingChildren"},
				{claim: "Reject a registry without the `govna-children-v1` header, a final newline, or unique, byte-sorted, slash-normalized relative paths.", implementation: "_children_validate \"$registry\" || return 1", regression: "TestChildRegistryReadersAgree"},
				{claim: "Compile each selected utility once in an invocation-owned external temporary directory.", implementation: "go build -o \"$compiled_path\"", regression: "TestRenderedGoBuildExecutesWithoutNetwork"},
				{claim: "Terminate after handling HUP, INT, or TERM.", implementation: "_build_signal_exit", regression: "TestGoBuildSignalsTerminateAndCleanOwnedArtifacts"},
				{claim: "Validate every selected compiled utility's help output against `## CLI Usage Formatting` before installing any selected utility.", implementation: "_validate_utility_help_output \"$compiled_path\"", regression: "TestRenderedGoHelpProbeRejectsEachDefect"},
				{claim: "Validate every compiled utility's help output before installation during release compilation.", implementation: "_validate_utility_help_output \"$compiled\" \"$target\" \"$version\"", regression: "TestGoReleaseCompilesEachUtilityOnceBeforeInstall"},
				{claim: "Recheck every installed utility's help output before tagging.", implementation: "_validate_utility_help_output \"$output\" \"$target\" \"$version\"", regression: "TestGoReleaseCompilesEachUtilityOnceBeforeInstall"},
				{claim: "Accept `--yes` or `-y` after the two release arguments in every stack.", implementation: "-y | --yes) _rel_assume_yes=1", regression: "TestGoReleaseYesSkipsOnlyThePrompt"},
				{claim: "Skip only the approval prompt under `--yes`.", implementation: "printf '%s\\n' 'y (--yes)'", regression: "TestGoReleaseYesSkipsOnlyThePrompt"},
				{claim: "Refuse a release from a detached `HEAD` before the approval prompt in every stack.", implementation: "_rel_refuse_detached_head || return 1", regression: "TestDetachedHeadReleaseIsRefused"},
				{claim: "Push the branch with `git push -u origin HEAD` when it has no upstream.", implementation: "_rel_push_branch_args=(push -u origin HEAD)", regression: "TestFirstReleaseWithoutCommitsSetsUpstream"},
				{claim: "Go prep runs the `plan.md` check in `## plan.md Check` right after that scan, before any write.", implementation: "  # plan.md, before any write.\n  _bare_id_check || return 1\n  _plan_check || return 1\n", regression: "TestGoPrepStopsOnPlanCheckFinding"},
				{claim: "Skip `go install` for the pinned staticcheck when `$(go env GOPATH)/bin/staticcheck` is that pin, built by any patch version of the active Go minor version, and starts.", implementation: `if _staticcheck_is_pinned "$_staticcheck_path"; then`, regression: "TestGoBuildSkipsInstalledPinnedStaticcheck"},
				{claim: "Read the installed staticcheck's package path, module version, replacement, and Go version from `go version -m`.", implementation: `info=$(go version -m "$path" 2>/dev/null) || return 1`, regression: "TestGoBuildSkipsInstalledPinnedStaticcheck"},
				{claim: "Compare the major and minor numbers of that Go version with those of the one `go env GOVERSION` prints.", implementation: `minor_line(head[n]) == minor_line(go_version)`, regression: "TestGoBuildSkipsInstalledPinnedStaticcheck"},
				{claim: "Require equal full versions unless both are release versions, such as `go1.27` or `go1.27.2`.", implementation: `if (v !~ /^go[0-9]+\.[0-9]+(\.[0-9]+)?$/) return ""`, regression: "TestGoBuildSkipsInstalledPinnedStaticcheck"},
				{claim: "Treat a replaced module or a `(devel)` module version as not the pin.", implementation: `$2 == "=>" { if (last == "mod") replaced = 1; next }`, regression: "TestGoBuildSkipsInstalledPinnedStaticcheck"},
				{claim: "Treat a staticcheck whose `-version` call fails as not installed.", implementation: `"$path" -version >/dev/null 2>&1 || return 1`, regression: "TestGoBuildSkipsInstalledPinnedStaticcheck"},
				{claim: "Print `already installed: <pin>` in place of `installing: <pin>` when the build skips that install.", implementation: "already installed: %s", regression: "TestGoBuildSkipsInstalledPinnedStaticcheck"},
				{claim: "Stop the build with `go fix failed` when `go fix` fails.", implementation: `printf 'go fix failed\n' >&2`, regression: "TestGoBuildStopsOnFailedGoFix"},
				{claim: "List under `Fixed files:` only each previewed file whose content changed when `go fix` fails.", implementation: `cmp -s -- "$fix_path" "$fix_copies/$fix_index" || fix_changed+="$fix_path"$'\n'`, regression: "TestGoBuildStopsOnFailedGoFix"},
				{claim: "Install command binaries into `$(go env GOPATH)/bin`, except in a build under the Codex sandbox marker.", implementation: `install_dir="$bin_dir"`, regression: "TestGoBuildUnderSandboxMarkerInstallsIntoTemporaryFolder"},
				{claim: "Treat `CODEX_SANDBOX=seatbelt` as the Codex sandbox marker in full and targeted builds.", implementation: `if [ "${CODEX_SANDBOX:-}" = seatbelt ]; then`, regression: "TestGoBuildIgnoresOtherSandboxMarkerValues"},
				{claim: "Ignore the marker in a `--markdown` build, a build with no Go package, prep, and release.", implementation: `if [ "${CODEX_SANDBOX:-}" = seatbelt ]; then`, regression: "TestGoReleaseCompilesEachUtilityOnceBeforeInstall"},
				{claim: "Print the step heading `" + sandboxHeading + "` under the marker, before the first Go command.", implementation: sandboxHeading, regression: "TestGoBuildUnderSandboxMarkerInstallsIntoTemporaryFolder"},
				{claim: "Keep each inherited cache folder that the build can write to under the marker.", implementation: `if ! _sandbox_cache_writable "$go_cache"; then`, regression: "TestGoBuildUnderSandboxMarkerKeepsWritableCaches"},
				{claim: "Take the inherited Go build cache from `go env GOCACHE`.", implementation: `go_cache=$(go env GOCACHE 2>/dev/null) || go_cache=''`, regression: "TestGoBuildUnderSandboxMarkerKeepsWritableCaches"},
				{claim: "Take the inherited staticcheck cache from `STATICCHECK_CACHE`, or from `$HOME/Library/Caches/staticcheck` when that variable is unset or empty.", implementation: `static_cache="${HOME:-}/Library/Caches/staticcheck"`, regression: "TestGoBuildUnderSandboxMarkerKeepsWritableCaches"},
				{claim: "Export `GOCACHE` or `STATICCHECK_CACHE` as a folder inside the build's temporary folder for each cache that the build cannot write to.", implementation: `export STATICCHECK_CACHE="$static_cache"`, regression: "TestGoBuildUnderSandboxMarkerInstallsIntoTemporaryFolder"},
				{claim: "Treat a cache folder as writable only when every step of the build's probe succeeds.", implementation: `_sandbox_cache_writable() { # $1=dir`, regression: "TestGoBuildUnderSandboxMarkerKeepsWritableCaches"},
				{claim: "Create an absent cache folder as the first probe step.", implementation: `mkdir -p -- "$dir" 2>/dev/null || return 1`, regression: "TestGoBuildUnderSandboxMarkerKeepsWritableCaches"},
				{claim: "Create a uniquely named subfolder with one file in the cache folder as the next probe step.", implementation: `mktemp -d "$dir/.govna-probe.XXXXXX"`, regression: "TestGoBuildUnderSandboxMarkerKeepsWritableCaches"},
				{claim: "Remove that subfolder as the last probe step.", implementation: `rm -rf -- "$_build_probe_dir" 2>/dev/null || rc=1`, regression: "TestGoBuildUnderSandboxMarkerKeepsWritableCaches"},
				{claim: "Treat a cache value that is not an absolute path as not writable.", implementation: `case "$dir" in /*) ;; *) return 1 ;; esac`, regression: "TestGoBuildUnderSandboxMarkerKeepsWritableCaches"},
				{claim: "Print nothing from a cache probe.", implementation: `{ : >"$_build_probe_dir/probe"; } 2>/dev/null || rc=1`, regression: "TestGoBuildUnderSandboxMarkerKeepsWritableCaches"},
				{claim: "Remove a leftover cache probe on every handled exit.", implementation: `! rm -rf -- "$_build_probe_dir"; then`, regression: "TestGoBuildSignalsTerminateAndCleanOwnedArtifacts"},
				{claim: "Print `Go build cache: <path>` and `staticcheck cache: <path>` under the heading, with the folder each one uses.", implementation: "staticcheck cache: %s", regression: "TestGoBuildUnderSandboxMarkerInstallsIntoTemporaryFolder"},
				{claim: "Install a missing staticcheck under the marker with `GOBIN` set to a folder inside the temporary folder.", implementation: `export GOBIN="$tools_dir"`, regression: "TestGoBuildUnderSandboxMarkerInstallsMissingStaticcheckInTemporaryFolder"},
				{claim: "Run that staticcheck from that folder.", implementation: `_staticcheck_path="$tools_dir/staticcheck$ext"`, regression: "TestGoBuildUnderSandboxMarkerInstallsMissingStaticcheckInTemporaryFolder"},
				{claim: "Print `" + sandboxStaticcheckLine + "` when that install fails.", implementation: sandboxStaticcheckLine, regression: "TestGoBuildUnderSandboxMarkerInstallsMissingStaticcheckInTemporaryFolder"},
				{claim: "Install each validated utility under the marker into a folder inside the temporary folder, with the same atomic step.", implementation: `install_dir="$_build_owned_dir/installed"`, regression: "TestGoBuildUnderSandboxMarkerInstallsIntoTemporaryFolder"},
				{claim: "Apply the absent-or-regular-file destination check to that folder under the marker.", implementation: `output_path="$install_dir/$target$ext"`, regression: "TestGoBuildUnderSandboxMarkerLeavesBinSymlink"},
				{claim: "Print `not updated: <path>` in place of each `installed: <path>` line under the marker, where `<path>` is the utility's place in `$(go env GOPATH)/bin`.", implementation: "not updated: %s", regression: "TestGoBuildUnderSandboxMarkerInstallsIntoTemporaryFolder"},
				{claim: "Print `" + sandboxClosingLine + "` after those lines.", implementation: sandboxClosingLine, regression: "TestGoBuildUnderSandboxMarkerInstallsIntoTemporaryFolder"},
				{claim: "Leave `$(go env GOPATH)/bin` untouched under the marker, even when the build can write to it.", implementation: "# A sandboxed build never writes to the real bin folder.", regression: "TestGoBuildUnderSandboxMarkerKeepsWritableCaches"},
			},
		},
		{
			name: "Rust", claimsPath: "govna/canon-spec.md",
			config: canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: "Rust", Utilities: true},
			bindings: []binding{
				{claim: "Run each declared child's `build.sh` before the parent's own build steps during a full build.", implementation: "_build_children \"$child_scoped\" build.sh", regression: "TestChildBuildHelperRunsMatchingChildren"},
				{claim: "Reject a registry without the `govna-children-v1` header, a final newline, or unique, byte-sorted, slash-normalized relative paths.", implementation: "_children_validate \"$registry\" || return 1", regression: "TestChildRegistryReadersAgree"},
				{claim: "Refuse a release from a detached `HEAD` before the approval prompt in every stack.", implementation: "_rel_refuse_detached_head || return 1", regression: "TestDetachedHeadReleaseIsRefused"},
				{claim: "Push the branch with `git push -u origin HEAD` when it has no upstream.", implementation: "_rel_push_branch_args=(push -u origin HEAD)", regression: "TestFirstReleaseWithoutCommitsSetsUpstream"},
				{claim: "Use `unborn` in place of the `HEAD` hash in the validation token before the first commit.", implementation: "printf 'unborn\\n'", regression: "test_validation_token_without_commits", shellRegression: true, claimsPath: "govna/development-guidelines.md"},
				{claim: "Accept `--yes` or `-y` after the two release arguments in every stack.", implementation: "-y | --yes) _rel_assume_yes=1", regression: "TestNonGoReleaseYesSkipsOnlyThePrompt"},
				{claim: "Skip only the approval prompt under `--yes`.", implementation: "printf '%s\\n' 'y (--yes)'", regression: "TestNonGoReleaseYesSkipsOnlyThePrompt"},
				{claim: "Reject a Rust or Swift release whose tag, message, or CHANGELOG row prep did not prepare in the current repository before the approval prompt.", implementation: "_release_validate_prepared", regression: "TestNonGoReleaseRefusesUnpreparedTagAndMessage"},
				{claim: "Require one literal `PROGRAM_VERSION: &str` strict stable SemVer declaration in each declared binary path.", implementation: "_validate_utility_declarations", regression: "test_utility_declaration_validation", shellRegression: true},
				{claim: "Validate each compiled utility result before installing that utility.", implementation: "_validate_compiled_utility \"$target\" \"$version\"", regression: "test_compiled_version_output", shellRegression: true, claimsPath: "govna/build-release.md"},
				{claim: "Install binaries into `$CARGO_HOME/bin`, or `$HOME/.cargo/bin` when `CARGO_HOME` is unset, except in a build under the Codex sandbox marker.", implementation: `install_dest="$install_root"`, regression: "test_sandbox_marker_values", shellRegression: true},
				{claim: "Treat `CODEX_SANDBOX=seatbelt` as the Codex sandbox marker in full and scoped Rust builds.", implementation: `if [ "${CODEX_SANDBOX:-}" = seatbelt ] && [ -z "${GOVNA_PREP_CARGO_TARGET_DIR:-}" ]; then`, regression: "test_sandbox_marker_values", shellRegression: true},
				{claim: "Ignore the marker in a `--markdown` build, a build with no Rust package, and each build that prep starts.", implementation: `[ -z "${GOVNA_PREP_CARGO_TARGET_DIR:-}" ]`, regression: "test_sandbox_ignored_by_prep_builds", shellRegression: true},
				{claim: "Print the step heading `" + sandboxHeading + "` under the marker, before the first Cargo command.", implementation: sandboxHeading, regression: "test_sandbox_full_build", shellRegression: true},
				{claim: "Install each utility under the marker with `--root` set to a folder inside the Cargo target.", implementation: `install_dest="$_cargo_target/govna-sandbox-install"`, regression: "test_sandbox_full_build", shellRegression: true},
				{claim: "Leave `bin`, `.crates.toml`, and `.crates2.json` in the Cargo install root unchanged under the marker, even when that root is writable.", implementation: `--root "$install_dest"`, regression: "test_sandbox_full_build", shellRegression: true},
				{claim: "Pass `--offline` to each `cargo install` under the marker.", implementation: `--locked ${install_offline:+"$install_offline"} --root "$install_dest"`, regression: "test_sandbox_full_build", shellRegression: true},
				{claim: "Print `not updated: <path>` in place of the script's install status line under the marker, where `<path>` is the utility's place in the Cargo install root.", implementation: `printf '    not updated: %s\n' "$(cya4 "$output")"`, regression: "test_sandbox_full_build", shellRegression: true},
				{claim: "End the Rust build's `not updated:` lines with the closing line that the Go build prints under the marker.", implementation: sandboxClosingLine, regression: "test_sandbox_full_build", shellRegression: true},
			},
		},
		{
			name: "Swift", claimsPath: "govna/canon-spec.md",
			config: canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: "Swift", Utilities: true},
			bindings: []binding{
				{claim: "Run each declared child's `build.sh` before the parent's own build steps during a full build.", implementation: "_build_children \"$child_scoped\" build.sh", regression: "TestChildBuildHelperRunsMatchingChildren"},
				{claim: "Reject a registry without the `govna-children-v1` header, a final newline, or unique, byte-sorted, slash-normalized relative paths.", implementation: "_children_validate \"$registry\" || return 1", regression: "TestChildRegistryReadersAgree"},
				{claim: "Refuse a release from a detached `HEAD` before the approval prompt in every stack.", implementation: "_rel_refuse_detached_head || return 1", regression: "TestDetachedHeadReleaseIsRefused"},
				{claim: "Push the branch with `git push -u origin HEAD` when it has no upstream.", implementation: "_rel_push_branch_args=(push -u origin HEAD)", regression: "TestFirstReleaseWithoutCommitsSetsUpstream"},
				{claim: "Accept `--yes` or `-y` after the two release arguments in every stack.", implementation: "-y | --yes) _rel_assume_yes=1", regression: "TestNonGoReleaseYesSkipsOnlyThePrompt"},
				{claim: "Skip only the approval prompt under `--yes`.", implementation: "printf '%s\\n' 'y (--yes)'", regression: "TestNonGoReleaseYesSkipsOnlyThePrompt"},
				{claim: "Reject a Rust or Swift release whose tag, message, or CHANGELOG row prep did not prepare in the current repository before the approval prompt.", implementation: "_release_validate_prepared", regression: "TestNonGoReleaseRefusesUnpreparedTagAndMessage"},
				{claim: "Keep SwiftPM artifacts in one invocation-owned external scratch directory and clean it on success, failure, and handled signals.", implementation: "govna-swift-build.XXXXXX", regression: "TestSupportedProfileCommandParity"},
				{claim: "Run strict toolchain formatting, debug compilation, tests, and release compilation with compiler warnings as errors.", implementation: "-Xswiftc -warnings-as-errors", regression: "TestSupportedProfileCommandParity"},
				{claim: "Install executable products into `${SWIFT_BIN_HOME:-$HOME/.local/bin}` by atomically replacing regular destination files and refusing unsafe entries, except in a build under the Codex sandbox marker.", implementation: `_install_real="$physical"`, regression: "TestSwiftBuildIgnoresSandboxMarker"},
				{claim: "Stop the Swift build when the install step fails.", implementation: `_install_products "$bin_path" "${install_products[@]}" || return $?`, regression: "TestSwiftBuildStopsWhenInstallFails"},
				{claim: "Treat `CODEX_SANDBOX=seatbelt` as the Codex sandbox marker in full and scoped Swift builds.", implementation: `if [ "${CODEX_SANDBOX:-}" = seatbelt ] && [ -z "${GOVERNA_SWIFT_PREP:-}" ]; then`, regression: "TestSwiftBuildIgnoresSandboxMarker"},
				{claim: "Ignore the marker in a `--markdown` build, a build with no Swift package, and each build that prep starts.", implementation: `[ -z "${GOVERNA_SWIFT_PREP:-}" ]`, regression: "TestSwiftBuildIgnoresSandboxMarker"},
				{claim: "Print the step heading `" + sandboxHeading + "` under the marker, before the `Package.swift` check.", implementation: sandboxHeading, regression: "TestSwiftBuildUnderSandboxMarkerStopsOnFailures"},
				{claim: "Set `CLANG_MODULE_CACHE_PATH` under the marker to a folder inside the scratch directory for each Swift command that runs after the scratch directory exists.", implementation: `export CLANG_MODULE_CACHE_PATH="$_swift_scratch/clang-module-cache"`, regression: "TestSwiftBuildUnderSandboxMarkerInstallsIntoTemporaryFolder"},
				{claim: "Pass `--disable-sandbox` to each `swift package`, `swift build`, and `swift test` call under the marker.", implementation: "common+=(--disable-sandbox)", regression: "TestSwiftBuildUnderSandboxMarkerInstallsIntoTemporaryFolder"},
				{claim: "Pass `-debug-info-format none` to each release compilation under the marker.", implementation: "release_extra=(-debug-info-format none)", regression: "TestSwiftScopedBuildUnderSandboxMarker"},
				{claim: "Install executable products under the marker into a folder inside the scratch directory.", implementation: `_install_root="$_swift_scratch/govna-sandbox-install"`, regression: "TestSwiftBuildUnderSandboxMarkerInstallsIntoTemporaryFolder"},
				{claim: "Leave the install directory unchanged under the marker, even when it is writable.", implementation: `physical=$(_resolve_missing_path "$root")`, regression: "TestSwiftBuildUnderSandboxMarkerLeavesInstallFolder"},
				{claim: "Keep the relative-path, inside-repository, and unsafe-directory refusals for the install directory under the marker.", implementation: "_fail 'build: unsafe Swift install directory; choose a dedicated bin directory'", regression: "TestSwiftBuildUnderSandboxMarkerStopsOnFailures"},
				{claim: "Print `not updated: \"<path>\"` in place of `installed: \"<path>\"` under the marker, where `<path>` is the product's place in the install directory.", implementation: `'not updated:' "$(gra5 "$(_quote "$_install_real/$product")")"`, regression: "TestSwiftBuildUnderSandboxMarkerInstallsIntoTemporaryFolder"},
				{claim: "End the Swift build's `not updated:` lines with the closing line that the Go build prints under the marker.", implementation: sandboxClosingLine, regression: "TestSwiftScopedBuildUnderSandboxMarker"},
			},
		},
	}

	scanTest := "TestBareIdentifierScanFindsOnlyDisallowedIdentifiers"
	sharedScan := []binding{
		{claim: "Count a symbolic link by its own path.", implementation: "[ -f \"$rel\" ] || continue", regression: scanTest},
		{claim: "Run the scan at the start of every prep, before any write or dry-run report.", implementation: "_bare_id_check || return 1", regression: "TestPrepStopsOnBareIdentifierBeforeAnyWrite"},
		{claim: "Treat an uppercase AC, AT, or IE followed by digits, with no adjacent letter, digit, or underscore, as bare.", implementation: "match(rest, /(AC|AT|IE)[0-9]+/)", regression: scanTest},
		{claim: "Treat a one-line `<!-- Historical: ... -->` comment as a Markdown `Historical:` comment.", implementation: "rest ~ /^[ \\t]*Historical:/", regression: scanTest},
		{claim: "Skip `tests/fixtures/` and every `testdata/` directory.", implementation: "tests/fixtures/* | testdata/* | */testdata/*) continue", regression: scanTest},
		{claim: "Name the file, line, identifier, and a placeholder fix such as `AC<N>` in each finding.", implementation: "bare identifier %s; replace it with plain words or a placeholder such as AC<N>", regression: scanTest},
	}
	for i := range profiles {
		profiles[i].bindings = append(profiles[i].bindings, sharedScan...)
		profiles[i].bindings = append(profiles[i].bindings,
			binding{claim: "Accept a repository with no commits during release prep.", implementation: "_head_is_unborn", regression: "TestPrepWithoutCommits"},
			binding{claim: "Capture the complete candidate Git tree without changing the repository index.", implementation: "GIT_INDEX_FILE=", regression: "TestReleaseCoreCandidateAndRetry"},
			binding{claim: "Display the candidate files and exact release sequence before approval.", implementation: "Candidate tree files:", regression: "TestReleaseCoreCandidateAndRetry"},
			binding{claim: "Verify the staged and committed trees against the approved candidate.", implementation: "_verify_release_commit", regression: "TestReleaseCoreRejectsCorruptedResults"},
			binding{claim: "Require the release commit to use the exact approved message.", implementation: "new commit message differs from the approved release message", regression: "TestReleaseCoreRejectsCorruptedResults"},
			binding{claim: "Require the release tag to identify the verified commit before pushing.", implementation: "created tag does not identify verified HEAD", regression: "TestReleaseCoreRejectsCorruptedResults"},
			binding{claim: "Require a clean working tree after the release commit.", implementation: "working tree is not clean after commit", regression: "TestReleaseCoreRejectsCorruptedResults"},
			binding{claim: "Keep prep and release temporary state outside the resolved worktree when `TMPDIR` points inside it.", implementation: "_release_temp_root", regression: "TestPrepAndReleaseKeepTemporaryStateOutsideWorktree"},
		)
		profiles[i].bindings = append(profiles[i].bindings,
			binding{claim: "Keep release and prep safety checks in one fragment that every build script renders.", implementation: "# --- release core (one fragment in every build script) ---", regression: "TestReleaseCoreIsSharedByEveryScript"},
			binding{claim: "Reject a changed candidate tree after approval.", implementation: "candidate tree changed after approval; nothing was staged", regression: "TestReleaseCoreCandidateAndRetry"},
			binding{claim: "Reuse an approved retry commit only when the tag is absent, Git state is clean, the full commit message matches, and prepared metadata matches.", implementation: "reuse the displayed clean HEAD commit", regression: "TestReleaseCoreCandidateAndRetry"},
			binding{claim: "Create the first commit during release in a repository with no commits.", implementation: "_head_is_unborn", regression: "TestFirstReleaseWithoutCommitsSetsUpstream"},
			binding{claim: "Compare prep's resulting paths with its planned transformations after its last write and post-change build.", implementation: "_prep_plan_verify", regression: "TestPrepCoreRejectsUnplannedChanges"},
			binding{claim: "Verify each planned version bump, CHANGELOG row, AC deletion, and `plan.md` sweep against its expected result.", implementation: "_prep_verify_expected_files", regression: "TestPrepCoreRejectsUnplannedChanges"},
			binding{claim: "Skip the pre-write Git tree capture during a release-prep dry run.", implementation: "_prep_plan_begin", regression: "TestPrepDryRunWritesNoGitObjectsPerStack"},
		)
		if profiles[i].name == "DOC" {
			profiles[i].bindings = append(profiles[i].bindings,
				binding{claim: "Scan only root `AGENTS.md`, `README.md`, `plan.md`, `CHANGELOG.md`, and every Markdown file under `govna/` for bare AC, AT, and IE identifiers.", implementation: "AGENTS.md | README.md | plan.md | CHANGELOG.md | govna/*) ;;", regression: scanTest},
				binding{claim: "Keep the scan in one helper block that differs from the CODE block only in its file list.", implementation: strings.TrimSuffix(bareIdentifierDocBlockStart, "\n"), regression: "TestBareIdentifierScanIsSharedByEveryScript"},
				binding{claim: "Stop prep on each identifier that the `AGENTS.md` bare-identifier rules do not allow.", implementation: "bare identifier scan found %s issue(s)", regression: scanTest},
				binding{claim: "Require Bash 5.0 or later in the self-contained build script, through a version check that runs under any Bash.", implementation: bashGateLine, regression: "TestBuildScriptsStopOnOldBash"},
				binding{claim: "Fail prep when the root `CHANGELOG.md` target is missing.", implementation: "no canonical CHANGELOG.md target was found", regression: "TestPrepChangelogChecksPerStack"},
				binding{claim: "Reject an existing row whose first cell equals the target version before any write.", implementation: "if (value == version) count++", regression: "TestPrepChangelogChecksPerStack"},
				binding{claim: "Keep these checks and the row insert in one fragment that every build script renders.", implementation: strings.TrimSuffix(changelogBlockStart, "\n"), regression: "TestChangelogFragmentIsSharedByEveryScript"},
				binding{claim: "Keep AC reference parsing, AC deletion, and the `plan.md` sweep in one fragment that every build script renders.", implementation: strings.TrimSuffix(acCleanupBlockStart, "\n"), regression: "TestACCleanupFragmentIsSharedByEveryScript"},
				binding{claim: "Prep runs two automated checks: the Markdown identifier scan of governed Markdown and the `plan.md` check.", implementation: "_bare_id_check || return 1", regression: "TestPrepStopsOnBareIdentifierBeforeAnyWrite"},
				binding{claim: "Run the `plan.md` check in `## plan.md Check` right after the Markdown identifier scan at the start of every prep.", implementation: "_plan_check || return 1", regression: "TestRenderedPlanCheckPerStack"},
				binding{claim: "Sweep each `plan.md` IE item whose AC pointer, on any of its lines, matches: its first line through its indented later lines.", implementation: "isitem = ($0 ~ /^- IE[0-9]+: /)", regression: "TestRenderedSweepRemovesWrappedPointerItems"},
			)
			continue
		}
		formatting := "TestBareIdentifierScanRunsBeforeFormatting"
		if profiles[i].name == "Go" {
			formatting = "TestRenderedGoBuildExecutesWithoutNetwork"
		}
		profiles[i].bindings = append(profiles[i].bindings,
			binding{claim: "Scan only root `AGENTS.md`, `README.md`, `arch.md`, `plan.md`, `history.md`, `CHANGELOG.md`, and every Markdown file under `govna/` for bare AC, AT, and IE identifiers.", implementation: "AGENTS.md | README.md | arch.md | plan.md | history.md | CHANGELOG.md | govna/*) ;;", regression: scanTest},
			binding{claim: "Keep the scan in one helper block that is identical in every CODE build script.", implementation: strings.TrimSuffix(bareIdentifierBlockStart, "\n"), regression: "TestBareIdentifierScanIsSharedByEveryScript"},
			binding{claim: "Run the scan before the first formatting step of every full and scoped build.", implementation: "_bare_id_check || return 1", regression: formatting},
			binding{claim: "Fail on each identifier that `AGENTS.md` `### AC Mechanics` and `### Child Repositories` do not allow.", implementation: "bare identifier scan found %s issue(s)", regression: scanTest},
			binding{claim: "Treat a repository as a child when its `AGENTS.md` has a line that starts with `This repository is a Govna child repository.`.", implementation: "_bare_id_is_child", regression: scanTest},
			binding{claim: "Check root `plan.md` right after the Markdown identifier scan in every build that runs that scan.", implementation: "_plan_check || return 1", regression: "TestRenderedPlanCheckPerStack"},
			binding{claim: "Keep the check in one fragment that every build script renders.", implementation: strings.TrimSuffix(planCheckBlockStart, "\n"), regression: "TestPlanCheckIsSharedByEveryScript"},
			binding{claim: "Fail on each line over 110 characters outside a fenced code block.", implementation: "wrap it at a space within 110 characters", regression: "TestRenderedPlanCheckPerStack"},
			binding{claim: "Fail on a `## Product Direction` heading in a CODE `plan.md`.", implementation: "## Product Direction belongs in arch.md", regression: "TestRenderedPlanCheckPerStack"},
			binding{claim: "Require `## Ideas To Explore` to hold exactly one `Highest IE number used: <N>` line, above `### Deferred`.", implementation: "## Ideas To Explore lacks a Highest IE number used line", regression: "TestRenderedPlanCheckNumberFindingsPerStack"},
			binding{claim: "Fail on each IE item whose number is above that line's number.", implementation: `" is above Highest IE number used: "`, regression: "TestRenderedPlanCheckNumberFindingsPerStack"},
			binding{claim: "Fail on each IE item whose number an earlier item in the file holds.", implementation: `" repeats the number of an earlier item; `, regression: "TestRenderedPlanCheckNumberFindingsPerStack"},
			binding{claim: "Fail on each IE item that lacks exactly one blank line between it and the adjacent item above, as `## IE spacing` defines both.", implementation: "keep exactly one blank line between adjacent IE items", regression: "TestRenderedPlanCheckNumberFindingsPerStack"},
			binding{claim: "Fail when that line's number is below the number of the line in the `plan.md` at `HEAD`.", implementation: `"Highest IE number used dropped from "`, regression: "TestRenderedPlanCheckAgainstHeadPerStack"},
			binding{claim: "Fail on each IE item that the `plan.md` at `HEAD` lacks, unless its number is above the number of the line at `HEAD`.", implementation: `" is a new item, but the committed Highest IE number used is "`, regression: "TestRenderedPlanCheckAgainstHeadPerStack"},
			binding{claim: "Read the `plan.md` at `HEAD` with one `git show HEAD:./plan.md`, with lazy fetching disabled through `GIT_NO_LAZY_FETCH=1`.", implementation: "head_plan=$(GIT_NO_LAZY_FETCH=1 git show HEAD:./plan.md 2>/dev/null) || head_plan=''", regression: "TestRenderedPlanCheckAgainstHeadPerStack"},
			binding{claim: "Skip both comparisons with `HEAD`, with no git error in the output, when git cannot read that file or it holds no line.", implementation: "      if (hhave) {\n", regression: "TestRenderedPlanCheckAgainstHeadPerStack"},
			binding{claim: "Treat no line in fenced code as an IE item or as the `Highest IE number used` line.", implementation: "    fchar != \"\" { next }\n", regression: "TestRenderedPlanCheckPerStack"},
			binding{claim: "Pass a `plan.md` that holds the line and no IE item.", implementation: "        for (i = 1; i <= items; i++)\n          if (itemnum[i] > highest)\n", regression: "TestRenderedPlanCheckPerStack"},
			binding{claim: "Require Bash 5.0 or later in self-contained build scripts, through a version check that runs under any Bash.", implementation: bashGateLine, regression: "TestBuildScriptsStopOnOldBash"},
			binding{claim: "Fail prep when the root `CHANGELOG.md` target is missing.", implementation: "no canonical CHANGELOG.md target was found", regression: "TestPrepChangelogChecksPerStack"},
			binding{claim: "Reject an existing row whose first cell equals the target version before any write.", implementation: "if (value == version) count++", regression: "TestPrepChangelogChecksPerStack"},
			binding{claim: "Keep these checks and the row insert in one fragment that every build script renders.", implementation: strings.TrimSuffix(changelogBlockStart, "\n"), regression: "TestChangelogFragmentIsSharedByEveryScript"},
			binding{claim: "Keep AC reference parsing, AC deletion, and the `plan.md` sweep in one fragment that every build script renders.", implementation: strings.TrimSuffix(acCleanupBlockStart, "\n"), regression: "TestACCleanupFragmentIsSharedByEveryScript"},
			binding{claim: "Sweep each `plan.md` IE item whose AC pointer, on any of its lines, matches: its first line through its indented later lines.", implementation: "isitem = ($0 ~ /^- IE[0-9]+: /)", regression: "TestRenderedSweepRemovesWrappedPointerItems"},
		)
	}

	root := repoRoot(t)
	goRegressions := string(mustRead(t, filepath.Join(root, "internal/buildtest/release_core_test.go"))) + string(mustRead(t, filepath.Join(root, "internal/buildtest/build_test.go"))) + string(mustRead(t, filepath.Join(root, "internal/buildtest/plan_check_test.go"))) + string(mustRead(t, filepath.Join(root, "internal/buildtest/changelog_test.go"))) + string(mustRead(t, filepath.Join(root, "internal/buildtest/ac_cleanup_test.go")))
	rustRegressions := string(mustRead(t, filepath.Join(root, "internal/buildtest/testdata/rust-build-cli.sh")))
	spec := string(mustRead(t, filepath.Join(root, "govna/canon-spec.md")))
	for _, profile := range profiles {
		t.Run(profile.name, func(t *testing.T) {
			files, err := canon.Render(profile.config)
			if err != nil {
				t.Fatal(err)
			}
			rendered := map[string]string{}
			for _, file := range files {
				rendered[file.Path] = string(file.Content)
			}
			// The tool specification is repository-owned, so no render carries
			// it. Claims come from it and from the rendered release document.
			rendered["govna/canon-spec.md"] = spec
			script := rendered["build.sh"]
			claims := rendered[profile.claimsPath]
			if profile.claimsPath != "govna/canon-spec.md" {
				claims += "\n" + spec
			}
			if script == "" || claims == "" {
				t.Fatalf("render omits build.sh or %s", profile.claimsPath)
			}
			check := exec.Command(bash5, "-n")
			check.Stdin = strings.NewReader(script)
			if output, err := check.CombinedOutput(); err != nil {
				t.Fatalf("rendered build syntax: %v: %s", err, output)
			}
			for _, item := range profile.bindings {
				governing := claims
				if item.claimsPath != "" {
					governing = rendered[item.claimsPath]
				}
				if !strings.Contains(governing, item.claim) {
					t.Errorf("governing claims omit %q", item.claim)
				}
				if !strings.Contains(script, item.implementation) {
					t.Errorf("rendered command omits implementation marker %q for claim %q", item.implementation, item.claim)
				}
				regressions := goRegressions
				declaration := "func " + item.regression + "("
				if item.shellRegression {
					regressions = rustRegressions
					declaration = item.regression + "()"
				}
				if !strings.Contains(regressions, declaration) {
					t.Errorf("claim %q has no named regression %s", item.claim, item.regression)
				}
			}
		})
	}
}

func TestGoBuildRejectsValidationTokens(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	script, err := os.ReadFile(filepath.Join(root, "build.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"_validation_token()", "_validation_fingerprints()", "refresh_validation_token_run()", "==> Validation token:"} {
		if strings.Contains(string(script), forbidden) {
			t.Fatalf("Go build contains token behavior %q", forbidden)
		}
	}
	out, err := run(t, root, "", "./build.sh", "prep", "--validation-token", "secret-evidence", "v9.9.9", "test")
	if err == nil || !strings.Contains(out, "unsupported for Go") || strings.Contains(out, "secret-evidence") {
		t.Fatalf("token rejection: %v: %s", err, out)
	}
}

func TestRenderedGoBuildMatchesRoot(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	a, err := os.ReadFile(filepath.Join(root, "build.sh"))
	if err != nil {
		t.Fatal(err)
	}
	b := mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl"))
	for _, marker := range []string{"Validate compiled utility versions", "Install validated utilities", "Compile release utilities", "resulting paths differ from the planned transformations", sandboxHeading} {
		if !strings.Contains(string(a), marker) || !strings.Contains(string(b), marker) {
			t.Fatalf("root/rendered Go build scripts lack shared marker %q", marker)
		}
	}
	for _, marker := range []string{
		"for d in cmd/*/; do\n    [ -f \"${d}main.go\" ] || continue\n    discovered_targets+=(\"$(basename \"$d\")\")\n  done",
		"discovered_list=$(printf '%s\\n' \"${discovered_targets[@]}\" | LC_ALL=C sort)",
		"_install_validated_utility()",
		"_pin_go_toolchain()",
		"_staticcheck_failure_hint()",
		"trap '_build_signal_exit 143' TERM",
	} {
		if !strings.Contains(string(a), marker) || !strings.Contains(string(b), marker) {
			t.Fatalf("root/rendered Go target discovery lacks shared marker %q", marker)
		}
	}
	if !strings.Contains(string(a), "_validate_root_canon_version") || strings.Contains(string(b), "_validate_root_canon_version") {
		t.Fatal("root-only canon-version boundary is incorrect")
	}
	if strings.Contains(string(a), "_install_compiled_utility") || strings.Contains(string(b), "_install_compiled_utility") {
		t.Fatal("retired root-only install wrapper remains")
	}
	releaseMarker := []byte("# Release path\n")
	aRelease := bytes.Index(a, releaseMarker)
	bRelease := bytes.Index(b, releaseMarker)
	if aRelease < 0 || bRelease < 0 || !bytes.Equal(a[aRelease:], b[bRelease:]) {
		t.Fatal("root and rendered Go prep/release implementations differ")
	}
}

func TestRenderedGoHelperClosure(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	path := filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl")
	script := string(mustRead(t, path))
	closure := scanShellHelperClosure(script)
	if err := closure.validate(); err != nil {
		t.Fatal(err)
	}
	for _, helper := range []string{"_build_signal_exit", "_capture_worktree_tree", "_extract_template_version", "_print_coverage_summary", "_domain_coverage", "_extract_program_version", "_install_validated_utility", "_is_strict_stable_semver", "_pin_go_toolchain", "_release_compile_validate_install", "_staticcheck_failure_hint", "_tmp_root", "_utility_count_label", "_validate_changelog_shape", "_bare_id_check", "_bare_id_is_child", "_bare_id_list_files", "_bare_id_scan"} {
		if closure.definitions[helper] != 1 {
			t.Errorf("%s definitions=%d", helper, closure.definitions[helper])
		}
	}
	wantReferences := []string{
		"_bare_id_check",
		"_bare_id_is_child",
		"_bare_id_list_files",
		"_bare_id_scan",
		"_build_children",
		"_byte_len",
		"_capture_worktree_tree",
		"_changelog_prep_check",
		"_child_override_candidates",
		"_child_override_recovery",
		"_children_check_overrides",
		"_children_dirs",
		"_children_fail",
		"_children_owner",
		"_children_run_build",
		"_children_validate",
		"_cleanup_build_owned",
		"_cleanup_prep_owned",
		"_collect_test_files",
		"_color_init",
		"_count_program_version_declarations",
		"_domain_coverage",
		"_emit_usage_line",
		"_empty_tree",
		"_ensure_git_repo",
		"_ensure_staticcheck",
		"_extract_program_version",
		"_extract_template_version",
		"_failure",
		"_go_quote",
		"_go_workspace_child",
		"_go_workspace_file",
		"_go_workspace_uses",
		"_head_is_unborn",
		"_help_probe_fail",
		"_install_validated_utility",
		"_is_blank",
		"_is_strict_stable_semver",
		"_join_comma_space",
		"_lint_regex_hits",
		"_lint_test_naming",
		"_markdown_change_set",
		"_markdown_checks",
		"_markdown_only_check",
		"_md_files",
		"_module_path",
		"_next_patch_tag",
		"_no_package",
		"_pin_go_toolchain",
		"_plan_check",
		"_plan_scan",
		"_prep_apply_changelog_insert",
		"_prep_apply_readme_usage",
		"_prep_apply_version_bump",
		"_prep_check_planned_paths",
		"_prep_delete_ac_files",
		"_prep_detect_changelog_targets",
		"_prep_detect_version_targets",
		"_prep_emit_package_report",
		"_prep_emit_release_command",
		"_prep_expected_paths",
		"_prep_find_ac_files",
		"_prep_find_ie_lines",
		"_prep_module_basename",
		"_prep_module_path",
		"_prep_parse_ac_refs",
		"_prep_plan_begin",
		"_prep_plan_verify",
		"_prep_prepare_expected_files",
		"_prep_print_dry_run",
		"_prep_release_class",
		"_prep_remove_ie_lines",
		"_prep_run_inner",
		"_prep_strip_module_major",
		"_prep_sweep_plan",
		"_prep_trim_line",
		"_prep_validate_ac_selection",
		"_prep_validate_git_state",
		"_prep_validate_module_major",
		"_prep_validate_multi_utility_versions",
		"_prep_validate_readme_usage",
		"_prep_validate_version_plan",
		"_prep_verify_expected_files",
		"_prep_verify_shared_result",
		"_prep_verify_version_targets",
		"_print_coverage_summary",
		"_readme_usage_line",
		"_readme_usage_version",
		"_recovery_error",
		"_rel_choose_branch_push",
		"_rel_refuse_detached_head",
		"_rel_step",
		"_release_compile_validate_install",
		"_release_core_cleanup",
		"_release_core_run",
		"_release_has_utilities",
		"_release_stack_after_commit",
		"_release_stack_sequence",
		"_release_stack_tag",
		"_release_stack_validate",
		"_release_temp_root",
		"_release_validate_prepared",
		"_run_git",
		"_sandbox_build_setup",
		"_sandbox_cache_writable",
		"_scan_nested_fences",
		"_shell_quote",
		"_staticcheck_failure_hint",
		"_staticcheck_is_pinned",
		"_tmp_root",
		"_trim",
		"_utility_count_label",
		"_validate_binary_provenance",
		"_validate_changelog_release_row",
		"_validate_changelog_shape",
		"_validate_prepared_changelogs",
		"_validate_release_message",
		"_validate_utility_help_output",
		"_validate_utility_version_output",
		"_verify_release_commit",
		"_wrap",
	}
	if got := closure.referenceNames(); strings.Join(got, "\n") != strings.Join(wantReferences, "\n") {
		t.Fatalf("helper references:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(wantReferences, "\n"))
	}
	if out, err := exec.Command(bash5, "-n", path).CombinedOutput(); err != nil {
		t.Fatalf("bash syntax: %v: %s", err, out)
	}
}

func TestRenderedGoHelperClosureRecognizesCallForms(t *testing.T) {
	t.Parallel()
	forms := []struct {
		name string
		call string
	}{
		{"direct call", "_known_helper"},
		{"command-boundary call", "true && _known_helper"},
		{"conditional call", "if ! _known_helper; then :; fi"},
		{"command substitution", "value=$(_known_helper)"},
		{"nested command substitution", `value=$(printf '%s' "$(_known_helper)")`},
		{"input process substitution", "cat < <(_known_helper)"},
		{"output process substitution", "cat > >(_known_helper)"},
		{"active heredoc substitution", "cat <<EOF\n$(_known_helper)\nEOF"},
	}
	for _, form := range forms {
		t.Run(form.name, func(t *testing.T) {
			closure := scanShellHelperClosure("_known_helper() { :; }\n" + form.call + "\n")
			if err := closure.validate(); err != nil {
				t.Fatal(err)
			}
			if got := closure.referenceNames(); len(got) != 1 || got[0] != "_known_helper" {
				t.Fatalf("helper references=%v", got)
			}
		})
	}
}

func TestRenderedGoHelperClosureRejectsMutations(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	script := string(mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl")))
	removed := strings.Replace(script, "_extract_program_version() {", "extract_program_version_removed() {", 1)
	if removed == script {
		t.Fatal("definition-removal mutation did not change the script")
	}
	mutations := map[string]string{
		"definition removed":          removed,
		"definition duplicated":       script + "\n_extract_program_version() { :; }\n",
		"direct call":                 script + "\n_missing_helper\n",
		"command-boundary call":       script + "\ntrue && _missing_helper\n",
		"conditional call":            script + "\nif ! _missing_helper; then :; fi\n",
		"command substitution":        script + "\nvalue=$(_missing_helper)\n",
		"nested command substitution": script + "\nvalue=$(printf '%s' \"$(_missing_helper)\")\n",
		"input process substitution":  script + "\ncat < <(_missing_helper)\n",
		"output process substitution": script + "\ncat > >(_missing_helper)\n",
		"active heredoc substitution": script + "\ncat <<EOF\n$(_missing_helper)\nEOF\n",
	}
	for name, mutated := range mutations {
		t.Run(name, func(t *testing.T) {
			if err := scanShellHelperClosure(mutated).validate(); err == nil {
				t.Fatal("mutation passed helper-closure validation")
			}
		})
	}
}

func TestRenderedGoHelperClosureIgnoresNonCalls(t *testing.T) {
	t.Parallel()
	corpus := `_known_helper() { :; }
_shell_variable=value
$_variable_command argument
"$_quoted_variable_command" argument
# _comment_only
pattern='(_single_quoted_data)'
pattern="(_double_quoted_data)"
awk 'BEGIN { _embedded_language() }'
cat <<'EOF'
_quoted_heredoc_data
$(_quoted_heredoc_substitution)
EOF
cat <<EOF
_unquoted_heredoc_data
EOF
`
	closure := scanShellHelperClosure(corpus)
	if err := closure.validate(); err != nil {
		t.Fatal(err)
	}
	if got := closure.referenceNames(); len(got) != 0 {
		t.Fatalf("non-calls classified as helpers: %v", got)
	}
	if closure.definitions["_known_helper"] != 1 {
		t.Fatalf("definition count=%d", closure.definitions["_known_helper"])
	}
}

func TestRenderedGoBuildExecutesWithoutNetwork(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := t.TempDir()
	script := mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl"))
	writeBuildFixture(t, filepath.Join(dir, "build.sh"), script, 0o755)
	writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte("module example.com/widget\n\ngo 1.27.0\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "cmd/alpha/main.go"), []byte("package main\n\nconst programVersion = \"1.0.0\"\n\nfunc main() {}\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "cmd/widget/main.go"), []byte("package main\n\nconst programVersion = \"1.2.3\"\n\nfunc main() {}\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "cmd/zeta/main.go"), []byte("package main\n\nconst programVersion = \"2.0.0\"\n\nfunc main() {}\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "cmd/shared/shared.go"), []byte("package shared\n\nfunc Value() string { return \"shared\" }\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "internal/domain/domain.go"), []byte("package domain\n"), 0o644)

	fakeBin := filepath.Join(dir, "fakebin")
	gopath := filepath.Join(dir, "gopath")
	tmpRoot := filepath.Join(dir, "tmp")
	trace := filepath.Join(dir, "go.trace")
	if err := os.MkdirAll(fakeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(tmpRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeGo := fakeGoScript
	writeBuildFixture(t, filepath.Join(fakeBin, "go"), []byte(fakeGo), 0o755)
	fakeMv := "#!/bin/bash\nprintf 'mv %s\\n' \"$*\" >>\"$FAKE_TRACE\"\nif [ \"${FAKE_MV_FAIL:-}\" = 1 ]; then printf 'injected install failure\\n' >&2; exit 9; fi\nexec /bin/mv \"$@\"\n"
	writeBuildFixture(t, filepath.Join(fakeBin, "mv"), []byte(fakeMv), 0o755)
	realMktemp, err := exec.LookPath("mktemp")
	if err != nil {
		t.Fatal(err)
	}
	fakeMktemp := fmt.Sprintf("#!/bin/bash\nprintf 'mktemp %%s\\n' \"$*\" >>\"$FAKE_TRACE\"\nexec %q \"$@\"\n", realMktemp)
	writeBuildFixture(t, filepath.Join(fakeBin, "mktemp"), []byte(fakeMktemp), 0o755)
	if err := os.MkdirAll(filepath.Join(gopath, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(bash5, "./build.sh")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"NO_COLOR=1",
		"TERM=dumb",
		"GOVNA_FORCE_TTY=0",
		"FAKE_GOPATH="+gopath,
		"FAKE_TRACE="+trace,
		"TMPDIR="+tmpRoot+"/", // macOS exports TMPDIR with a trailing slash
		"PATH="+fakeBin+":"+os.Getenv("PATH"),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("rendered build: %v:\n%s", err, out)
	}
	output := string(out)
	for _, want := range []string{"domain coverage: 100.0%", `programVersion = "1.0.0"`, `programVersion = "1.2.3"`, `programVersion = "2.0.0"`, "installed: " + filepath.Join(gopath, "bin", "alpha"), "installed: " + filepath.Join(gopath, "bin", "widget"), "installed: " + filepath.Join(gopath, "bin", "zeta")} {
		if !strings.Contains(output, want) {
			t.Errorf("rendered build output omits %q:\n%s", want, output)
		}
	}
	if strings.Contains(output, "cmd/shared: programVersion") {
		t.Fatalf("rendered full build treated shared package as a utility:\n%s", output)
	}
	pinAt := strings.Index(output, "==> Pin the Go toolchain from go.mod\n    GOTOOLCHAIN=go1.27.0\n")
	tidyAt := strings.Index(output, "==> Update go.mod to reflect actual dependencies")
	if pinAt < 0 || tidyAt < 0 || pinAt > tidyAt {
		t.Fatalf("rendered build does not print the toolchain pin before the go.mod update:\n%s", output)
	}
	toolchainLines := strings.Split(strings.TrimSpace(string(mustRead(t, trace+".toolchain"))), "\n")
	if len(toolchainLines) < 2 {
		t.Fatalf("toolchain trace recorded %d calls, want the go calls plus staticcheck", len(toolchainLines))
	}
	for _, line := range toolchainLines {
		if line != "go1.27.0" {
			t.Fatalf("a go or staticcheck call ran without the go.mod toolchain pin: GOTOOLCHAIN=%q", line)
		}
	}
	if strings.Contains(output, "command not found") {
		t.Fatalf("rendered build has undefined command:\n%s", output)
	}
	traceBody := string(mustRead(t, trace))
	for _, validation := range []string{"fmt ./...\n", "fix ./...\n", "vet ./...\n"} {
		if !strings.Contains(traceBody, validation) {
			t.Fatalf("full build trace omits repository-wide validation %q:\n%s", validation, traceBody)
		}
	}
	if previewAt, fixAt := strings.Index(traceBody, "fix -diff ./...\n"), strings.Index(traceBody, "fix ./...\n"); previewAt < 0 || previewAt > fixAt {
		t.Fatalf("full build did not preview go fix changes before applying them:\n%s", traceBody)
	}
	if !strings.Contains(output, "==> Automatically fix code for API/language changes\n    No fixes applied.\n") {
		t.Fatalf("rendered build without go fix changes omits the no-fix report:\n%s", output)
	}
	if got := utilityBuildTargets(traceBody); strings.Join(got, ",") != "./cmd/alpha,./cmd/widget,./cmd/zeta" {
		t.Fatalf("full-build utility order=%v trace:\n%s", got, traceBody)
	}
	buildOutputs := utilityBuildOutputs(traceBody)
	if len(buildOutputs) != 3 {
		t.Fatalf("full-build outputs=%v trace:\n%s", buildOutputs, traceBody)
	}
	for _, buildOutput := range buildOutputs {
		if strings.Contains(buildOutput, "//") {
			t.Fatalf("trailing slash in TMPDIR doubled a slash in the build output path: %s", buildOutput)
		}
	}
	ownedDir := filepath.Dir(buildOutputs[0])
	if filepath.Dir(ownedDir) != tmpRoot || !strings.HasPrefix(filepath.Base(ownedDir), "govna-go-build.") {
		t.Fatalf("full-build output is not in an invocation-owned directory: %s", buildOutputs[0])
	}
	seenOutputs := map[string]bool{}
	for _, buildOutput := range buildOutputs {
		if filepath.Dir(buildOutput) != ownedDir || seenOutputs[buildOutput] {
			t.Fatalf("full-build output is outside shared unique staging: %v", buildOutputs)
		}
		seenOutputs[buildOutput] = true
	}
	if strings.Count(traceBody, "staticcheck ./...\n") != 1 {
		t.Fatalf("full build did not invoke the pinned Staticcheck binary exactly once:\n%s", traceBody)
	}
	firstInstall := strings.Index(traceBody, "mv ")
	if firstInstall < 0 {
		t.Fatalf("full-build trace omits atomic installation:\n%s", traceBody)
	}
	installMoves := utilityInstallMoves(traceBody)
	if len(installMoves) != 3 {
		t.Fatalf("full-build install moves=%v trace:\n%s", installMoves, traceBody)
	}
	seenInstallSources := map[string]bool{}
	for utility, move := range installMoves {
		if filepath.Dir(move[0]) != filepath.Join(gopath, "bin") || filepath.Dir(move[1]) != filepath.Join(gopath, "bin") ||
			!strings.HasPrefix(filepath.Base(move[0]), ".govna-install-"+utility+".") || filepath.Base(move[1]) != utility || seenInstallSources[move[0]] {
			t.Fatalf("%s installation was not a unique adjacent atomic move: %v", utility, move)
		}
		seenInstallSources[move[0]] = true
	}
	for _, utility := range []string{"alpha", "widget", "zeta"} {
		versionCheck := strings.Index(traceBody, "version "+utility+"\n")
		if versionCheck < 0 || versionCheck > firstInstall {
			t.Fatalf("%s version validation did not precede every installation:\n%s", utility, traceBody)
		}
	}
	if _, statErr := os.Stat(filepath.Join(gopath, "bin", "shared")); !os.IsNotExist(statErr) {
		t.Fatalf("shared package produced an installed utility: %v", statErr)
	}

	scoped := exec.Command(bash5, "./build.sh", "zeta")
	scoped.Dir = dir
	scoped.Env = cmd.Env
	scopedOut, scopedErr := scoped.CombinedOutput()
	if scopedErr != nil {
		t.Fatalf("rendered scoped build: %v:\n%s", scopedErr, scopedOut)
	}
	if !strings.Contains(string(scopedOut), "Building specific utilities: zeta") || !strings.Contains(string(scopedOut), "cmd/zeta: programVersion") || strings.Contains(string(scopedOut), "cmd/alpha: programVersion") || strings.Contains(string(scopedOut), "cmd/widget: programVersion") || strings.Contains(string(scopedOut), "command not found") {
		t.Fatalf("rendered scoped build output:\n%s", scopedOut)
	}
	traceBody = string(mustRead(t, trace))
	if got := utilityBuildTargets(traceBody); strings.Join(got, ",") != "./cmd/alpha,./cmd/widget,./cmd/zeta,./cmd/zeta" {
		t.Fatalf("scoped utility order=%v trace:\n%s", got, traceBody)
	}
	if !strings.Contains(traceBody, "install honnef.co/go/tools/cmd/staticcheck@v0.8.2\n") {
		t.Fatalf("go trace omits exact Staticcheck pin:\n%s", traceBody)
	}
	if strings.Count(traceBody, "staticcheck ./cmd/zeta\n") != 1 {
		t.Fatalf("scoped build did not invoke the pinned Staticcheck binary exactly once:\n%s", traceBody)
	}
	installedBeforeFailures := map[string]string{}
	for utility, version := range map[string]string{"alpha": "1.0.0", "widget": "1.2.3", "zeta": "2.0.0"} {
		installed := filepath.Join(gopath, "bin", utility)
		if versionOut, versionErr := exec.Command(installed, "--version").CombinedOutput(); versionErr != nil || string(versionOut) != utility+" v"+version+"\n" {
			t.Fatalf("installed %s version: %v: %q", utility, versionErr, versionOut)
		}
		installedBeforeFailures[utility] = string(mustRead(t, installed))
	}

	traceBeforeRejected := string(mustRead(t, trace))
	goModBeforeRejected := string(mustRead(t, filepath.Join(dir, "go.mod")))
	for _, rejected := range []struct {
		name string
		args []string
		want string
	}{
		{"non-command directory", []string{"shared"}, "unknown target"},
		{"unknown target", []string{"missing"}, "unknown target"},
		{"duplicate target", []string{"zeta", "zeta"}, "duplicate target"},
		{"path-containing target", []string{"../cmd/zeta"}, "invalid target"},
	} {
		t.Run(rejected.name, func(t *testing.T) {
			invalid := exec.Command(bash5, append([]string{"./build.sh"}, rejected.args...)...)
			invalid.Dir = dir
			invalid.Env = cmd.Env
			invalidOut, invalidErr := invalid.CombinedOutput()
			if invalidErr == nil || !strings.Contains(string(invalidOut), rejected.want) {
				t.Fatalf("rejected selector result: %v:\n%s", invalidErr, invalidOut)
			}
			if after := string(mustRead(t, trace)); after != traceBeforeRejected {
				t.Fatalf("rejected selector ran mutable build work:\n%s", after[len(traceBeforeRejected):])
			}
			if after := string(mustRead(t, filepath.Join(dir, "go.mod"))); after != goModBeforeRejected {
				t.Fatal("rejected selector changed go.mod")
			}
			assertInstalledUtilitiesUnchanged(t, gopath, installedBeforeFailures)
		})
	}
	if _, statErr := os.Stat(filepath.Join(gopath, "bin", "shared")); !os.IsNotExist(statErr) {
		t.Fatalf("scoped shared package produced an installed utility: %v", statErr)
	}

	widgetMain := filepath.Join(dir, "cmd/widget/main.go")
	validWidgetMain := mustRead(t, widgetMain)
	writeBuildFixture(t, widgetMain, []byte("package main\n\nconst programVersion = \"invalid\"\n\nfunc main() {}\n"), 0o644)
	traceBeforeDeclarationFailure := string(mustRead(t, trace))
	declarationFailure := exec.Command(bash5, "./build.sh")
	declarationFailure.Dir = dir
	declarationFailure.Env = cmd.Env
	declarationOut, declarationErr := declarationFailure.CombinedOutput()
	writeBuildFixture(t, widgetMain, validWidgetMain, 0o644)
	if declarationErr == nil || !strings.Contains(string(declarationOut), "invalid utility version") {
		t.Fatalf("rendered invalid declaration: %v:\n%s", declarationErr, declarationOut)
	}
	if after := string(mustRead(t, trace)); after != traceBeforeDeclarationFailure {
		t.Fatalf("invalid declaration ran mutable build work:\n%s", after[len(traceBeforeDeclarationFailure):])
	}
	assertInstalledUtilitiesUnchanged(t, gopath, installedBeforeFailures)
	for _, failure := range []struct {
		name string
		env  string
		want string
	}{
		{"test", "FAKE_TEST_FAIL=1", "injected test failure"},
		{"coverage", "FAKE_COVER_FAIL=1", "injected coverage failure"},
		{"installation", "FAKE_MV_FAIL=1", "injected install failure"},
	} {
		t.Run(failure.name+" failure cleanup", func(t *testing.T) {
			failed := exec.Command(bash5, "./build.sh")
			failed.Dir = dir
			failed.Env = append(cmd.Env, failure.env)
			failedOut, failedErr := failed.CombinedOutput()
			if failedErr == nil || !strings.Contains(string(failedOut), failure.want) {
				t.Fatalf("%s failure result: %v:\n%s", failure.name, failedErr, failedOut)
			}
			assertInstalledUtilitiesUnchanged(t, gopath, installedBeforeFailures)
			assertNoGoBuildArtifacts(t, tmpRoot, gopath)
		})
	}

	compileFailure := exec.Command(bash5, "./build.sh")
	compileFailure.Dir = dir
	compileFailure.Env = append(cmd.Env, "FAKE_BUILD_FAIL_TARGET=widget")
	compileOut, compileErr := compileFailure.CombinedOutput()
	if compileErr == nil || !strings.Contains(string(compileOut), "injected build failure") {
		t.Fatalf("rendered compilation failure: %v:\n%s", compileErr, compileOut)
	}
	assertInstalledUtilitiesUnchanged(t, gopath, installedBeforeFailures)

	invalidVersion := exec.Command(bash5, "./build.sh")
	invalidVersion.Dir = dir
	invalidVersion.Env = append(cmd.Env, "FAKE_BAD_VERSION_TARGET=widget")
	invalidOut, invalidErr := invalidVersion.CombinedOutput()
	if invalidErr == nil || !strings.Contains(string(invalidOut), "--version output") {
		t.Fatalf("rendered invalid compiled version: %v:\n%s", invalidErr, invalidOut)
	}
	assertInstalledUtilitiesUnchanged(t, gopath, installedBeforeFailures)
	assertNoGoBuildArtifacts(t, tmpRoot, gopath)

	for _, tc := range []struct {
		mode         string
		want, absent []string
	}{
		{"export", []string{
			"error in importing \"math/bits\" (cannot decode \"math/bits\", export data version 5 is greater than maximum supported version 4); please report an issue\n",
			"staticcheck v0.8.2 cannot decode export data from GOTOOLCHAIN=go1.27.0\n",
			"fix: keep go.mod on a Go version this staticcheck release supports, or bump the staticcheck pin in build.sh after its release notes name this Go version\n",
		}, []string{"staticcheck found issues"}},
		{"issue", []string{"cmd/alpha/main.go:3:7: const programVersion is unused (U1000)\n", "staticcheck found issues\n"}, []string{"cannot decode export data", "fix: keep go.mod"}},
	} {
		mismatch := exec.Command(bash5, "./build.sh")
		mismatch.Dir = dir
		mismatch.Env = append(append([]string{}, cmd.Env...), "FAKE_STATICCHECK_FAIL="+tc.mode)
		mismatchOut, mismatchErr := mismatch.CombinedOutput()
		if mismatchErr == nil {
			t.Fatalf("staticcheck %s failure did not fail the rendered build:\n%s", tc.mode, mismatchOut)
		}
		for _, want := range tc.want {
			if !strings.Contains(string(mismatchOut), want) {
				t.Errorf("staticcheck %s failure output omits %q:\n%s", tc.mode, want, mismatchOut)
			}
		}
		for _, absent := range tc.absent {
			if strings.Contains(string(mismatchOut), absent) {
				t.Errorf("staticcheck %s failure output unexpectedly contains %q:\n%s", tc.mode, absent, mismatchOut)
			}
		}
	}
	assertInstalledUtilitiesUnchanged(t, gopath, installedBeforeFailures)
	assertNoGoBuildArtifacts(t, tmpRoot, gopath)

	fixed := exec.Command(bash5, "./build.sh")
	fixed.Dir = dir
	fixed.Env = append(append([]string{}, cmd.Env...), "FAKE_FIX_FILE=internal/domain/domain.go")
	fixedOut, fixedErr := fixed.CombinedOutput()
	if fixedErr != nil {
		t.Fatalf("rendered build with go fix changes: %v:\n%s", fixedErr, fixedOut)
	}
	if !strings.Contains(string(fixedOut), "==> Automatically fix code for API/language changes\n    Fixed files:\n    internal/domain/domain.go\n") || strings.Contains(string(fixedOut), "No fixes applied.") {
		t.Fatalf("rendered build did not list the files go fix changed:\n%s", fixedOut)
	}

	if !strings.Contains(output, "==> Check markdown for nested fence issues\n    No nested-fence issues found.\n\n"+bareIdentifierStepHeader+"\n"+bareIdentifierCleanLine+"\n") {
		t.Fatalf("rendered build does not run the bare identifier scan right after the nested-fence step:\n%s", output)
	}
	writeBuildFixture(t, filepath.Join(dir, "README.md"), []byte("# Widget\n\nSee AT3 for details.\n"), 0o644)
	if err := os.Remove(trace); err != nil {
		t.Fatal(err)
	}
	bare := exec.Command(bash5, "./build.sh")
	bare.Dir = dir
	bare.Env = cmd.Env
	bareOut, bareErr := bare.CombinedOutput()
	if bareErr == nil || !strings.Contains(string(bareOut), bareIdentifierFinding("README.md", 3, "AT3")+"\n") {
		t.Fatalf("rendered build passed a bare identifier: %v\n%s", bareErr, bareOut)
	}
	if traceAfter, err := os.ReadFile(trace); err == nil && strings.Contains(string(traceAfter), "fmt ") {
		t.Fatalf("rendered build ran go fmt after a bare identifier finding:\n%s", traceAfter)
	}
}

func assertInstalledUtilitiesUnchanged(t *testing.T, gopath string, expected map[string]string) {
	t.Helper()
	for utility, want := range expected {
		if got := string(mustRead(t, filepath.Join(gopath, "bin", utility))); got != want {
			t.Fatalf("failed build replaced installed %s", utility)
		}
	}
}

func assertNoGoBuildArtifacts(t *testing.T, tmpRoot, gopath string) {
	t.Helper()
	var artifacts []string
	if err := filepath.Walk(tmpRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		name := info.Name()
		if strings.HasPrefix(name, "govna-go-build.") || strings.HasPrefix(name, "build-cover.") || strings.HasPrefix(name, "govna-version.") {
			artifacts = append(artifacts, path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	installArtifacts, err := filepath.Glob(filepath.Join(gopath, "bin", ".govna-install-*"))
	if err != nil {
		t.Fatal(err)
	}
	artifacts = append(artifacts, installArtifacts...)
	if len(artifacts) != 0 {
		t.Fatalf("owned build artifacts remain: %v", artifacts)
	}
}

func TestGoBuildSignalsTerminateAndCleanOwnedArtifacts(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	scripts := map[string][]byte{
		"root":     mustRead(t, filepath.Join(root, "build.sh")),
		"rendered": mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl")),
	}
	interruptions := []struct {
		phase      string
		signal     syscall.Signal
		exitStatus int
		// marked runs the build under the Codex sandbox marker.
		marked bool
	}{
		{"coverage", syscall.SIGHUP, 129, false},
		{"version", syscall.SIGINT, 130, false},
		{"install", syscall.SIGTERM, 143, false},
		{"probe", syscall.SIGTERM, 143, true},
		{"install", syscall.SIGINT, 130, true},
	}
	for scriptName, script := range scripts {
		for _, interruption := range interruptions {
			name := scriptName + "_" + interruption.phase
			if interruption.marked {
				name += "_marked"
			}
			t.Run(name, func(t *testing.T) {
				dir := t.TempDir()
				writeBuildFixture(t, filepath.Join(dir, "build.sh"), script, 0o755)
				writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte("module example.com/widget\n\ngo 1.27.0\n"), 0o644)
				writeBuildFixture(t, filepath.Join(dir, "cmd/widget/main.go"), []byte("package main\n\nconst programVersion = \"1.2.3\"\n\nfunc main() {}\n"), 0o644)
				writeBuildFixture(t, filepath.Join(dir, "internal/domain/domain.go"), []byte("package domain\n"), 0o644)

				fakeBin := filepath.Join(dir, "fakebin")
				gopath := filepath.Join(dir, "gopath")
				tmpRoot := filepath.Join(dir, "tmp")
				ready := filepath.Join(dir, "ready")
				for _, path := range []string{fakeBin, filepath.Join(gopath, "bin"), tmpRoot} {
					if err := os.MkdirAll(path, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				fakeGo := `#!/bin/bash
set -euo pipefail
pause_phase() {
  [ "${PAUSE_PHASE:-}" = "$1" ] || return 0
  : >"$READY_FILE"
  while :; do /bin/sleep 1; done
}
case "$1" in
list) printf '%s\n' 'example.com/widget' ;;
env)
  case "$2" in
  GOPATH) printf '%s\n' "$FAKE_GOPATH" ;;
  GOEXE) printf '\n' ;;
  GOCACHE) printf '%s\n' "${GOCACHE:-}" ;;
  *) exit 2 ;;
  esac
  ;;
mod) [ "$2" = tidy ] ;;
fmt|fix|vet) ;;
test)
  cover=''
  for arg in "$@"; do case "$arg" in -coverprofile=*) cover="${arg#-coverprofile=}" ;; esac; done
  [ -n "$cover" ]
  printf '%s\n' 'mode: set' 'example.com/widget/internal/domain/domain.go:1.1,1.2 1 1' >"$cover"
  pause_phase coverage
  ;;
tool)
  [ "$2" = cover ]
  printf '%s\n' 'example.com/widget/internal/domain/domain.go:1: f 100.0%' 'total: (statements) 100.0%'
  ;;
install)
  [ "$2" = 'honnef.co/go/tools/cmd/staticcheck@v0.8.2' ]
  tools="${GOBIN:-$FAKE_GOPATH/bin}"
  printf '%s\n' '#!/bin/bash' 'exit 0' >"$tools/staticcheck"
  chmod 0755 "$tools/staticcheck"
  ;;
build)
  output=''
  shift
  while [ "$#" -gt 0 ]; do
    if [ "$1" = -o ]; then shift; output="$1"; fi
    shift
  done
  [ -n "$output" ]
  cat >"$output" <<'EOF'
#!/bin/bash
if [ "${1:-}" = --version ]; then
  if [ "${PAUSE_PHASE:-}" = version ]; then
    : >"$READY_FILE"
    while :; do /bin/sleep 1; done
  fi
  printf 'widget v1.2.3\n'
  exit 0
fi
case "${1:-}" in
-h | '-?' | --help)
  printf '%s\n' 'widget v1.2.3' 'Fake widget utility' 'example.com/widget' '' 'Usage' '  widget [options]' '' 'Options' '  -v, --version   print executable version' '  -h, -?, --help  show this help'
  exit 0
  ;;
esac
exit 2
EOF
  chmod 0755 "$output"
  ;;
*) exit 2 ;;
esac
`
				fakeChmod := `#!/bin/bash
if [ "${PAUSE_PHASE:-}" = install ]; then
  case "$*" in
  *'.govna-install-'*)
    : >"$READY_FILE"
    while :; do /bin/sleep 1; done
    ;;
  esac
fi
exec /bin/chmod "$@"
`
				// The fake rm pauses once, while the first cache probe still exists.
				fakeRm := `#!/bin/bash
if [ "${PAUSE_PHASE:-}" = probe ] && [ ! -e "$READY_FILE" ]; then
  case "$*" in
  *'.govna-probe.'*)
    : >"$READY_FILE"
    while :; do /bin/sleep 1; done
    ;;
  esac
fi
exec /bin/rm "$@"
`
				writeBuildFixture(t, filepath.Join(fakeBin, "go"), []byte(fakeGo), 0o755)
				writeBuildFixture(t, filepath.Join(fakeBin, "chmod"), []byte(fakeChmod), 0o755)
				writeBuildFixture(t, filepath.Join(fakeBin, "rm"), []byte(fakeRm), 0o755)
				goCache := filepath.Join(dir, "caches", "go")
				staticCache := filepath.Join(dir, "caches", "staticcheck")

				cmd := exec.Command(bash5, "./build.sh", "widget")
				cmd.Dir = dir
				cmd.Env = append(os.Environ(),
					"NO_COLOR=1",
					"TERM=dumb",
					"GOVNA_FORCE_TTY=0",
					"FAKE_GOPATH="+gopath,
					"PAUSE_PHASE="+interruption.phase,
					"READY_FILE="+ready,
					"TMPDIR="+tmpRoot,
					"PATH="+fakeBin+":"+os.Getenv("PATH"),
				)
				if interruption.marked {
					cmd.Env = append(cmd.Env, sandboxMarker+"=seatbelt", "GOCACHE="+goCache, "STATICCHECK_CACHE="+staticCache)
				}
				cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
				var output bytes.Buffer
				cmd.Stdout = &output
				cmd.Stderr = &output
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				waited := make(chan error, 1)
				go func() { waited <- cmd.Wait() }()
				deadline := time.Now().Add(5 * time.Second)
				for {
					if _, err := os.Stat(ready); err == nil {
						break
					} else if !os.IsNotExist(err) {
						t.Fatal(err)
					}
					select {
					case err := <-waited:
						t.Fatalf("build exited before %s interruption: %v:\n%s", interruption.phase, err, output.String())
					default:
					}
					if time.Now().After(deadline) {
						_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
						<-waited
						t.Fatalf("build did not reach %s interruption point:\n%s", interruption.phase, output.String())
					}
					time.Sleep(10 * time.Millisecond)
				}
				if err := syscall.Kill(-cmd.Process.Pid, interruption.signal); err != nil {
					t.Fatal(err)
				}
				var runErr error
				select {
				case runErr = <-waited:
				case <-time.After(5 * time.Second):
					_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
					<-waited
					t.Fatalf("build did not terminate after %s:\n%s", interruption.signal, output.String())
				}
				exitErr, ok := runErr.(*exec.ExitError)
				if !ok {
					t.Fatalf("signal result=%v, want exit %d:\n%s", runErr, interruption.exitStatus, output.String())
				}
				if exitErr.ExitCode() != interruption.exitStatus {
					t.Fatalf("signal exit=%d, want %d:\n%s", exitErr.ExitCode(), interruption.exitStatus, output.String())
				}
				if strings.Contains(output.String(), "installed:") || strings.Contains(output.String(), "not updated:") {
					t.Fatalf("build continued through installation after signal:\n%s", output.String())
				}
				assertNoGoBuildArtifacts(t, tmpRoot, gopath)
				if interruption.marked {
					assertNoCacheProbe(t, goCache, staticCache)
					if leftovers, err := os.ReadDir(tmpRoot); err != nil || len(leftovers) != 0 {
						t.Fatalf("marked build left its temporary folder after signal: %v %v", leftovers, err)
					}
				}
			})
		}
	}
}

func utilityBuildTargets(trace string) []string {
	targets := []string{}
	for line := range strings.SplitSeq(trace, "\n") {
		if !strings.HasPrefix(line, "build ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 0 {
			targets = append(targets, fields[len(fields)-1])
		}
	}
	return targets
}

func utilityBuildOutputs(trace string) []string {
	outputs := []string{}
	for line := range strings.SplitSeq(trace, "\n") {
		if !strings.HasPrefix(line, "build ") {
			continue
		}
		fields := strings.Fields(line)
		for index, field := range fields {
			if field == "-o" && index+1 < len(fields) {
				outputs = append(outputs, fields[index+1])
				break
			}
		}
	}
	return outputs
}

func utilityInstallMoves(trace string) map[string][2]string {
	moves := map[string][2]string{}
	for line := range strings.SplitSeq(trace, "\n") {
		if !strings.HasPrefix(line, "mv ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 4 || fields[1] != "-f" {
			continue
		}
		moves[filepath.Base(fields[3])] = [2]string{fields[2], fields[3]}
	}
	return moves
}

func TestRenderedGoVersionHelpers(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := t.TempDir()
	writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl")), 0o755)
	writeBuildFixture(t, filepath.Join(dir, "single.go"), []byte("package main\nconst programVersion string = \"1.2.3\"\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "grouped.go"), []byte("package main\nconst (\n\tprogramVersion = \"2.3.4\"\n)\n"), 0o644)
	check := `source ./build.sh
[ "$(_extract_program_version single.go)" = 1.2.3 ]
[ "$(_extract_program_version grouped.go)" = 2.3.4 ]
`
	if out, err := run(t, dir, "", "-c", check); err != nil {
		t.Fatalf("version extraction: %v: %s", err, out)
	}
	for _, version := range []string{"0.0.0", "1.2.3", "10.20.30"} {
		if out, err := run(t, dir, "", "-c", `source ./build.sh; _is_strict_stable_semver "$1"`, "fixture", version); err != nil {
			t.Errorf("valid SemVer %q rejected: %v: %s", version, err, out)
		}
	}
	for _, version := range []string{"01.2.3", "1.02.3", "1.2.03", "1.2.3-rc.1", "1.2.3+meta", "1.2", "v1.2.3", ""} {
		if _, err := run(t, dir, "", "-c", `source ./build.sh; _is_strict_stable_semver "$1"`, "fixture", version); err == nil {
			t.Errorf("invalid SemVer %q accepted", version)
		}
	}
}

func TestRenderedGoTempRootAndUtilityCountHelpers(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := t.TempDir()
	writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl")), 0o755)
	probe := `source ./build.sh
printf '%s\n' "$(TMPDIR=/x/y// _tmp_root)" "$(TMPDIR=/ _tmp_root)" "$(TMPDIR='' _tmp_root)"
unset TMPDIR
printf '%s\n' "$(_tmp_root)" "$(_utility_count_label 1)" "$(_utility_count_label 34)"
`
	out, err := run(t, dir, "", "-c", probe)
	if err != nil {
		t.Fatalf("helper probe: %v: %s", err, out)
	}
	if want := "/x/y\n\n/tmp\n/tmp\n1 utility\n34 utilities\n"; out != want {
		t.Fatalf("helper probe output=%q want=%q", out, want)
	}
}

func TestRenderedGoPrepDryRunValidatesEveryUtility(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := t.TempDir()
	writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl")), 0o755)
	writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte("module example.com/widget/v3\n\ngo 1.27.0\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "cmd/alpha/main.go"), []byte("package main\nconst programVersion = \"1.2.3\"\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "cmd/beta/main.go"), []byte("package main\nconst (\n\tprogramVersion string = \"2.3.4\"\n)\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "CHANGELOG.md"), []byte("# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "govna/ac14-fixture.md"), []byte("fixture\n"), 0o644)
	gitFixture(t, dir, "init", "-q")
	gitFixture(t, dir, "config", "user.name", "Fixture")
	gitFixture(t, dir, "config", "user.email", "fixture@example.com")
	gitFixture(t, dir, "add", ".")
	gitFixture(t, dir, "commit", "-qm", "fixture")
	before, err := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	if err != nil {
		t.Fatal(err)
	}
	out, runErr := run(t, dir, "", "./build.sh", "prep", "v3.0.0", "AC14 fixture", "--dry-run")
	if runErr != nil {
		t.Fatalf("prep dry-run: %v: %s", runErr, out)
	}
	for _, want := range []string{"multi-utility repo detected (2 programVersion targets", "cmd/alpha/main.go", "cmd/beta/main.go", "release command:"} {
		if !strings.Contains(out, want) {
			t.Errorf("prep output omits %q: %s", want, out)
		}
	}
	after, err := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("prep dry-run changed fixture: before=%q after=%q", before, after)
	}
	// Prep ignores the Codex sandbox marker.
	marked, markedErr := run(t, dir, "", "-c", `export `+sandboxMarker+`=seatbelt; exec ./build.sh "$@"`, "fixture", "prep", "v3.0.0", "AC14 fixture", "--dry-run")
	if markedErr != nil || marked != out {
		t.Fatalf("prep dry-run under the sandbox marker differs: %v\nunmarked:\n%s\nmarked:\n%s", markedErr, out, marked)
	}
}

func TestGoPrepIsBookkeepingOnlyAndEmitsShellSafeCommand(t *testing.T) {
	t.Parallel()
	dir := writeGoPrepBookkeepingFixture(t)
	message := "AC29 $HOME `uname` 'quoted'"

	fakeBin := filepath.Join(t.TempDir(), "fakebin")
	trace := filepath.Join(t.TempDir(), "go.trace")
	writeBuildFixture(t, filepath.Join(fakeBin, "go"), []byte("#!/bin/bash\nprintf '%s\\n' \"$*\" >>\"$FAKE_TRACE\"\nexit 97\n"), 0o755)
	cmd := exec.Command(bash5, "./build.sh", "prep", "v1.2.3", message)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "TERM=dumb", "FAKE_TRACE="+trace, "PATH="+fakeBin+":"+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Go prep: %v:\n%s", err, out)
	}
	if _, err := os.Stat(trace); !os.IsNotExist(err) {
		t.Fatalf("Go prep invoked Go tooling: %v: %s", err, mustRead(t, trace))
	}
	output := string(out)
	if strings.Contains(output, "pre-check build") || strings.Contains(output, "post-check build") {
		t.Fatalf("Go prep ran canonical validation: %s", output)
	}
	if strings.Contains(output, "grep:") {
		t.Fatalf("Go prep leaked a grep diagnostic while checking the plan.md sweep: %s", output)
	}
	if got := string(mustRead(t, filepath.Join(dir, "cmd/widget/main.go"))); !strings.Contains(got, `programVersion = "1.2.3"`) {
		t.Fatalf("prepared version=%s", got)
	}
	changelog := string(mustRead(t, filepath.Join(dir, "CHANGELOG.md")))
	if !strings.Contains(changelog, "| Unreleased | |\n| 1.2.3 | "+message+" |\n") {
		t.Fatalf("prepared changelog=%s", changelog)
	}
	if _, err := os.Stat(filepath.Join(dir, "govna/ac29-fixture.md")); !os.IsNotExist(err) {
		t.Fatalf("released AC remains: %v", err)
	}
	if plan := string(mustRead(t, filepath.Join(dir, "plan.md"))); plan != goPrepPlanHead+"- keep\n" {
		t.Fatalf("prepared plan=%q", plan)
	}

	var commandLine string
	for line := range strings.SplitSeq(output, "\n") {
		if after, ok := strings.CutPrefix(line, "./build.sh "); ok {
			commandLine = after
		}
	}
	if commandLine == "" {
		t.Fatalf("release command missing: %s", output)
	}
	probe := exec.Command(bash5, "-c", `eval "set -- $REPRO"; printf '%s\n%s\n%s\n' "$#" "$1" "$2"`)
	probe.Env = append(os.Environ(), "REPRO="+commandLine)
	decoded, err := probe.CombinedOutput()
	if err != nil || string(decoded) != "2\nv1.2.3\n"+message+"\n" {
		t.Fatalf("shell-safe command decoded=%q err=%v command=%q", decoded, err, commandLine)
	}
	help, err := run(t, dir, "", "./build.sh", "prep", "--help")
	if err != nil {
		t.Fatal(err)
	}
	for _, retired := range []string{"--no-build", "-B", "--verbose", "-v"} {
		if strings.Contains(help, retired) {
			t.Errorf("prep help retains %s: %s", retired, help)
		}
	}
	if rejected, err := run(t, dir, "", "./build.sh", "prep", "--no-build", "v1.2.4", "AC29 again"); err == nil || !strings.Contains(rejected, "unsupported prep option") {
		t.Fatalf("retired prep option accepted: %v: %s", err, rejected)
	}
	for _, bad := range []struct {
		name, message, want string
	}{
		{name: "table delimiter", message: "AC29 bad | cell", want: "one Markdown table cell"},
		{name: "escaped table delimiter", message: `AC29 bad \| cell`, want: "one Markdown table cell"},
		{name: "newline", message: "AC29 first\nsecond", want: "one line"},
	} {
		t.Run(bad.name, func(t *testing.T) {
			out, err := run(t, dir, "", "./build.sh", "prep", "v1.2.4", bad.message)
			if err == nil || !strings.Contains(out, bad.want) {
				t.Fatalf("unsafe message accepted: %v: %s", err, out)
			}
		})
	}
}

func TestGoPrepReleasesDirectHandledChangesWithoutACReferences(t *testing.T) {
	t.Parallel()
	dir := writeGoPrepBookkeepingFixture(t)
	const message = "fix help typo"
	before, err := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	if err != nil {
		t.Fatal(err)
	}
	out, err := run(t, dir, "", "./build.sh", "prep", "v1.2.3", message, "--dry-run")
	if err != nil {
		t.Fatalf("dry-run prep without AC references: %v:\n%s", err, out)
	}
	if !strings.Contains(out, "AC deletions:\nplan.md AC-pointer IE removals:\n") {
		t.Fatalf("dry run planned an AC deletion or plan.md sweep without an AC reference:\n%s", out)
	}
	if !strings.Contains(out, "release command:") {
		t.Fatalf("dry run omitted the release command:\n%s", out)
	}
	after, err := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("dry run changed the fixture: before=%q after=%q", before, after)
	}

	out, err = run(t, dir, "", "./build.sh", "prep", "v1.2.3", message)
	if err != nil {
		t.Fatalf("prep without AC references: %v:\n%s", err, out)
	}
	if !strings.HasSuffix(out, "\nPackage complete: v1.2.3, first release because <reason>.\n\nRun below to release:\n./build.sh v1.2.3 'fix help typo'\n") {
		t.Fatalf("prep omitted the Package report:\n%s", out)
	}
	if got := string(mustRead(t, filepath.Join(dir, "cmd/widget/main.go"))); !strings.Contains(got, `programVersion = "1.2.3"`) {
		t.Fatalf("prepared version=%s", got)
	}
	if changelog := string(mustRead(t, filepath.Join(dir, "CHANGELOG.md"))); !strings.Contains(changelog, "| Unreleased | |\n| 1.2.3 | "+message+" |\n") {
		t.Fatalf("prepared changelog=%s", changelog)
	}
	if _, err := os.Stat(filepath.Join(dir, "govna/ac29-fixture.md")); err != nil {
		t.Fatalf("prep touched an unreferenced AC file: %v", err)
	}
	if plan := string(mustRead(t, filepath.Join(dir, "plan.md"))); plan != goPrepPlanHead+goPrepPlanPointer+"\n- keep\n" {
		t.Fatalf("prep swept plan.md without an AC reference: %q", plan)
	}
}

func TestGoPrepRejectsNamedACWithoutExactlyOneFile(t *testing.T) {
	t.Parallel()
	dir := writeGoPrepBookkeepingFixture(t)
	out, err := run(t, dir, "", "./build.sh", "prep", "v1.2.3", "AC31 fix")
	if err == nil {
		t.Fatalf("prep accepted AC31 without a matching AC file:\n%s", out)
	}
	if !strings.Contains(out, "prep: AC31 must select exactly one govna/ac31-*.md file; found 0") {
		t.Fatalf("prep did not name the missing AC file: %v:\n%s", err, out)
	}
	if got := string(mustRead(t, filepath.Join(dir, "cmd/widget/main.go"))); !strings.Contains(got, `programVersion = "1.0.0"`) {
		t.Fatalf("rejected prep bumped the version: %s", got)
	}
}

func TestRenderedPrepAcceptsMessagesWithoutACReferences(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	const message = "fix help typo"
	for _, tc := range []struct {
		name  string
		path  string
		parse string
		find  string
	}{
		{"Go", "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl", "_prep_parse_ac_refs", `_prep_find_ac_files "$PWD" "$refs"`},
		{"Rust", "internal/canon/assets/overlays/code/stacks/rust/build.sh.tmpl", "_prep_parse_ac_refs", `_prep_find_ac_files "$PWD" "$refs"`},
		{"DOC", "internal/canon/assets/overlays/doc/files/build.sh.tmpl", "_prep_parse_ac_refs", `_prep_find_ac_files "$PWD" "$refs"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, tc.path)), 0o755)
			writeBuildFixture(t, filepath.Join(dir, "govna", "ac70-first.md"), []byte("fixture\n"), 0o644)
			command := fmt.Sprintf(`source ./build.sh
refs=$(%s '%s')
files=$(%s)
printf 'refs:[%%s]\nfiles:[%%s]\n' "$refs" "$files"
`, tc.parse, message, tc.find)
			out, err := run(t, dir, "", "-c", command)
			if err != nil {
				t.Fatalf("reference-less message: %v: %s", err, out)
			}
			if want := "refs:[]\nfiles:[]\n"; out != want {
				t.Fatalf("reference-less selection:\n%s\nwant:\n%s", out, want)
			}
		})
	}

	t.Run("Go validator", func(t *testing.T) {
		dir := t.TempDir()
		writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl")), 0o755)
		out, err := run(t, dir, "", "-c", `source ./build.sh
_prep_validate_ac_selection "$PWD" "" "" && printf 'accepted\n'
`)
		if err != nil || out != "accepted\n" {
			t.Fatalf("Go validator rejected empty references: %v: %s", err, out)
		}
	})

	t.Run("Swift", func(t *testing.T) {
		dir := t.TempDir()
		writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/swift/build.sh.tmpl")), 0o755)
		writeBuildFixture(t, filepath.Join(dir, "CHANGELOG.md"), []byte("# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n"), 0o644)
		writeBuildFixture(t, filepath.Join(dir, "govna", "ac70-first.md"), []byte("fixture\n"), 0o644)
		command := `source ./build.sh
refs=$(_prep_parse_ac_refs 'fix help typo')
printf 'refs:[%s]\n' "$refs"
_prep_apply v1.2.3 'fix help typo'
printf 'remaining:\n'
for file in govna/ac*.md; do [ -f "$file" ] && printf '%s\n' "$file"; done
`
		out, err := run(t, dir, "", "-c", command)
		if err != nil {
			t.Fatalf("reference-less Swift prep: %v: %s", err, out)
		}
		if want := "refs:[]\nremaining:\ngovna/ac70-first.md\n"; out != want {
			t.Fatalf("reference-less Swift selection:\n%s\nwant:\n%s", out, want)
		}
		if changelog := string(mustRead(t, filepath.Join(dir, "CHANGELOG.md"))); !strings.Contains(changelog, "| 1.2.3 | fix help typo |\n") {
			t.Fatalf("Swift prep omitted the changelog row: %s", changelog)
		}
	})
}

func TestGoPrepRejectsPlanPointerThatSurvivesSweep(t *testing.T) {
	t.Parallel()
	dir := writeGoPrepBookkeepingFixture(t)
	// Replace the sweep with a stub that rewrites plan.md to only the pointer
	// line. plan.md stays inside prep's planned path set and byte-identical to
	// its expected copy, so the pointer guard is the only check left to fail.
	script := strings.Join([]string{
		"source ./build.sh",
		"_color_init",
		"_prep_remove_ie_lines() { printf '%s\\n' '" + goPrepPlanPointer + "' >\"$1/plan.md\"; }",
		"prep_run 0 v1.2.3 'AC29 fixture'",
	}, "\n")
	out, err := run(t, dir, "", "-c", script)
	if err == nil {
		t.Fatalf("prep accepted a plan.md pointer that survived the sweep:\n%s", out)
	}
	if !strings.Contains(out, "prep: planned plan.md pointer remains: "+goPrepPlanPointer) {
		t.Fatalf("prep did not report the surviving pointer: %v:\n%s", err, out)
	}
	if strings.Contains(out, "grep:") {
		t.Fatalf("prep leaked a grep diagnostic instead of reading plan.md:\n%s", out)
	}
	if plan := string(mustRead(t, filepath.Join(dir, "plan.md"))); plan != goPrepPlanPointer+"\n" {
		t.Fatalf("stubbed plan=%q", plan)
	}
}

// goPrepPlanPointer is the plan.md AC-pointer line the Go prep fixtures sweep.
// It starts with a dash, so a grep that receives it as a pattern without `--`
// treats it as options.
const goPrepPlanPointer = "- IE-1: release → govna/ac29-fixture.md"

// goPrepPlanHead opens each Go prep fixture's plan.md, so the plan.md check
// that Go prep runs before any write passes.
const goPrepPlanHead = "# Plan\n\n## Ideas To Explore\n\nHighest IE number used: 3\n\n### Deferred\n\n### Open\n\n"

// writeGoPrepBookkeepingFixture stages a committed Go module built from the
// rendered Go build.sh template whose plan.md carries one AC-pointer line for
// the fixture AC file, and returns the module directory.
func writeGoPrepBookkeepingFixture(t *testing.T) string {
	t.Helper()
	return writeGoPrepFixtureWithPlan(t, goPrepPlanHead+goPrepPlanPointer+"\n- keep\n", "ac29-fixture.md")
}

// writeGoPrepFixtureWithPlan stages the same committed Go module with the
// given plan.md and one fixture document per named AC file under govna/.
func writeGoPrepFixtureWithPlan(t *testing.T, plan string, acFiles ...string) string {
	t.Helper()
	root := repoRoot(t)
	dir := t.TempDir()
	writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl")), 0o755)
	writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte("module example.com/widget\n\ngo 1.27.0\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "cmd/widget/main.go"), []byte("package main\nconst programVersion = \"1.0.0\"\nfunc main() {}\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "CHANGELOG.md"), []byte("# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n| 1.0.0 | earlier |\n"), 0o644)
	for _, name := range acFiles {
		writeBuildFixture(t, filepath.Join(dir, "govna", name), []byte("fixture\n"), 0o644)
	}
	writeBuildFixture(t, filepath.Join(dir, "plan.md"), []byte(plan), 0o644)
	gitFixture(t, dir, "init", "-q")
	gitFixture(t, dir, "config", "user.name", "Fixture")
	gitFixture(t, dir, "config", "user.email", "fixture@example.com")
	gitFixture(t, dir, "add", ".")
	gitFixture(t, dir, "commit", "-qm", "baseline")
	return dir
}

// TestGoPrepSweepsAdjacentPointersFromSpacedPlan releases two ACs whose
// AC-pointer lines sit next to each other in a blank-line-separated plan.md
// and checks that prep leaves one blank line where they stood.
func TestGoPrepSweepsAdjacentPointersFromSpacedPlan(t *testing.T) {
	t.Parallel()
	const second = "- IE2: second → govna/ac30-second.md"
	plan := goPrepPlanHead + "- IE0: keep\n\n" + goPrepPlanPointer + "\n\n" + second + "\n\n- IE3: keep\n"
	dir := writeGoPrepFixtureWithPlan(t, plan, "ac29-fixture.md", "ac30-second.md")
	out, err := run(t, dir, "", "./build.sh", "prep", "v1.2.3", "AC29+AC30 spaced sweep")
	if err != nil {
		t.Fatalf("Go prep: %v:\n%s", err, out)
	}
	for _, pointer := range []string{goPrepPlanPointer, second} {
		if !strings.Contains(out, "prep: removed plan.md IE line: "+pointer+"\n") {
			t.Fatalf("prep did not report %q:\n%s", pointer, out)
		}
	}
	if got := string(mustRead(t, filepath.Join(dir, "plan.md"))); got != goPrepPlanHead+"- IE0: keep\n\n- IE3: keep\n" {
		t.Fatalf("prepared plan=%q", got)
	}
	for _, name := range []string{"ac29-fixture.md", "ac30-second.md"} {
		if _, err := os.Stat(filepath.Join(dir, "govna", name)); !os.IsNotExist(err) {
			t.Fatalf("released AC %s remains: %v", name, err)
		}
	}
}

// TestRenderedSweepKeepsOneBlankLineBetweenIEs runs every stack's plan.md
// sweep on blank-line-separated and compact lists. A removed pointer takes the
// blank line after it only when a blank line (or nothing) precedes it, so one
// blank line stays between the neighbours and a compact list loses only the
// pointer lines. The sweep reports pointer lines, never a blank line.
func TestRenderedSweepKeepsOneBlankLineBetweenIEs(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	const (
		first  = "- IE1: first → govna/ac70-first.md"
		second = "- IE2: second → govna/ac71-second.md"
		head   = "# Plan\n\n## Ideas To Explore\n\nIdeas captured for future reference.\n\n"
	)
	cases := []struct {
		name, plan, want string
	}{
		{"middle item", head + "- IE0: keep\n\n" + first + "\n\n- IE3: keep\n", head + "- IE0: keep\n\n- IE3: keep\n"},
		{"last item before heading", head + "- IE0: keep\n\n" + first + "\n\n## Next\n", head + "- IE0: keep\n\n## Next\n"},
		{"first item after paragraph", head + first + "\n\n- IE3: keep\n", head + "- IE3: keep\n"},
		{"adjacent pointers", head + "- IE0: keep\n\n" + first + "\n\n" + second + "\n\n- IE3: keep\n", head + "- IE0: keep\n\n- IE3: keep\n"},
		{"compact list", head + "- IE0: keep\n" + first + "\n" + second + "\n- IE3: keep\n\n## Next\n", head + "- IE0: keep\n- IE3: keep\n\n## Next\n"},
		{"compact last items", head + "- IE0: keep\n" + first + "\n" + second + "\n\n## Next\n", head + "- IE0: keep\n\n## Next\n"},
	}
	stacks := []struct {
		name, path, sweep string
	}{
		{"Go", "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl", `_prep_remove_ie_lines "$PWD" "$lines"`},
		{"DOC", "internal/canon/assets/overlays/doc/files/build.sh.tmpl", `_prep_remove_ie_lines "$PWD" "$lines"`},
		{"Rust", "internal/canon/assets/overlays/code/stacks/rust/build.sh.tmpl", `_color_init && _prep_sweep_plan "$PWD" "$(_prep_find_ie_lines "$PWD" "$refs")"`},
		{"Swift", "internal/canon/assets/overlays/code/stacks/swift/build.sh.tmpl", `_prep_sweep_plan "$PWD" "$(_prep_find_ie_lines "$PWD" "$refs")"`},
	}
	for _, stack := range stacks {
		t.Run(stack.name, func(t *testing.T) {
			script := string(mustRead(t, filepath.Join(root, stack.path)))
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					dir := t.TempDir()
					writeBuildFixture(t, filepath.Join(dir, "build.sh"), []byte(script), 0o755)
					writeBuildFixture(t, filepath.Join(dir, "plan.md"), []byte(tc.plan), 0o644)
					command := "source ./build.sh\nlines='" + first + "\n" + second + "'\nrefs=$'70\\n71'\n" + stack.sweep + "\n"
					out, err := run(t, dir, "", "-c", command)
					if err != nil {
						t.Fatalf("sweep: %v: %s", err, out)
					}
					if got := string(mustRead(t, filepath.Join(dir, "plan.md"))); got != tc.want {
						t.Fatalf("plan after sweep=%q want %q", got, tc.want)
					}
					for line := range strings.SplitSeq(out, "\n") {
						if rest, ok := strings.CutPrefix(line, "prep: removed plan.md IE line:"); ok && strings.TrimSpace(rest) == "" {
							t.Fatalf("sweep reported a blank line:\n%s", out)
						}
					}
					if stack.name != "Rust" {
						return
					}
					for _, pointer := range []string{first, second} {
						if strings.Contains(tc.plan, pointer) != strings.Contains(out, "prep: removed plan.md IE line: "+pointer+"\n") {
							t.Fatalf("Rust sweep report for %q:\n%s", pointer, out)
						}
					}
				})
			}
		})
	}
}

func TestChangelogShapeAcceptsEscapedPipesInHistory(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := t.TempDir()
	history := "| 1.0.0 | `short\\|long` alias and a \\\\| edge |\n"
	writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl")), 0o755)
	writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte("module example.com/widget\n\ngo 1.27.0\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "cmd/widget/main.go"), []byte("package main\nconst programVersion = \"1.0.0\"\nfunc main() {}\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "CHANGELOG.md"), []byte("# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n"+history), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "govna/ac30-fixture.md"), []byte("fixture\n"), 0o644)
	gitFixture(t, dir, "init", "-q")
	gitFixture(t, dir, "config", "user.name", "Fixture")
	gitFixture(t, dir, "config", "user.email", "fixture@example.com")
	gitFixture(t, dir, "add", ".")
	gitFixture(t, dir, "commit", "-qm", "baseline")

	out, err := run(t, dir, "", "./build.sh", "prep", "v1.1.0", "AC30 fixture release")
	if err != nil {
		t.Fatalf("prep with escaped-pipe history: %v:\n%s", err, out)
	}
	changelog := string(mustRead(t, filepath.Join(dir, "CHANGELOG.md")))
	if !strings.Contains(changelog, "| Unreleased | |\n| 1.1.0 | AC30 fixture release |\n"+history) {
		t.Fatalf("prepared changelog=%s", changelog)
	}

	probe := "source ./build.sh\n" + strings.Join([]string{
		`_validate_prepared_changelogs "$PWD" 1.1.0 "AC30 fixture release" || exit 10`,
		"exit 0",
	}, "\n") + "\n"
	if out, err := run(t, dir, "", "-c", probe); err != nil {
		t.Fatalf("release prepared-changelog validation rejected escaped-pipe history: %v: %s", err, out)
	}
	if out, err := run(t, dir, "", "./build.sh", "v1.1.1", `AC30 bad \| cell`); err == nil || !strings.Contains(out, "one Markdown table cell") {
		t.Fatalf("release entry accepted escaped-pipe message: %v: %s", err, out)
	}

	shapes := []struct {
		name, body string
		accept     bool
	}{
		{name: "escaped pipe", body: "| 1.0.0 | uses a \\| literal |\n", accept: true},
		{name: "backslash then escaped pipe", body: "| 1.0.0 | edge \\\\| case |\n", accept: true},
		{name: "raw pipe in summary", body: "| 1.0.0 | raw | pipe |\n", accept: false},
		{name: "pipe in version cell", body: "| 1.0\\|0 | summary |\n", accept: false},
		{name: "malformed row", body: "not a table row\n", accept: false},
	}
	header := "# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n"
	for _, script := range []struct{ label, path string }{
		{label: "root", path: "build.sh"},
		{label: "rendered", path: "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl"},
	} {
		for _, shape := range shapes {
			t.Run(script.label+"/"+shape.name, func(t *testing.T) {
				probeDir := t.TempDir()
				writeBuildFixture(t, filepath.Join(probeDir, "build.sh"), mustRead(t, filepath.Join(root, script.path)), 0o755)
				writeBuildFixture(t, filepath.Join(probeDir, "probe.md"), []byte(header+shape.body), 0o644)
				out, err := run(t, probeDir, "", "-c", "source ./build.sh\n_validate_changelog_shape ./probe.md\n")
				if shape.accept && err != nil {
					t.Fatalf("valid shape rejected: %v: %s", err, out)
				}
				if !shape.accept && err == nil {
					t.Fatalf("invalid shape accepted: %s", out)
				}
			})
		}
		for _, bad := range []string{
			"bad heading\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n",
			"# Changelog\n\n| Version | Summary |\n|--bad--|--bad--|\n| Unreleased | |\n",
			"# Changelog\n\n| Version | Summary |\n|---------|---------|\n| 1.0.0 | no unreleased row |\n",
		} {
			probeDir := t.TempDir()
			writeBuildFixture(t, filepath.Join(probeDir, "build.sh"), mustRead(t, filepath.Join(root, script.path)), 0o755)
			writeBuildFixture(t, filepath.Join(probeDir, "probe.md"), []byte(bad), 0o644)
			if out, err := run(t, probeDir, "", "-c", "source ./build.sh\n_validate_changelog_shape ./probe.md\n"); err == nil {
				t.Fatalf("non-canonical changelog accepted for %s: %s", script.path, out)
			}
		}
	}
}

func TestRenderedPrepCompositeACReferences(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	for _, tc := range []struct {
		name  string
		path  string
		parse string
		find  string
	}{
		{"Go", "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl", "_prep_parse_ac_refs", `_prep_find_ac_files "$PWD" "$refs" | sed "s|$PWD/||"`},
		{"Rust", "internal/canon/assets/overlays/code/stacks/rust/build.sh.tmpl", "_prep_parse_ac_refs", `_prep_find_ac_files "$PWD" "$refs" | sed "s|$PWD/||"`},
		{"DOC", "internal/canon/assets/overlays/doc/files/build.sh.tmpl", "_prep_parse_ac_refs", `_prep_find_ac_files "$PWD" "$refs" | sed "s|$PWD/||"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, tc.path)), 0o755)
			for _, name := range []string{"ac70-first.md", "ac71-second.md", "ac72-unrelated.md"} {
				writeBuildFixture(t, filepath.Join(dir, "govna", name), []byte("fixture\n"), 0o644)
			}
			command := fmt.Sprintf(`source ./build.sh
refs=$(%s 'AC71+AC70+AC71 delivered result')
printf 'refs:\n%%s\nfiles:\n' "$refs"
%s
`, tc.parse, tc.find)
			out, err := run(t, dir, "", "-c", command)
			if err != nil {
				t.Fatalf("composite refs: %v: %s", err, out)
			}
			want := "refs:\n70\n71\nfiles:\ngovna/ac70-first.md\ngovna/ac71-second.md\n"
			if out != want {
				t.Fatalf("composite selection:\n%s\nwant:\n%s", out, want)
			}
		})
	}

	t.Run("Swift", func(t *testing.T) {
		dir := t.TempDir()
		writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/swift/build.sh.tmpl")), 0o755)
		writeBuildFixture(t, filepath.Join(dir, "CHANGELOG.md"), []byte("# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n"), 0o644)
		for _, name := range []string{"ac70-first.md", "ac71-second.md", "ac72-unrelated.md"} {
			writeBuildFixture(t, filepath.Join(dir, "govna", name), []byte("fixture\n"), 0o644)
		}
		command := `source ./build.sh
refs=$(_prep_parse_ac_refs 'AC71+AC70+AC71 delivered result')
printf 'refs:\n%s\n' "$refs"
_prep_apply v1.2.3 'AC71+AC70+AC71 delivered result' >/dev/null
printf 'remaining:\n'
for file in govna/ac*.md; do [ -f "$file" ] && printf '%s\n' "$file"; done
`
		out, err := run(t, dir, "", "-c", command)
		if err != nil {
			t.Fatalf("composite refs: %v: %s", err, out)
		}
		want := "refs:\n70\n71\nremaining:\ngovna/ac72-unrelated.md\n"
		if out != want {
			t.Fatalf("composite selection:\n%s\nwant:\n%s", out, want)
		}
	})
}

func TestRenderedReleaseMessageByteBoundary(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	sourceLoader := "source ./build.sh\n"
	swiftLoader := "source ./build.sh\n"
	validatorProbe := strings.Join([]string{
		"_validate_release_inputs prep v1.2.3 \"$1\" >/dev/null 2>&1 || exit 10",
		"_validate_release_inputs prep v1.2.3 \"$2\" >/dev/null 2>&1 && exit 11",
		"_validate_release_inputs prep v1.2.3 \"$3\" >/dev/null 2>&1 || exit 12",
		"_validate_release_inputs prep v1.2.3 \"$4\" >/dev/null 2>&1 && exit 13",
		"exit 0",
	}, "\n") + "\n"
	goProbe := strings.Join([]string{
		"probe() {",
		"  local reached=0",
		"  _prep_validate_git_state() { reached=1; return 1; }",
		"  prep_run 1 v1.2.3 \"$1\" >/dev/null 2>&1 || true",
		"  [ \"$reached\" -eq \"$2\" ]",
		"}",
		"probe \"$1\" 1 || exit 10",
		"probe \"$2\" 0 || exit 11",
		"probe \"$3\" 1 || exit 12",
		"probe \"$4\" 0 || exit 13",
	}, "\n") + "\n"
	docProbe := strings.Join([]string{
		"probe() {",
		"  local reached=0",
		"  _prep_validate_git_state() { reached=1; return 1; }",
		"  prep_run 1 v1.2.3 \"$1\" >/dev/null 2>&1 || true",
		"  [ \"$reached\" -eq \"$2\" ]",
		"}",
		"probe \"$1\" 1 || exit 10",
		"probe \"$2\" 0 || exit 11",
		"probe \"$3\" 1 || exit 12",
		"probe \"$4\" 0 || exit 13",
	}, "\n") + "\n"
	profiles := []struct {
		name, path, command string
	}{
		{name: "Root Go", path: "build.sh", command: sourceLoader + goProbe},
		{name: "Go", path: "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl", command: sourceLoader + goProbe},
		{name: "Rust", path: "internal/canon/assets/overlays/code/stacks/rust/build.sh.tmpl", command: sourceLoader + validatorProbe},
		{name: "Swift", path: "internal/canon/assets/overlays/code/stacks/swift/build.sh.tmpl", command: swiftLoader + validatorProbe},
		{name: "DOC", path: "internal/canon/assets/overlays/doc/files/build.sh.tmpl", command: sourceLoader + docProbe},
	}
	ascii80 := strings.Repeat("a", 80)
	ascii81 := strings.Repeat("a", 81)
	multibyte80 := strings.Repeat("é", 40)
	multibyte82 := strings.Repeat("é", 41)
	if len(multibyte80) != 80 || len(multibyte82) != 82 {
		t.Fatal("multibyte boundary fixture has unexpected UTF-8 length")
	}
	for _, profile := range profiles {
		t.Run(profile.name, func(t *testing.T) {
			dir := t.TempDir()
			script := mustRead(t, filepath.Join(root, profile.path))
			if !bytes.Contains(script, []byte("Release message must be 80 bytes or fewer.")) || !bytes.Contains(script, []byte("message must be 80 bytes or fewer")) {
				t.Fatal("release adapter omits accurate byte-limit help or error text")
			}
			if bytes.Contains(script, []byte("80 characters")) {
				t.Fatal("release adapter still describes the byte boundary as characters")
			}
			writeBuildFixture(t, filepath.Join(dir, "build.sh"), script, 0o755)
			out, err := run(t, dir, "", "-c", profile.command, "_", ascii80, ascii81, multibyte80, multibyte82)
			if err != nil {
				t.Fatalf("byte-boundary probe: %v: %s", err, out)
			}
			if got := mustRead(t, filepath.Join(dir, "build.sh")); !bytes.Equal(got, script) {
				t.Fatal("byte-boundary validation mutated the release adapter")
			}
		})
	}
}

func TestReleaseCommandEmissionStandardized(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	sourceLoader := "source ./build.sh\n"
	swiftLoader := "source ./build.sh\n"
	probe := strings.Join([]string{
		"type _color_init >/dev/null 2>&1 && _color_init",
		`msg="$1"`,
		`out=$(_prep_emit_release_command v1.2.3 "$msg") || exit 10`,
		`line=$(printf '%s\n' "$out" | grep -F './build.sh ' | head -n 1) || exit 11`,
		`line="./build.sh ${line#*./build.sh }"`,
		`case "$line" in "./build.sh v1.2.3 '"*) ;; *) exit 12 ;; esac`,
		`eval "set -- ${line#./build.sh }"`,
		`[ "$#" -eq 2 ] || exit 13`,
		`[ "$1" = v1.2.3 ] || exit 14`,
		`[ "$2" = "$msg" ] || exit 15`,
		"exit 0",
	}, "\n") + "\n"
	message := "AC1 $HOME `uname` 'sq' \"dq\" \\ ; *"
	profiles := []struct {
		name, path, loader string
		helperCount        int
	}{
		{name: "root Go", path: "build.sh", loader: sourceLoader, helperCount: 2},
		{name: "Go", path: "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl", loader: sourceLoader, helperCount: 2},
		{name: "Rust", path: "internal/canon/assets/overlays/code/stacks/rust/build.sh.tmpl", loader: sourceLoader, helperCount: 2},
		{name: "Swift", path: "internal/canon/assets/overlays/code/stacks/swift/build.sh.tmpl", loader: swiftLoader, helperCount: 2},
		{name: "DOC", path: "internal/canon/assets/overlays/doc/files/build.sh.tmpl", loader: sourceLoader, helperCount: 2},
	}
	for _, profile := range profiles {
		t.Run(profile.name, func(t *testing.T) {
			script := mustRead(t, filepath.Join(root, profile.path))
			text := string(script)
			if got := strings.Count(text, "_prep_emit_release_command"); got != profile.helperCount {
				t.Errorf("release-command emit routing count=%d, want %d (one helper definition plus the dry-run call)", got, profile.helperCount)
			}
			if got := strings.Count(text, `_prep_emit_package_report "$version" "$message"`); got != 1 {
				t.Errorf("Package report call count=%d, want 1 at the end of a writing prep", got)
			}
			if !strings.Contains(text, `_shell_quote "$2"`) {
				t.Error("emit helper does not single-quote the message")
			}
			if !strings.Contains(text, `v[0-9]+\.[0-9]+\.[0-9]+`) && !strings.Contains(text, "_is_strict_stable_semver") {
				t.Error("adapter lacks tag validation confining the tag to v, digits, and dots")
			}
			if hasDated := strings.Contains(text, "_is_dated_version"); hasDated != (profile.name == "DOC") {
				t.Errorf("dated-version acceptance present=%v, want DOC only", hasDated)
			}
			dir := t.TempDir()
			writeBuildFixture(t, filepath.Join(dir, "build.sh"), script, 0o755)
			out, err := run(t, dir, "", "-c", profile.loader+probe, "_", message)
			if err != nil {
				t.Fatalf("standardized emission probe: %v: %s", err, out)
			}
		})
	}
}

// TestPackageReportNamesReleaseClass runs every build script's Package report
// against tagged fixtures and checks the exact lines: the release class from
// the tag that git describe reports, the literal <reason>, and the quoted
// release command.
func TestPackageReportNamesReleaseClass(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	const message = "it's ready"
	cases := []struct{ tag, version, class string }{
		{"v1.2.3", "v2.0.0", "MAJOR"},
		{"v1.2.3", "v1.3.0", "MINOR"},
		{"v1.2.3", "v1.2.4", "PATCH"},
		{"", "v1.0.0", "first release"},
		{"release-1", "v1.0.0", "first release"},
		{"v1.2.3", "v26.12.08a", "dated release"},
		{"v1.2.3", "v18446744073709551617.3.0", "MAJOR"},
		{"v1.02.3", "v1.2.4", "first release"},
	}
	for _, profile := range []struct{ name, path string }{
		{"root Go", "build.sh"},
		{"Go", "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl"},
		{"Rust", "internal/canon/assets/overlays/code/stacks/rust/build.sh.tmpl"},
		{"Swift", "internal/canon/assets/overlays/code/stacks/swift/build.sh.tmpl"},
		{"DOC", "internal/canon/assets/overlays/doc/files/build.sh.tmpl"},
	} {
		t.Run(profile.name, func(t *testing.T) {
			t.Parallel()
			script := mustRead(t, filepath.Join(root, profile.path))
			for _, tc := range cases {
				dir := t.TempDir()
				writeBuildFixture(t, filepath.Join(dir, "build.sh"), script, 0o755)
				gitFixture(t, dir, "init", "-q")
				gitFixture(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "base")
				if tc.tag != "" {
					gitFixture(t, dir, "tag", tc.tag)
				}
				out, err := run(t, dir, "", "-c", "source ./build.sh\n_prep_emit_package_report \"$1\" \"$2\"\n", "_", tc.version, message)
				want := "\nPackage complete: " + tc.version + ", " + tc.class + " because <reason>.\n\n" +
					"Run below to release:\n./build.sh " + tc.version + " 'it'\\''s ready'\n"
				if err != nil || out != want {
					t.Errorf("tag %q version %s: %v\ngot  %q\nwant %q", tc.tag, tc.version, err, out, want)
				}
			}
		})
	}
}

func TestReleaseCancellationIsNonMutating(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := t.TempDir()
	prepareReleaseFixture(t, root, dir, "1.0.0", "AC29 cancel", "")
	before, _ := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	out, err := run(t, dir, "n\n", "./build.sh", "v1.0.0", "AC29 cancel")
	if err == nil || !strings.Contains(out, "release aborted") {
		t.Fatalf("unexpected cancellation: %v: %s", err, out)
	}
	after, _ := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	if string(before) != string(after) {
		t.Fatalf("cancellation changed Git state")
	}
}

func TestReleaseRejectsCandidateChangeAfterApproval(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := t.TempDir()
	prepareReleaseFixture(t, root, dir, "1.0.0", "AC29 changed", "")
	beforeIndex := strings.TrimSpace(string(gitFixtureOutput(t, dir, "write-tree")))
	command := `source ./build.sh
_color_init
read() {
  if [ "$#" -eq 2 ] && [ "$2" = answer ]; then
    printf '\n// changed after approval\n' >> cmd/widget/main.go
    printf -v "$2" '%s' y
    return 0
  fi
  builtin read "$@"
}
rel_run v1.0.0 'AC29 changed'
`
	out, err := run(t, dir, "", "-c", command)
	if err == nil || !strings.Contains(out, "candidate tree changed after approval; nothing was staged") {
		t.Fatalf("changed candidate accepted: %v: %s", err, out)
	}
	afterIndex := strings.TrimSpace(string(gitFixtureOutput(t, dir, "write-tree")))
	if afterIndex != beforeIndex {
		t.Fatalf("candidate rejection changed the repository index: before=%s after=%s", beforeIndex, afterIndex)
	}
	if got := strings.TrimSpace(string(gitFixtureOutput(t, dir, "show", "-s", "--format=%B", "HEAD"))); got != "baseline" {
		t.Fatalf("candidate rejection created a commit: %q", got)
	}
}

func TestReleaseApprovalAndFailureOrdering(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := t.TempDir()
	remote := filepath.Join(t.TempDir(), "origin.git")
	prepareReleaseFixture(t, root, dir, "1.2.3", "AC29 release", remote)

	failing := `source ./build.sh
_color_init
_release_compile_validate_install() { return 9; }
printf 'y\n' | rel_run v1.2.3 'AC29 release'
`
	out, err := run(t, dir, "", "-c", failing)
	if err == nil || !strings.Contains(out, "no tag or push was attempted") || !strings.Contains(out, "rerun the same two-argument release command") {
		t.Fatalf("release compilation failure: %v: %s", err, out)
	}
	if tags := strings.TrimSpace(string(gitFixtureOutput(t, dir, "tag", "--list", "v1.2.3"))); tags != "" {
		t.Fatalf("tag created after compilation failure: %s", tags)
	}
	if got := strings.TrimSpace(string(gitFixtureOutput(t, dir, "show", "-s", "--format=%B", "HEAD"))); got != "AC29 release" {
		t.Fatalf("release commit message=%q", got)
	}
	committed := strings.TrimSpace(string(gitFixtureOutput(t, dir, "rev-parse", "HEAD")))

	retry := `source ./build.sh
_color_init
_release_compile_validate_install() { return 0; }
printf 'y\n' | rel_run v1.2.3 'AC29 release'
`
	out, err = run(t, dir, "", "-c", retry)
	if err != nil {
		t.Fatalf("release retry: %v: %s", err, out)
	}
	if !strings.Contains(out, "Retry commit files:") || !strings.Contains(out, "reuse the displayed clean HEAD commit") {
		t.Fatalf("retry approval details missing: %s", out)
	}
	if got := strings.TrimSpace(string(gitFixtureOutput(t, dir, "rev-parse", "HEAD"))); got != committed {
		t.Fatalf("retry created another commit: got %s want %s", got, committed)
	}
	if got := strings.TrimSpace(string(gitFixtureOutput(t, dir, "rev-parse", "v1.2.3^{commit}"))); got != committed {
		t.Fatalf("tag commit=%s want %s", got, committed)
	}
	if got := strings.TrimSpace(string(gitFixtureOutput(t, remote, "rev-parse", "refs/tags/v1.2.3^{commit}"))); got != committed {
		t.Fatalf("remote tag commit=%s want %s", got, committed)
	}
}

func prepareReleaseFixture(t *testing.T, root, dir, version, message, remote string) {
	t.Helper()
	writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, "build.sh")), 0o755)
	writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte("module example.com/widget\n\ngo 1.27.0\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "cmd/widget/main.go"), []byte("package main\nconst programVersion = \"0.9.0\"\nfunc main() {}\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "CHANGELOG.md"), []byte("# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n"), 0o644)
	gitFixture(t, dir, "init", "-q")
	gitFixture(t, dir, "config", "user.name", "Fixture")
	gitFixture(t, dir, "config", "user.email", "fixture@example.com")
	gitFixture(t, dir, "add", ".")
	gitFixture(t, dir, "commit", "-qm", "baseline")
	if remote != "" {
		if err := os.MkdirAll(remote, 0o755); err != nil {
			t.Fatal(err)
		}
		gitFixture(t, remote, "init", "--bare", "-q")
		gitFixture(t, dir, "remote", "add", "origin", remote)
		gitFixture(t, dir, "push", "-qu", "origin", "HEAD")
	}
	writeBuildFixture(t, filepath.Join(dir, "cmd/widget/main.go"), []byte(fmt.Sprintf("package main\nconst programVersion = %q\nfunc main() {}\n", version)), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "CHANGELOG.md"), []byte(fmt.Sprintf("# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n| %s | %s |\n", version, message)), 0o644)
}

func gitFixtureOutput(t *testing.T, dir string, args ...string) []byte {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return out
}

// fakeReleaseGo stands in for the Go toolchain during a release: it compiles a
// shell utility that reports the declared version and the committed revision.
const fakeReleaseGo = `#!/bin/bash
set -euo pipefail
case "$1" in
env)
  case "$2" in
  GOPATH) printf '%s\n' "$FAKE_GOPATH" ;;
  GOEXE) printf '\n' ;;
  *) exit 2 ;;
  esac
  ;;
build)
  shift
  output=''
  target=''
  while [ "$#" -gt 0 ]; do
    case "$1" in
    -o) shift; output="$1" ;;
    -ldflags) shift ;;
    ./cmd/*) target="${1#./cmd/}" ;;
    esac
    shift
  done
  mkdir -p "$(dirname "$output")"
  cat >"$output" <<EOF
#!/bin/bash
case "\${1:-}" in
-h | '-?' | --help)
  printf '%s\n' '$target v$FAKE_VERSION' 'Fake $target utility' 'example.com/widget' '' 'Usage' '  $target [options]' ''
  printf '%s\n' 'Options' '  -v, --version   print executable version' '  -h, -?, --help  show this help'
  exit 0
  ;;
esac
printf '$target v$FAKE_VERSION\n'
EOF
  chmod +x "$output"
  ;;
version)
  printf 'path\tfixture\nbuild\tvcs.revision=%s\nbuild\tvcs.modified=false\n' "$(git rev-parse HEAD)"
  ;;
*) exit 4 ;;
esac
`

func TestGoReleaseCreatesFirstCommitInRepositoryWithoutCommits(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	external := t.TempDir()
	remote := filepath.Join(external, "origin.git")
	dir := filepath.Join(external, "widget")
	if out, err := exec.Command("git", "init", "--bare", "-q", remote).CombinedOutput(); err != nil {
		t.Fatalf("create the empty remote: %v: %s", err, out)
	}
	if out, err := exec.Command("git", "clone", "-q", remote, dir).CombinedOutput(); err != nil {
		t.Fatalf("clone the empty remote: %v: %s", err, out)
	}
	gitFixture(t, dir, "config", "user.name", "Fixture")
	gitFixture(t, dir, "config", "user.email", "fixture@example.com")
	writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl")), 0o755)
	writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte("module example.com/widget\n\ngo 1.27.0\n"), 0o644)
	mainPath := filepath.Join(dir, "cmd/widget/main.go")
	changelogPath := filepath.Join(dir, "CHANGELOG.md")
	writeBuildFixture(t, mainPath, []byte("package main\nconst programVersion = \"0.9.0\"\nfunc main() {}\n"), 0o644)
	writeBuildFixture(t, changelogPath, []byte("# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n"), 0o644)
	if out, err := exec.Command("git", "-C", dir, "rev-parse", "-q", "--verify", "HEAD").CombinedOutput(); err == nil {
		t.Fatalf("fixture already has a commit: %s", out)
	}
	const message = "first release"

	mainBefore, changelogBefore := mustRead(t, mainPath), mustRead(t, changelogPath)
	dry, err := run(t, dir, "", "./build.sh", "prep", "-n", "v1.0.0", message)
	if err != nil || !strings.Contains(dry, "release command:") {
		t.Fatalf("prep dry run without commits: %v: %s", err, dry)
	}
	if !bytes.Equal(mustRead(t, mainPath), mainBefore) || !bytes.Equal(mustRead(t, changelogPath), changelogBefore) {
		t.Fatalf("prep dry run changed the fixture: %s", dry)
	}

	prepared, err := run(t, dir, "", "./build.sh", "prep", "v1.0.0", message)
	if err != nil || !strings.Contains(prepared, "Run below to release:\n./build.sh v1.0.0 ") {
		t.Fatalf("prep without commits: %v: %s", err, prepared)
	}
	if got := string(mustRead(t, mainPath)); !strings.Contains(got, `programVersion = "1.0.0"`) {
		t.Fatalf("prepared version=%s", got)
	}
	if got := string(mustRead(t, changelogPath)); !strings.Contains(got, "| Unreleased | |\n| 1.0.0 | "+message+" |\n") {
		t.Fatalf("prepared changelog=%s", got)
	}

	fakeBin := filepath.Join(external, "fakebin")
	tmpRoot := filepath.Join(external, "tmp")
	if err := os.MkdirAll(tmpRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	writeBuildFixture(t, filepath.Join(fakeBin, "go"), []byte(fakeReleaseGo), 0o755)
	release := exec.Command(bash5, "./build.sh", "v1.0.0", message)
	release.Dir = dir
	release.Stdin = strings.NewReader("y\n")
	release.Env = append(os.Environ(),
		"NO_COLOR=1",
		"TERM=dumb",
		"FAKE_GOPATH="+filepath.Join(external, "gopath"),
		"FAKE_VERSION=1.0.0",
		"TMPDIR="+tmpRoot,
		"PATH="+fakeBin+":"+os.Getenv("PATH"),
	)
	out, err := release.CombinedOutput()
	if err != nil {
		t.Fatalf("release without commits: %v:\n%s", err, out)
	}
	output := string(out)
	for _, added := range []string{"A\tCHANGELOG.md\n", "A\tbuild.sh\n", "A\tcmd/widget/main.go\n", "A\tgo.mod\n"} {
		if !strings.Contains(output, added) {
			t.Errorf("release preview omits %q:\n%s", added, output)
		}
	}
	if strings.Contains(output, "Retry commit files:") {
		t.Errorf("release without commits took the retry path:\n%s", output)
	}

	committed := strings.TrimSpace(string(gitFixtureOutput(t, dir, "rev-parse", "HEAD")))
	if got := strings.TrimSpace(string(gitFixtureOutput(t, dir, "rev-list", "--count", "HEAD"))); got != "1" {
		t.Fatalf("local commit count=%s, want 1", got)
	}
	if got := strings.TrimSpace(string(gitFixtureOutput(t, dir, "show", "-s", "--format=%B", "HEAD"))); got != message {
		t.Fatalf("first commit message=%q", got)
	}
	if got := strings.TrimSpace(string(gitFixtureOutput(t, remote, "rev-parse", "refs/tags/v1.0.0^{commit}"))); got != committed {
		t.Fatalf("remote tag commit=%s want %s", got, committed)
	}
	branches := strings.Fields(string(gitFixtureOutput(t, remote, "for-each-ref", "--format=%(objectname)", "refs/heads")))
	if len(branches) != 1 || branches[0] != committed {
		t.Fatalf("remote branches=%v, want one branch at %s", branches, committed)
	}
	if got := strings.TrimSpace(string(gitFixtureOutput(t, remote, "rev-list", "--count", "--all"))); got != "1" {
		t.Fatalf("remote commit count=%s, want 1", got)
	}
}

func TestGoPrepDryRunWritesNoGitObjects(t *testing.T) {
	t.Parallel()
	for _, flag := range []string{"--dry-run", "-n"} {
		t.Run(flag, func(t *testing.T) {
			dir := writeGoPrepBookkeepingFixture(t)
			// An uncommitted file gives a snapshot content that the object
			// store lacks, so a capture would have to write a new object.
			writeBuildFixture(t, filepath.Join(dir, "notes/pending.txt"), []byte("uncommitted "+flag+"\n"), 0o644)
			gitDir := filepath.Join(dir, ".git")
			// A normal index refresh may rewrite .git/index; every other path
			// under .git, objects and refs included, must stay the same.
			gitBefore := pathSnapshot(t, gitDir, "index")
			workBefore := pathSnapshot(t, dir, ".git")

			out, err := run(t, dir, "", "./build.sh", "prep", flag, "v1.2.3", "AC29 dry run")
			if err != nil || !strings.Contains(out, "release command:") {
				t.Fatalf("prep dry run: %v: %s", err, out)
			}
			if got := pathSnapshot(t, gitDir, "index"); got != gitBefore {
				t.Fatalf("prep dry run changed Git metadata other than the index:\nbefore:\n%s\nafter:\n%s", gitBefore, got)
			}
			if got := pathSnapshot(t, dir, ".git"); got != workBefore {
				t.Fatalf("prep dry run changed the work tree:\nbefore:\n%s\nafter:\n%s", workBefore, got)
			}
			if _, err := os.Lstat(filepath.Join(gitDir, "govna")); !os.IsNotExist(err) {
				t.Fatalf("prep dry run left Govna state under .git: %v", err)
			}
		})
	}
}

func TestGoPrepFailsAtCaptureBeforeAnyEdit(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("the superuser can read the unreadable fixture file")
	}
	dir := writeGoPrepBookkeepingFixture(t)
	locked := filepath.Join(dir, "notes/locked.txt")
	writeBuildFixture(t, locked, []byte("unreadable\n"), 0o644)
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	mainPath := filepath.Join(dir, "cmd/widget/main.go")
	changelogPath := filepath.Join(dir, "CHANGELOG.md")
	mainBefore, changelogBefore := mustRead(t, mainPath), mustRead(t, changelogPath)
	const failure = "prep: capture candidate files in temporary index failed"

	out, err := run(t, dir, "", "./build.sh", "prep", "v1.2.3", "AC29 capture")
	if err == nil || !strings.Contains(out, failure) {
		t.Fatalf("prep passed a failing capture: %v: %s", err, out)
	}
	if !bytes.Equal(mustRead(t, mainPath), mainBefore) || !bytes.Equal(mustRead(t, changelogPath), changelogBefore) {
		t.Fatal("failed capture changed the fixture")
	}
	if _, err := os.Stat(filepath.Join(dir, "govna/ac29-fixture.md")); err != nil {
		t.Fatalf("failed capture removed the AC file: %v", err)
	}
}

// writeGoModuleFixture writes a committed Go fixture whose utilities map names
// to declared versions. An empty module path writes no go.mod file.
func writeGoModuleFixture(t *testing.T, module string, utilities map[string]string) string {
	t.Helper()
	root := repoRoot(t)
	dir := t.TempDir()
	writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl")), 0o755)
	if module != "" {
		writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte("module "+module+"\n\ngo 1.27.0\n"), 0o644)
	}
	for name, version := range utilities {
		writeBuildFixture(t, filepath.Join(dir, "cmd", name, "main.go"), []byte(fmt.Sprintf("package main\nconst programVersion = %q\nfunc main() {}\n", version)), 0o644)
	}
	writeBuildFixture(t, filepath.Join(dir, "CHANGELOG.md"), []byte("# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n"), 0o644)
	gitFixture(t, dir, "init", "-q")
	gitFixture(t, dir, "config", "user.name", "Fixture")
	gitFixture(t, dir, "config", "user.email", "fixture@example.com")
	gitFixture(t, dir, "add", ".")
	gitFixture(t, dir, "commit", "-qm", "baseline")
	return dir
}

func TestGoPrepGuardsModuleMajorVersion(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, module, version, required string
	}{
		{"second major without suffix", "example.com/tool", "v2.0.0", "example.com/tool/v2"},
		{"third major with second suffix", "example.com/tool/v2", "v3.0.0", "example.com/tool/v3"},
	} {
		for _, dry := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s dry=%t", tc.name, dry), func(t *testing.T) {
				dir := writeGoModuleFixture(t, tc.module, map[string]string{"tool": "1.9.0"})
				before := gitState(t, dir)
				args := []string{"./build.sh", "prep", tc.version, "guard the module path"}
				if dry {
					args = append(args, "-n")
				}
				out, err := run(t, dir, "", args...)
				if err == nil {
					t.Fatalf("prep accepted %s for module %s: %s", tc.version, tc.module, out)
				}
				for _, want := range []string{
					"prep: tag " + tc.version + " requires go.mod module path " + tc.required + "; go.mod declares " + tc.module + "\n",
					"set the go.mod module line to " + tc.required,
					"go install " + tc.module + "/...@latest still resolves",
				} {
					if !strings.Contains(out, want) {
						t.Errorf("guard output omits %q:\n%s", want, out)
					}
				}
				if after := gitState(t, dir); after != before {
					t.Fatalf("rejected prep changed the fixture:\nbefore:\n%s\nafter:\n%s", before, after)
				}
			})
		}
	}
	for _, tc := range []struct {
		name, module, version string
	}{
		{"second major with suffix", "example.com/tool/v2", "v2.0.0"},
		{"first major without suffix", "example.com/tool", "v1.4.0"},
		{"second major without a module file", "", "v2.0.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeGoModuleFixture(t, tc.module, map[string]string{"tool": "1.0.0"})
			out, err := run(t, dir, "", "./build.sh", "prep", tc.version, "guard the module path")
			if err != nil || strings.Contains(out, "requires go.mod module path") {
				t.Fatalf("prep rejected %s for module %q: %v: %s", tc.version, tc.module, err, out)
			}
			want := fmt.Sprintf("programVersion = %q", strings.TrimPrefix(tc.version, "v"))
			if got := string(mustRead(t, filepath.Join(dir, "cmd/tool/main.go"))); !strings.Contains(got, want) {
				t.Fatalf("prepared version=%s, want %s", got, want)
			}
		})
	}
}

func TestGoPrepKeepsPrimaryUtilityForMajorVersionModule(t *testing.T) {
	t.Parallel()
	dir := writeGoModuleFixture(t, "example.com/tool/v2", map[string]string{"tool": "1.9.0", "helper": "0.3.0"})
	out, err := run(t, dir, "", "./build.sh", "prep", "v2.0.0", "keep the primary utility")
	if err != nil {
		t.Fatalf("prep: %v: %s", err, out)
	}
	if !strings.Contains(out, "primary cmd/tool/main.go bumped") {
		t.Errorf("prep output omits the primary utility: %s", out)
	}
	if got := string(mustRead(t, filepath.Join(dir, "cmd/tool/main.go"))); !strings.Contains(got, `programVersion = "2.0.0"`) {
		t.Errorf("primary utility version=%s", got)
	}
	if got := string(mustRead(t, filepath.Join(dir, "cmd/helper/main.go"))); !strings.Contains(got, `programVersion = "0.3.0"`) {
		t.Errorf("secondary utility version=%s", got)
	}
}

func TestCanonAssetChangesRequireVersionIncrease(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := t.TempDir()
	for path, content := range map[string]string{
		"build.sh":                    string(mustRead(t, filepath.Join(root, "build.sh"))),
		"internal/canon/canon.go":     "package canon\nconst Version = \"1.0.0\"\n",
		"internal/canon/assets/a.txt": "one\n",
	} {
		full := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitFixture(t, dir, "init", "-q")
	gitFixture(t, dir, "config", "user.name", "Fixture")
	gitFixture(t, dir, "config", "user.email", "fixture@example.com")
	gitFixture(t, dir, "add", ".")
	gitFixture(t, dir, "commit", "-qm", "baseline")
	gitFixture(t, dir, "tag", "v1.0.0")
	if err := os.WriteFile(filepath.Join(dir, "internal/canon/assets/a.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, dir, "", "-c", "source ./build.sh; _color_init; _validate_root_canon_version")
	if err == nil || !strings.Contains(out, "increase internal/canon.Version") {
		t.Fatalf("unchanged version accepted: %v: %s", err, out)
	}
	if err := os.WriteFile(filepath.Join(dir, "internal/canon/canon.go"), []byte("package canon\nconst Version = \"1.1.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, dir, "", "-c", "source ./build.sh; _color_init; _validate_root_canon_version"); err != nil {
		t.Fatalf("increased version rejected: %v: %s", err, out)
	}
}

func TestReleaseBinaryProvenanceVerification(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := t.TempDir()
	tooling := mustRead(t, filepath.Join(root, "build.sh"))
	if err := os.WriteFile(filepath.Join(dir, "tooling.sh"), tooling, 0o644); err != nil {
		t.Fatal(err)
	}
	fakebin := filepath.Join(dir, "fakebin")
	if err := os.MkdirAll(fakebin, 0o755); err != nil {
		t.Fatal(err)
	}
	goTool := "#!/bin/bash\nif [ \"$1\" = version ]; then printf 'path\\twidget\\nbuild\\tvcs.revision=%s\\nbuild\\tvcs.modified=false\\n' \"$(git rev-parse HEAD)\"; exit; fi\nexit 1\n"
	if err := os.WriteFile(filepath.Join(fakebin, "go"), []byte(goTool), 0o755); err != nil {
		t.Fatal(err)
	}
	gitFixture(t, dir, "init", "-q")
	gitFixture(t, dir, "config", "user.name", "Fixture")
	gitFixture(t, dir, "config", "user.email", "fixture@example.com")
	gitFixture(t, dir, "add", ".")
	gitFixture(t, dir, "commit", "-qm", "release")
	cmd := exec.Command(bash5, "-c", "source ./tooling.sh; _color_init; revision=$(git rev-parse HEAD); _validate_binary_provenance ./widget \"$revision\" fixture")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "TERM=dumb", "PATH="+fakebin+":"+os.Getenv("PATH"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("provenance rejected: %v: %s", err, out)
	}
}

func TestGoReleaseCompilesEachUtilityOnceBeforeInstall(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := t.TempDir()
	writeBuildFixture(t, filepath.Join(dir, "tooling.sh"), mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl")), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte("module example.com/widget\n\ngo 1.27.0\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "cmd/alpha/main.go"), []byte("package main\nconst programVersion = \"1.0.0\"\nfunc main() {}\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "cmd/widget/main.go"), []byte("package main\nconst programVersion = \"1.2.3\"\nfunc main() {}\n"), 0o644)
	gitFixture(t, dir, "init", "-q")
	gitFixture(t, dir, "config", "user.name", "Fixture")
	gitFixture(t, dir, "config", "user.email", "fixture@example.com")
	gitFixture(t, dir, "add", ".")
	gitFixture(t, dir, "commit", "-qm", "release")
	revision := strings.TrimSpace(string(gitFixtureOutput(t, dir, "rev-parse", "HEAD")))

	external := t.TempDir()
	fakeBin := filepath.Join(external, "fakebin")
	gopath := filepath.Join(external, "gopath")
	tmpRoot := filepath.Join(external, "tmp")
	trace := filepath.Join(external, "go.trace")
	if err := os.MkdirAll(tmpRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeGo := `#!/bin/bash
set -euo pipefail
printf '%s\n' "$*" >>"$FAKE_TRACE"
case "$1" in
env)
  case "$2" in
  GOPATH) printf '%s\n' "$FAKE_GOPATH" ;;
  GOEXE) printf '\n' ;;
  *) exit 2 ;;
  esac
  ;;
build)
  shift
  output=''
  target=''
  while [ "$#" -gt 0 ]; do
    case "$1" in
    -o) shift; output="$1" ;;
    -ldflags) shift; [ "$1" = '-s -w' ] ;;
    ./cmd/*) target="${1#./cmd/}" ;;
    esac
    shift
  done
  case "$target" in
  alpha) version=1.0.0 ;;
  widget) version=1.2.3 ;;
  *) exit 3 ;;
  esac
  mkdir -p "$(dirname "$output")"
  help_tail='Options
  -v, --version   print executable version
  -h, -?, --help  show this help'
  if [ "${FAKE_BAD_HELP_TARGET:-}" = "$target" ]; then
    help_tail='Notes
  drifted help'
  fi
  cat >"$output" <<EOF
#!/bin/bash
case "\${1:-}" in
-h | '-?' | --help)
  printf '%s\n' '$target v$version' 'Fake $target utility' 'example.com/widget' '' 'Usage' '  $target [options]' ''
  printf '%s\n' '$help_tail'
  exit 0
  ;;
esac
printf '$target v$version\n'
EOF
  chmod +x "$output"
  ;;
version)
  [ "$2" = -m ]
  modified=false
  [ "${FAKE_DIRTY:-0}" != 1 ] || modified=true
  printf 'path\tfixture\nbuild\tvcs.revision=%s\nbuild\tvcs.modified=%s\n' "$FAKE_REVISION" "$modified"
  ;;
*) exit 4 ;;
esac
`
	writeBuildFixture(t, filepath.Join(fakeBin, "go"), []byte(fakeGo), 0o755)

	command := `source ./tooling.sh
_color_init
_build_install_temps=()
_build_owned_dir=$(mktemp -d "$TMPDIR/release-test.XXXXXX")
rc=0
_release_compile_validate_install v1.2.3 || rc=$?
_cleanup_build_owned
exit "$rc"
`
	cmd := exec.Command(bash5, "-c", command)
	cmd.Dir = dir
	// Release ignores the Codex sandbox marker, so its install lands in the bin
	// folder with the marker set.
	cmd.Env = append(os.Environ(),
		"NO_COLOR=1",
		"TERM=dumb",
		sandboxMarker+"=seatbelt",
		"FAKE_TRACE="+trace,
		"FAKE_GOPATH="+gopath,
		"FAKE_REVISION="+revision,
		"TMPDIR="+tmpRoot,
		"PATH="+fakeBin+":"+os.Getenv("PATH"),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("release compilation: %v:\n%s", err, out)
	}
	output := string(out)
	binDir := filepath.Join(gopath, "bin")
	for _, summary := range []string{"verified: 2 utilities\n", "installed: 2 utilities to " + binDir + "\n", "verified installed: 2 utilities\n"} {
		if count := strings.Count(output, summary); count != 1 {
			t.Fatalf("release summary line %q count=%d:\n%s", summary, count, output)
		}
	}
	for _, perUtility := range []string{"verified: alpha", "installed: " + filepath.Join(binDir, "alpha"), "verified installed: " + filepath.Join(binDir, "alpha")} {
		if strings.Contains(output, perUtility) {
			t.Fatalf("release printed a per-utility line %q:\n%s", perUtility, output)
		}
	}
	traceBody := string(mustRead(t, trace))
	if got := utilityBuildTargets(traceBody); strings.Join(got, ",") != "./cmd/alpha,./cmd/widget" {
		t.Fatalf("release utility order=%v trace:\n%s", got, traceBody)
	}
	for line := range strings.SplitSeq(traceBody, "\n") {
		if strings.HasPrefix(line, "build ") && !strings.Contains(line, "build -mod=readonly -buildvcs=true -o ") {
			t.Fatalf("release build command=%q", line)
		}
	}
	for _, forbidden := range []string{"fmt ", "fix ", "vet ", "test ", "mod tidy", "install "} {
		if strings.Contains(traceBody, forbidden) {
			t.Fatalf("release ran canonical validation %q:\n%s", forbidden, traceBody)
		}
	}
	for utility, version := range map[string]string{"alpha": "1.0.0", "widget": "1.2.3"} {
		binary := filepath.Join(gopath, "bin", utility)
		out, err := exec.Command(binary, "--version").CombinedOutput()
		if err != nil || string(out) != utility+" v"+version+"\n" {
			t.Fatalf("installed %s: %v: %s", utility, err, out)
		}
	}
	if matches, err := filepath.Glob(filepath.Join(tmpRoot, "release-test.*")); err != nil || len(matches) != 0 {
		t.Fatalf("release scratch remains: %v err=%v", matches, err)
	}

	colorGopath := filepath.Join(external, "color-gopath")
	colorTrace := filepath.Join(external, "color.trace")
	colored := exec.Command(bash5, "-c", command)
	colored.Dir = dir
	colored.Env = append(environWithout("NO_COLOR", "TERM", "COLORTERM"),
		"GOVNA_FORCE_TTY=1",
		"COLORTERM=truecolor",
		"TERM=xterm-256color",
		"FAKE_TRACE="+colorTrace,
		"FAKE_GOPATH="+colorGopath,
		"FAKE_REVISION="+revision,
		"TMPDIR="+tmpRoot,
		"PATH="+fakeBin+":"+os.Getenv("PATH"),
	)
	coloredOut, err := colored.CombinedOutput()
	if err != nil {
		t.Fatalf("colored release compilation: %v:\n%s", err, coloredOut)
	}
	const cyan, reset = "\x1b[38;5;44m", "\x1b[0m"
	for _, summary := range []string{
		"verified: " + cyan + "2 utilities" + reset + "\n",
		"installed: " + cyan + "2 utilities" + reset + " to " + cyan + filepath.Join(colorGopath, "bin") + reset + "\n",
		"verified installed: " + cyan + "2 utilities" + reset + "\n",
	} {
		if count := strings.Count(string(coloredOut), summary); count != 1 {
			t.Fatalf("colored release summary line %q count=%d:\n%s", summary, count, coloredOut)
		}
	}

	dirtyGopath := filepath.Join(external, "dirty-gopath")
	dirtyTrace := filepath.Join(external, "dirty.trace")
	dirty := exec.Command(bash5, "-c", command)
	dirty.Dir = dir
	dirty.Env = append(os.Environ(),
		"NO_COLOR=1",
		"TERM=dumb",
		"FAKE_TRACE="+dirtyTrace,
		"FAKE_GOPATH="+dirtyGopath,
		"FAKE_REVISION="+revision,
		"FAKE_DIRTY=1",
		"TMPDIR="+tmpRoot,
		"PATH="+fakeBin+":"+os.Getenv("PATH"),
	)
	if out, err := dirty.CombinedOutput(); err == nil || !bytes.Contains(out, []byte("release: compiled alpha build information is dirty")) {
		t.Fatalf("dirty provenance accepted: %v: %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dirtyGopath, "bin", "alpha")); !os.IsNotExist(err) {
		t.Fatalf("utility installed before every provenance check passed: %v", err)
	}

	badHelpGopath := filepath.Join(external, "bad-help-gopath")
	badHelpTrace := filepath.Join(external, "bad-help.trace")
	badHelp := exec.Command(bash5, "-c", command)
	badHelp.Dir = dir
	badHelp.Env = append(os.Environ(),
		"NO_COLOR=1",
		"TERM=dumb",
		"FAKE_TRACE="+badHelpTrace,
		"FAKE_GOPATH="+badHelpGopath,
		"FAKE_REVISION="+revision,
		"FAKE_BAD_HELP_TARGET=widget",
		"TMPDIR="+tmpRoot,
		"PATH="+fakeBin+":"+os.Getenv("PATH"),
	)
	if out, err := badHelp.CombinedOutput(); err == nil || !bytes.Contains(out, []byte("utility widget: heading Notes: Usage appears once; Overview and Notes belong in the README")) {
		t.Fatalf("nonconforming release help accepted: %v: %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(badHelpGopath, "bin", "alpha")); !os.IsNotExist(err) {
		t.Fatalf("utility installed before every help check passed: %v", err)
	}
}

func TestGoReleaseSignalCleansOwnedOutputs(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := t.TempDir()
	writeBuildFixture(t, filepath.Join(dir, "tooling.sh"), mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl")), 0o644)
	owned := filepath.Join(dir, "owned-release")
	staging := filepath.Join(dir, ".govna-install-widget.fixture")
	if err := os.Mkdir(owned, 0o755); err != nil {
		t.Fatal(err)
	}
	writeBuildFixture(t, filepath.Join(owned, "widget"), []byte("compiled\n"), 0o755)
	writeBuildFixture(t, staging, []byte("staged\n"), 0o600)
	command := `source ./tooling.sh
_build_owned_dir="$OWNED_RELEASE"
_build_install_temps=("$INSTALL_STAGING")
trap '_release_signal_exit 143' TERM
kill -TERM $$
exit 99
`
	cmd := exec.Command(bash5, "-c", command)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "OWNED_RELEASE="+owned, "INSTALL_STAGING="+staging)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("release signal returned success: %s", out)
	}
	if exit := cmd.ProcessState.ExitCode(); exit != 143 {
		t.Fatalf("release signal exit=%d want=143 output=%s", exit, out)
	}
	for _, path := range []string{owned, staging} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("release-owned output remains after signal: %s: %v", path, err)
		}
	}
}

func TestUtilityDeclarationValidationAndAtomicInstall(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tooling.sh"), mustRead(t, filepath.Join(root, "build.sh")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nconst programVersion = \"1.2.3\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	compiled := filepath.Join(dir, "compiled")
	if err := os.WriteFile(compiled, []byte("#!/bin/bash\nprintf 'widget v1.2.3\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(dir, "bin", "widget")
	if err := os.Mkdir(filepath.Dir(destination), 0o755); err != nil {
		t.Fatal(err)
	}
	script := "source ./tooling.sh; _color_init; [ \"$(_extract_program_version main.go)\" = 1.2.3 ]; _validate_utility_version_output ./compiled widget 1.2.3 && _install_validated_utility ./compiled ./bin/widget widget"
	if out, err := run(t, dir, "", "-c", script); err != nil {
		t.Fatalf("install failed: %v: %s", err, out)
	}
	if out, err := exec.Command(destination, "--version").CombinedOutput(); err != nil || string(out) != "widget v1.2.3\n" {
		t.Fatalf("installed output: %v: %s", err, out)
	}
	installedBeforeFailure := string(mustRead(t, destination))
	if err := os.WriteFile(compiled, []byte("#!/bin/bash\nprintf 'widget 9.9.9\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, dir, "", "-c", "source ./tooling.sh; _color_init; _validate_utility_version_output ./compiled widget 1.2.3 && _install_validated_utility ./compiled ./bin/widget widget"); err == nil || !strings.Contains(out, "--version output") {
		t.Fatalf("invalid compiled version accepted: %v: %s", err, out)
	}
	if installedAfterFailure := string(mustRead(t, destination)); installedAfterFailure != installedBeforeFailure {
		t.Fatal("failed root validation replaced the installed utility")
	}
	if err := os.WriteFile(compiled, []byte("#!/bin/bash\nprintf 'widget v1.2.3\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Run("bare version form rejected", func(t *testing.T) {
		if err := os.WriteFile(compiled, []byte("#!/bin/bash\nprintf 'widget 1.2.3\\n'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		out, err := run(t, dir, "", "-c", "source ./tooling.sh; _color_init; _validate_utility_version_output ./compiled widget 1.2.3")
		if err == nil || !strings.Contains(out, `expected exactly "widget v1.2.3" on stdout; print the v form and rebuild`) {
			t.Fatalf("bare version form accepted: %v: %s", err, out)
		}
		if err := os.WriteFile(compiled, []byte("#!/bin/bash\nprintf 'widget v1.2.3\\n'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	})
	for _, failure := range []struct {
		name    string
		command string
	}{
		{"staging copy", "cp"},
		{"staging permission", "chmod"},
		{"atomic rename", "mv"},
	} {
		t.Run(failure.name, func(t *testing.T) {
			fixture := "source ./tooling.sh; _color_init; " + failure.command + "() { return 9; }; _validate_utility_version_output ./compiled widget 1.2.3 && _install_validated_utility ./compiled ./bin/widget widget"
			if out, err := run(t, dir, "", "-c", fixture); err == nil {
				t.Fatalf("injected %s failure accepted: %s", failure.name, out)
			}
			if got := string(mustRead(t, destination)); got != installedBeforeFailure {
				t.Fatalf("%s failure replaced the installed utility", failure.name)
			}
			matches, err := filepath.Glob(filepath.Join(dir, "bin", ".govna-install-*"))
			if err != nil || len(matches) != 0 {
				t.Fatalf("%s staging files=%v err=%v", failure.name, matches, err)
			}
		})
	}
	if err := os.Remove(destination); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("compiled", destination); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, dir, "", "-c", "source ./tooling.sh; _color_init; _validate_utility_version_output ./compiled widget 1.2.3 && _install_validated_utility ./compiled ./bin/widget widget"); err == nil || !strings.Contains(out, "must be absent or a regular file") {
		t.Fatalf("unsafe destination accepted: %v: %s", err, out)
	}
}

func TestPreparationMutationFailureAndCleanup(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tooling.sh"), mustRead(t, filepath.Join(root, "build.sh")), 0o644); err != nil {
		t.Fatal(err)
	}
	versionFile := filepath.Join(dir, "main.go")
	if err := os.WriteFile(versionFile, []byte("package main\nconst programVersion = \"1.0.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	owned := filepath.Join(dir, "owned")
	if err := os.Mkdir(owned, 0o755); err != nil {
		t.Fatal(err)
	}
	script := "source ./tooling.sh; _color_init; _prep_apply_version_bump main.go programVersion 1.1.0; _build_owned_dir=owned; _cleanup_build_owned; ! _prep_apply_version_bump main.go unknown 2.0.0"
	if out, err := run(t, dir, "", "-c", script); err != nil {
		t.Fatalf("prep fixture failed: %v: %s", err, out)
	}
	content := string(mustRead(t, versionFile))
	if !strings.Contains(content, `programVersion = "1.1.0"`) || strings.Contains(content, "2.0.0") {
		t.Fatalf("version mutation=%s", content)
	}
	if _, err := os.Stat(owned); !os.IsNotExist(err) {
		t.Fatalf("owned scratch remains: %v", err)
	}
	matches, err := filepath.Glob(filepath.Join(dir, ".govna-install-*"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("install temporaries=%v err=%v", matches, err)
	}
}

type shellHelperClosure struct {
	definitions map[string]int
	references  map[string]bool
}

type shellLexState struct {
	quote            byte
	heredoc          string
	heredocQuoted    bool
	heredocStripTabs bool
}

var shellFunctionDefinitionRE = regexp.MustCompile(`^[\t ]*(_[A-Za-z][A-Za-z0-9_]*)[\t ]*\(\)[\t ]*\{`)
var shellDirectStartRE = regexp.MustCompile(`^[\t ]*((if|elif|while|until|then|do|else)[\t ]+)?(![\t ]+)?(?P<helper>_[A-Za-z][A-Za-z0-9_]*)`)
var shellDirectBoundaryRE = regexp.MustCompile(`[;|&{}(][\t ]*((if|elif|while|until|then|do|else)[\t ]+)?(![\t ]+)?(?P<helper>_[A-Za-z][A-Za-z0-9_]*)`)

func scanShellHelperClosure(script string) shellHelperClosure {
	closure := shellHelperClosure{definitions: map[string]int{}, references: map[string]bool{}}
	state := shellLexState{}
	for line := range strings.SplitSeq(script, "\n") {
		if state.heredoc != "" {
			candidate := line
			if state.heredocStripTabs {
				candidate = strings.TrimLeft(candidate, "\t")
			}
			if candidate == state.heredoc {
				state.heredoc = ""
				state.heredocQuoted = false
				state.heredocStripTabs = false
				continue
			}
			if !state.heredocQuoted {
				scanHeredocSubstitutions(line, closure.references)
			}
			continue
		}

		code := maskShellLine(line, &state.quote, closure.references)
		if match := shellFunctionDefinitionRE.FindStringSubmatch(code); match != nil {
			closure.definitions[match[1]]++
		}
		addDirectShellHelpers(code, closure.references)
		if delimiter, quoted, stripTabs, ok := shellHeredocStart(line, code); ok {
			state.heredoc = delimiter
			state.heredocQuoted = quoted
			state.heredocStripTabs = stripTabs
		}
	}
	return closure
}

func (closure shellHelperClosure) validate() error {
	issues := []string{}
	definitionNames := make([]string, 0, len(closure.definitions))
	for name := range closure.definitions {
		definitionNames = append(definitionNames, name)
	}
	sort.Strings(definitionNames)
	for _, name := range definitionNames {
		if closure.definitions[name] > 1 {
			issues = append(issues, fmt.Sprintf("duplicate helper %s has %d definitions", name, closure.definitions[name]))
		}
	}
	for _, name := range closure.referenceNames() {
		if closure.definitions[name] == 0 {
			issues = append(issues, "undefined helper "+name)
		}
	}
	if len(issues) != 0 {
		return fmt.Errorf("shell helper closure: %s", strings.Join(issues, "; "))
	}
	return nil
}

func (closure shellHelperClosure) referenceNames() []string {
	names := make([]string, 0, len(closure.references))
	for name := range closure.references {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func maskShellLine(line string, quote *byte, references map[string]bool) string {
	masked := []byte(strings.Repeat(" ", len(line)))
	for index := 0; index < len(line); index++ {
		char := line[index]
		if *quote != 0 {
			if *quote == '"' && char == '$' && index+1 < len(line) && line[index+1] == '(' {
				end := shellMatchingParen(line, index+1)
				if end == len(line) {
					continue
				}
				if index+2 >= len(line) || line[index+2] != '(' {
					scanShellFragment(line[index+2:end], references)
				}
				index = end
				continue
			}
			if char == '\\' && *quote != '\'' && index+1 < len(line) {
				index++
				continue
			}
			if char == *quote {
				*quote = 0
			}
			continue
		}

		if char == '#' && shellCommentStart(line, index) {
			break
		}
		if char == '\'' || char == '"' || char == '`' {
			*quote = char
			continue
		}
		if char == '\\' && index+1 < len(line) {
			index++
			continue
		}
		if char == '$' && index+1 < len(line) && line[index+1] == '(' {
			end := shellMatchingParen(line, index+1)
			if end == len(line) {
				masked[index] = char
				masked[index+1] = line[index+1]
				index++
				continue
			}
			if index+2 >= len(line) || line[index+2] != '(' {
				scanShellFragment(line[index+2:end], references)
			}
			index = end
			continue
		}
		if (char == '<' || char == '>') && index+1 < len(line) && line[index+1] == '(' {
			end := shellMatchingParen(line, index+1)
			if end == len(line) {
				masked[index] = char
				masked[index+1] = line[index+1]
				index++
				continue
			}
			scanShellFragment(line[index+2:end], references)
			index = end
			continue
		}
		if char == '$' && index+1 < len(line) && line[index+1] == '{' {
			if end := shellMatchingBrace(line, index+1); end < len(line) {
				index = end
				continue
			}
		}
		masked[index] = char
	}
	return string(masked)
}

func scanShellFragment(fragment string, references map[string]bool) {
	quote := byte(0)
	code := maskShellLine(fragment, &quote, references)
	addDirectShellHelpers(code, references)
}

func scanHeredocSubstitutions(line string, references map[string]bool) {
	for index := 0; index+1 < len(line); index++ {
		if line[index] == '\\' {
			index++
			continue
		}
		if line[index] != '$' || line[index+1] != '(' {
			continue
		}
		end := shellMatchingParen(line, index+1)
		if index+2 >= len(line) || line[index+2] != '(' {
			scanShellFragment(line[index+2:end], references)
		}
		index = end
	}
}

func shellMatchingParen(line string, open int) int {
	depth := 0
	quote := byte(0)
	for index := open; index < len(line); index++ {
		char := line[index]
		if quote != 0 {
			if char == '\\' && quote != '\'' && index+1 < len(line) {
				index++
				continue
			}
			if char == quote {
				quote = 0
			}
			continue
		}
		if char == '\'' || char == '"' || char == '`' {
			quote = char
			continue
		}
		if char == '\\' && index+1 < len(line) {
			index++
			continue
		}
		switch char {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return index
			}
		}
	}
	return len(line)
}

func shellMatchingBrace(line string, open int) int {
	depth := 0
	for index := open; index < len(line); index++ {
		if line[index] == '\\' && index+1 < len(line) {
			index++
			continue
		}
		switch line[index] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return index
			}
		}
	}
	return len(line)
}

func shellCommentStart(line string, index int) bool {
	if index == 0 {
		return true
	}
	return strings.ContainsRune(" \t;|&(){}", rune(line[index-1]))
}

func addDirectShellHelpers(code string, references map[string]bool) {
	for _, expression := range []*regexp.Regexp{shellDirectStartRE, shellDirectBoundaryRE} {
		helperGroup := expression.SubexpIndex("helper")
		for _, match := range expression.FindAllStringSubmatchIndex(code, -1) {
			start := match[helperGroup*2]
			end := match[helperGroup*2+1]
			if start < 0 || end < 0 {
				continue
			}
			if end < len(code) && strings.ContainsRune("=([+-", rune(code[end])) {
				continue
			}
			references[code[start:end]] = true
		}
	}
}

func shellHeredocStart(line, code string) (string, bool, bool, bool) {
	for index := 0; index+1 < len(code); index++ {
		if code[index] != '<' || code[index+1] != '<' || index+2 < len(code) && code[index+2] == '<' {
			continue
		}
		cursor := index + 2
		stripTabs := false
		if cursor < len(line) && line[cursor] == '-' {
			stripTabs = true
			cursor++
		}
		for cursor < len(line) && (line[cursor] == ' ' || line[cursor] == '\t') {
			cursor++
		}
		if cursor >= len(line) {
			return "", false, false, false
		}
		quoted := false
		quote := byte(0)
		if line[cursor] == '\'' || line[cursor] == '"' {
			quoted = true
			quote = line[cursor]
			cursor++
		} else if line[cursor] == '\\' {
			quoted = true
			cursor++
		}
		start := cursor
		for cursor < len(line) {
			if quote != 0 {
				if line[cursor] == quote {
					break
				}
			} else if strings.ContainsRune(" \t;|&<>", rune(line[cursor])) {
				break
			}
			cursor++
		}
		if cursor > start {
			return line[start:cursor], quoted, stripTabs, true
		}
	}
	return "", false, false, false
}

// environWithout returns the current environment minus the named variables so a
// fixture can set them explicitly.
func environWithout(names ...string) []string {
	skip := map[string]bool{}
	for _, name := range names {
		skip[name] = true
	}
	environ := []string{}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if !skip[key] {
			environ = append(environ, entry)
		}
	}
	return environ
}

func writeBuildFixture(t *testing.T, path string, content []byte, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, mode); err != nil {
		t.Fatal(err)
	}
}

// mustRead returns the file at path. For a build script template it returns
// the rendered script instead, because a template holds a placeholder where
// the render inserts the Markdown identifier scan.
func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	if filepath.Base(path) == "build.sh.tmpl" {
		return renderedBuildScript(t, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// renderedBuildScript renders the profile that owns the template at path and
// returns its build.sh.
func renderedBuildScript(t *testing.T, path string) []byte {
	t.Helper()
	slash := filepath.ToSlash(path)
	config := canon.Config{Flavor: canon.Doc, RepoName: "handbook"}
	if !strings.Contains(slash, "/overlays/doc/") {
		stack := filepath.Base(filepath.Dir(slash))
		config = canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: stack, ModulePath: "example.com/widget"}
	}
	files, err := canon.Render(config)
	if err != nil {
		t.Fatalf("render %s: %v", path, err)
	}
	for _, file := range files {
		if file.Path == "build.sh" {
			return file.Content
		}
	}
	t.Fatalf("render for %s omits build.sh", path)
	return nil
}

func gitFixture(t *testing.T, dir string, args ...string) {
	t.Helper()
	// Keep fixture setup from leaving background writes in object-store snapshots.
	cmd := exec.Command("git", append([]string{"-c", "maintenance.auto=false", "-c", "gc.auto=0", "-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func helpProbeQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", "'\\''") + "'"
}

func TestRenderedGoHelpProbeRejectsEachDefect(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	tooling := mustRead(t, filepath.Join(root, "build.sh"))
	conforming := "widget v1.2.3\nShape widgets\nexample.com/widget\n\nUsage\n  widget [options]\n\nOptions\n  -v, --version   print executable version\n  -h, -?, --help  show this help\n"
	helpStub := func(help string) string {
		return "#!/bin/bash\ncase \"${1:-}\" in -h | '-?' | --help) printf '%s' " + helpProbeQuote(help) + "; exit 0 ;; esac\nexit 2\n"
	}
	cases := []struct {
		name, module, help, readme, stub, want string
	}{
		{name: "conforming", help: conforming},
		{name: "conforming with matching README", help: conforming, readme: "# widget\n\nIntro.\n\n### Usage\n\n```text\n" + conforming + "```\n"},
		{name: "URL sub-path", help: strings.Replace(conforming, "example.com/widget\n", "example.com/widget/tree/main/cmd/widget\n", 1)},
		{name: "module major-version suffix", module: "example.com/widget/v2", help: conforming},
		{name: "Commands and Examples in order", help: strings.Replace(conforming, "Options\n", "Commands\n  run  run it\n\nOptions\n", 1) + "\nExamples\n  widget run\n"},
		{name: "non-zero exit", stub: "#!/bin/bash\nexit 3\n", want: "utility widget: -h exited 3 or wrote to stderr"},
		{name: "stderr output", stub: "#!/bin/bash\nprintf 'noise\\n' >&2\nprintf '%s' " + helpProbeQuote(conforming) + "\n", want: "-h exited 0 or wrote to stderr"},
		{name: "differing output", stub: "#!/bin/bash\ncase \"${1:-}\" in '-?') printf '%s' " + helpProbeQuote(conforming+"extra\n") + "; exit 0 ;; *) printf '%s' " + helpProbeQuote(conforming) + "; exit 0 ;; esac\n", want: "-h, -?, and --help print different help"},
		{name: "escape sequence", help: strings.Replace(conforming, "widget v1.2.3", "\x1b[1;38;5;231mwidget\x1b[0m v1.2.3", 1), want: "help carries an escape sequence without a terminal"},
		{name: "wrong line 1", help: strings.Replace(conforming, "widget v1.2.3", "widget 1.2.3", 1), want: "help line 1 must be exactly 'widget v1.2.3'"},
		{name: "description with period", help: strings.Replace(conforming, "Shape widgets\n", "Shape widgets.\n", 1), want: "help line 2 must be a one-line description with no trailing period"},
		{name: "URL outside module", help: strings.Replace(conforming, "example.com/widget\n", "example.com/other\n", 1), want: "help line 3 must be the utility's URL without a scheme: example.com/widget or example.com/widget/<path>"},
		{name: "URL with scheme", help: strings.Replace(conforming, "example.com/widget\n", "https://example.com/widget\n", 1), want: "help line 3 must be the utility's URL without a scheme"},
		{name: "URL sub-path with trailing text", help: strings.Replace(conforming, "example.com/widget\n", "example.com/widget/docs and more\n", 1), want: "help line 3 must carry the URL alone with no scheme"},
		{name: "missing blank line 4", help: strings.Replace(conforming, "\n\nUsage", "\nUsage", 1), want: "help line 4 must be blank and line 5 must be Usage"},
		{name: "missing Usage", help: strings.Replace(conforming, "Usage\n", "Synopsis\n", 1), want: "help line 4 must be blank and line 5 must be Usage"},
		{name: "Notes heading", help: conforming + "\nNotes\n  keep\n", want: "heading Notes: Usage appears once; Overview and Notes belong in the README"},
		{name: "text outside a section", help: conforming + "\nSee also the manual\n", want: "help text outside a section: See also the manual"},
		{name: "second utility-specific section", help: conforming + "\nCheatsheet\n  a\n\nTips\n  b\n", want: "second utility-specific section Tips; at most one is allowed"},
		{name: "Examples not last", help: conforming + "\nExamples\n  widget\n\nCheatsheet\n  a\n", want: "section Cheatsheet is out of order"},
		{name: "missing Options", help: "widget v1.2.3\nShape widgets\nexample.com/widget\n\nUsage\n  widget [options]\n", want: "help has no Options section"},
		{name: "missing go.mod module line", module: "-", help: conforming, want: "help probe needs the module line in go.mod"},
		{name: "README block differs", help: conforming, readme: "# widget\n\n### Usage\n\n```text\nwidget v1.2.3\n```\n", want: "cmd/widget/README.md '### Usage' text block differs from the help"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			tmpRoot := filepath.Join(dir, "tmp")
			if err := os.MkdirAll(tmpRoot, 0o755); err != nil {
				t.Fatal(err)
			}
			writeBuildFixture(t, filepath.Join(dir, "tooling.sh"), tooling, 0o644)
			module := tc.module
			if module == "" {
				module = "example.com/widget"
			}
			if module != "-" {
				writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte("module "+module+"\n\ngo 1.27.0\n"), 0o644)
			}
			if tc.readme != "" {
				writeBuildFixture(t, filepath.Join(dir, "cmd/widget/README.md"), []byte(tc.readme), 0o644)
			}
			stub := tc.stub
			if stub == "" {
				stub = helpStub(tc.help)
			}
			writeBuildFixture(t, filepath.Join(dir, "compiled"), []byte(stub), 0o755)
			cmd := exec.Command(bash5, "-c", "source ./tooling.sh; _color_init; _validate_utility_help_output ./compiled widget 1.2.3")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "NO_COLOR=1", "TERM=dumb", "TMPDIR="+tmpRoot)
			out, err := cmd.CombinedOutput()
			if tc.want == "" {
				if err != nil {
					t.Fatalf("conforming help rejected: %v: %s", err, out)
				}
			} else if err == nil || !strings.Contains(string(out), tc.want) {
				t.Fatalf("expected rejection %q: err=%v output=%s", tc.want, err, out)
			}
			if matches, globErr := filepath.Glob(filepath.Join(tmpRoot, "govna-help.*")); globErr != nil || len(matches) != 0 {
				t.Fatalf("help probe workspace remains: %v err=%v", matches, globErr)
			}
		})
	}
}

const goPrepUsageHelp = "widget vVERSION\nShape widgets\nexample.com/widget\n\nUsage\n  widget [options]\n\nOptions\n  -v, --version   print executable version\n  -h, -?, --help  show this help\n"

// goPrepReadme returns a utility README whose first "### Usage" text fence
// carries the help output at the given version, followed by unrelated prose
// that also mentions the old version.
func goPrepReadme(version string) string {
	return "# widget\n\nIntro.\n\n### Usage\n\n```text\n" + strings.ReplaceAll(goPrepUsageHelp, "VERSION", version) + "```\n\nMore prose that mentions widget v1.0.0 and stays untouched.\n"
}

func TestGoPrepRewritesReadmeUsageVersion(t *testing.T) {
	t.Parallel()
	dir := writeGoPrepBookkeepingFixture(t)
	writeBuildFixture(t, filepath.Join(dir, "cmd/widget/README.md"), []byte(goPrepReadme("1.0.0")), 0o644)
	stub := "#!/bin/bash\ncase \"${1:-}\" in -h | '-?' | --help) printf '%s' " + helpProbeQuote(strings.ReplaceAll(goPrepUsageHelp, "VERSION", "1.2.3")) + "; exit 0 ;; esac\nexit 2\n"
	writeBuildFixture(t, filepath.Join(dir, "compiled"), []byte(stub), 0o755)
	gitFixture(t, dir, "add", ".")
	gitFixture(t, dir, "commit", "-qm", "readme")
	probe := func() (string, error) {
		cmd := exec.Command(bash5, "-c", "source ./build.sh; _color_init; _validate_utility_help_output ./compiled widget 1.2.3")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "NO_COLOR=1", "TERM=dumb")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := probe(); err == nil || !strings.Contains(out, "'### Usage' text block differs from the help") {
		t.Fatalf("help probe accepted the stale README before prep: %v: %s", err, out)
	}
	dry, err := run(t, dir, "", "./build.sh", "prep", "--dry-run", "v1.2.3", "AC29 readme")
	if err != nil {
		t.Fatalf("dry run: %v: %s", err, dry)
	}
	if !strings.Contains(dry, "cmd/widget/README.md → 1.2.3 (readmeUsage)") {
		t.Fatalf("dry run omits the README usage rewrite: %s", dry)
	}
	if got := string(mustRead(t, filepath.Join(dir, "cmd/widget/README.md"))); got != goPrepReadme("1.0.0") {
		t.Fatalf("dry run changed the README: %q", got)
	}
	out, err := run(t, dir, "", "./build.sh", "prep", "v1.2.3", "AC29 readme")
	if err != nil {
		t.Fatalf("prep: %v: %s", err, out)
	}
	if !strings.Contains(out, "prep: verified README usage line in cmd/widget/README.md") {
		t.Fatalf("prep omits the README verification line: %s", out)
	}
	if got := string(mustRead(t, filepath.Join(dir, "cmd/widget/README.md"))); got != goPrepReadme("1.2.3") {
		t.Fatalf("prepared README=%q", got)
	}
	if got := string(mustRead(t, filepath.Join(dir, "cmd/widget/main.go"))); !strings.Contains(got, `programVersion = "1.2.3"`) {
		t.Fatalf("prepared version=%s", got)
	}
	if out, err := probe(); err != nil {
		t.Fatalf("help probe failed after prep: %v: %s", err, out)
	}
}

func TestGoReleaseValidatesPreparedReadmeUsage(t *testing.T) {
	t.Parallel()
	dir := writeGoPrepBookkeepingFixture(t)
	writeBuildFixture(t, filepath.Join(dir, "cmd/widget/README.md"), []byte(goPrepReadme("1.0.0")), 0o644)
	gitFixture(t, dir, "add", ".")
	gitFixture(t, dir, "commit", "-qm", "readme")
	if out, err := run(t, dir, "", "./build.sh", "prep", "v1.2.3", "AC29 readme"); err != nil {
		t.Fatalf("prep: %v: %s", err, out)
	}
	// The release path re-validates every prepared version target, including the
	// README usage line prep rewrote, so it must read that line as the new version.
	out, err := run(t, dir, "", "-c", "source ./build.sh; _color_init; _release_validate_prepared v1.2.3 'AC29 readme'")
	if err != nil {
		t.Fatalf("release validation rejected the prepared tree: %v: %s", err, out)
	}
	if strings.Contains(out, "prepared readmeUsage") {
		t.Fatalf("release validation reported the README usage target: %s", out)
	}
}

func TestGoPrepRejectsReadmeWithoutMatchingUsageLine(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, readme, found string }{
		{name: "no usage heading", readme: "# widget\n\nIntro.\n\n```text\nwidget v1.0.0\n```\n"},
		{name: "no text fence", readme: "# widget\n\n### Usage\n\nRun widget v1.0.0.\n"},
		{name: "foreign version", readme: "# widget\n\n### Usage\n\n```text\nwidget v9.9.9\n```\n", found: "widget v9.9.9"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeGoPrepBookkeepingFixture(t)
			writeBuildFixture(t, filepath.Join(dir, "cmd/widget/README.md"), []byte(tc.readme), 0o644)
			gitFixture(t, dir, "add", ".")
			gitFixture(t, dir, "commit", "-qm", "readme")
			want := `prep: cmd/widget/README.md '### Usage' text block must open with "widget v1.0.0" (found "` + tc.found + `"); paste the plain help output there and retry`
			for _, args := range [][]string{
				{"./build.sh", "prep", "--dry-run", "v1.2.3", "AC29 readme"},
				{"./build.sh", "prep", "v1.2.3", "AC29 readme"},
			} {
				out, err := run(t, dir, "", args...)
				if err == nil || !strings.Contains(out, want) {
					t.Fatalf("%v accepted an unmatchable README: %v: %s", args[1:], err, out)
				}
			}
			if got := string(mustRead(t, filepath.Join(dir, "cmd/widget/README.md"))); got != tc.readme {
				t.Fatalf("rejected prep changed README=%q", got)
			}
			if got := string(mustRead(t, filepath.Join(dir, "cmd/widget/main.go"))); !strings.Contains(got, `programVersion = "1.0.0"`) {
				t.Fatalf("rejected prep bumped the version: %s", got)
			}
			if _, err := os.Stat(filepath.Join(dir, "govna/ac29-fixture.md")); err != nil {
				t.Fatalf("rejected prep removed the AC file: %v", err)
			}
		})
	}
	t.Run("already bumped", func(t *testing.T) {
		readme := "# widget\n\n### Usage\n\n```text\nwidget v1.2.3\n```\n"
		dir := writeGoPrepBookkeepingFixture(t)
		writeBuildFixture(t, filepath.Join(dir, "cmd/widget/README.md"), []byte(readme), 0o644)
		gitFixture(t, dir, "add", ".")
		gitFixture(t, dir, "commit", "-qm", "readme")
		dry, err := run(t, dir, "", "./build.sh", "prep", "--dry-run", "v1.2.3", "AC29 readme")
		if err != nil {
			t.Fatalf("dry run: %v: %s", err, dry)
		}
		if strings.Contains(dry, "README.md") {
			t.Fatalf("dry run lists a README already at the new version: %s", dry)
		}
		if out, err := run(t, dir, "", "./build.sh", "prep", "v1.2.3", "AC29 readme"); err != nil {
			t.Fatalf("prep: %v: %s", err, out)
		}
		if got := string(mustRead(t, filepath.Join(dir, "cmd/widget/README.md"))); got != readme {
			t.Fatalf("prep changed README=%q", got)
		}
	})
}

func TestRustCompiledUtilityRequiresVersionVForm(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := t.TempDir()
	writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/rust/build.sh.tmpl")), 0o755)
	release := filepath.Join(dir, "target", "release")
	if err := os.MkdirAll(release, 0o755); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(release, "widget")
	probe := "source ./build.sh; _color_init; _cargo_target=./target; _validate_compiled_utility widget 1.2.3"
	if err := os.WriteFile(binary, []byte("#!/bin/bash\nprintf 'widget 1.2.3\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, dir, "", "-c", probe); err == nil || !strings.Contains(out, "expected exactly widget v1.2.3 plus one newline on stdout; print the v form and rebuild") {
		t.Fatalf("bare version form accepted by the Rust check: %v: %s", err, out)
	}
	if err := os.WriteFile(binary, []byte("#!/bin/bash\nprintf 'widget v1.2.3\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, dir, "", "-c", probe); err != nil || !strings.Contains(out, "--version = 1.2.3") {
		t.Fatalf("v form rejected by the Rust check: %v: %s", err, out)
	}
}

// nonGoReleaseProfiles lists every rendered release path that lacked the Go
// prepared-state guard before AC46.
var nonGoReleaseProfiles = []struct {
	name   string
	config canon.Config
}{
	{name: "DOC", config: canon.Config{Flavor: canon.Doc, RepoName: "handbook"}},
	{name: "Rust", config: canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: "Rust", Utilities: true}},
	{name: "Swift", config: canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: "Swift", Utilities: true}},
}

// prepareProfileReleaseFixture renders one profile's build.sh into a Git
// repository whose CHANGELOG.md carries the prepared row for version and
// message, with a Cargo.toml root package at cargoVersion for Rust.
func prepareProfileReleaseFixture(t *testing.T, config canon.Config, dir, version, message, cargoVersion string) {
	t.Helper()
	files, err := canon.Render(config)
	if err != nil {
		t.Fatal(err)
	}
	var script []byte
	for _, file := range files {
		if file.Path == "build.sh" {
			script = file.Content
		}
	}
	if len(script) == 0 {
		t.Fatal("render omits build.sh")
	}
	writeBuildFixture(t, filepath.Join(dir, "build.sh"), script, 0o755)
	changelog := fmt.Sprintf("# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n| %s | %s |\n", version, message)
	writeBuildFixture(t, filepath.Join(dir, "CHANGELOG.md"), []byte(changelog), 0o644)
	if config.Stack == "Rust" {
		cargo := fmt.Sprintf("[package]\nname = \"widget\"\nversion = \"%s\"\nedition = \"2021\"\n", cargoVersion)
		writeBuildFixture(t, filepath.Join(dir, "Cargo.toml"), []byte(cargo), 0o644)
	}
	gitFixture(t, dir, "init", "-q")
	gitFixture(t, dir, "config", "user.name", "Fixture")
	gitFixture(t, dir, "config", "user.email", "fixture@example.com")
	gitFixture(t, dir, "add", ".")
	gitFixture(t, dir, "commit", "-qm", "baseline")
	// A prepared release leaves its changes uncommitted for release to commit.
	writeBuildFixture(t, filepath.Join(dir, "notes.txt"), []byte("pending release change\n"), 0o644)
}

func gitState(t *testing.T, dir string) string {
	t.Helper()
	status := gitFixtureOutput(t, dir, "status", "--porcelain")
	head := gitFixtureOutput(t, dir, "rev-parse", "HEAD")
	tags := gitFixtureOutput(t, dir, "tag", "--list")
	return string(status) + string(head) + string(tags)
}

func assertRefusedBeforePrompt(t *testing.T, dir, out string, err error, wants ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("release was not refused: %s", out)
	}
	if strings.Contains(out, "Proceed") {
		t.Fatalf("release reached the approval prompt: %s", out)
	}
	for _, want := range wants {
		if !strings.Contains(out, want) {
			t.Fatalf("refusal omits %q: %s", want, out)
		}
	}
}

func TestNonGoReleaseRefusesUnpreparedTagAndMessage(t *testing.T) {
	t.Parallel()
	for _, profile := range nonGoReleaseProfiles {
		t.Run(profile.name, func(t *testing.T) {
			dir := t.TempDir()
			prepareProfileReleaseFixture(t, profile.config, dir, "1.0.0", "AC29 release", "1.0.0")
			before := gitState(t, dir)
			resolved, err := filepath.EvalSymlinks(dir)
			if err != nil {
				t.Fatal(err)
			}
			out, err := run(t, dir, "", "./build.sh", "v2.0.0", "AC106 other")
			assertRefusedBeforePrompt(t, dir, out, err,
				"CHANGELOG.md must contain the exact row | 2.0.0 | AC106 other | immediately after Unreleased",
				" in "+resolved,
				`run ./build.sh prep v2.0.0 "AC106 other" in the intended repository`)
			if gitState(t, dir) != before {
				t.Fatal("refusal changed Git state")
			}
		})
	}
}

func TestNonGoReleaseRefusesExistingTag(t *testing.T) {
	t.Parallel()
	for _, profile := range nonGoReleaseProfiles {
		t.Run(profile.name, func(t *testing.T) {
			dir := t.TempDir()
			prepareProfileReleaseFixture(t, profile.config, dir, "1.0.0", "AC29 release", "1.0.0")
			gitFixture(t, dir, "tag", "v1.0.0")
			before := gitState(t, dir)
			out, err := run(t, dir, "", "./build.sh", "v1.0.0", "AC29 release")
			assertRefusedBeforePrompt(t, dir, out, err, "tag v1.0.0 already exists")
			if gitState(t, dir) != before {
				t.Fatal("refusal changed Git state")
			}
		})
	}
}

func TestNonGoReleaseValidatesTagAndMessageLikeGo(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("x", 81)
	cases := []struct {
		name, tag, message, want string
	}{
		{name: "leading zero tag", tag: "v01.0.0", message: "AC29 release", want: "strict stable SemVer"},
		{name: "81-byte message", tag: "v1.0.0", message: long, want: "80 bytes"},
		{name: "pipe in message", tag: "v1.0.0", message: "AC29 | release", want: "cannot contain |"},
		{name: "empty message", tag: "v1.0.0", message: "", want: "non-empty"},
	}
	for _, profile := range nonGoReleaseProfiles {
		for _, tc := range cases {
			t.Run(profile.name+"/"+tc.name, func(t *testing.T) {
				dir := t.TempDir()
				prepareProfileReleaseFixture(t, profile.config, dir, "1.0.0", "AC29 release", "1.0.0")
				before := gitState(t, dir)
				out, err := run(t, dir, "", "./build.sh", tc.tag, tc.message)
				assertRefusedBeforePrompt(t, dir, out, err, tc.want)
				if gitState(t, dir) != before {
					t.Fatal("refusal changed Git state")
				}
			})
		}
	}
}

func TestRustReleaseRequiresPreparedRootVersion(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	prepareProfileReleaseFixture(t, canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: "Rust", Utilities: true}, dir, "1.0.0", "AC29 release", "0.9.0")
	before := gitState(t, dir)
	out, err := run(t, dir, "", "./build.sh", "v1.0.0", "AC29 release")
	assertRefusedBeforePrompt(t, dir, out, err, "prepared Cargo.toml [package].version is 0.9.0; require 1.0.0")
	if gitState(t, dir) != before {
		t.Fatal("refusal changed Git state")
	}
}

func TestNonGoReleaseReachesPromptWhenPrepared(t *testing.T) {
	t.Parallel()
	for _, profile := range nonGoReleaseProfiles {
		t.Run(profile.name, func(t *testing.T) {
			dir := t.TempDir()
			prepareProfileReleaseFixture(t, profile.config, dir, "1.0.0", "AC29 release", "1.0.0")
			before := gitState(t, dir)
			out, err := run(t, dir, "n\n", "./build.sh", "v1.0.0", "AC29 release")
			if err == nil || !strings.Contains(out, "release aborted") || !strings.Contains(out, "Proceed") {
				t.Fatalf("prepared release did not reach the prompt and cancel: %v: %s", err, out)
			}
			if gitState(t, dir) != before {
				t.Fatal("cancellation changed Git state")
			}
		})
	}
}

func TestRenderedDocReleaseVersionHelpers(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := t.TempDir()
	writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/doc/files/build.sh.tmpl")), 0o755)
	for _, version := range []string{"26.10.10a", "26.01.01z", "99.12.31a"} {
		if out, err := run(t, dir, "", "-c", `source ./build.sh; _is_dated_version "$1"`, "fixture", version); err != nil {
			t.Errorf("valid dated version %q rejected: %v: %s", version, err, out)
		}
	}
	for _, version := range []string{"26.10.10", "26.10.10A", "2026.10.10a", "26.1.10a", "26.13.10a", "26.10.32a", "26.10.10ab", "0.110.0", "v26.10.10a", ""} {
		if _, err := run(t, dir, "", "-c", `source ./build.sh; _is_dated_version "$1"`, "fixture", version); err == nil {
			t.Errorf("invalid dated version %q accepted", version)
		}
	}
	for _, version := range []string{"0.110.0", "26.10.10a"} {
		if out, err := run(t, dir, "", "-c", `source ./build.sh; _is_release_version "$1"`, "fixture", version); err != nil {
			t.Errorf("valid release version %q rejected: %v: %s", version, err, out)
		}
	}
	for _, version := range []string{"26.10.10A", "01.0.0"} {
		if _, err := run(t, dir, "", "-c", `source ./build.sh; _is_release_version "$1"`, "fixture", version); err == nil {
			t.Errorf("invalid release version %q accepted", version)
		}
	}
}

// writeDocPrepFixture renders the DOC build script beside an empty CHANGELOG in
// a committed Git work tree with no tags.
func writeDocPrepFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files, err := canon.Render(canon.Config{Flavor: canon.Doc, RepoName: "handbook"})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file.Path == "build.sh" {
			writeBuildFixture(t, filepath.Join(dir, "build.sh"), file.Content, 0o755)
		}
	}
	writeBuildFixture(t, filepath.Join(dir, "CHANGELOG.md"), []byte("# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n"), 0o644)
	gitFixture(t, dir, "init", "-q")
	gitFixture(t, dir, "config", "user.name", "Fixture")
	gitFixture(t, dir, "config", "user.email", "fixture@example.com")
	gitFixture(t, dir, "add", ".")
	gitFixture(t, dir, "commit", "-qm", "baseline")
	return dir
}

func TestDocPrepAcceptsDatedVersion(t *testing.T) {
	t.Parallel()
	dir := writeDocPrepFixture(t)
	const message = "dated versions"
	out, err := run(t, dir, "", "./build.sh", "prep", "-h")
	if err != nil || !strings.Contains(out, "Version: vMAJOR.MINOR.PATCH or dated vYY.MM.DDa (a to z orders one day).") {
		t.Fatalf("prep usage omits the version line: %v: %s", err, out)
	}
	out, err = run(t, dir, "", "./build.sh", "prep", "-n", "v26.10.10A", message)
	if err == nil || !strings.Contains(out, "prep: version must match vMAJOR.MINOR.PATCH or dated vYY.MM.DDa: \"v26.10.10A\"") {
		t.Fatalf("prep accepted a dated version with an uppercase letter: %v: %s", err, out)
	}
	before := gitState(t, dir)
	out, err = run(t, dir, "", "./build.sh", "prep", "-n", "v26.10.10a", message)
	if err != nil || !strings.Contains(out, "CHANGELOG.md: | 26.10.10a | "+message+" |") {
		t.Fatalf("dry run omits the dated CHANGELOG row: %v: %s", err, out)
	}
	if gitState(t, dir) != before {
		t.Fatal("dry run changed Git state")
	}
	out, err = run(t, dir, "", "./build.sh", "prep", "v26.10.10a", message)
	if err != nil {
		t.Fatalf("dated prep failed: %v: %s", err, out)
	}
	if changelog := string(mustRead(t, filepath.Join(dir, "CHANGELOG.md"))); !strings.Contains(changelog, "| Unreleased | |\n| 26.10.10a | "+message+" |\n") {
		t.Fatalf("dated prep did not insert the row after Unreleased: %s", changelog)
	}
	before = gitState(t, dir)
	out, err = run(t, dir, "n\n", "./build.sh", "v26.10.10a", message)
	if err == nil || !strings.Contains(out, "Proceed") || !strings.Contains(out, "release aborted") {
		t.Fatalf("prepared dated release did not reach the prompt and cancel: %v: %s", err, out)
	}
	if gitState(t, dir) != before {
		t.Fatal("cancellation changed Git state")
	}
}

func TestDocReleaseAcceptsDatedTag(t *testing.T) {
	t.Parallel()
	docConfig := canon.Config{Flavor: canon.Doc, RepoName: "handbook"}
	t.Run("prepared dated tag reaches the prompt", func(t *testing.T) {
		dir := t.TempDir()
		prepareProfileReleaseFixture(t, docConfig, dir, "26.10.10a", "dated release", "")
		before := gitState(t, dir)
		out, err := run(t, dir, "n\n", "./build.sh", "v26.10.10a", "dated release")
		if err == nil || !strings.Contains(out, "release aborted") || !strings.Contains(out, "Proceed") {
			t.Fatalf("prepared dated release did not reach the prompt and cancel: %v: %s", err, out)
		}
		if gitState(t, dir) != before {
			t.Fatal("cancellation changed Git state")
		}
	})
	const want = "strict stable SemVer vMAJOR.MINOR.PATCH or dated vYY.MM.DDa"
	for _, tc := range []struct{ name, tag string }{
		{"uppercase letter", "v26.10.10A"},
		{"bad month", "v26.13.10a"},
		{"leading zero semver", "v01.0.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			prepareProfileReleaseFixture(t, docConfig, dir, "26.10.10a", "dated release", "")
			before := gitState(t, dir)
			out, err := run(t, dir, "", "./build.sh", tc.tag, "dated release")
			assertRefusedBeforePrompt(t, dir, out, err, want)
			if gitState(t, dir) != before {
				t.Fatal("refusal changed Git state")
			}
		})
	}
}

func TestCodeReleasePathsRefuseDatedTag(t *testing.T) {
	t.Parallel()
	t.Run("Swift release", func(t *testing.T) {
		dir := t.TempDir()
		prepareProfileReleaseFixture(t, canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: "Swift", Utilities: true}, dir, "26.10.10a", "dated release", "")
		before := gitState(t, dir)
		out, err := run(t, dir, "", "./build.sh", "v26.10.10a", "dated release")
		assertRefusedBeforePrompt(t, dir, out, err, "version must match vMAJOR.MINOR.PATCH")
		if gitState(t, dir) != before {
			t.Fatal("refusal changed Git state")
		}
	})
	t.Run("Go prep", func(t *testing.T) {
		dir := writeGoPrepBookkeepingFixture(t)
		out, err := run(t, dir, "", "./build.sh", "prep", "--dry-run", "v26.10.10a", "dated release")
		if err == nil || !strings.Contains(out, "prep: version must match strict vMAJOR.MINOR.PATCH") {
			t.Fatalf("Go prep accepted a dated version: %v: %s", err, out)
		}
	})
}

func TestRenderedGoPinsToolchainFromGoMod(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	script := mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl"))
	for _, tc := range []struct {
		name, gomod, preset, want string
	}{
		{"toolchain directive wins", "module example.com/widget\n\ngo 1.27.0\ntoolchain go1.27.1\n", "", "go1.27.1"},
		{"two-part go directive gains .0", "module example.com/widget\n\ngo 1.27\n", "", "go1.27.0"},
		{"prerelease go directive passes through", "module example.com/widget\n\ngo 1.28rc1\n", "", "go1.28rc1"},
		{"pin replaces a preset value", "module example.com/widget\n\ngo 1.27.0\n", "local", "go1.27.0"},
		{"no go directive leaves the preset", "module example.com/widget\n", "local", "local"},
		{"missing go.mod leaves the preset", "", "local", "local"},
		{"non-version toolchain directive leaves the preset", "module example.com/widget\n\ngo 1.27.0\ntoolchain default\n", "local", "local"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeBuildFixture(t, filepath.Join(dir, "build.sh"), script, 0o755)
			if tc.gomod != "" {
				writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte(tc.gomod), 0o644)
			}
			command := "unset GOTOOLCHAIN\n"
			if tc.preset != "" {
				command = "export GOTOOLCHAIN=" + tc.preset + "\n"
			}
			command += "source ./build.sh\n_pin_go_toolchain\nprintf '%s' \"${GOTOOLCHAIN:-}\"\n"
			out, err := run(t, dir, "", "-c", command)
			if err != nil || out != tc.want {
				t.Fatalf("GOTOOLCHAIN=%q err=%v, want %q", out, err, tc.want)
			}
		})
	}
	t.Run("main pins before dispatch", func(t *testing.T) {
		dir := t.TempDir()
		writeBuildFixture(t, filepath.Join(dir, "build.sh"), script, 0o755)
		writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte("module example.com/widget\n\ngo 1.27.0\n"), 0o644)
		out, err := run(t, dir, "", "-c", "unset GOTOOLCHAIN\nsource ./build.sh\nmain -h >/dev/null\nprintf '%s' \"${GOTOOLCHAIN:-}\"\n")
		if err != nil || out != "go1.27.0" {
			t.Fatalf("GOTOOLCHAIN after main -h=%q err=%v, want go1.27.0", out, err)
		}
	})
}

// addReleaseRemote gives a release fixture a bare origin and one uncommitted
// change for the release commit, and returns the origin path.
func addReleaseRemote(t *testing.T, dir string) string {
	t.Helper()
	remote := filepath.Join(t.TempDir(), "origin.git")
	if err := os.MkdirAll(remote, 0o755); err != nil {
		t.Fatal(err)
	}
	gitFixture(t, remote, "init", "--bare", "-q")
	gitFixture(t, dir, "remote", "add", "origin", remote)
	gitFixture(t, dir, "push", "-qu", "origin", "HEAD")
	writeBuildFixture(t, filepath.Join(dir, "notes.txt"), []byte("release notes\n"), 0o644)
	return remote
}

// approvalView returns the release output shown before the approval answer.
func approvalView(out string) string {
	view, _, _ := strings.Cut(out, "Proceed")
	return view
}

// assertYesRelease checks that a --yes release showed the interactive approval
// view, skipped only the prompt, and pushed the release commit and tag.
func assertYesRelease(t *testing.T, dir, remote, tag, message, interactive, out string) {
	t.Helper()
	if !strings.Contains(out, "y (--yes)") {
		t.Fatalf("--yes release did not report the skipped prompt: %s", out)
	}
	if got, want := approvalView(out), approvalView(interactive); got != want {
		t.Fatalf("--yes changed the approval view:\ngot:\n%s\nwant:\n%s", got, want)
	}
	if got := strings.TrimSpace(string(gitFixtureOutput(t, dir, "show", "-s", "--format=%B", "HEAD"))); got != message {
		t.Fatalf("release commit message=%q want %q", got, message)
	}
	head := strings.TrimSpace(string(gitFixtureOutput(t, dir, "rev-parse", "HEAD")))
	if got := strings.TrimSpace(string(gitFixtureOutput(t, remote, "rev-parse", "refs/tags/"+tag+"^{commit}"))); got != head {
		t.Fatalf("remote tag commit=%s want %s", got, head)
	}
}

func TestNonGoReleaseYesSkipsOnlyThePrompt(t *testing.T) {
	t.Parallel()
	for _, profile := range nonGoReleaseProfiles {
		for _, flag := range []string{"--yes", "-y"} {
			t.Run(profile.name+"/"+flag, func(t *testing.T) {
				dir := t.TempDir()
				prepareProfileReleaseFixture(t, profile.config, dir, "1.0.0", "AC29 release", "1.0.0")
				remote := addReleaseRemote(t, dir)
				interactive, err := run(t, dir, "n\n", "./build.sh", "v1.0.0", "AC29 release")
				if err == nil || !strings.Contains(interactive, "release aborted") {
					t.Fatalf("interactive release did not cancel: %v: %s", err, interactive)
				}
				out, err := run(t, dir, "", "./build.sh", "v1.0.0", "AC29 release", flag)
				if err != nil {
					t.Fatalf("%s release: %v: %s", flag, err, out)
				}
				assertYesRelease(t, dir, remote, "v1.0.0", "AC29 release", interactive, out)
			})
		}
	}
}

func TestGoReleaseYesSkipsOnlyThePrompt(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	for _, flag := range []string{"--yes", "-y"} {
		t.Run(flag, func(t *testing.T) {
			dir := t.TempDir()
			remote := filepath.Join(t.TempDir(), "origin.git")
			prepareReleaseFixture(t, root, dir, "1.2.3", "AC29 release", remote)
			release := func(input, args string) (string, error) {
				command := "source ./build.sh\n_color_init\n_release_compile_validate_install() { return 0; }\nrel_main v1.2.3 'AC29 release'" + args + "\n"
				return run(t, dir, input, "-c", command)
			}
			interactive, err := release("n\n", "")
			if err == nil || !strings.Contains(interactive, "release aborted") {
				t.Fatalf("interactive release did not cancel: %v: %s", err, interactive)
			}
			out, err := release("", " "+flag)
			if err != nil {
				t.Fatalf("%s release: %v: %s", flag, err, out)
			}
			assertYesRelease(t, dir, remote, "v1.2.3", "AC29 release", interactive, out)
		})
	}
}

func TestReleaseYesKeepsRefusalsAndPromptDefault(t *testing.T) {
	t.Parallel()
	type profile struct {
		name    string
		prepare func(t *testing.T, dir string)
	}
	root := repoRoot(t)
	profiles := []profile{{name: "Go", prepare: func(t *testing.T, dir string) {
		prepareReleaseFixture(t, root, dir, "1.0.0", "AC29 release", "")
	}}}
	for _, p := range nonGoReleaseProfiles {
		config := p.config
		profiles = append(profiles, profile{name: p.name, prepare: func(t *testing.T, dir string) {
			prepareProfileReleaseFixture(t, config, dir, "1.0.0", "AC29 release", "1.0.0")
		}})
	}
	for _, p := range profiles {
		t.Run(p.name, func(t *testing.T) {
			dir := t.TempDir()
			p.prepare(t, dir)
			before := gitState(t, dir)
			out, err := run(t, dir, "", "./build.sh", "v2.0.0", "AC106 other", "--yes")
			assertRefusedBeforePrompt(t, dir, out, err, "2.0.0")
			out, err = run(t, dir, "", "./build.sh", "v1.0.0", "AC29 release", "--force")
			assertRefusedBeforePrompt(t, dir, out, err)
			out, err = run(t, dir, "", "./build.sh", "v1.0.0", "AC29 release")
			if err == nil || !strings.Contains(out, "release aborted") || !strings.Contains(out, "Proceed") || strings.Contains(out, "(--yes)") {
				t.Fatalf("release without --yes did not stop at the prompt: %v: %s", err, out)
			}
			if gitState(t, dir) != before {
				t.Fatal("refused or cancelled release changed Git state")
			}
		})
	}
}

// releaseProfile names one stack whose rendered build.sh a release test runs.
type releaseProfile struct {
	name   string
	config canon.Config
}

// allReleaseProfiles lists every supported profile, Go first.
func allReleaseProfiles() []releaseProfile {
	profiles := []releaseProfile{{name: "Go", config: canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: "Go", ModulePath: "example.com/widget", Utilities: true}}}
	for _, p := range nonGoReleaseProfiles {
		profiles = append(profiles, releaseProfile{name: p.name, config: p.config})
	}
	return profiles
}

// prepareUnbornReleaseFixture writes one profile's rendered build.sh and its
// release inputs into a Git repository with no commits and an origin remote
// that no branch tracks, and returns the origin path. A non-empty version
// adds the prepared CHANGELOG row and declarations; an empty one leaves the
// fixture ready for prep at 1.0.0.
func prepareUnbornReleaseFixture(t *testing.T, config canon.Config, dir, version, message string) string {
	t.Helper()
	files, err := canon.Render(config)
	if err != nil {
		t.Fatal(err)
	}
	var script []byte
	for _, file := range files {
		if file.Path == "build.sh" {
			script = file.Content
		}
		if file.Path == ".gitignore" {
			writeBuildFixture(t, filepath.Join(dir, file.Path), file.Content, 0o644)
		}
	}
	if len(script) == 0 {
		t.Fatal("render omits build.sh")
	}
	writeBuildFixture(t, filepath.Join(dir, "build.sh"), script, 0o755)
	changelog := "# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n"
	declared := "0.9.0"
	if version != "" {
		changelog += fmt.Sprintf("| %s | %s |\n", version, message)
		declared = version
	}
	writeBuildFixture(t, filepath.Join(dir, "CHANGELOG.md"), []byte(changelog), 0o644)
	switch config.Stack {
	case "Go":
		writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte("module example.com/widget\n\ngo 1.27.0\n"), 0o644)
		writeBuildFixture(t, filepath.Join(dir, "cmd/widget/main.go"), []byte(fmt.Sprintf("package main\nconst programVersion = %q\nfunc main() {}\n", declared)), 0o644)
	case "Rust":
		writeBuildFixture(t, filepath.Join(dir, "Cargo.toml"), []byte(fmt.Sprintf("[package]\nname = \"widget\"\nversion = \"%s\"\nedition = \"2021\"\n", declared)), 0o644)
	case "Swift":
		writeBuildFixture(t, filepath.Join(dir, "Package.swift"), []byte("// swift-tools-version:5.9\nimport PackageDescription\nlet package = Package(name: \"widget\", targets: [.executableTarget(name: \"widget\")])\n"), 0o644)
		writeBuildFixture(t, filepath.Join(dir, "Sources/widget/main.swift"), []byte(fmt.Sprintf("let programVersion = %q\nprint(programVersion)\n", declared)), 0o644)
	}
	gitFixture(t, dir, "init", "-q")
	gitFixture(t, dir, "config", "user.name", "Fixture")
	gitFixture(t, dir, "config", "user.email", "fixture@example.com")
	remote := filepath.Join(t.TempDir(), "origin.git")
	if err := os.MkdirAll(remote, 0o755); err != nil {
		t.Fatal(err)
	}
	gitFixture(t, remote, "init", "--bare", "-q")
	gitFixture(t, dir, "remote", "add", "origin", remote)
	return remote
}

// prepareUpstreamReleaseFixture writes a prepared release fixture whose branch
// already tracks origin, and returns the origin path.
func prepareUpstreamReleaseFixture(t *testing.T, p releaseProfile, dir, version, message string) string {
	t.Helper()
	if p.config.Stack == "Go" {
		remote := filepath.Join(t.TempDir(), "origin.git")
		prepareReleaseFixture(t, repoRoot(t), dir, version, message, remote)
		return remote
	}
	prepareProfileReleaseFixture(t, p.config, dir, version, message, version)
	return addReleaseRemote(t, dir)
}

// runRelease runs build.sh in dir with a stand-in Go toolchain on PATH, so a
// Go release can compile, validate, and install its utility at version.
func runRelease(t *testing.T, dir, version string, args ...string) (string, error) {
	t.Helper()
	external := t.TempDir()
	fakeBin := filepath.Join(external, "fakebin")
	tmpRoot := filepath.Join(external, "tmp")
	if err := os.MkdirAll(tmpRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	writeBuildFixture(t, filepath.Join(fakeBin, "go"), []byte(fakeReleaseGo), 0o755)
	cmd := exec.Command(bash5, append([]string{"./build.sh"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"NO_COLOR=1",
		"TERM=dumb",
		"FAKE_GOPATH="+filepath.Join(external, "gopath"),
		"FAKE_VERSION="+version,
		"TMPDIR="+tmpRoot,
		"PATH="+fakeBin+":"+os.Getenv("PATH"),
	)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// remoteRefs lists every ref and object in a bare remote.
func remoteRefs(t *testing.T, remote string) string {
	t.Helper()
	return string(gitFixtureOutput(t, remote, "for-each-ref", "--format=%(refname) %(objectname)"))
}

func TestFirstReleaseWithoutCommitsSetsUpstream(t *testing.T) {
	t.Parallel()
	for _, p := range allReleaseProfiles() {
		t.Run(p.name, func(t *testing.T) {
			dir := t.TempDir()
			remote := prepareUnbornReleaseFixture(t, p.config, dir, "1.0.0", "first release")
			out, err := runRelease(t, dir, "1.0.0", "v1.0.0", "first release", "--yes")
			if err != nil {
				t.Fatalf("first release: %v:\n%s", err, out)
			}
			if !strings.Contains(approvalView(out), "git push -u origin HEAD") {
				t.Fatalf("release plan omits the upstream push:\n%s", out)
			}
			if got := strings.TrimSpace(string(gitFixtureOutput(t, dir, "rev-list", "--count", "HEAD"))); got != "1" {
				t.Fatalf("local commit count=%s, want 1", got)
			}
			head := strings.TrimSpace(string(gitFixtureOutput(t, dir, "rev-parse", "HEAD")))
			branch := strings.TrimSpace(string(gitFixtureOutput(t, dir, "symbolic-ref", "--short", "HEAD")))
			if got := strings.TrimSpace(string(gitFixtureOutput(t, remote, "rev-parse", "refs/tags/v1.0.0^{commit}"))); got != head {
				t.Fatalf("remote tag commit=%s want %s", got, head)
			}
			if got := strings.TrimSpace(string(gitFixtureOutput(t, remote, "rev-parse", "refs/heads/"+branch))); got != head {
				t.Fatalf("remote branch %s=%s want %s", branch, got, head)
			}
			if got := strings.TrimSpace(string(gitFixtureOutput(t, dir, "rev-parse", "--abbrev-ref", "@{u}"))); got != "origin/"+branch {
				t.Fatalf("upstream=%q want origin/%s", got, branch)
			}
		})
	}
}

func TestReleaseKeepsBranchPushWithUpstream(t *testing.T) {
	t.Parallel()
	for _, p := range allReleaseProfiles() {
		t.Run(p.name, func(t *testing.T) {
			dir := t.TempDir()
			remote := prepareUpstreamReleaseFixture(t, p, dir, "1.2.3", "AC29 release")
			out, err := runRelease(t, dir, "1.2.3", "v1.2.3", "AC29 release", "--yes")
			if err != nil {
				t.Fatalf("release with upstream: %v:\n%s", err, out)
			}
			want := "- git push origin\n"
			if p.config.Stack == "Swift" {
				want = "- git push origin HEAD\n"
			}
			if view := approvalView(out); !strings.Contains(view, want) || strings.Contains(out, "push -u") {
				t.Fatalf("release with upstream changed the branch push, want %q:\n%s", want, out)
			}
			head := strings.TrimSpace(string(gitFixtureOutput(t, dir, "rev-parse", "HEAD")))
			branch := strings.TrimSpace(string(gitFixtureOutput(t, dir, "symbolic-ref", "--short", "HEAD")))
			if got := strings.TrimSpace(string(gitFixtureOutput(t, remote, "rev-parse", "refs/heads/"+branch))); got != head {
				t.Fatalf("remote branch %s=%s want %s", branch, got, head)
			}
		})
	}
}

var branchRetryPattern = regexp.MustCompile(`retry(:| with) git push -u origin HEAD`)

func TestBranchPushRecoveryNamesChosenPush(t *testing.T) {
	t.Parallel()
	const hook = "#!/bin/sh\nwhile read -r old new ref; do\n  case \"$ref\" in refs/heads/*) echo 'branch pushes refused' >&2; exit 1 ;; esac\ndone\nexit 0\n"
	for _, p := range allReleaseProfiles() {
		t.Run(p.name, func(t *testing.T) {
			dir := t.TempDir()
			remote := prepareUnbornReleaseFixture(t, p.config, dir, "1.0.0", "first release")
			writeBuildFixture(t, filepath.Join(remote, "hooks", "pre-receive"), []byte(hook), 0o755)
			out, err := runRelease(t, dir, "1.0.0", "v1.0.0", "first release", "--yes")
			if err == nil {
				t.Fatalf("release succeeded although the remote refused the branch:\n%s", out)
			}
			if !branchRetryPattern.MatchString(out) {
				t.Fatalf("branch-push recovery omits the chosen push:\n%s", out)
			}
			if !strings.Contains(remoteRefs(t, remote), "refs/tags/v1.0.0 ") {
				t.Fatalf("fixture did not reach the branch push:\n%s", out)
			}
		})
	}
}

func TestPrepWithoutCommits(t *testing.T) {
	t.Parallel()
	for _, p := range allReleaseProfiles() {
		args := []string{"prep", "v1.0.0", "first release"}
		switch p.config.Stack {
		case "Rust":
			continue
		case "Swift":
			args = []string{"prep", "-B", "v1.0.0", "first release"}
		}
		t.Run(p.name, func(t *testing.T) {
			if p.config.Stack == "Swift" {
				if _, err := exec.LookPath("swift"); err != nil {
					t.Skip("Swift prep needs the swift toolchain")
				}
				if insideSandbox {
					t.Skip("the Codex sandbox blocks the real swift package command")
				}
			}
			dir := t.TempDir()
			prepareUnbornReleaseFixture(t, p.config, dir, "", "")
			out, err := run(t, dir, "", append([]string{"./build.sh"}, args...)...)
			if err != nil || !strings.HasSuffix(out, "\nPackage complete: v1.0.0, first release because <reason>.\n\nRun below to release:\n./build.sh v1.0.0 'first release'\n") {
				t.Fatalf("prep without commits: %v:\n%s", err, out)
			}
			if got := string(mustRead(t, filepath.Join(dir, "CHANGELOG.md"))); !strings.Contains(got, "| Unreleased | |\n| 1.0.0 | first release |\n") {
				t.Fatalf("prepared changelog=%s", got)
			}
			if out, err := exec.Command("git", "-C", dir, "rev-parse", "-q", "--verify", "HEAD").CombinedOutput(); err == nil {
				t.Fatalf("prep created a commit: %s", out)
			}
		})
	}
}

func TestDetachedHeadReleaseIsRefused(t *testing.T) {
	t.Parallel()
	for _, p := range allReleaseProfiles() {
		t.Run(p.name, func(t *testing.T) {
			dir := t.TempDir()
			remote := prepareUpstreamReleaseFixture(t, p, dir, "1.2.3", "AC29 release")
			gitFixture(t, dir, "checkout", "-q", "--detach")
			before, beforeRemote := gitState(t, dir), remoteRefs(t, remote)
			out, err := runRelease(t, dir, "1.2.3", "v1.2.3", "AC29 release", "--yes")
			assertRefusedBeforePrompt(t, dir, out, err, "HEAD is detached", "check out the release branch")
			if gitState(t, dir) != before || remoteRefs(t, remote) != beforeRemote {
				t.Fatal("detached-HEAD refusal changed local or remote Git state")
			}
		})
	}
}

func TestRenderedRustBuildSuitePasses(t *testing.T) {
	t.Parallel()
	files, err := canon.Render(canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: "Rust", Utilities: true})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, file := range files {
		if file.Path == "tests/build_cli.sh" {
			t.Fatal("Rust render still ships tests/build_cli.sh")
		}
		mode := os.FileMode(0o644)
		if strings.HasSuffix(file.Path, ".sh") {
			mode = 0o755
		}
		writeBuildFixture(t, filepath.Join(dir, filepath.FromSlash(file.Path)), file.Content, mode)
	}
	suite := mustRead(t, filepath.Join(repoRoot(t), "internal/buildtest/testdata/rust-build-cli.sh"))
	writeBuildFixture(t, filepath.Join(dir, "tests", "build_cli.sh"), suite, 0o755)
	// The suite lives in govna test data and no consumer build runs it, so it
	// runs here against the rendered build.sh under the Bash 5 it requires.
	for _, shell := range []string{bash5} {
		cmd := exec.Command(shell, "tests/build_cli.sh")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "NO_COLOR=1", "TERM=dumb")
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "build CLI tests:") {
			t.Fatalf("rendered Rust build suite under %s (%s): %v:\n%s", shell, bashVersion(t, shell), err, out)
		}
	}
}

// bashVersion prints the BASH_VERSION of the bash at path.
func bashVersion(t *testing.T, path string) string {
	t.Helper()
	out, err := exec.Command(path, "-c", `printf '%s' "$BASH_VERSION"`).Output()
	if err != nil {
		t.Fatalf("read %s version: %v", path, err)
	}
	return string(out)
}

// fakeStaticcheckScript is the fake staticcheck that the fake go installs and
// that a test places in the bin folder as an already installed command. With
// FAKE_CACHE_CHECK=1 it fails when it cannot write its cache folder.
const fakeStaticcheckScript = `#!/bin/bash
if [ "${1:-}" = -version ]; then
  [ "${FAKE_STATICCHECK_BROKEN:-}" != 1 ] || exit 1
  printf 'staticcheck 2026.2.2 (0.8.2)\n'
  exit 0
fi
printf 'staticcheck %s\n' "$*" >>"$FAKE_TRACE"
printf '%s\n' "${GOTOOLCHAIN:-}" >>"$FAKE_TRACE.toolchain"
printf 'staticcheck\t%s\t%s\t%s\n' "${GOCACHE:-}" "${STATICCHECK_CACHE:-}" "${GOBIN:-}" >>"$FAKE_TRACE.env"
if [ "${FAKE_CACHE_CHECK:-}" = 1 ]; then
  cache="${STATICCHECK_CACHE:-$HOME/Library/Caches/staticcheck}"
  if ! { mkdir -p "$cache" && : >"$cache/.fake-write" && rm -f "$cache/.fake-write"; } 2>/dev/null; then
    printf 'fake staticcheck: cannot write the cache %s\n' "$cache"
    exit 7
  fi
fi
case "${FAKE_STATICCHECK_FAIL:-}" in
export)
  printf '%s\n' '-: # math/bits' 'error in importing "math/bits" (cannot decode "math/bits", export data version 5 is greater than maximum supported version 4); please report an issue'
  exit 1
  ;;
issue)
  printf '%s\n' 'cmd/alpha/main.go:3:7: const programVersion is unused (U1000)'
  exit 1
  ;;
esac
exit 0
`

// fakeGoScript is the fake go toolchain shared by the rendered Go build tests.
// It records each call's cache and bin variables in $FAKE_TRACE.env. With
// FAKE_FIX_FAIL=1, go fix fails; with FAKE_FIX_WRITE=1, it first rewrites
// $FAKE_FIX_FILE. With
// FAKE_CACHE_CHECK=1, a call that uses the build cache fails when it cannot
// write that folder.
const fakeGoScript = `#!/bin/bash
set -euo pipefail
printf '%s\n' "$*" >>"$FAKE_TRACE"
printf '%s\n' "${GOTOOLCHAIN:-}" >>"$FAKE_TRACE.toolchain"
printf '%s\t%s\t%s\t%s\n' "$1" "${GOCACHE:-}" "${STATICCHECK_CACHE:-}" "${GOBIN:-}" >>"$FAKE_TRACE.env"
need_cache() {
  [ "${FAKE_CACHE_CHECK:-}" = 1 ] || return 0
  local cache="${GOCACHE:-$FAKE_GOPATH/default-go-cache}"
  if ! { mkdir -p "$cache" && : >"$cache/.fake-write" && rm -f "$cache/.fake-write"; } 2>/dev/null; then
    printf 'fake go: cannot write the build cache %s\n' "$cache" >&2
    exit 7
  fi
}
case "$1" in
vet|test|build|install) need_cache ;;
esac
case "$1" in
version)
  # Like go version -m, print the build information a test supplies.
  [ "${2:-}" = -m ] && [ -n "${FAKE_STATICCHECK_INFO:-}" ] || exit 2
  printf '%s\n' "$FAKE_STATICCHECK_INFO"
  ;;
list)
  # Like go list -m, list every workspace module while go.work is active.
  printf '%s\n' 'example.com/widget'
  if [ "${GOWORK:-}" != off ] && [ -f go.work ]; then
    printf '%s\n' 'example.com/child'
  fi
  ;;
env)
  case "$2" in
  GOPATH) printf '%s\n' "$FAKE_GOPATH" ;;
  GOEXE) printf '\n' ;;
  GOCACHE) printf '%s\n' "${GOCACHE:-$FAKE_GOPATH/default-go-cache}" ;;
  GOVERSION) printf '%s\n' "${FAKE_GOVERSION:-go1.27.0}" ;;
  *) exit 2 ;;
  esac
  ;;
mod)
  [ "$2" = tidy ]
  ;;
fmt|vet)
  ;;
fix)
  if [ "$2" = -diff ]; then
    if [ -n "${FAKE_FIX_FILE:-}" ]; then
      printf -- '--- %s (old)\n+++ %s (new)\n@@ -1 +1 @@\n-old\n+new\n' "$PWD/$FAKE_FIX_FILE" "$PWD/$FAKE_FIX_FILE"
      exit 1
    fi
  else
    if [ "${FAKE_FIX_WRITE:-}" = 1 ]; then
      printf '// fixed\n' >>"$FAKE_FIX_FILE"
    fi
    if [ "${FAKE_FIX_FAIL:-}" = 1 ]; then
      printf 'fake go: fix failed\n' >&2
      exit 9
    fi
  fi
  ;;
test)
  cover=''
  for arg in "$@"; do
    case "$arg" in -coverprofile=*) cover="${arg#-coverprofile=}" ;; esac
  done
  [ -n "$cover" ]
  printf '%s\n' 'mode: set' 'example.com/widget/internal/domain/domain.go:1.1,1.2 1 1' >"$cover"
  if [ "${FAKE_TEST_FAIL:-}" = 1 ]; then
    printf 'injected test failure\n' >&2
    exit 8
  fi
  ;;
tool)
  [ "$2" = cover ]
  if [ "${FAKE_COVER_FAIL:-}" = 1 ]; then
    printf 'injected coverage failure\n' >&2
    exit 8
  fi
  printf '%s\n' 'example.com/widget/internal/domain/domain.go:1: f 100.0%' 'total: (statements) 100.0%'
  ;;
install)
  [ "$2" = 'honnef.co/go/tools/cmd/staticcheck@v0.8.2' ]
  if [ "${FAKE_INSTALL_FAIL:-}" = 1 ]; then
    printf 'injected install failure: no network\n' >&2
    exit 9
  fi
  # Like go install, write to GOBIN when it is set.
  tools="${GOBIN:-$FAKE_GOPATH/bin}"
  mkdir -p "$tools"
  cat >"$tools/staticcheck" <<'STATICCHECK'
` + fakeStaticcheckScript + `STATICCHECK
  chmod +x "$tools/staticcheck"
  ;;
build)
  output=''
  target=''
  shift
  while [ "$#" -gt 0 ]; do
    if [ "$1" = -o ]; then
      shift
      output="$1"
    else
      target="$1"
    fi
    shift
  done
  [ -n "$output" ]
  case "$target" in
  ./cmd/alpha) utility=alpha; version=1.0.0 ;;
  ./cmd/widget) utility=widget; version=1.2.3 ;;
  ./cmd/zeta) utility=zeta; version=2.0.0 ;;
  *) printf 'unexpected fake go build target: %s\n' "$target" >&2; exit 2 ;;
  esac
  if [ "${FAKE_BUILD_FAIL_TARGET:-}" = "$utility" ]; then
    printf 'injected build failure for %s\n' "$utility" >&2
    exit 9
  fi
  reported_version="$version"
  if [ "${FAKE_BAD_VERSION_TARGET:-}" = "$utility" ]; then
    reported_version=9.9.9
  fi
  mkdir -p "$(dirname "$output")"
  cat >"$output" <<EOF
#!/bin/bash
if [ "\${1:-}" = --version ]; then
  if [ -n "\${FAKE_TRACE:-}" ]; then printf 'version $utility\n' >>"\${FAKE_TRACE}"; fi
  printf '$utility v$reported_version\n'
  exit 0
fi
case "\${1:-}" in
-h | '-?' | --help)
  printf '%s\n' '$utility v$reported_version' 'Fake $utility utility' 'example.com/widget' '' 'Usage' '  $utility [options]' '' 'Options' '  -v, --version   print executable version' '  -h, -?, --help  show this help'
  exit 0
  ;;
esac
exit 2
EOF
  chmod +x "$output"
  ;;
*)
  printf 'unexpected fake go command: %s\n' "$*" >&2
  exit 2
  ;;
esac
`

// childRegistryFixtures pairs each child registry body with whether every reader accepts it.
var childRegistryFixtures = []struct {
	name   string
	body   string
	accept bool
}{
	{"header only", "govna-children-v1\n", true},
	{"sorted siblings", "govna-children-v1\n../a\n../b/c\n", true},
	{"missing header", "../a\n", false},
	{"unsorted entries", "govna-children-v1\n../b\n../a\n", false},
	{"duplicate entries", "govna-children-v1\n../a\n../a\n", false},
	{"missing final newline", "govna-children-v1\n../a", false},
	{"absolute path", "govna-children-v1\n/srv/a\n", false},
	{"backslash", "govna-children-v1\n..\\a\n", false},
	{"tab", "govna-children-v1\n../a\tb\n", false},
	{"blank entry", "govna-children-v1\n\n", false},
	{"trailing slash", "govna-children-v1\n../a/\n", false},
	{"dot component", "govna-children-v1\n./a\n", false},
	{"dotdot after a name", "govna-children-v1\n../a/../b\n", false},
}

type childBuildProfile struct {
	name, path, loader string
	tooling            []string
}

func childBuildProfiles() []childBuildProfile {
	source := "source ./build.sh\n"
	swift := "source ./build.sh\n"
	stacks := "internal/canon/assets/overlays/code/stacks/"
	return []childBuildProfile{
		{name: "root Go", path: "build.sh", loader: source, tooling: []string{"build.sh"}},
		{name: "Go", path: stacks + "go/build.sh.tmpl", loader: source, tooling: []string{"build.sh"}},
		{name: "Rust", path: stacks + "rust/build.sh.tmpl", loader: source, tooling: []string{"build.sh"}},
		{name: "Swift", path: stacks + "swift/build.sh.tmpl", loader: swift, tooling: []string{"build.sh"}},
	}
}

// writeChildTooling copies a profile's build tooling into dir.
func writeChildTooling(t *testing.T, root, dir string, profile childBuildProfile) {
	t.Helper()
	writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, profile.path)), 0o755)
	for _, path := range profile.tooling {
		if path == "build.sh" {
			continue
		}
		source := filepath.Join(root, "internal/canon/assets/overlays/code/stacks/rust", path+".tmpl")
		writeBuildFixture(t, filepath.Join(dir, filepath.FromSlash(path)), mustRead(t, source), 0o755)
	}
}

func TestChildBuildHelperIsSharedByEveryStack(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	var want string
	for _, profile := range childBuildProfiles() {
		script := string(mustRead(t, filepath.Join(root, profile.path)))
		start := strings.Index(script, "# --- child repositories (identical in every CODE stack build script) ---\n")
		end := strings.Index(script, "# --- end child repositories ---\n")
		if start < 0 || end < start {
			t.Fatalf("%s lacks the shared child-build helper", profile.name)
		}
		block := script[start:end]
		if want == "" {
			want = block
		} else if block != want {
			t.Errorf("%s child-build helper differs from the other stacks", profile.name)
		}
	}
}

func TestChildRegistryReadersAgree(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	for _, fixture := range childRegistryFixtures {
		if _, err := repository.ParseChildren([]byte(fixture.body)); (err == nil) != fixture.accept {
			t.Errorf("Go reader %s: err=%v want accept=%v", fixture.name, err, fixture.accept)
		}
	}
	for _, profile := range childBuildProfiles() {
		t.Run(profile.name, func(t *testing.T) {
			dir := t.TempDir()
			writeChildTooling(t, root, dir, profile)
			for _, fixture := range childRegistryFixtures {
				writeBuildFixture(t, filepath.Join(dir, "govna", "children.txt"), []byte(fixture.body), 0o644)
				out, err := run(t, dir, "", "-c", profile.loader+"_color_init\n_children_validate govna/children.txt\n")
				if (err == nil) != fixture.accept {
					t.Errorf("shell reader %s: err=%v want accept=%v: %s", fixture.name, err, fixture.accept, out)
				}
				if !fixture.accept && !strings.Contains(out, "build: govna/children.txt: ") {
					t.Errorf("shell reader %s rejection omits the registry and its rule: %s", fixture.name, out)
				}
			}
		})
	}
}

func TestChildBuildHelperRunsMatchingChildren(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	for _, profile := range childBuildProfiles() {
		t.Run(profile.name, func(t *testing.T) {
			base := t.TempDir()
			parent := filepath.Join(base, "parent")
			trace := filepath.Join(base, "trace")
			for _, dir := range []string{parent, filepath.Join(base, "c1"), filepath.Join(base, "c2")} {
				writeChildTooling(t, root, dir, profile)
			}
			probe := profile.loader + "_color_init\n" +
				"_children_run_build() { printf '%s\\n' \"$1\" >>\"$TRACE\"; [ \"${FAIL_CHILD:-}\" != \"${1##*/}\" ]; }\n" +
				"_build_children \"$1\" " + strings.Join(profile.tooling, " ") + "\n"
			runProbe := func(scoped string, env ...string) (string, string, error) {
				_ = os.Remove(trace)
				cmd := exec.Command(bash5, "-c", probe, "_", scoped)
				cmd.Dir = parent
				cmd.Env = append(append(os.Environ(), "NO_COLOR=1", "TERM=dumb", "TRACE="+trace), env...)
				out, err := cmd.CombinedOutput()
				ran, _ := os.ReadFile(trace)
				return string(out), string(ran), err
			}
			if out, ran, err := runProbe("0"); err != nil || out != "" || ran != "" {
				t.Fatalf("build without a registry changed: err=%v out=%q ran=%q", err, out, ran)
			}
			writeBuildFixture(t, filepath.Join(parent, "govna", "children.txt"), []byte("govna-children-v1\n../c1\n../c2\n"), 0o644)
			resolved, err := filepath.EvalSymlinks(base)
			if err != nil {
				t.Fatal(err)
			}
			c1, c2 := filepath.Join(resolved, "c1"), filepath.Join(resolved, "c2")
			out, ran, err := runProbe("0")
			if err != nil || ran != c1+"\n"+c2+"\n" {
				t.Fatalf("full build ran=%q err=%v out=%s", ran, err, out)
			}
			if first, second := strings.Index(out, "==> Build child repository ../c1"), strings.Index(out, "==> Build child repository ../c2"); first < 0 || second < first {
				t.Fatalf("full build did not announce children in registry order:\n%s", out)
			}
			out, ran, err = runProbe("1")
			if err != nil || ran != "" || out != "==> Skip child repository builds for a scoped build\n" {
				t.Fatalf("scoped build: err=%v ran=%q out=%q", err, ran, out)
			}
			out, ran, err = runProbe("0", "FAIL_CHILD=c1")
			if err == nil || ran != c1+"\n" || !strings.Contains(out, "build: child ../c1: build failed; fix the child repository and rerun ./build.sh") {
				t.Fatalf("failing child: err=%v ran=%q out=%s", err, ran, out)
			}
			last := profile.tooling[len(profile.tooling)-1]
			changed := filepath.Join(base, "c2", filepath.FromSlash(last))
			writeBuildFixture(t, changed, append(mustRead(t, changed), []byte("# local edit\n")...), 0o755)
			out, ran, err = runProbe("0")
			if err == nil || ran != c1+"\n" || !strings.Contains(out, "build: child ../c2: "+last+" differs from this repository's copy; run govna audit here and apply its child updates") {
				t.Fatalf("differing tooling: err=%v ran=%q out=%s", err, ran, out)
			}
			writeBuildFixture(t, filepath.Join(parent, "inner", "build.sh"), []byte("#!/bin/bash\n"), 0o755)
			writeBuildFixture(t, filepath.Join(parent, "govna", "children.txt"), []byte("govna-children-v1\ninner\n"), 0o644)
			if out, ran, err = runProbe("0"); err == nil || ran != "" || !strings.Contains(out, "build: child inner is inside this repository") {
				t.Fatalf("child inside the parent: err=%v ran=%q out=%s", err, ran, out)
			}
			writeBuildFixture(t, filepath.Join(parent, "govna", "children.txt"), []byte("govna-children-v1\n../missing\n"), 0o644)
			if out, ran, err = runProbe("0"); err == nil || ran != "" || !strings.Contains(out, "build: child ../missing is missing; clone the child repository at ../missing, run a scoped build, which skips children, or remove it with govna rm --child") {
				t.Fatalf("missing child: err=%v ran=%q out=%s", err, ran, out)
			}
			writeBuildFixture(t, filepath.Join(base, "file-child"), []byte("not a directory\n"), 0o644)
			writeBuildFixture(t, filepath.Join(parent, "govna", "children.txt"), []byte("govna-children-v1\n../file-child\n"), 0o644)
			if out, ran, err = runProbe("0"); err == nil || ran != "" || !strings.Contains(out, "build: child ../file-child is not a directory; restore the child repository or remove it with govna rm --child") {
				t.Fatalf("file at the child path: err=%v ran=%q out=%s", err, ran, out)
			}
		})
	}
}

func TestRenderedGoBuildRunsChildFirst(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	base := t.TempDir()
	parent := filepath.Join(base, "parent")
	child := filepath.Join(base, "child")
	script := mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl"))
	for _, dir := range []string{parent, child} {
		writeBuildFixture(t, filepath.Join(dir, "build.sh"), script, 0o755)
		writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte("module example.com/widget\n\ngo 1.27.0\n"), 0o644)
		writeBuildFixture(t, filepath.Join(dir, "cmd/widget/main.go"), []byte("package main\n\nconst programVersion = \"1.2.3\"\n\nfunc main() {}\n"), 0o644)
		writeBuildFixture(t, filepath.Join(dir, "internal/domain/domain.go"), []byte("package domain\n"), 0o644)
	}
	writeBuildFixture(t, filepath.Join(parent, "govna", "children.txt"), []byte("govna-children-v1\n../child\n"), 0o644)
	fakeBin := filepath.Join(base, "fakebin")
	gopath := filepath.Join(base, "gopath")
	tmpRoot := filepath.Join(base, "tmp")
	trace := filepath.Join(base, "go.trace")
	for _, dir := range []string{fakeBin, filepath.Join(gopath, "bin"), tmpRoot} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeBuildFixture(t, filepath.Join(fakeBin, "go"), []byte(fakeGoScript), 0o755)
	cmd := exec.Command(bash5, "./build.sh")
	cmd.Dir = parent
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "TERM=dumb", "GOVNA_FORCE_TTY=0", "FAKE_GOPATH="+gopath, "FAKE_TRACE="+trace, "TMPDIR="+tmpRoot+"/", "PATH="+fakeBin+":"+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("parent build with a child: %v:\n%s", err, out)
	}
	output := string(out)
	header := strings.Index(output, "==> Build child repository ../child")
	tidy := strings.Index(output, "==> Update go.mod to reflect actual dependencies")
	if header < 0 || tidy < header || strings.Count(output, "==> Update go.mod to reflect actual dependencies") != 2 {
		t.Fatalf("parent build did not run the child build before its own steps:\n%s", output)
	}
	if _, err := os.Stat(filepath.Join(child, "govna")); !os.IsNotExist(err) {
		t.Fatalf("child fixture must have no govna directory: %v", err)
	}
	if got := strings.Count(string(mustRead(t, trace)), "mod tidy\n"); got != 2 {
		t.Fatalf("go mod tidy ran %d times, want once for the child and once for the parent", got)
	}
}

// childOverrideCase is one local-override fixture for a stack's prep and
// release guard: files written into the parent and the expected refusal.
type childOverrideCase struct {
	name  string
	files map[string]string
	env   []string
	want  string
}

func childOverrideCases(stack string) []childOverrideCase {
	switch stack {
	case "Go":
		replace := "remove the override, then move the pin with go mod edit -dropreplace=example.com/child when a replace exists and go get example.com/child@<tag>"
		return []childOverrideCase{
			{name: "replace", files: map[string]string{"go.mod": "module example.com/widget\n\ngo 1.27.0\n\nreplace example.com/child => ../child\n"},
				want: "go.mod replace ../child builds against declared child ../child; " + replace},
			{name: "replace block", files: map[string]string{"go.mod": "module example.com/widget\n\ngo 1.27.0\n\nreplace (\n\texample.com/child v0.1.0 => ../child\n)\n"},
				want: "go.mod replace ../child builds against declared child ../child; " + replace},
			{name: "workspace", files: map[string]string{"go.mod": "module example.com/widget\n\ngo 1.27.0\n", "go.work": "go 1.27.0\n\nuse (\n\t.\n\t../child\n)\n"},
				want: "/../child builds against declared child ../child; " + replace},
			{name: "workspace off", files: map[string]string{"go.mod": "module example.com/widget\n\ngo 1.27.0\n", "go.work": "go 1.27.0\n\nuse ../child\n"}, env: []string{"GOWORK=off"}},
			{name: "other replace", files: map[string]string{"go.mod": "module example.com/widget\n\ngo 1.27.0\n\nreplace example.com/other => ../other\n"}},
		}
	case "Rust":
		pin := "remove the override, then move the pin by setting the dependency tag to <tag> and running cargo update -p child"
		return []childOverrideCase{
			{name: "path dependency", files: map[string]string{"Cargo.toml": "[package]\nname = \"widget\"\n\n[dependencies]\nchild = { path = \"../child\" }\n"},
				want: "Cargo.toml path dependency or [patch] entry ./../child builds against declared child ../child; " + pin},
			{name: "config patch", files: map[string]string{"Cargo.toml": "[package]\nname = \"widget\"\n", ".cargo/config.toml": "[patch.\"https://example.com/child\"]\nchild = { path = \"../child\" }\n"},
				want: ".cargo/config.toml path override or [patch] entry ./../child builds against declared child ../child; " + pin},
			{name: "other paths", files: map[string]string{"Cargo.toml": "[package]\nname = \"widget\"\n\n[lib]\npath = \"src/lib.rs\"\n\n[dependencies]\nother = { path = \"../other\" }\n", "src/lib.rs": ""}},
		}
	case "Swift":
		pin := "remove the override, then move the pin by setting the version in Package.swift, running swift package unedit child, and swift package resolve"
		return []childOverrideCase{
			{name: "package path", files: map[string]string{"Package.swift": "let package = Package(name: \"widget\", dependencies: [.package(path: \"../child\")])\n"},
				want: "Package.swift .package(path:) ./../child builds against declared child ../child; " + pin},
			{name: "edit mode", files: map[string]string{"Package.swift": "let package = Package(name: \"widget\")\n", ".build/workspace-state.json": "{\n  \"dependencies\" : [\n    {\n      \"state\" : {\n        \"name\" : \"edited\",\n        \"path\" : \"../child\"\n      }\n    }\n  ]\n}\n"},
				want: "swift package edit ./../child builds against declared child ../child; " + pin},
			{name: "other path", files: map[string]string{"Package.swift": "let package = Package(name: \"widget\", dependencies: [.package(path: \"../other\")])\n"}},
		}
	default:
		return []childOverrideCase{
			{name: "module source", files: map[string]string{"main.tf": "module \"child\" {\n  source = \"../child//modules/x\"\n}\n"},
				want: "main.tf module source ./../child//modules/x builds against declared child ../child; replace the local source with the git source of ../child and set ?ref=<tag> in each module block"},
			{name: "local module", files: map[string]string{"main.tf": "module \"local\" {\n  source = \"./modules/local\"\n}\n", "modules/local/main.tf": ""}},
		}
	}
}

func TestChildOverrideChecksNameTheChild(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	for _, profile := range childBuildProfiles() {
		stack := strings.TrimPrefix(profile.name, "root ")
		for _, tc := range childOverrideCases(stack) {
			for _, label := range []string{"prep", "release"} {
				t.Run(profile.name+"/"+tc.name+"/"+label, func(t *testing.T) {
					base := t.TempDir()
					parent := filepath.Join(base, "parent")
					writeChildTooling(t, root, parent, profile)
					writeBuildFixture(t, filepath.Join(parent, "govna", "children.txt"), []byte("govna-children-v1\n../child\n"), 0o644)
					writeBuildFixture(t, filepath.Join(base, "child", "go.mod"), []byte("module example.com/child\n\ngo 1.27.0\n"), 0o644)
					writeBuildFixture(t, filepath.Join(base, "child", "Cargo.toml"), []byte("[package]\nname = \"child\"\n"), 0o644)
					writeBuildFixture(t, filepath.Join(base, "child", "modules", "x", "main.tf"), nil, 0o644)
					writeBuildFixture(t, filepath.Join(base, "other", "go.mod"), []byte("module example.com/other\n"), 0o644)
					for path, content := range tc.files {
						writeBuildFixture(t, filepath.Join(parent, filepath.FromSlash(path)), []byte(content), 0o644)
					}
					cmd := exec.Command(bash5, "-c", profile.loader+"_color_init\n_children_check_overrides \"$1\"\n", "_", label)
					cmd.Dir = parent
					cmd.Env = append(append(os.Environ(), "NO_COLOR=1", "TERM=dumb", "GOWORK="), tc.env...)
					out, err := cmd.CombinedOutput()
					if tc.want == "" {
						if err != nil || len(out) != 0 {
							t.Fatalf("override outside every declared child stopped %s: err=%v out=%s", label, err, out)
						}
						return
					}
					if err == nil || !strings.HasPrefix(string(out), label+": ") || !strings.Contains(string(out), tc.want) {
						t.Fatalf("%s did not refuse the child override: err=%v out=%s want %q", label, err, out, tc.want)
					}
				})
			}
		}
	}
}

func TestChildOverrideChecksGuardOnlyPrepAndRelease(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	for _, profile := range childBuildProfiles() {
		script := string(mustRead(t, filepath.Join(root, profile.path)))
		for _, call := range []string{"_children_check_overrides prep || return 1\n", "_children_check_overrides release || return 1\n"} {
			if count := strings.Count(script, call); count != 1 {
				t.Errorf("%s calls %q %d times, want once", profile.name, strings.TrimSpace(call), count)
			}
		}
		start := strings.Index(script, "\n_build_children() {")
		end := strings.Index(script[start+1:], "\n}\n")
		if start < 0 || end < 0 || strings.Contains(script[start:start+1+end], "_children_check_overrides") {
			t.Errorf("%s full build must accept a local override to a declared child", profile.name)
		}
	}
}

func TestRenderedGoBuildSkipsTidyOnlyForChildWorkspace(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	script := mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl"))
	for _, tc := range []struct {
		name, use string
		tidies    int
		skip      bool
	}{
		{name: "child workspace", use: "use (\n\t.\n\t../child\n)\n", tidies: 1, skip: true},
		{name: "workspace without a child", use: "use .\n", tidies: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			parent := filepath.Join(base, "parent")
			child := filepath.Join(base, "child")
			for _, dir := range []string{parent, child} {
				writeBuildFixture(t, filepath.Join(dir, "build.sh"), script, 0o755)
				writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte("module example.com/widget\n\ngo 1.27.0\n"), 0o644)
				writeBuildFixture(t, filepath.Join(dir, "cmd/widget/main.go"), []byte("package main\n\nconst programVersion = \"1.2.3\"\n\nfunc main() {}\n"), 0o644)
				writeBuildFixture(t, filepath.Join(dir, "internal/domain/domain.go"), []byte("package domain\n"), 0o644)
			}
			writeBuildFixture(t, filepath.Join(parent, "govna", "children.txt"), []byte("govna-children-v1\n../child\n"), 0o644)
			writeBuildFixture(t, filepath.Join(parent, "go.work"), []byte("go 1.27.0\n\n"+tc.use), 0o644)
			fakeBin := filepath.Join(base, "fakebin")
			gopath := filepath.Join(base, "gopath")
			tmpRoot := filepath.Join(base, "tmp")
			trace := filepath.Join(base, "go.trace")
			for _, dir := range []string{fakeBin, filepath.Join(gopath, "bin"), tmpRoot} {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			writeBuildFixture(t, filepath.Join(fakeBin, "go"), []byte(fakeGoScript), 0o755)
			cmd := exec.Command(bash5, "./build.sh")
			cmd.Dir = parent
			cmd.Env = append(os.Environ(), "NO_COLOR=1", "TERM=dumb", "GOVNA_FORCE_TTY=0", "GOWORK=", "FAKE_GOPATH="+gopath, "FAKE_TRACE="+trace, "TMPDIR="+tmpRoot+"/", "PATH="+fakeBin+":"+os.Getenv("PATH"))
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("parent build with a workspace: %v:\n%s", err, out)
			}
			skipLine := "==> Skip go mod tidy while go.work names child ../child; the release rebuild runs it"
			if got := strings.Contains(string(out), skipLine); got != tc.skip {
				t.Fatalf("skip line present=%v, want %v:\n%s", got, tc.skip, out)
			}
			if got := strings.Count(string(mustRead(t, trace)), "mod tidy\n"); got != tc.tidies {
				t.Fatalf("go mod tidy ran %d times, want %d", got, tc.tidies)
			}
		})
	}
}

func TestGoLibraryReleasesFromItsTagAlone(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := t.TempDir()
	writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl")), 0o755)
	writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte("module example.com/engine\n\ngo 1.27.0\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "engine.go"), []byte("package engine\n"), 0o644)
	writeBuildFixture(t, filepath.Join(dir, "CHANGELOG.md"), []byte("# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n"), 0o644)
	gitFixture(t, dir, "init", "-q")
	gitFixture(t, dir, "config", "user.name", "Fixture")
	gitFixture(t, dir, "config", "user.email", "fixture@example.com")
	gitFixture(t, dir, "add", ".")
	gitFixture(t, dir, "commit", "-qm", "baseline")
	remote := addReleaseRemote(t, dir)
	fakeBin := t.TempDir()
	trace := filepath.Join(t.TempDir(), "go.trace")
	writeBuildFixture(t, filepath.Join(fakeBin, "go"), []byte("#!/bin/bash\nprintf '%s\\n' \"$*\" >>\"$FAKE_TRACE\"\n[ \"$1\" != build ]\n"), 0o755)
	env := []string{"NO_COLOR=1", "TERM=dumb", "FAKE_TRACE=" + trace, "PATH=" + fakeBin + ":" + os.Getenv("PATH")}
	runWith := func(args ...string) string {
		cmd := exec.Command(bash5, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), env...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v:\n%s", strings.Join(args, " "), err, out)
		}
		return string(out)
	}
	runWith("./build.sh", "prep", "v0.2.0", "library release")
	if !strings.Contains(string(mustRead(t, filepath.Join(dir, "CHANGELOG.md"))), "| 0.2.0 | library release |") {
		t.Fatal("library prep did not add the CHANGELOG row")
	}
	out := runWith("./build.sh", "v0.2.0", "library release", "--yes")
	for _, want := range []string{"- release the library from its tag; compile and install no utility", "==> Release a library with no cmd/<target>/main.go from its tag alone"} {
		if !strings.Contains(out, want) {
			t.Fatalf("library release output lacks %q:\n%s", want, out)
		}
	}
	head := strings.TrimSpace(string(gitFixtureOutput(t, dir, "rev-parse", "HEAD")))
	if got := strings.TrimSpace(string(gitFixtureOutput(t, remote, "rev-parse", "refs/tags/v0.2.0^{commit}"))); got != head {
		t.Fatalf("remote tag commit=%s want %s", got, head)
	}
	if data, err := os.ReadFile(trace); err == nil && strings.Contains(string(data), "build") {
		t.Fatalf("library release ran go build:\n%s", data)
	}
}

func TestGoBuildReadsOneModulePathInAWorkspace(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	for _, path := range []string{"build.sh", "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl"} {
		script := string(mustRead(t, filepath.Join(root, path)))
		if count := strings.Count(script, "GOWORK=off go list -m -f '{{.Path}}'"); count != 1 {
			t.Errorf("%s reads the module path with the workspace off %d times, want once", path, count)
		}
		if count := strings.Count(script, "go list -m"); count != 1 {
			t.Errorf("%s runs go list -m %d times, want only the workspace-off read", path, count)
		}
	}
}

const (
	bareIdentifierBlockStart = "# --- bare identifier scan (identical in every build script) ---\n"
	bareIdentifierBlockEnd   = "# --- end bare identifier scan ---\n"
	// The DOC block differs from the CODE block in exactly these three lines,
	// because DOC governs neither arch.md nor history.md.
	bareIdentifierDocBlockStart = "# --- bare identifier scan (the CODE block with the DOC file list) ---\n"
	bareIdentifierDocComment    = "# AGENTS.md, README.md, plan.md, and CHANGELOG.md, plus\n"
	bareIdentifierCodeComment   = "# AGENTS.md, README.md, arch.md, plan.md, history.md, and CHANGELOG.md, plus\n"
	bareIdentifierDocList       = "      AGENTS.md | README.md | plan.md | CHANGELOG.md | govna/*) ;;\n"
	bareIdentifierCodeList      = "      AGENTS.md | README.md | arch.md | plan.md | history.md | CHANGELOG.md | govna/*) ;;\n"
	bareIdentifierStepHeader    = "==> Check markdown for bare AC, AT, and IE identifiers"
	bareIdentifierCleanLine     = "    No bare AC, AT, or IE identifiers found."
)

// bareIdentifierScript names one build script that carries the shared bare
// identifier scan and the shell loader that defines its functions without
// running main.
type bareIdentifierScript struct {
	name, path, loader string
}

// bareIdentifierScripts lists the root Go build script and every canon build
// script template.
func bareIdentifierScripts() []bareIdentifierScript {
	source := "source ./build.sh\n"
	swift := "source ./build.sh\n"
	stacks := "internal/canon/assets/overlays/code/stacks/"
	return []bareIdentifierScript{
		{name: "root Go", path: "build.sh", loader: source},
		{name: "Go", path: stacks + "go/build.sh.tmpl", loader: source},
		{name: "Rust", path: stacks + "rust/build.sh.tmpl", loader: source},
		{name: "Swift", path: stacks + "swift/build.sh.tmpl", loader: swift},
		{name: "DOC", path: "internal/canon/assets/overlays/doc/files/build.sh.tmpl", loader: source},
	}
}

// bareIdentifierFinding formats one indented scan finding as the build prints it.
func bareIdentifierFinding(path string, line int, id string) string {
	return fmt.Sprintf("    %s:%d: bare identifier %s; replace it with plain words or a placeholder such as AC<N>, or move it to a place the AGENTS.md bare-identifier rules allow", path, line, id)
}

// bareIdentifierFindings returns the sorted finding lines in scan output.
func bareIdentifierFindings(output string) []string {
	var findings []string
	for line := range strings.SplitSeq(output, "\n") {
		if strings.HasPrefix(line, "    ") && strings.Contains(line, ": bare identifier ") {
			findings = append(findings, line)
		}
	}
	sort.Strings(findings)
	return findings
}

// runBareIdentifierScan runs the shared scan step from script in dir.
func runBareIdentifierScan(t *testing.T, dir string, script bareIdentifierScript) (string, error) {
	t.Helper()
	return run(t, dir, "", "-c", script.loader+"_color_init\n_bare_id_check\n")
}

func TestBareIdentifierScanIsSharedByEveryScript(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	var want string
	for _, script := range bareIdentifierScripts() {
		text := string(mustRead(t, filepath.Join(root, script.path)))
		if strings.HasSuffix(script.path, ".tmpl") {
			// A template carries only the placeholder; the scan source lives
			// in one shared fragment that the render fills per flavor.
			raw, err := os.ReadFile(filepath.Join(root, script.path))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Count(string(raw), "{{BARE_ID_SCAN}}\n") != 1 || strings.Contains(string(raw), "_bare_id_scan() {") {
				t.Errorf("%s template requires one scan placeholder and no scan source", script.name)
			}
		}
		if script.name == "DOC" {
			// Map the three DOC lines to their CODE forms, so the rest of the
			// block must match the CODE blocks exactly.
			for _, pair := range [][2]string{{bareIdentifierDocBlockStart, bareIdentifierBlockStart}, {bareIdentifierDocComment, bareIdentifierCodeComment}, {bareIdentifierDocList, bareIdentifierCodeList}} {
				if strings.Count(text, pair[0]) != 1 || strings.Contains(text, pair[1]) {
					t.Fatalf("DOC scan block requires one %q and no %q", pair[0], pair[1])
				}
				text = strings.Replace(text, pair[0], pair[1], 1)
			}
		}
		start := strings.Index(text, bareIdentifierBlockStart)
		end := strings.Index(text, bareIdentifierBlockEnd)
		if strings.Count(text, bareIdentifierBlockStart) != 1 || strings.Count(text, bareIdentifierBlockEnd) != 1 || end < start {
			t.Fatalf("%s lacks exactly one shared bare identifier scan block", script.name)
		}
		block := text[start : end+len(bareIdentifierBlockEnd)]
		if want == "" {
			want = block
		} else if block != want {
			t.Errorf("%s bare identifier scan block differs from the other build scripts", script.name)
		}
	}
}

func TestBareIdentifierScanFindsOnlyDisallowedIdentifiers(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	changelog := "# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n| 1.0.0 | AC12 shipped |\n"
	files := map[string]string{
		"README.md":                "# Widget\n\nUse `Package AC70+AC71` to release.\nUse `Package AC<N>+AC<M>` instead.\nACs, FAT32, " + "_" + "AT1, and AC1x hold none.\nThe player decodes AC3 audio.\n",
		"history.md":               "# History\n\nShipped in AT3.\n<!-- Historical: AC12 shipped this -->\n",
		"govna/notes.md":           "See AC4.\n",
		"arch.md":                  "See AT6.\n",
		"docs/guide.md":            "# Guide\n\nSupports IE11.\n",
		"index.md":                 "Published under AT7.\n",
		"life/prompt-cards.md":     "Copy video, AC3 audio at 640k.\n",
		"govna/ac-template.md":     "**AT1** [Automated]\n\nSee IE2.\n",
		"govna/ac81-example.md":    "# AC81 Example\n",
		"plan.md":                  "# Plan\n\n- IE5: Explore a scan; see AC3 and IE9.\nNext: IE5.\n",
		"CHANGELOG.md":             changelog,
		"internal/x/testdata/g.md": "AC1 fixture\n",
		"tests/fixtures/f.md":      "AC2 fixture\n",
	}
	shared := []string{
		bareIdentifierFinding("README.md", 3, "AC70"),
		bareIdentifierFinding("README.md", 3, "AC71"),
		bareIdentifierFinding("history.md", 3, "AT3"),
		bareIdentifierFinding("README.md", 6, "AC3"),
		bareIdentifierFinding("govna/notes.md", 1, "AC4"),
		bareIdentifierFinding("arch.md", 1, "AT6"),
		bareIdentifierFinding("govna/ac-template.md", 3, "IE2"),
		bareIdentifierFinding("plan.md", 3, "AC3"),
	}
	untracked := bareIdentifierFinding("govna/draft.md", 1, "AT9")
	child := []string{
		bareIdentifierFinding("CHANGELOG.md", 6, "AC12"),
		bareIdentifierFinding("govna/ac81-example.md", 1, "AC81"),
		bareIdentifierFinding("govna/ac-template.md", 1, "AT1"),
		bareIdentifierFinding("plan.md", 3, "IE5"),
		bareIdentifierFinding("plan.md", 3, "IE9"),
		bareIdentifierFinding("plan.md", 4, "IE5"),
		bareIdentifierFinding("history.md", 4, "AC12"),
	}
	pointer := mustRead(t, filepath.Join(root, "internal/canon/assets/child/pointer-AGENTS.md.tmpl"))
	expect := func(t *testing.T, label, output string, err error, want []string) {
		t.Helper()
		sorted := append([]string{}, want...)
		sort.Strings(sorted)
		if got := bareIdentifierFindings(output); strings.Join(got, "\n") != strings.Join(sorted, "\n") {
			t.Fatalf("%s findings:\n%s\nwant:\n%s\noutput:\n%s", label, strings.Join(got, "\n"), strings.Join(sorted, "\n"), output)
		}
		if err == nil || !strings.Contains(output, fmt.Sprintf("bare identifier scan found %d issue(s)\n", len(want))) {
			t.Fatalf("%s scan did not fail with the count line: err=%v\n%s", label, err, output)
		}
		if !strings.HasPrefix(output, bareIdentifierStepHeader+"\n") {
			t.Fatalf("%s scan omits the step header:\n%s", label, output)
		}
	}
	// DOC governs neither arch.md nor history.md, so its scan skips both.
	docOnly := func(findings []string) []string {
		var kept []string
		for _, finding := range findings {
			if !strings.HasPrefix(finding, "    arch.md:") && !strings.HasPrefix(finding, "    history.md:") {
				kept = append(kept, finding)
			}
		}
		return kept
	}
	for _, script := range bareIdentifierScripts() {
		t.Run(script.name, func(t *testing.T) {
			shared, child := shared, child
			if script.name == "DOC" {
				shared, child = docOnly(shared), docOnly(child)
			}
			tooling := mustRead(t, filepath.Join(root, script.path))
			write := func(dir string, extra map[string]string) {
				writeBuildFixture(t, filepath.Join(dir, "build.sh"), tooling, 0o755)
				for path, body := range files {
					writeBuildFixture(t, filepath.Join(dir, filepath.FromSlash(path)), []byte(body), 0o644)
				}
				for path, body := range extra {
					writeBuildFixture(t, filepath.Join(dir, filepath.FromSlash(path)), []byte(body), 0o644)
				}
			}

			repo := t.TempDir()
			write(repo, map[string]string{".gitignore": "govna/ignored.md\n", "govna/ignored.md": "AT8 ignored\n"})
			gitFixture(t, repo, "init", "-q")
			gitFixture(t, repo, "add", "-A")
			writeBuildFixture(t, filepath.Join(repo, "govna", "draft.md"), []byte("AT9 note\n"), 0o644)
			// A link outside governed Markdown counts by its own path, so the
			// scan skips it even though it points at a governed file.
			if err := os.Symlink("README.md", filepath.Join(repo, "readme-link.md")); err != nil {
				t.Fatal(err)
			}
			out, err := runBareIdentifierScan(t, repo, script)
			expect(t, "git repository", out, err, append(append([]string{}, shared...), untracked))

			writeBuildFixture(t, filepath.Join(repo, "AGENTS.md"), pointer, 0o644)
			out, err = runBareIdentifierScan(t, repo, script)
			expect(t, "child repository", out, err, append(append(append([]string{}, shared...), untracked), child...))
			if err := os.Remove(filepath.Join(repo, "AGENTS.md")); err != nil {
				t.Fatal(err)
			}

			plain := t.TempDir()
			write(plain, nil)
			out, err = runBareIdentifierScan(t, plain, script)
			expect(t, "directory outside Git", out, err, shared)

			clean := map[string]string{
				"README.md":            "# Widget\n\nUse `Package AC<N>+AC<M>` instead.\nACs, FAT32, " + "_" + "AT1, and AC1x hold none.\n",
				"history.md":           "# History\n\n<!-- Historical: AC12 shipped this -->\n",
				"govna/ac-template.md": "**AT1** [Automated]\n",
				"govna/notes.md":       "See the note.\n",
				"arch.md":              "# Architecture\n",
				"plan.md":              "# Plan\n\n- IE5: Explore a scan after IE9.\nNext: IE5.\n",
				"govna/draft.md":       "A note\n",
			}
			for path, body := range clean {
				writeBuildFixture(t, filepath.Join(repo, filepath.FromSlash(path)), []byte(body), 0o644)
			}
			out, err = runBareIdentifierScan(t, repo, script)
			if err != nil || !strings.Contains(out, bareIdentifierCleanLine+"\n") || len(bareIdentifierFindings(out)) != 0 {
				t.Fatalf("clean scan: err=%v\n%s", err, out)
			}
		})
	}
}

func TestBareIdentifierScanRunsBeforeFormatting(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ stack, header string }{
		{stack: "Rust", header: "==> Check Rust formatting"},
		{stack: "Swift", header: "==> Check Swift formatting"},
	} {
		t.Run(tc.stack, func(t *testing.T) {
			files, err := canon.Render(canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: tc.stack})
			if err != nil {
				t.Fatal(err)
			}
			var script string
			for _, file := range files {
				if file.Path == "build.sh" {
					script = string(file.Content)
				}
			}
			header := "  printf '%s\\n' \"$(yel7 '" + tc.header + "')\"\n"
			guarded := "  _bare_id_check || return 1\n  _plan_check || return 1\n  printf '\\n'\n" + header
			if count := strings.Count(script, header); count == 0 || strings.Count(script, guarded) != count {
				t.Fatalf("%s: %d formatting step(s), %d preceded by the bare identifier scan", tc.stack, count, strings.Count(script, guarded))
			}
		})
	}
}

func TestPrepStopsOnBareIdentifierBeforeAnyWrite(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	changelog := "# Changelog\n\n| Version | Summary |\n|---------|---------|\n| Unreleased | |\n"
	for _, script := range bareIdentifierScripts() {
		t.Run(script.name, func(t *testing.T) {
			dir := t.TempDir()
			writeBuildFixture(t, filepath.Join(dir, "build.sh"), mustRead(t, filepath.Join(root, script.path)), 0o755)
			writeBuildFixture(t, filepath.Join(dir, "CHANGELOG.md"), []byte(changelog), 0o644)
			writeBuildFixture(t, filepath.Join(dir, "plan.md"), []byte("# Plan\n\nShipped in AC12.\n"), 0o644)
			writeBuildFixture(t, filepath.Join(dir, "life", "prompt-cards.md"), []byte("Copy video, AC3 audio at 640k.\n"), 0o644)
			writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte("module example.com/widget\n\ngo 1.27.0\n"), 0o644)
			gitFixture(t, dir, "init", "-q")
			gitFixture(t, dir, "add", "-A")
			gitFixture(t, dir, "-c", "user.email=fixture@example.invalid", "-c", "user.name=Fixture", "commit", "-qm", "fixture")
			before := string(gitFixtureOutput(t, dir, "status", "--porcelain"))
			for _, args := range [][]string{{"prep", "v1.0.0", "Fix docs"}, {"prep", "-n", "v1.0.0", "Fix docs"}} {
				out, err := run(t, dir, "", append([]string{"./build.sh"}, args...)...)
				if err == nil {
					t.Fatalf("%v passed with a bare identifier in plan.md:\n%s", args, out)
				}
				if !strings.Contains(out, bareIdentifierFinding("plan.md", 3, "AC12")+"\n") || !strings.Contains(out, "bare identifier scan found 1 issue(s)\n") {
					t.Fatalf("%v output omits the finding:\n%s", args, out)
				}
				if strings.Contains(out, "./build.sh v1.0.0") {
					t.Fatalf("%v reported a release command after the finding:\n%s", args, out)
				}
				if after := string(gitFixtureOutput(t, dir, "status", "--porcelain")); after != before {
					t.Fatalf("%v changed the repository: before=%q after=%q", args, before, after)
				}
			}
			writeBuildFixture(t, filepath.Join(dir, "plan.md"), []byte("# Plan\n"), 0o644)
			out, _ := run(t, dir, "", "./build.sh", "prep", "-n", "v1.0.0", "Fix docs")
			if !strings.Contains(out, bareIdentifierCleanLine+"\n") {
				t.Fatalf("prep scan rejected a content entry outside governed Markdown:\n%s", out)
			}
		})
	}
}

func TestRenderedProfilesHaveNoBareIdentifiers(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	configs := []canon.Config{{Flavor: canon.Doc, RepoName: "handbook"}}
	for _, stack := range canon.Stacks() {
		config := canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: stack}
		if stack == "Go" {
			config.ModulePath = "example.com/widget"
		}
		configs = append(configs, config)
	}
	for _, config := range configs {
		name := string(config.Flavor) + "/" + config.Stack
		t.Run(name, func(t *testing.T) {
			files, err := canon.Render(config)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			for _, file := range files {
				writeBuildFixture(t, filepath.Join(dir, filepath.FromSlash(file.Path)), file.Content, 0o755)
			}
			script := bareIdentifierScript{name: name, loader: "source ./build.sh\n"}
			if config.Stack == "Swift" {
				script.loader = "source ./build.sh\n"
			}
			out, err := runBareIdentifierScan(t, dir, script)
			if err != nil || !strings.Contains(out, bareIdentifierCleanLine+"\n") {
				t.Fatalf("rendered %s holds bare identifiers: %v\n%s", name, err, out)
			}
		})
	}
	for _, path := range []string{
		"internal/canon/assets/overlays/code/files/README.md.tmpl",
		"internal/canon/assets/overlays/doc/files/README.md.tmpl",
		"internal/canon/assets/overlays/code/files/arch.md.tmpl",
		"README.md",
		"arch.md",
	} {
		text := string(mustRead(t, filepath.Join(root, path)))
		if strings.Contains(text, "Package AC70+AC71") || !strings.Contains(text, "`Package AC<N>+AC<M>`") {
			t.Errorf("%s does not use the placeholder named-batch example", path)
		}
	}
}

// noPackageProfile names one stack whose rendered build.sh a no-package test
// runs: its manifest, a source file that ends the no-package state, the
// failure that source file causes, the skip notice, and its toolchain.
type noPackageProfile struct {
	stack     string
	manifest  string
	source    string
	missing   string
	notice    string
	toolchain []string
}

func noPackageProfiles() []noPackageProfile {
	return []noPackageProfile{
		{stack: "Go", manifest: "go.mod", source: "main.go",
			missing:   "build: go.mod is missing; run go mod init <module-path> and retry",
			notice:    "==> Skip Go steps: no .go files yet",
			toolchain: []string{"go", "gofmt", "staticcheck"}},
		{stack: "Rust", manifest: "Cargo.toml", source: "main.rs",
			missing:   "build: inspect Cargo targets: Cargo.toml is missing; restore the root manifest and retry",
			notice:    "==> Skip Rust steps: no Cargo.toml and no .rs files yet",
			toolchain: []string{"cargo", "rustc", "rustup", "rustfmt", "rustdoc", "clippy-driver"}},
		{stack: "Swift", manifest: "Package.swift", source: "main.swift",
			missing:   "build: Package.swift is missing; run from the Swift package root",
			notice:    "==> Skip Swift steps: no Package.swift and no .swift files yet",
			toolchain: []string{"swift", "swiftc", "xcrun", "sourcekit-lsp"}},
	}
}

// toolchainFreePath returns a PATH of one directory that links every command
// on the current PATH except the named toolchain commands and any command that
// starts with one of those names plus a dash.
func toolchainFreePath(t *testing.T, toolchain []string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	excluded := func(name string) bool {
		for _, tool := range toolchain {
			if name == tool || strings.HasPrefix(name, tool+"-") {
				return true
			}
		}
		return false
	}
	seen := map[string]bool{}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			if seen[name] || excluded(name) {
				continue
			}
			info, err := os.Stat(filepath.Join(dir, name))
			if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
				continue
			}
			seen[name] = true
			if err := os.Symlink(filepath.Join(dir, name), filepath.Join(bin, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	return bin
}

// writeNoPackageFixture renders one stack's Govna files into a new Git
// repository with one commit and no stack manifest or source file.
func writeNoPackageFixture(t *testing.T, p noPackageProfile) string {
	t.Helper()
	dir := t.TempDir()
	files, err := canon.Render(canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: p.stack, ModulePath: "example.com/widget"})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		mode := os.FileMode(0o644)
		if strings.HasSuffix(file.Path, ".sh") {
			mode = 0o755
		}
		writeBuildFixture(t, filepath.Join(dir, filepath.FromSlash(file.Path)), file.Content, mode)
	}
	gitFixture(t, dir, "init", "-q")
	gitFixture(t, dir, "config", "user.name", "Fixture")
	gitFixture(t, dir, "config", "user.email", "fixture@example.com")
	gitFixture(t, dir, "add", ".")
	gitFixture(t, dir, "commit", "-qm", "adopt Govna")
	return dir
}

// runNoPackageBuild runs build.sh in dir with PATH set to path.
func runNoPackageBuild(t *testing.T, dir, path string, args ...string) (string, error) {
	t.Helper()
	tmpRoot := filepath.Join(t.TempDir(), "tmp")
	if err := os.MkdirAll(tmpRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bash5, append([]string{"./build.sh"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(environWithout("PATH", "GOVNA_PREP_VALIDATION_TOKEN"), "NO_COLOR=1", "TERM=dumb", "TMPDIR="+tmpRoot, "PATH="+path)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestNoPackageBuildSkipsStackStepsWithoutToolchain(t *testing.T) {
	t.Parallel()
	for _, p := range noPackageProfiles() {
		t.Run(p.stack, func(t *testing.T) {
			dir := writeNoPackageFixture(t, p)
			out, err := runNoPackageBuild(t, dir, toolchainFreePath(t, p.toolchain))
			if err != nil {
				t.Fatalf("no-package build failed: %v\n%s", err, out)
			}
			if got := strings.Count(out, p.notice); got != 1 {
				t.Fatalf("notice %q printed %d times, want 1:\n%s", p.notice, got, out)
			}
			wants := []string{"==> Check markdown for bare AC, AT, and IE identifiers"}
			if p.stack == "Go" {
				wants = append(wants, "==> Check markdown for nested fence issues")
			}
			for _, want := range wants {
				if !strings.Contains(out, want) {
					t.Fatalf("no-package build skipped %q:\n%s", want, out)
				}
			}
		})
	}
}

func TestNoPackageBuildFailsWhenStackSourceExists(t *testing.T) {
	t.Parallel()
	for _, p := range noPackageProfiles() {
		t.Run(p.stack, func(t *testing.T) {
			dir := writeNoPackageFixture(t, p)
			writeBuildFixture(t, filepath.Join(dir, p.source), []byte("// source\n"), 0o644)
			path := toolchainFreePath(t, p.toolchain)
			if p.stack == "Swift" {
				// Swift checks its toolchain before its manifest, so a stand-in
				// Swift 6 lets the manifest check run.
				fake := filepath.Join(t.TempDir(), "fakebin")
				writeBuildFixture(t, filepath.Join(fake, "swift"), []byte("#!/bin/sh\necho 'Swift version 6.1'\n"), 0o755)
				path = fake + string(os.PathListSeparator) + path
			}
			out, err := runNoPackageBuild(t, dir, path)
			if err == nil {
				t.Fatalf("build passed with %s and no %s:\n%s", p.source, p.manifest, out)
			}
			if !strings.Contains(out, p.missing) {
				t.Fatalf("build output lacks %q:\n%s", p.missing, out)
			}
			if strings.Contains(out, p.notice) {
				t.Fatalf("build printed the no-package notice with %s present:\n%s", p.source, out)
			}
		})
	}
}

func TestNoPackageBuildIgnoresIgnoredStackSource(t *testing.T) {
	t.Parallel()
	for _, p := range noPackageProfiles() {
		t.Run(p.stack, func(t *testing.T) {
			dir := writeNoPackageFixture(t, p)
			writeBuildFixture(t, filepath.Join(dir, ".git", "info", "exclude"), []byte("scratch/\n"), 0o644)
			writeBuildFixture(t, filepath.Join(dir, "scratch", p.source), []byte("// ignored\n"), 0o644)
			out, err := runNoPackageBuild(t, dir, toolchainFreePath(t, p.toolchain))
			if err != nil {
				t.Fatalf("build failed on an ignored %s: %v\n%s", p.source, err, out)
			}
			if !strings.Contains(out, p.notice) {
				t.Fatalf("build lacks the no-package notice:\n%s", out)
			}
		})
	}
}

func TestNoPackagePrepAndReleaseRunWithoutManifestOrToolchain(t *testing.T) {
	t.Parallel()
	const version, message = "v0.1.0", "AC1 adopt Govna"
	for _, p := range noPackageProfiles() {
		t.Run(p.stack, func(t *testing.T) {
			dir := writeNoPackageFixture(t, p)
			acFile := filepath.Join(dir, "govna", "ac1-adopt-govna.md")
			writeBuildFixture(t, acFile, []byte("# AC1 Adopt Govna\n\n## Status\n\n`PENDING` — awaiting Package.\n"), 0o644)
			gitFixture(t, dir, "add", ".")
			gitFixture(t, dir, "commit", "-qm", "draft adoption")
			path := toolchainFreePath(t, p.toolchain)

			out, err := runNoPackageBuild(t, dir, path, "prep", version, message)
			if err != nil {
				t.Fatalf("no-package prep failed: %v\n%s", err, out)
			}
			changelog := string(mustRead(t, filepath.Join(dir, "CHANGELOG.md")))
			if !strings.Contains(changelog, "| "+message+" |") {
				t.Fatalf("prep did not insert the CHANGELOG row:\n%s", changelog)
			}
			if _, err := os.Stat(acFile); !os.IsNotExist(err) {
				t.Fatalf("prep kept the released AC file: %v", err)
			}
			if _, err := os.Stat(filepath.Join(dir, p.manifest)); !os.IsNotExist(err) {
				t.Fatalf("prep created %s: %v", p.manifest, err)
			}
			if p.stack == "Rust" && !strings.Contains(out, "Cargo.toml: absent; no version to update") {
				t.Fatalf("Rust prep lacks the absent-manifest line:\n%s", out)
			}

			remote := filepath.Join(t.TempDir(), "origin.git")
			if err := os.MkdirAll(remote, 0o755); err != nil {
				t.Fatal(err)
			}
			gitFixture(t, remote, "init", "--bare", "-q")
			gitFixture(t, dir, "remote", "add", "origin", remote)
			gitFixture(t, dir, "push", "-qu", "origin", "HEAD")
			out, err = runNoPackageBuild(t, dir, path, version, message, "--yes")
			if err != nil {
				t.Fatalf("no-package release failed: %v\n%s", err, out)
			}
			refs := remoteRefs(t, remote)
			if !strings.Contains(refs, "refs/tags/"+version+" ") {
				t.Fatalf("release did not push tag %s:\n%s", version, refs)
			}
			if subject := strings.TrimSpace(string(gitFixtureOutput(t, dir, "log", "-1", "--format=%s"))); subject != message {
				t.Fatalf("release commit subject = %q, want %q", subject, message)
			}
		})
	}
}

// goModOnlyContent is the go.mod that go mod init writes before any Go code.
const goModOnlyContent = "module example.com/widget\n\ngo 1.24\n"

// goModOnlyScripts names the Go build scripts that a go.mod-only test runs:
// the rendered template and the self-hosted root copy.
func goModOnlyScripts(t *testing.T) map[string][]byte {
	t.Helper()
	return map[string][]byte{
		"rendered": nil,
		"root":     mustRead(t, filepath.Join(repoRoot(t), "build.sh")),
	}
}

// writeGoModOnlyFixture renders the Go profile into a Git repository, swaps in
// script when it is not nil, and commits a go.mod with no .go file.
func writeGoModOnlyFixture(t *testing.T, script []byte) (string, noPackageProfile) {
	t.Helper()
	p := noPackageProfiles()[0]
	dir := writeNoPackageFixture(t, p)
	if script != nil {
		writeBuildFixture(t, filepath.Join(dir, "build.sh"), script, 0o755)
	}
	writeBuildFixture(t, filepath.Join(dir, "go.mod"), []byte(goModOnlyContent), 0o644)
	gitFixture(t, dir, "add", ".")
	gitFixture(t, dir, "commit", "-qm", "go mod init")
	return dir, p
}

func TestGoBuildSkipsGoStepsWithGoModAndNoGoFile(t *testing.T) {
	t.Parallel()
	for name, script := range goModOnlyScripts(t) {
		t.Run(name, func(t *testing.T) {
			dir, p := writeGoModOnlyFixture(t, script)
			out, err := runNoPackageBuild(t, dir, toolchainFreePath(t, p.toolchain))
			if err != nil {
				t.Fatalf("build with go.mod and no .go file failed: %v\n%s", err, out)
			}
			if got := strings.Count(out, p.notice); got != 1 {
				t.Fatalf("notice %q printed %d times, want 1:\n%s", p.notice, got, out)
			}
			for _, want := range []string{
				"==> Check markdown for nested fence issues",
				"==> Check markdown for bare AC, AT, and IE identifiers",
			} {
				if !strings.Contains(out, want) {
					t.Fatalf("build skipped %q:\n%s", want, out)
				}
			}
		})
	}
}

func TestGoBuildRefusesTargetWithGoModAndNoGoFile(t *testing.T) {
	t.Parallel()
	const refusal = "build: no Go package exists yet; run build without target names"
	for name, script := range goModOnlyScripts(t) {
		t.Run(name, func(t *testing.T) {
			dir, p := writeGoModOnlyFixture(t, script)
			out, err := runNoPackageBuild(t, dir, toolchainFreePath(t, p.toolchain), "widget")
			if code := buildExitCode(t, err); code != 2 {
				t.Fatalf("build widget exit = %d, want 2:\n%s", code, out)
			}
			if !strings.Contains(out, refusal) {
				t.Fatalf("build output lacks %q:\n%s", refusal, out)
			}
		})
	}
}

func TestGoBuildRunsGoStepsWithGoModAndGoFile(t *testing.T) {
	t.Parallel()
	for name, script := range goModOnlyScripts(t) {
		t.Run(name, func(t *testing.T) {
			dir, p := writeGoModOnlyFixture(t, script)
			writeBuildFixture(t, filepath.Join(dir, p.source), []byte("package main\n\nfunc main() {}\n"), 0o644)
			out, err := runNoPackageBuild(t, dir, toolchainFreePath(t, p.toolchain))
			if err == nil {
				t.Fatalf("build passed with %s and no Go toolchain:\n%s", p.source, out)
			}
			if strings.Contains(out, p.notice) {
				t.Fatalf("build printed the no-package notice with %s present:\n%s", p.source, out)
			}
		})
	}
}

func TestGoPrepAndReleaseRunWithGoModAndNoGoFile(t *testing.T) {
	t.Parallel()
	const version, message = "v0.1.0", "AC1 adopt Govna"
	dir, p := writeGoModOnlyFixture(t, nil)
	acFile := filepath.Join(dir, "govna", "ac1-adopt-govna.md")
	writeBuildFixture(t, acFile, []byte("# AC1 Adopt Govna\n\n## Status\n\n`PENDING` — awaiting Package.\n"), 0o644)
	gitFixture(t, dir, "add", ".")
	gitFixture(t, dir, "commit", "-qm", "draft adoption")
	path := toolchainFreePath(t, p.toolchain)

	out, err := runNoPackageBuild(t, dir, path, "prep", version, message)
	if err != nil {
		t.Fatalf("prep with go.mod and no .go file failed: %v\n%s", err, out)
	}
	if changelog := string(mustRead(t, filepath.Join(dir, "CHANGELOG.md"))); !strings.Contains(changelog, "| "+message+" |") {
		t.Fatalf("prep did not insert the CHANGELOG row:\n%s", changelog)
	}
	if _, err := os.Stat(acFile); !os.IsNotExist(err) {
		t.Fatalf("prep kept the released AC file: %v", err)
	}
	if got := string(mustRead(t, filepath.Join(dir, "go.mod"))); got != goModOnlyContent {
		t.Fatalf("prep changed go.mod:\n%s", got)
	}

	remote := filepath.Join(t.TempDir(), "origin.git")
	if err := os.MkdirAll(remote, 0o755); err != nil {
		t.Fatal(err)
	}
	gitFixture(t, remote, "init", "--bare", "-q")
	gitFixture(t, dir, "remote", "add", "origin", remote)
	gitFixture(t, dir, "push", "-qu", "origin", "HEAD")
	out, err = runNoPackageBuild(t, dir, path, version, message, "--yes")
	if err != nil {
		t.Fatalf("release with go.mod and no .go file failed: %v\n%s", err, out)
	}
	if refs := remoteRefs(t, remote); !strings.Contains(refs, "refs/tags/"+version+" ") {
		t.Fatalf("release did not push tag %s:\n%s", version, refs)
	}
	if subject := strings.TrimSpace(string(gitFixtureOutput(t, dir, "log", "-1", "--format=%s"))); subject != message {
		t.Fatalf("release commit subject = %q, want %q", subject, message)
	}
}

// markdownModeNotice is the line that a Markdown-only build prints before its checks.
const markdownModeNotice = "==> Markdown checks only; run ./build.sh before Package"

// markdownModeProfiles returns the supported CODE profiles for Markdown-only builds.
func markdownModeProfiles() []noPackageProfile {
	return noPackageProfiles()
}

// writeMarkdownModeFixture renders one stack into a Git repository and commits
// its manifest, when the stack has one, and one source file.
func writeMarkdownModeFixture(t *testing.T, p noPackageProfile) string {
	t.Helper()
	dir := writeNoPackageFixture(t, p)
	if p.manifest != "" {
		writeBuildFixture(t, filepath.Join(dir, p.manifest), []byte("# manifest\n"), 0o644)
	}
	writeBuildFixture(t, filepath.Join(dir, p.source), []byte("// source\n"), 0o644)
	gitFixture(t, dir, "add", ".")
	gitFixture(t, dir, "commit", "-qm", "add source")
	return dir
}

// appendFixtureLine appends one line to a fixture file, creating it when absent.
func appendFixtureLine(t *testing.T, path, line string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(line + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// buildExitCode returns the exit status of a finished build command.
func buildExitCode(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		return 0
	}
	exitErr, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("build did not run: %v", err)
	}
	return exitErr.ExitCode()
}

func TestMarkdownBuildRunsOnlyMarkdownChecksWithoutToolchain(t *testing.T) {
	t.Parallel()
	for _, p := range markdownModeProfiles() {
		t.Run(p.stack, func(t *testing.T) {
			dir := writeMarkdownModeFixture(t, p)
			appendFixtureLine(t, filepath.Join(dir, "README.md"), "One more line.")
			path := toolchainFreePath(t, p.toolchain)
			for _, flag := range []string{"--markdown", "-m"} {
				out, err := runNoPackageBuild(t, dir, path, flag)
				if code := buildExitCode(t, err); code != 0 {
					t.Fatalf("%s exited %d:\n%s", flag, code, out)
				}
				if got := strings.Count(out, markdownModeNotice); got != 1 {
					t.Fatalf("%s printed the Markdown notice %d times, want 1:\n%s", flag, got, out)
				}
				if !strings.Contains(out, "==> Check markdown for bare AC, AT, and IE identifiers") {
					t.Fatalf("%s skipped the identifier check:\n%s", flag, out)
				}
				for _, unwanted := range []string{"To release, run", "Skip " + p.stack + " steps"} {
					if strings.Contains(out, unwanted) {
						t.Fatalf("%s printed %q:\n%s", flag, unwanted, out)
					}
				}
			}
			out, err := runNoPackageBuild(t, dir, path, "--help")
			if code := buildExitCode(t, err); code != 0 || !strings.Contains(out, "-m, --markdown") {
				t.Fatalf("--help exited %d without -m, --markdown:\n%s", code, out)
			}
		})
	}
}

func TestMarkdownBuildRefusesNonMarkdownChange(t *testing.T) {
	t.Parallel()
	for _, p := range markdownModeProfiles() {
		t.Run(p.stack, func(t *testing.T) {
			path := toolchainFreePath(t, p.toolchain)
			cases := []struct {
				name, changed string
				change        func(dir string)
			}{
				{"edited source", p.source, func(dir string) { appendFixtureLine(t, filepath.Join(dir, p.source), "// edit") }},
				{"untracked file", "notes.txt", func(dir string) { appendFixtureLine(t, filepath.Join(dir, "notes.txt"), "note") }},
				// Git quotes a name with a control character, so a name that
				// ends in a newline cannot pass as a .md path.
				{"name ending in a newline", `"notes.md\n"`, func(dir string) { appendFixtureLine(t, filepath.Join(dir, "notes.md\n"), "note") }},
			}
			for _, c := range cases {
				dir := writeMarkdownModeFixture(t, p)
				appendFixtureLine(t, filepath.Join(dir, "README.md"), "One more line.")
				c.change(dir)
				out, err := runNoPackageBuild(t, dir, path, "--markdown")
				if code := buildExitCode(t, err); code != 1 {
					t.Fatalf("%s: exited %d, want 1:\n%s", c.name, code, out)
				}
				want := "build: --markdown covers Markdown-only changes; " + c.changed + " changed; run ./build.sh"
				if !strings.Contains(out, want) {
					t.Fatalf("%s: output lacks %q:\n%s", c.name, want, out)
				}
				if strings.Contains(out, markdownModeNotice) {
					t.Fatalf("%s: printed the Markdown notice:\n%s", c.name, out)
				}
			}
			dir := writeMarkdownModeFixture(t, p)
			if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
				t.Fatal(err)
			}
			out, err := runNoPackageBuild(t, dir, path, "--markdown")
			if code := buildExitCode(t, err); code != 1 || !strings.Contains(out, "build: --markdown needs a Git work tree; run ./build.sh") {
				t.Fatalf("outside Git: exited %d:\n%s", code, out)
			}
		})
	}
}

func TestMarkdownBuildFailsOnBareIdentifierAndRefusesTargets(t *testing.T) {
	t.Parallel()
	for _, p := range markdownModeProfiles() {
		t.Run(p.stack, func(t *testing.T) {
			path := toolchainFreePath(t, p.toolchain)
			dir := writeMarkdownModeFixture(t, p)
			appendFixtureLine(t, filepath.Join(dir, "plan.md"), "- See AC12 for the change.")
			out, err := runNoPackageBuild(t, dir, path, "--markdown")
			if code := buildExitCode(t, err); code != 1 {
				t.Fatalf("bare identifier: exited %d, want 1:\n%s", code, out)
			}
			dir = writeMarkdownModeFixture(t, p)
			out, err = runNoPackageBuild(t, dir, path, "--markdown", "widget")
			if code := buildExitCode(t, err); code != 2 {
				t.Fatalf("target: exited %d, want 2:\n%s", code, out)
			}
			if !strings.Contains(out, "build: --markdown checks the whole repository; run it without target names") {
				t.Fatalf("target: output lacks the refusal:\n%s", out)
			}
		})
	}
}

func TestMarkdownBuildRunsInNoPackageState(t *testing.T) {
	t.Parallel()
	for _, p := range noPackageProfiles() {
		t.Run(p.stack, func(t *testing.T) {
			dir := writeNoPackageFixture(t, p)
			appendFixtureLine(t, filepath.Join(dir, "README.md"), "One more line.")
			out, err := runNoPackageBuild(t, dir, toolchainFreePath(t, p.toolchain), "-m")
			if code := buildExitCode(t, err); code != 0 || !strings.Contains(out, markdownModeNotice) {
				t.Fatalf("no-package Markdown build exited %d:\n%s", code, out)
			}
		})
	}
}

func TestBuildRefusesUnsupportedOptionNamingEveryBuildFlag(t *testing.T) {
	t.Parallel()
	for _, p := range markdownModeProfiles() {
		t.Run(p.stack, func(t *testing.T) {
			dir := writeMarkdownModeFixture(t, p)
			out, err := runNoPackageBuild(t, dir, toolchainFreePath(t, p.toolchain), "--bogus")
			if code := buildExitCode(t, err); code != 2 {
				t.Fatalf("exited %d, want 2:\n%s", code, out)
			}
			for _, want := range []string{"unsupported option", "--verbose", "-m, --markdown"} {
				if !strings.Contains(out, want) {
					t.Fatalf("output lacks %q:\n%s", want, out)
				}
			}
		})
	}
}

// gitMetadataSnapshot reads Git file types, modes, link targets, and contents without timestamps.
func gitMetadataSnapshot(t *testing.T, dir string) string {
	t.Helper()
	return pathSnapshot(t, filepath.Join(dir, ".git"))
}

// pathSnapshot reads every path under root, except the root-relative paths in
// skip and everything below them, with its file type, mode, symlink target, and
// file content; it ignores timestamps.
func pathSnapshot(t *testing.T, root string, skip ...string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if slices.Contains(skip, rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%s %s", rel, info.Mode())
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(&b, " -> %s", target)
		case info.Mode().IsRegular():
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(&b, " %x", sha256.Sum256(content))
		}
		b.WriteString("\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestOrdinaryBuildsLeaveGitMetadataUnchanged(t *testing.T) {
	t.Parallel()
	for _, p := range markdownModeProfiles() {
		t.Run(p.stack, func(t *testing.T) {
			dir := writeNoPackageFixture(t, p)
			path := toolchainFreePath(t, p.toolchain)
			appendFixtureLine(t, filepath.Join(dir, "README.md"), "One more line.")
			appendFixtureLine(t, filepath.Join(dir, "notes.md"), "Untracked note.")
			runs := []struct {
				name string
				args []string
				code int
			}{
				{"full build", nil, 0},
				{"Markdown pass", []string{"--markdown"}, 0},
				{"refused targeted build", []string{"widget"}, 2},
			}
			for _, r := range runs {
				before := gitMetadataSnapshot(t, dir)
				out, err := runNoPackageBuild(t, dir, path, r.args...)
				if code := buildExitCode(t, err); code != r.code {
					t.Fatalf("%s: exited %d, want %d:\n%s", r.name, code, r.code, out)
				}
				if after := gitMetadataSnapshot(t, dir); after != before {
					t.Fatalf("%s changed Git metadata:\nbefore:\n%s\nafter:\n%s", r.name, before, after)
				}
			}
			appendFixtureLine(t, filepath.Join(dir, "notes.txt"), "Untracked text.")
			before := gitMetadataSnapshot(t, dir)
			out, err := runNoPackageBuild(t, dir, path, "--markdown")
			if code := buildExitCode(t, err); code != 1 {
				t.Fatalf("Markdown refusal: exited %d, want 1:\n%s", code, out)
			}
			if after := gitMetadataSnapshot(t, dir); after != before {
				t.Fatalf("Markdown refusal changed Git metadata:\nbefore:\n%s\nafter:\n%s", before, after)
			}
		})
	}
}

// bashGateLine is the first line of the Bash version check that every build
// script runs before any other code.
const bashGateLine = `if [ "${BASH_VERSINFO[0]}" -lt 5 ]; then`

// TestBuildScriptsStopOnOldBash checks that every rendered build script and
// the root one stop under a Bash older than 5.0 with the install hint, run no
// step, and change no file, and that under Bash 5 they can be sourced without
// running main.
func TestBuildScriptsStopOnOldBash(t *testing.T) {
	t.Parallel()
	scripts := map[string]string{"root": string(mustRead(t, filepath.Join(repoRoot(t), "build.sh")))}
	for _, stack := range canon.Stacks() {
		files, err := canon.Render(canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: stack, ModulePath: "example.com/widget"})
		if err != nil {
			t.Fatal(err)
		}
		scripts[stack] = renderedFile(t, files, "build.sh")
	}
	files, err := canon.Render(canon.Config{Flavor: canon.Doc, RepoName: "handbook"})
	if err != nil {
		t.Fatal(err)
	}
	scripts["DOC"] = renderedFile(t, files, "build.sh")
	old := "/bin/bash"
	version, err := exec.Command(old, "-c", `printf '%s %s' "${BASH_VERSINFO[0]}" "$BASH_VERSION"`).Output()
	majorText, oldVersion, _ := strings.Cut(string(version), " ")
	major, convErr := strconv.Atoi(majorText)
	oldBash := err == nil && convErr == nil && major < 5
	wantMessage := "build.sh: needs Bash 5.0 or later; this is Bash " + oldVersion + " (" + old + ")."
	for name, script := range scripts {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if strings.Count(script, bashGateLine) != 1 || strings.Index(script, bashGateLine) > strings.Index(script, "set -euo pipefail") {
				t.Fatalf("%s build.sh lacks one Bash version check before its first command", name)
			}
			dir := t.TempDir()
			writeBuildFixture(t, filepath.Join(dir, "build.sh"), []byte(script), 0o755)
			gitFixture(t, dir, "init", "-q")
			gitFixture(t, dir, "config", "user.name", "Fixture")
			gitFixture(t, dir, "config", "user.email", "fixture@example.com")
			gitFixture(t, dir, "add", ".")
			gitFixture(t, dir, "commit", "-qm", "fixture")
			sourced := exec.Command(bash5, "-c", "source ./build.sh && printf sourced")
			sourced.Dir = dir
			if out, err := sourced.CombinedOutput(); err != nil || string(out) != "sourced" {
				t.Fatalf("sourcing under Bash 5 ran more than the definitions: %v: %q", err, out)
			}
			if !oldBash {
				t.Skipf("%s is Bash 5 or later on this machine, so no older Bash can run the check", old)
			}
			for _, args := range [][]string{{"./build.sh"}, {"./build.sh", "--markdown"}} {
				cmd := exec.Command(old, args...)
				cmd.Dir = dir
				out, err := cmd.CombinedOutput()
				if buildExitCode(t, err) != 1 || !strings.Contains(string(out), wantMessage) ||
					!strings.Contains(string(out), "brew install bash") || strings.Contains(string(out), "==>") {
					t.Errorf("%v under %s: err=%v\n%s", args, old, err, out)
				}
			}
			status := exec.Command("git", "status", "--porcelain")
			status.Dir = dir
			if out, err := status.Output(); err != nil || len(out) != 0 {
				t.Fatalf("the stopped build changed files: %v %q", err, out)
			}
		})
	}
}

// TestNoDocumentPromisesBash32 checks that no rendered profile file and none of
// the documents that described the build scripts still says they target or
// stay compatible with Bash 3.2.
func TestNoDocumentPromisesBash32(t *testing.T) {
	t.Parallel()
	promise := regexp.MustCompile(`Bash 3\.2\+|[Cc]ompatible with Bash 3\.2|Targets Bash 3\.2|target Bash 3\.2`)
	texts := map[string]string{}
	for _, path := range []string{"arch.md", "govna/canon-spec.md", "build.sh", "internal/canon/assets/overlays/code/README.md", "internal/canon/assets/overlays/doc/README.md"} {
		texts[path] = string(mustRead(t, filepath.Join(repoRoot(t), path)))
	}
	configs := []canon.Config{{Flavor: canon.Doc, RepoName: "handbook"}}
	for _, stack := range canon.Stacks() {
		configs = append(configs, canon.Config{Flavor: canon.Code, RepoName: "widget", Stack: stack, ModulePath: "example.com/widget"})
	}
	for _, config := range configs {
		files, err := canon.Render(config)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			texts[string(config.Flavor)+" "+config.Stack+" "+file.Path] = string(file.Content)
		}
	}
	for name, text := range texts {
		if match := promise.FindString(text); match != "" {
			t.Errorf("%s still promises %q", name, match)
		}
	}
}

// The Codex sandbox marker and the lines that a Go build prints under it. Codex
// sets the marker to seatbelt inside its macOS sandbox.
const (
	sandboxMarker          = "CODEX_SANDBOX"
	sandboxHeading         = "==> Codex sandbox: command installs use this build's temporary folder"
	sandboxStaticcheckLine = "Codex sandbox: run ./build.sh outside the sandbox once to install staticcheck."
	sandboxClosingLine     = "Codex sandbox: installed commands were not updated; run ./build.sh outside the sandbox to install."
	staticcheckPin         = "honnef.co/go/tools/cmd/staticcheck@v0.8.2"
	// pinnedStaticcheckInfo is what go version -m prints for the pinned
	// staticcheck built by the fake toolchain's Go version.
	pinnedStaticcheckInfo = "staticcheck: go1.27.0\n\tpath\thonnef.co/go/tools/cmd/staticcheck\n\tmod\thonnef.co/go/tools\tv0.8.2\th1:fake=\n\tbuild\t-buildmode=exe"
)

// sandboxCacheLines matches the two cache lines of a build under the marker.
var sandboxCacheLines = regexp.MustCompile(`(?m)^    Go build cache: (.+)\n    staticcheck cache: (.+)\n`)

// sandboxBuildFixture is a three-utility Go build fixture with a traced fake
// toolchain. Its bin folder, home, temporary folder, and trace sit beside the
// repository folder, so a test can make each one read-only on its own.
type sandboxBuildFixture struct {
	base, dir, binDir, tmpRoot, home, trace string
	env                                     []string
}

// newSandboxBuildFixture writes the fixture for script. Its environment drops
// the marker and every inherited cache and bin setting, so each case sets its
// own.
func newSandboxBuildFixture(t *testing.T, script []byte) *sandboxBuildFixture {
	t.Helper()
	base := t.TempDir()
	f := &sandboxBuildFixture{
		base:    base,
		dir:     filepath.Join(base, "repo"),
		binDir:  filepath.Join(base, "gopath", "bin"),
		tmpRoot: filepath.Join(base, "tmp"),
		home:    filepath.Join(base, "home"),
		trace:   filepath.Join(base, "go.trace"),
	}
	writeBuildFixture(t, filepath.Join(f.dir, "build.sh"), script, 0o755)
	writeBuildFixture(t, filepath.Join(f.dir, "go.mod"), []byte("module example.com/widget\n\ngo 1.27.0\n"), 0o644)
	for utility, version := range map[string]string{"alpha": "1.0.0", "widget": "1.2.3", "zeta": "2.0.0"} {
		writeBuildFixture(t, filepath.Join(f.dir, "cmd", utility, "main.go"), []byte("package main\n\nconst programVersion = \""+version+"\"\n\nfunc main() {}\n"), 0o644)
	}
	writeBuildFixture(t, filepath.Join(f.dir, "internal/domain/domain.go"), []byte("package domain\n"), 0o644)
	fakeBin := filepath.Join(base, "fakebin")
	writeBuildFixture(t, filepath.Join(fakeBin, "go"), []byte(fakeGoScript), 0o755)
	writeBuildFixture(t, filepath.Join(fakeBin, "mv"), []byte("#!/bin/bash\nprintf 'mv %s\\n' \"$*\" >>\"$FAKE_TRACE\"\nexec /bin/mv \"$@\"\n"), 0o755)
	for _, path := range []string{f.binDir, f.tmpRoot, f.home} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f.env = append(environWithout(sandboxMarker, "GOCACHE", "STATICCHECK_CACHE", "GOBIN", "GOFLAGS", "HOME", "TMPDIR", "PATH"),
		"NO_COLOR=1",
		"TERM=dumb",
		"GOVNA_FORCE_TTY=0",
		"FAKE_CACHE_CHECK=1",
		"FAKE_GOPATH="+filepath.Dir(f.binDir),
		"FAKE_TRACE="+f.trace,
		"TMPDIR="+f.tmpRoot,
		"HOME="+f.home,
		"PATH="+fakeBin+":"+os.Getenv("PATH"),
	)
	return f
}

// build runs the fixture's build with extra environment entries and
// arguments, after it removes the traces of an earlier run.
func (f *sandboxBuildFixture) build(t *testing.T, extraEnv []string, args ...string) (string, error) {
	t.Helper()
	for _, path := range []string{f.trace, f.trace + ".env", f.trace + ".toolchain"} {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(bash5, append([]string{"./build.sh"}, args...)...)
	cmd.Dir = f.dir
	cmd.Env = append(append([]string{}, f.env...), extraEnv...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// installStaticcheck places the fake staticcheck in the bin folder and returns
// the environment entry that makes go version -m print info for it.
func (f *sandboxBuildFixture) installStaticcheck(t *testing.T, info string) string {
	t.Helper()
	writeBuildFixture(t, filepath.Join(f.binDir, "staticcheck"), []byte(fakeStaticcheckScript), 0o755)
	return "FAKE_STATICCHECK_INFO=" + info
}

// writableCaches returns environment entries for a Go build cache and a
// staticcheck cache that the build can create and write.
func (f *sandboxBuildFixture) writableCaches() (string, string, []string) {
	goCache := filepath.Join(f.base, "caches", "go")
	staticCache := filepath.Join(f.base, "caches", "staticcheck")
	return goCache, staticCache, []string{"GOCACHE=" + goCache, "STATICCHECK_CACHE=" + staticCache}
}

// traceText returns the command trace of the last build.
func (f *sandboxBuildFixture) traceText(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(f.trace)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

// tracedCommand reports whether the last build ran the traced command line.
func (f *sandboxBuildFixture) tracedCommand(t *testing.T, command string) bool {
	t.Helper()
	return slices.Contains(strings.Split(f.traceText(t), "\n"), command)
}

// envRows returns one row for each traced go or staticcheck call of the last
// build: the command, then the GOCACHE, STATICCHECK_CACHE, and GOBIN it saw.
func (f *sandboxBuildFixture) envRows(t *testing.T) [][]string {
	t.Helper()
	rows := [][]string{}
	for line := range strings.SplitSeq(strings.TrimSuffix(string(mustRead(t, f.trace+".env")), "\n"), "\n") {
		row := strings.Split(line, "\t")
		if len(row) != 4 {
			t.Fatalf("environment trace row has %d fields, want 4: %q", len(row), line)
		}
		rows = append(rows, row)
	}
	return rows
}

// binNames returns the sorted names in the bin folder, joined with commas.
func (f *sandboxBuildFixture) binNames(t *testing.T) string {
	t.Helper()
	entries, err := os.ReadDir(f.binDir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return strings.Join(names, ",")
}

// inOwnedTemp reports whether path is the named folder inside a build's own
// temporary folder under the fixture's TMPDIR.
func (f *sandboxBuildFixture) inOwnedTemp(path, name string) bool {
	return filepath.Base(path) == name && filepath.Dir(filepath.Dir(path)) == f.tmpRoot &&
		strings.HasPrefix(filepath.Base(filepath.Dir(path)), "govna-go-build.")
}

// sandboxCaches returns the Go build cache and the staticcheck cache that a
// build under the marker printed below its step heading.
func sandboxCaches(t *testing.T, out string) (string, string) {
	t.Helper()
	match := sandboxCacheLines.FindStringSubmatch(out)
	if match == nil || !strings.Contains(out, sandboxHeading+"\n    Go build cache: ") {
		t.Fatalf("build output omits the sandbox heading with both cache lines:\n%s", out)
	}
	return match[1], match[2]
}

// goBuildScripts returns the root Go build script and the rendered one.
func goBuildScripts(t *testing.T) map[string][]byte {
	t.Helper()
	root := repoRoot(t)
	return map[string][]byte{
		"root":     mustRead(t, filepath.Join(root, "build.sh")),
		"rendered": mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl")),
	}
}

// lockDir creates path and makes it read-only until the test ends.
func lockDir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o755) })
}

// skipWhenRoot skips a test that needs a read-only folder, which root can
// still write to.
func skipWhenRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root can write to a read-only folder")
	}
}

// assertNoCacheProbe fails when a cache folder still holds a writability probe.
func assertNoCacheProbe(t *testing.T, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		probes, err := filepath.Glob(filepath.Join(dir, ".govna-probe.*"))
		if err != nil {
			t.Fatal(err)
		}
		if len(probes) != 0 {
			t.Fatalf("cache probe remains: %v", probes)
		}
	}
}

// assertEmptyDir fails when dir holds any entry.
func assertEmptyDir(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("%s is not empty: %v", dir, entries)
	}
}

var sandboxFixtureUtilities = []string{"alpha", "widget", "zeta"}

// TestGoBuildUnderSandboxMarkerInstallsIntoTemporaryFolder checks a build under
// the marker whose inherited caches are read-only: it moves both caches and
// every install into its own temporary folder and leaves the bin folder alone.
func TestGoBuildUnderSandboxMarkerInstallsIntoTemporaryFolder(t *testing.T) {
	t.Parallel()
	skipWhenRoot(t)
	for name, script := range goBuildScripts(t) {
		t.Run(name, func(t *testing.T) {
			f := newSandboxBuildFixture(t, script)
			locked := filepath.Join(f.base, "locked")
			lockDir(t, locked)
			env := []string{
				sandboxMarker + "=seatbelt",
				"GOCACHE=" + filepath.Join(locked, "go"),
				"STATICCHECK_CACHE=" + filepath.Join(locked, "staticcheck"),
				f.installStaticcheck(t, pinnedStaticcheckInfo),
			}
			out, err := f.build(t, env)
			if err != nil {
				t.Fatalf("build under the marker: %v:\n%s", err, out)
			}
			goCache, staticCache := sandboxCaches(t, out)
			if !f.inOwnedTemp(goCache, "go-cache") || !f.inOwnedTemp(staticCache, "staticcheck-cache") || filepath.Dir(goCache) != filepath.Dir(staticCache) {
				t.Fatalf("cache lines do not name the build's temporary folder: %q %q", goCache, staticCache)
			}
			owned := filepath.Dir(goCache)
			headingAt := strings.Index(out, sandboxHeading)
			firstStepAt := strings.Index(out, "==> Check markdown for nested fence issues")
			if firstStepAt < 0 || headingAt > firstStepAt {
				t.Fatalf("sandbox heading does not precede the first build step:\n%s", out)
			}
			seen := map[string]bool{}
			for _, row := range f.envRows(t) {
				seen[row[0]] = true
				if row[0] == "env" {
					continue
				}
				if row[1] != goCache || row[2] != staticCache {
					t.Errorf("%s saw GOCACHE=%q STATICCHECK_CACHE=%q, want the build's temporary folder", row[0], row[1], row[2])
				}
			}
			for _, command := range []string{"vet", "test", "build", "staticcheck"} {
				if !seen[command] {
					t.Errorf("environment trace omits %s", command)
				}
			}
			if !f.tracedCommand(t, "staticcheck ./...") || seen["install"] {
				t.Fatalf("build did not run the installed staticcheck without go install:\n%s", f.traceText(t))
			}
			for _, utility := range sandboxFixtureUtilities {
				if want := "    not updated: " + filepath.Join(f.binDir, utility) + "\n"; strings.Count(out, want) != 1 {
					t.Errorf("build output does not hold %q once:\n%s", want, out)
				}
			}
			if !strings.Contains(out, "    "+sandboxClosingLine+"\n") {
				t.Errorf("build output omits the closing sandbox line:\n%s", out)
			}
			for line := range strings.SplitSeq(out, "\n") {
				if strings.HasPrefix(strings.TrimLeft(line, " "), "installed:") {
					t.Errorf("build under the marker printed %q", line)
				}
			}
			moves := utilityInstallMoves(f.traceText(t))
			if len(moves) != len(sandboxFixtureUtilities) {
				t.Fatalf("install moves=%v", moves)
			}
			for _, utility := range sandboxFixtureUtilities {
				move := moves[utility]
				if move[1] != filepath.Join(owned, "installed", utility) || filepath.Dir(move[0]) != filepath.Join(owned, "installed") {
					t.Errorf("%s was not installed inside the temporary folder: %v", utility, move)
				}
			}
			if names := f.binNames(t); names != "staticcheck" {
				t.Fatalf("bin folder holds %q, want only staticcheck", names)
			}
			assertEmptyDir(t, f.tmpRoot)
		})
		t.Run(name+" targeted", func(t *testing.T) {
			f := newSandboxBuildFixture(t, script)
			_, _, env := f.writableCaches()
			env = append(env, sandboxMarker+"=seatbelt", f.installStaticcheck(t, pinnedStaticcheckInfo))
			out, err := f.build(t, env, "zeta")
			if err != nil {
				t.Fatalf("targeted build under the marker: %v:\n%s", err, out)
			}
			if strings.Count(out, "not updated:") != 1 || !strings.Contains(out, "    not updated: "+filepath.Join(f.binDir, "zeta")+"\n") || !strings.Contains(out, "    "+sandboxClosingLine+"\n") {
				t.Fatalf("targeted build did not report only its own utility:\n%s", out)
			}
			if !f.tracedCommand(t, "staticcheck ./cmd/zeta") {
				t.Fatalf("targeted build did not run staticcheck on its target:\n%s", f.traceText(t))
			}
			if names := f.binNames(t); names != "staticcheck" {
				t.Fatalf("bin folder holds %q, want only staticcheck", names)
			}
			assertEmptyDir(t, f.tmpRoot)
		})
	}
}

// TestGoBuildBlockedWritesFailOnlyWithoutSandboxMarker checks that a blocked
// cache or bin folder still fails an ordinary build, and passes under the
// marker.
func TestGoBuildBlockedWritesFailOnlyWithoutSandboxMarker(t *testing.T) {
	t.Parallel()
	skipWhenRoot(t)
	for name, script := range goBuildScripts(t) {
		t.Run(name+" read-only caches", func(t *testing.T) {
			f := newSandboxBuildFixture(t, script)
			locked := filepath.Join(f.base, "locked")
			lockDir(t, locked)
			env := []string{
				"GOCACHE=" + filepath.Join(locked, "go"),
				"STATICCHECK_CACHE=" + filepath.Join(locked, "staticcheck"),
				f.installStaticcheck(t, pinnedStaticcheckInfo),
			}
			out, err := f.build(t, env)
			if err == nil || !strings.Contains(out, "fake go: cannot write the build cache") || !strings.Contains(out, "go vet found issues") {
				t.Fatalf("ordinary build with read-only caches did not fail at go vet: %v:\n%s", err, out)
			}
			for _, row := range f.envRows(t) {
				if row[0] == "test" || row[0] == "build" {
					t.Fatalf("ordinary build ran go %s after the blocked cache write", row[0])
				}
			}
			if out, err := f.build(t, append(env, sandboxMarker+"=seatbelt")); err != nil {
				t.Fatalf("build under the marker with read-only caches: %v:\n%s", err, out)
			}
		})
		t.Run(name+" read-only bin", func(t *testing.T) {
			f := newSandboxBuildFixture(t, script)
			_, _, env := f.writableCaches()
			env = append(env, f.installStaticcheck(t, pinnedStaticcheckInfo))
			lockDir(t, f.binDir)
			out, err := f.build(t, env)
			if err == nil || !strings.Contains(out, "create adjacent installation staging file failed") {
				t.Fatalf("ordinary build with a read-only bin folder did not fail at the install: %v:\n%s", err, out)
			}
			if !f.tracedCommand(t, "staticcheck ./...") {
				t.Fatalf("ordinary build did not reach staticcheck before the install:\n%s", f.traceText(t))
			}
			if out, err := f.build(t, append(env, sandboxMarker+"=seatbelt")); err != nil {
				t.Fatalf("build under the marker with a read-only bin folder: %v:\n%s", err, out)
			}
			if names := f.binNames(t); names != "staticcheck" {
				t.Fatalf("bin folder holds %q, want only staticcheck", names)
			}
		})
	}
}

// TestGoBuildIgnoresOtherSandboxMarkerValues checks that only the value
// seatbelt changes a build.
func TestGoBuildIgnoresOtherSandboxMarkerValues(t *testing.T) {
	t.Parallel()
	for name, script := range goBuildScripts(t) {
		for _, tc := range []struct {
			name string
			env  []string
		}{
			{"unset", nil},
			{"empty", []string{sandboxMarker + "="}},
			{"other", []string{sandboxMarker + "=other"}},
		} {
			t.Run(name+" "+tc.name, func(t *testing.T) {
				f := newSandboxBuildFixture(t, script)
				goCache := filepath.Join(f.base, "caches", "go")
				out, err := f.build(t, append([]string{"GOCACHE=" + goCache}, tc.env...))
				if err != nil {
					t.Fatalf("build: %v:\n%s", err, out)
				}
				for _, utility := range sandboxFixtureUtilities {
					if want := "    installed: " + filepath.Join(f.binDir, utility) + "\n"; !strings.Contains(out, want) {
						t.Errorf("build output omits %q:\n%s", want, out)
					}
				}
				for _, absent := range []string{"Codex sandbox", "not updated:", "Go build cache:", "staticcheck cache:"} {
					if strings.Contains(out, absent) {
						t.Errorf("build output holds the sandbox text %q:\n%s", absent, out)
					}
				}
				for _, row := range f.envRows(t) {
					if row[1] != goCache || row[2] != "" || row[3] != "" {
						t.Errorf("%s saw GOCACHE=%q STATICCHECK_CACHE=%q GOBIN=%q, want the inherited values", row[0], row[1], row[2], row[3])
					}
				}
				assertNoCacheProbe(t, goCache)
				if names := f.binNames(t); names != "alpha,staticcheck,widget,zeta" {
					t.Fatalf("bin folder holds %q", names)
				}
			})
		}
	}
}

// TestGoBuildUnderSandboxMarkerKeepsWritableCaches checks that a build under
// the marker decides each cache on its own: it keeps one it can write to and
// moves any other one into its temporary folder. The bin folder stays
// untouched even though the build can write to it.
func TestGoBuildUnderSandboxMarkerKeepsWritableCaches(t *testing.T) {
	t.Parallel()
	skipWhenRoot(t)
	kinds := []string{
		"writable",
		"read-only",
		"unset",
		"empty",
		"unset with a read-only home cache",
		"empty with a read-only home cache",
		"relative",
	}
	for name, script := range goBuildScripts(t) {
		for _, kind := range kinds {
			t.Run(name+" staticcheck cache "+kind, func(t *testing.T) {
				t.Parallel()
				f := newSandboxBuildFixture(t, script)
				goCache, setCache, _ := f.writableCaches()
				homeCache := filepath.Join(f.home, "Library", "Caches", "staticcheck")
				env := []string{sandboxMarker + "=seatbelt", "GOCACHE=" + goCache, f.installStaticcheck(t, pinnedStaticcheckInfo)}
				// wantFolder is the staticcheck cache the build must use, and
				// wantVariable is the STATICCHECK_CACHE each call must see.
				// moved means that both are the build's temporary folder.
				wantFolder, wantVariable, moved := "", "", false
				switch kind {
				case "writable":
					env = append(env, "STATICCHECK_CACHE="+setCache)
					wantFolder, wantVariable = setCache, setCache
				case "read-only":
					locked := filepath.Join(f.base, "locked")
					lockDir(t, locked)
					env = append(env, "STATICCHECK_CACHE="+filepath.Join(locked, "staticcheck"))
					moved = true
				case "unset":
					wantFolder = homeCache
				case "empty":
					env = append(env, "STATICCHECK_CACHE=")
					wantFolder = homeCache
				case "unset with a read-only home cache":
					lockDir(t, filepath.Dir(homeCache))
					moved = true
				case "empty with a read-only home cache":
					lockDir(t, filepath.Dir(homeCache))
					env = append(env, "STATICCHECK_CACHE=")
					moved = true
				case "relative":
					env = append(env, "STATICCHECK_CACHE=relative-cache")
					moved = true
				}
				out, err := f.build(t, env)
				if err != nil {
					t.Fatalf("build under the marker: %v:\n%s", err, out)
				}
				gotGo, gotStatic := sandboxCaches(t, out)
				if gotGo != goCache {
					t.Errorf("Go build cache line names %q, want the inherited %q", gotGo, goCache)
				}
				if moved {
					if !f.inOwnedTemp(gotStatic, "staticcheck-cache") {
						t.Fatalf("staticcheck cache line names %q, want the build's temporary folder", gotStatic)
					}
					wantVariable = gotStatic
				} else if gotStatic != wantFolder {
					t.Errorf("staticcheck cache line names %q, want %q", gotStatic, wantFolder)
				}
				for i, row := range f.envRows(t) {
					if row[1] != goCache {
						t.Errorf("%s saw GOCACHE=%q, want the inherited %q", row[0], row[1], goCache)
					}
					if i == 0 && row[0] == "env" && moved {
						continue // the go env GOCACHE call runs before the build decides
					}
					if row[2] != wantVariable {
						t.Errorf("%s saw STATICCHECK_CACHE=%q, want %q", row[0], row[2], wantVariable)
					}
				}
				assertNoCacheProbe(t, goCache, setCache, homeCache)
				if strings.Contains(out, ".govna-probe") {
					t.Errorf("a cache probe printed output:\n%s", out)
				}
				if strings.Count(out, "    not updated: ") != len(sandboxFixtureUtilities) {
					t.Errorf("build output does not hold one not-updated line for each utility:\n%s", out)
				}
				if names := f.binNames(t); names != "staticcheck" {
					t.Fatalf("writable bin folder holds %q, want only staticcheck", names)
				}
				if _, err := os.Lstat(filepath.Join(f.dir, "relative-cache")); !os.IsNotExist(err) {
					t.Fatalf("build created a folder for a relative cache value: %v", err)
				}
				assertEmptyDir(t, f.tmpRoot)
			})
		}
	}
}

// TestGoBuildUnderSandboxMarkerInstallsMissingStaticcheckInTemporaryFolder
// checks that a build under the marker installs a missing staticcheck with
// GOBIN inside its temporary folder, and names the fix when that install fails.
func TestGoBuildUnderSandboxMarkerInstallsMissingStaticcheckInTemporaryFolder(t *testing.T) {
	t.Parallel()
	for name, script := range goBuildScripts(t) {
		t.Run(name, func(t *testing.T) {
			f := newSandboxBuildFixture(t, script)
			_, _, env := f.writableCaches()
			env = append(env, sandboxMarker+"=seatbelt")
			out, err := f.build(t, env)
			if err != nil {
				t.Fatalf("build under the marker: %v:\n%s", err, out)
			}
			installs := 0
			for _, row := range f.envRows(t) {
				if row[0] != "install" {
					if row[3] != "" {
						t.Errorf("%s saw GOBIN=%q, want it unset", row[0], row[3])
					}
					continue
				}
				installs++
				if !f.inOwnedTemp(row[3], "tools") {
					t.Errorf("go install saw GOBIN=%q, want a folder inside the build's temporary folder", row[3])
				}
			}
			if installs != 1 || !f.tracedCommand(t, "install "+staticcheckPin) || !f.tracedCommand(t, "staticcheck ./...") {
				t.Fatalf("build did not install staticcheck once and run it:\n%s", f.traceText(t))
			}
			if !strings.Contains(out, "    installing: "+staticcheckPin+"\n") {
				t.Errorf("build output omits the installing line:\n%s", out)
			}
			if names := f.binNames(t); names != "" {
				t.Fatalf("bin folder holds %q, want nothing", names)
			}
			assertEmptyDir(t, f.tmpRoot)
		})
		t.Run(name+" failing install", func(t *testing.T) {
			f := newSandboxBuildFixture(t, script)
			_, _, env := f.writableCaches()
			env = append(env, sandboxMarker+"=seatbelt", "FAKE_INSTALL_FAIL=1")
			out, err := f.build(t, env)
			if err == nil || !strings.Contains(out, "injected install failure: no network") || !strings.Contains(out, sandboxStaticcheckLine+"\n") {
				t.Fatalf("failed staticcheck install under the marker: %v:\n%s", err, out)
			}
			if f.tracedCommand(t, "staticcheck ./...") {
				t.Fatalf("build ran staticcheck after its install failed:\n%s", f.traceText(t))
			}
			if names := f.binNames(t); names != "" {
				t.Fatalf("bin folder holds %q, want nothing", names)
			}
			assertEmptyDir(t, f.tmpRoot)
		})
	}
}

// TestGoBuildSkipsInstalledPinnedStaticcheck checks that an ordinary build,
// and a build under the sandbox marker, runs go install for staticcheck only
// when the bin folder does not hold the pin, built by a patch version of the
// active Go minor version and able to start. A version that is not a release
// version, such as a release candidate, must equal the other one.
func TestGoBuildSkipsInstalledPinnedStaticcheck(t *testing.T) {
	t.Parallel()
	type skipCase struct {
		name      string
		installed bool
		info      string
		env       []string
		skip      bool
	}
	// builtBy returns the build information of the pin built by Go version.
	builtBy := func(version string) string {
		info := strings.Replace(pinnedStaticcheckInfo, "staticcheck: go1.27.0\n", "staticcheck: "+version+"\n", 1)
		if version != "go1.27.0" && info == pinnedStaticcheckInfo {
			t.Fatal("pinnedStaticcheckInfo no longer names go1.27.0")
		}
		return info
	}
	cases := []skipCase{
		{"pinned", true, pinnedStaticcheckInfo, nil, true},
		{"absent", false, pinnedStaticcheckInfo, nil, false},
		{"another package path", true, strings.Replace(pinnedStaticcheckInfo, "\tpath\thonnef.co/go/tools/cmd/staticcheck\n", "\tpath\thonnef.co/go/tools/cmd/structlayout\n", 1), nil, false},
		{"another module version", true, strings.Replace(pinnedStaticcheckInfo, "\tv0.8.2\t", "\tv0.8.1\t", 1), nil, false},
		{"replaced module", true, strings.Replace(pinnedStaticcheckInfo, "\th1:fake=\n", "\th1:fake=\n\t=>\t../tools\t(devel)\t\n", 1), nil, false},
		{"devel version", true, strings.Replace(pinnedStaticcheckInfo, "\tv0.8.2\th1:fake=", "\t(devel)\t", 1), nil, false},
		{"failing version call", true, pinnedStaticcheckInfo, []string{"FAKE_STATICCHECK_BROKEN=1"}, false},
		{"under the sandbox marker", true, builtBy("go1.27.4"), []string{"FAKE_GOVERSION=go1.27.2", sandboxMarker + "=seatbelt"}, true},
	}
	for _, pair := range []struct {
		built, active string
		skip          bool
	}{
		{"go1.27.0", "go1.27.1", true},
		{"go1.27.4", "go1.27.2", true},
		{"go1.27", "go1.27.3", true},
		{"go1.27.3", "go1.27", true},
		{"go1.28rc1", "go1.28rc1", true},
		{"go1.27.0", "go1.28.0", false},
		{"go1.2.7", "go1.27.0", false},
		{"go2.27.0", "go1.27.0", false},
		{"go1.27rc1", "go1.27.0", false},
		{"go1.27.0", "go1.27rc1", false},
		{"go1.28rc1", "go1.28rc2", false},
		{"go1.28rc2", "go1.28rc1", false},
		{"go1.27.2-custom", "go1.27.4", false},
		{"go1.27.4", "go1.27.2-custom", false},
		{"go1.27.2 X:foo", "go1.27.4", false},
		{"go1.27.4", "go1.27.2 X:foo", false},
	} {
		cases = append(cases, skipCase{"built by " + pair.built + " under " + pair.active, true, builtBy(pair.built), []string{"FAKE_GOVERSION=" + pair.active}, pair.skip})
	}
	for name, script := range goBuildScripts(t) {
		for _, tc := range cases {
			t.Run(name+" "+tc.name, func(t *testing.T) {
				t.Parallel()
				f := newSandboxBuildFixture(t, script)
				_, _, env := f.writableCaches()
				env = append(env, tc.env...)
				if tc.installed {
					env = append(env, f.installStaticcheck(t, tc.info))
				} else {
					env = append(env, "FAKE_STATICCHECK_INFO="+tc.info)
				}
				out, err := f.build(t, env)
				if err != nil {
					t.Fatalf("build: %v:\n%s", err, out)
				}
				installed := f.tracedCommand(t, "install "+staticcheckPin)
				skipLine := strings.Contains(out, "    already installed: "+staticcheckPin+"\n")
				installLine := strings.Contains(out, "    installing: "+staticcheckPin+"\n")
				if installed == tc.skip || skipLine != tc.skip || installLine == tc.skip {
					t.Fatalf("skip=%v, but go install ran=%v, already-installed line=%v, installing line=%v:\n%s", tc.skip, installed, skipLine, installLine, out)
				}
				if !f.tracedCommand(t, "staticcheck ./...") {
					t.Fatalf("build did not run staticcheck:\n%s", f.traceText(t))
				}
			})
		}
	}
}

// TestGoBuildStopsOnFailedGoFix checks that a failed go fix stops the build
// before go vet and lists only the previewed files that it changed, while a
// successful go fix prints the same lines as before.
func TestGoBuildStopsOnFailedGoFix(t *testing.T) {
	t.Parallel()
	const (
		previewed  = "internal/domain/domain.go"
		dashed     = "-dash.go"
		fixOutput  = "    fake go: fix failed\n"
		fixedLines = "    Fixed files:\n    " + previewed + "\n"
		noFixLine  = "    No fixes applied.\n"
		stopLine   = "go fix failed\n"
		copyLine   = "build: copy internal/domain/missing.go for the go fix check failed\n"
	)
	cases := []struct {
		name         string
		env          []string
		fails        bool
		want, absent []string
		ranFix       bool
	}{
		{"failure with no previewed file", []string{"FAKE_FIX_FAIL=1"}, true,
			[]string{fixOutput + noFixLine + stopLine}, []string{"Fixed files:", copyLine}, true},
		{"failure after a rewrite of the previewed file", []string{"FAKE_FIX_FILE=" + previewed, "FAKE_FIX_WRITE=1", "FAKE_FIX_FAIL=1"}, true,
			[]string{fixOutput + fixedLines + stopLine}, []string{noFixLine, copyLine}, true},
		{"failure with the previewed file unchanged", []string{"FAKE_FIX_FILE=" + previewed, "FAKE_FIX_FAIL=1"}, true,
			[]string{fixOutput + noFixLine + stopLine}, []string{"Fixed files:", copyLine}, true},
		{"failure after a rewrite of a previewed file named with a leading dash", []string{"FAKE_FIX_FILE=" + dashed, "FAKE_FIX_WRITE=1", "FAKE_FIX_FAIL=1"}, true,
			[]string{fixOutput + "    Fixed files:\n    " + dashed + "\n" + stopLine}, []string{noFixLine, "build: copy"}, true},
		{"failure with a leading-dash previewed file unchanged", []string{"FAKE_FIX_FILE=" + dashed, "FAKE_FIX_FAIL=1"}, true,
			[]string{fixOutput + noFixLine + stopLine}, []string{"Fixed files:", "build: copy"}, true},
		{"previewed file that cannot be copied", []string{"FAKE_FIX_FILE=internal/domain/missing.go"}, true,
			[]string{copyLine}, []string{"Fixed files:", noFixLine, stopLine}, false},
		{"success with a previewed file", []string{"FAKE_FIX_FILE=" + previewed}, false,
			[]string{fixedLines}, []string{noFixLine, stopLine, copyLine}, true},
		{"success with no previewed file", nil, false,
			[]string{noFixLine}, []string{"Fixed files:", stopLine, copyLine}, true},
	}
	for name, script := range goBuildScripts(t) {
		for _, tc := range cases {
			t.Run(name+" "+tc.name, func(t *testing.T) {
				t.Parallel()
				f := newSandboxBuildFixture(t, script)
				if slices.Contains(tc.env, "FAKE_FIX_FILE="+dashed) {
					writeBuildFixture(t, filepath.Join(f.dir, dashed), []byte("package widget\n"), 0o644)
				}
				_, _, env := f.writableCaches()
				env = append(append(env, f.installStaticcheck(t, pinnedStaticcheckInfo)), tc.env...)
				out, err := f.build(t, env)
				if (err != nil) != tc.fails {
					t.Fatalf("build failed=%v, want %v: %v:\n%s", err != nil, tc.fails, err, out)
				}
				for _, want := range tc.want {
					if !strings.Contains(out, want) {
						t.Errorf("build output omits %q:\n%s", want, out)
					}
				}
				for _, absent := range tc.absent {
					if strings.Contains(out, absent) {
						t.Errorf("build output unexpectedly contains %q:\n%s", absent, out)
					}
				}
				if !f.tracedCommand(t, "fix -diff ./...") || f.tracedCommand(t, "fix ./...") != tc.ranFix {
					t.Errorf("go fix preview or run does not match ranFix=%v:\n%s", tc.ranFix, f.traceText(t))
				}
				for _, later := range []string{"vet", "test", "build"} {
					ran := slices.ContainsFunc(f.envRows(t), func(row []string) bool { return row[0] == later })
					if ran == tc.fails {
						t.Errorf("go %s ran=%v in a build with failed=%v:\n%s", later, ran, tc.fails, f.traceText(t))
					}
				}
				assertEmptyDir(t, f.tmpRoot)
			})
		}
	}
}

// TestGoBuildUnderSandboxMarkerLeavesBinSymlink checks that the destination
// check applies to the temporary install folder under the marker: a symlink in
// the bin folder fails an ordinary build and stays as it was under the marker.
func TestGoBuildUnderSandboxMarkerLeavesBinSymlink(t *testing.T) {
	t.Parallel()
	for name, script := range goBuildScripts(t) {
		t.Run(name, func(t *testing.T) {
			f := newSandboxBuildFixture(t, script)
			elsewhere := filepath.Join(f.base, "elsewhere")
			writeBuildFixture(t, elsewhere, []byte("kept\n"), 0o755)
			link := filepath.Join(f.binDir, "widget")
			if err := os.Symlink(elsewhere, link); err != nil {
				t.Fatal(err)
			}
			_, _, env := f.writableCaches()
			env = append(env, f.installStaticcheck(t, pinnedStaticcheckInfo))
			out, err := f.build(t, env)
			if err == nil || !strings.Contains(out, "utility widget: installed destination must be absent or a regular file: "+link) {
				t.Fatalf("ordinary build with a symlink in the bin folder: %v:\n%s", err, out)
			}
			if out, err := f.build(t, append(env, sandboxMarker+"=seatbelt")); err != nil {
				t.Fatalf("build under the marker with a symlink in the bin folder: %v:\n%s", err, out)
			}
			info, err := os.Lstat(link)
			if err != nil || info.Mode()&os.ModeSymlink == 0 {
				t.Fatalf("build under the marker replaced the symlink: %v", err)
			}
			if target, err := os.Readlink(link); err != nil || target != elsewhere {
				t.Fatalf("symlink target=%q err=%v", target, err)
			}
			if got := string(mustRead(t, elsewhere)); got != "kept\n" {
				t.Fatalf("build under the marker wrote through the symlink: %q", got)
			}
			if names := f.binNames(t); names != "staticcheck,widget" {
				t.Fatalf("bin folder holds %q", names)
			}
		})
	}
}

// TestFixtureBuildsIgnoreOuterSandboxMarker checks that a fixture build does
// not inherit the marker from the test process, as it would when the whole
// test run is inside the Codex sandbox.
func TestFixtureBuildsIgnoreOuterSandboxMarker(t *testing.T) {
	t.Setenv(sandboxMarker, "seatbelt")
	root := repoRoot(t)
	f := newSandboxBuildFixture(t, mustRead(t, filepath.Join(root, "internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl")))
	out, err := f.build(t, []string{"GOCACHE=" + filepath.Join(f.base, "caches", "go")})
	if err != nil {
		t.Fatalf("fixture build: %v:\n%s", err, out)
	}
	for _, utility := range sandboxFixtureUtilities {
		if want := "    installed: " + filepath.Join(f.binDir, utility) + "\n"; !strings.Contains(out, want) {
			t.Errorf("fixture build output omits %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Codex sandbox") {
		t.Fatalf("fixture build saw the outer marker:\n%s", out)
	}
	if seen, err := run(t, f.dir, "", "-c", `printf '%s' "${`+sandboxMarker+`-unset}"`); err != nil || seen != "unset" {
		t.Fatalf("the shared runner passed the outer marker through: %q %v", seen, err)
	}
}

// swiftStandIn logs each call's CLANG_MODULE_CACHE_PATH and arguments, then
// acts as just enough of swift for the Swift build script: a Swift 6 version,
// a manifest check that exits FAKE_DUMP_RC, a product parser that prints
// FAKE_PRODUCTS, and release builds that write one executable per product.
const swiftStandIn = `#!/bin/sh
printf '%s\t%s\n' "${CLANG_MODULE_CACHE_PATH-<unset>}" "$*" >>"$FAKE_SWIFT_LOG"
case "$1" in
--version) echo 'Swift version 6.4'; exit 0 ;;
package)
  for a in "$@"; do
    case "$a" in
    dump-package) exit "${FAKE_DUMP_RC:-0}" ;;
    describe) echo '{}'; exit 0 ;;
    esac
  done
  exit 0 ;;
build)
  scratch='' release=0 binpath=0 product='' prev=''
  for a in "$@"; do
    case "$prev" in
    --scratch-path) scratch="$a" ;;
    --product) product="$a" ;;
    -c) [ "$a" = release ] && release=1 ;;
    esac
    [ "$a" = --show-bin-path ] && binpath=1
    prev="$a"
  done
  bin="$scratch/fake-release"
  mkdir -p "$bin"
  if [ "$binpath" = 1 ]; then printf '%s\n' "$bin"; exit 0; fi
  if [ "$release" = 1 ]; then
    for p in ${product:-$FAKE_PRODUCTS}; do
      printf '#!/bin/sh\necho built-%s\n' "$p" >"$bin/$p"
      chmod 755 "$bin/$p"
    done
  fi
  exit 0 ;;
*.swift)
  cat >/dev/null
  for p in $FAKE_PRODUCTS; do printf '%s\0' "$p"; done
  exit 0 ;;
esac
exit 0
`

// swiftSandboxFixture is a rendered Swift repository with a stand-in swift.
type swiftSandboxFixture struct {
	dir, tmp, log, cache, fake, binHome string
}

// newSwiftSandboxFixture renders the Swift build script into a new Git
// repository with a manifest and one source file. TMPDIR, the preset clang
// module cache, and SWIFT_BIN_HOME each sit in their own test folder.
func newSwiftSandboxFixture(t *testing.T, withPackage bool) swiftSandboxFixture {
	t.Helper()
	f := swiftSandboxFixture{dir: writeNoPackageFixture(t, noPackageProfile{stack: "Swift"})}
	if withPackage {
		writeBuildFixture(t, filepath.Join(f.dir, "Package.swift"), []byte("// swift-tools-version:6.0\n"), 0o644)
		writeBuildFixture(t, filepath.Join(f.dir, "Sources", "widget", "main.swift"), []byte("print(\"widget\")\n"), 0o644)
		gitFixture(t, f.dir, "add", ".")
		gitFixture(t, f.dir, "commit", "-qm", "add package")
	}
	f.tmp = filepath.Join(t.TempDir(), "tmp")
	f.cache = filepath.Join(t.TempDir(), "preset-cache")
	f.fake = filepath.Join(t.TempDir(), "fakebin")
	f.log = filepath.Join(t.TempDir(), "swift.log")
	root := filepath.Join(t.TempDir(), "root")
	for _, d := range []string{f.tmp, f.cache, root} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f.binHome = filepath.Join(root, "bin")
	writeBuildFixture(t, filepath.Join(f.fake, "swift"), []byte(swiftStandIn), 0o755)
	return f
}

// env returns the build environment; each later entry in extra wins.
func (f swiftSandboxFixture) env(extra ...string) []string {
	env := environWithout("PATH", sandboxMarker, "SWIFT_BIN_HOME", "CLANG_MODULE_CACHE_PATH", "GOVERNA_SWIFT_PREP",
		"GOVERNA_SWIFT_INSTALL", "TMPDIR", "GOVNA_PREP_VALIDATION_TOKEN", "FAKE_PRODUCTS", "FAKE_DUMP_RC")
	env = append(env, "NO_COLOR=1", "TERM=dumb", "TMPDIR="+f.tmp,
		"PATH="+f.fake+string(os.PathListSeparator)+os.Getenv("PATH"), "FAKE_SWIFT_LOG="+f.log,
		"CLANG_MODULE_CACHE_PATH="+f.cache, "FAKE_PRODUCTS=widget", "SWIFT_BIN_HOME="+f.binHome)
	return append(env, extra...)
}

// run executes build.sh with args and the extra environment entries.
func (f swiftSandboxFixture) run(t *testing.T, extra []string, args ...string) (string, error) {
	t.Helper()
	if err := os.WriteFile(f.log, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bash5, append([]string{"./build.sh"}, args...)...)
	cmd.Dir = f.dir
	cmd.Env = f.env(extra...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// scratchPrefix is the physical prefix of every scratch folder the build makes.
func (f swiftSandboxFixture) scratchPrefix(t *testing.T) string {
	t.Helper()
	tmp, err := filepath.EvalSymlinks(f.tmp)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(tmp, "govna-swift-build.")
}

type swiftCall struct {
	cache string
	args  []string
}

// kind names a logged swift call by the build step it serves.
func (c swiftCall) kind() string {
	a := c.args
	switch {
	case len(a) == 0:
		return "empty"
	case a[0] == "--version":
		return "version"
	case a[0] == "package" && slices.Contains(a, "dump-package"):
		return "manifest"
	case a[0] == "package" && slices.Contains(a, "describe"):
		return "describe"
	case a[0] == "package" && slices.Contains(a, "resolve"):
		return "resolve"
	case a[0] == "format":
		return "format"
	case a[0] == "test":
		return "test"
	case a[0] == "build" && slices.Contains(a, "--show-bin-path"):
		return "bin-path"
	case a[0] == "build" && slices.Contains(a, "release"):
		return "release"
	case a[0] == "build":
		return "debug"
	case strings.HasSuffix(a[0], ".swift"):
		return "parser"
	}
	return "other"
}

func (c swiftCall) has(arg string) bool { return slices.Contains(c.args, arg) }

func (f swiftSandboxFixture) calls(t *testing.T) []swiftCall {
	t.Helper()
	data, err := os.ReadFile(f.log)
	if err != nil {
		t.Fatal(err)
	}
	var calls []swiftCall
	for line := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
		if line == "" {
			continue
		}
		cache, args, _ := strings.Cut(line, "\t")
		calls = append(calls, swiftCall{cache: cache, args: strings.Fields(args)})
	}
	return calls
}

// checkMarkedCalls checks the order of the logged calls without the version
// check, and the sandbox flag, cache, and debug-info rules of each call.
func checkMarkedCalls(t *testing.T, f swiftSandboxFixture, want []string) {
	t.Helper()
	prefix := f.scratchPrefix(t)
	var kinds []string
	for _, c := range f.calls(t) {
		k := c.kind()
		if k == "version" {
			continue
		}
		kinds = append(kinds, k)
		if c.args[0] == "package" || c.args[0] == "build" || c.args[0] == "test" {
			if !c.has("--disable-sandbox") {
				t.Errorf("%s call lacks --disable-sandbox: %q", k, c.args)
			}
		}
		if k != "parser" && !strings.HasPrefix(c.cache, prefix) {
			t.Errorf("%s call uses clang module cache %q, want one under %s", k, c.cache, prefix)
		}
		i := slices.Index(c.args, "-debug-info-format")
		if k == "release" {
			if i < 0 || i+1 >= len(c.args) || c.args[i+1] != "none" {
				t.Errorf("release call lacks -debug-info-format none: %q", c.args)
			}
		} else if i >= 0 {
			t.Errorf("%s call carries -debug-info-format: %q", k, c.args)
		}
	}
	if !slices.Equal(kinds, want) {
		t.Fatalf("swift calls = %q, want %q", kinds, want)
	}
}

// checkUnmarkedCalls checks that no call carries a sandbox flag and that
// each call but the parser keeps the preset clang module cache.
func checkUnmarkedCalls(t *testing.T, f swiftSandboxFixture) {
	t.Helper()
	for _, c := range f.calls(t) {
		if c.has("--disable-sandbox") || c.has("-debug-info-format") {
			t.Errorf("%s call carries a sandbox flag: %q", c.kind(), c.args)
		}
		if c.kind() != "parser" && c.cache != f.cache {
			t.Errorf("%s call uses clang module cache %q, want the preset %q", c.kind(), c.cache, f.cache)
		}
	}
}

func physicalJoin(t *testing.T, dir string, elem ...string) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(append([]string{p}, elem...)...)
}

var swiftFullBuildCalls = []string{"manifest", "describe", "parser", "format", "debug", "test", "release", "bin-path"}

func TestSwiftBuildUnderSandboxMarkerInstallsIntoTemporaryFolder(t *testing.T) {
	t.Parallel()
	f := newSwiftSandboxFixture(t, true)
	out, err := f.run(t, []string{sandboxMarker + "=seatbelt"})
	if err != nil {
		t.Fatalf("marked build failed: %v\n%s", err, out)
	}
	if got := strings.Count(out, sandboxHeading); got != 1 {
		t.Fatalf("heading printed %d times, want 1:\n%s", got, out)
	}
	checkMarkedCalls(t, f, swiftFullBuildCalls)
	notUpdated := `not updated: "` + physicalJoin(t, filepath.Dir(f.binHome), "bin", "widget") + `"`
	at := strings.Index(out, notUpdated)
	if at < 0 {
		t.Fatalf("output lacks %s:\n%s", notUpdated, out)
	}
	if strings.Contains(out, "installed:") {
		t.Fatalf("marked build printed an installed line:\n%s", out)
	}
	if strings.Count(out, sandboxClosingLine) != 1 || strings.Index(out, sandboxClosingLine) < at {
		t.Fatalf("closing line missing, repeated, or before the not updated line:\n%s", out)
	}
	if _, err := os.Lstat(f.binHome); !os.IsNotExist(err) {
		t.Fatalf("marked build created the install folder: %v", err)
	}

	// A sourced build shows what the scratch install folder holds just
	// before cleanup, and what the interruption report would name.
	probe := strings.Join([]string{
		"source ./build.sh",
		"_color_init",
		`eval "_orig_cleanup_all() $(declare -f _cleanup_all | tail -n +2)"`,
		`_cleanup_all() { local f; for f in "$_install_root"/*; do printf 'SNAP %s\n' "$f"; cat "$f"; done; _orig_cleanup_all; }`,
		"build_main",
		`printf 'RECORDED %s\n' "$_swift_installed_count"`,
	}, "\n")
	cmd := exec.Command(bash5, "-c", probe)
	cmd.Dir = f.dir
	cmd.Env = f.env(sandboxMarker + "=seatbelt")
	snap, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("sourced marked build failed: %v\n%s", err, snap)
	}
	if !strings.Contains(string(snap), "/govna-sandbox-install/widget\n#!/bin/sh\necho built-widget\n") {
		t.Fatalf("scratch install folder lacks the built executable before cleanup:\n%s", snap)
	}
	if !strings.Contains(string(snap), "RECORDED 0\n") {
		t.Fatalf("marked build recorded an executable as installed:\n%s", snap)
	}
}

func TestSwiftBuildUnderSandboxMarkerLeavesInstallFolder(t *testing.T) {
	t.Parallel()
	f := newSwiftSandboxFixture(t, true)
	old := []byte("#!/bin/sh\necho old\n")
	writeBuildFixture(t, filepath.Join(f.binHome, "widget"), old, 0o755)
	check := func(label string) {
		t.Helper()
		entries, err := os.ReadDir(f.binHome)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "widget" {
			t.Fatalf("%s: install folder holds %v, want only widget", label, entries)
		}
		if got, err := os.ReadFile(filepath.Join(f.binHome, "widget")); err != nil || !bytes.Equal(got, old) {
			t.Fatalf("%s: earlier executable changed: %q %v", label, got, err)
		}
	}
	if out, err := f.run(t, []string{sandboxMarker + "=seatbelt"}); err != nil {
		t.Fatalf("marked build failed: %v\n%s", err, out)
	}
	check("writable folder")
	if err := os.Chmod(f.binHome, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(f.binHome, 0o755) })
	if out, err := f.run(t, []string{sandboxMarker + "=seatbelt"}); err != nil {
		t.Fatalf("marked build tried to write to a read-only install folder: %v\n%s", err, out)
	}
	check("read-only folder")
}

func TestSwiftScopedBuildUnderSandboxMarker(t *testing.T) {
	t.Parallel()
	f := newSwiftSandboxFixture(t, true)
	out, err := f.run(t, []string{sandboxMarker + "=seatbelt", "FAKE_PRODUCTS=widget tool"}, "widget")
	if err != nil {
		t.Fatalf("marked scoped build failed: %v\n%s", err, out)
	}
	checkMarkedCalls(t, f, swiftFullBuildCalls)
	for _, c := range f.calls(t) {
		if (c.kind() == "debug" || c.kind() == "release") && !c.has("--product") {
			t.Errorf("scoped %s call lacks --product: %q", c.kind(), c.args)
		}
	}
	if got := strings.Count(out, "not updated:"); got != 1 || !strings.Contains(out, `/bin/widget"`) {
		t.Fatalf("scoped build printed %d not updated lines, want one for widget:\n%s", got, out)
	}
	if strings.Count(out, sandboxClosingLine) != 1 || strings.Index(out, sandboxClosingLine) < strings.Index(out, "not updated:") {
		t.Fatalf("closing line missing, repeated, or misplaced:\n%s", out)
	}
}

func TestSwiftLibraryBuildUnderSandboxMarker(t *testing.T) {
	t.Parallel()
	f := newSwiftSandboxFixture(t, true)
	out, err := f.run(t, []string{sandboxMarker + "=seatbelt", "FAKE_PRODUCTS="})
	if err != nil {
		t.Fatalf("marked library build failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, sandboxHeading) || strings.Contains(out, "not updated:") || strings.Contains(out, sandboxClosingLine) {
		t.Fatalf("library build output is wrong under the marker:\n%s", out)
	}
	checkMarkedCalls(t, f, []string{"manifest", "describe", "parser", "format", "debug", "test", "release"})
}

func TestSwiftBuildIgnoresSandboxMarker(t *testing.T) {
	t.Parallel()
	installs := func(t *testing.T, f swiftSandboxFixture, out string) {
		t.Helper()
		checkUnmarkedCalls(t, f)
		if !strings.Contains(out, "installed:") {
			t.Fatalf("output lacks an installed line:\n%s", out)
		}
		if _, err := os.Stat(filepath.Join(f.binHome, "widget")); err != nil {
			t.Fatalf("executable is not in the install folder: %v", err)
		}
	}
	cases := []struct {
		name    string
		env     []string
		args    []string
		pkg     bool
		install bool
	}{
		{name: "unset", pkg: true, install: true},
		{name: "empty", env: []string{sandboxMarker + "="}, pkg: true, install: true},
		{name: "other value", env: []string{sandboxMarker + "=other"}, pkg: true, install: true},
		{name: "markdown", env: []string{sandboxMarker + "=seatbelt"}, args: []string{"--markdown"}, pkg: true},
		{name: "no package", env: []string{sandboxMarker + "=seatbelt"}},
		{name: "prep without install", env: []string{sandboxMarker + "=seatbelt", "GOVERNA_SWIFT_PREP=1", "GOVERNA_SWIFT_INSTALL=0"}, pkg: true},
		{name: "prep with install", env: []string{sandboxMarker + "=seatbelt", "GOVERNA_SWIFT_PREP=1", "GOVERNA_SWIFT_INSTALL=1"}, pkg: true, install: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newSwiftSandboxFixture(t, tc.pkg)
			out, err := f.run(t, tc.env, tc.args...)
			if err != nil {
				t.Fatalf("build failed: %v\n%s", err, out)
			}
			if strings.Contains(out, sandboxHeading) {
				t.Fatalf("build printed the sandbox heading:\n%s", out)
			}
			for _, c := range f.calls(t) {
				if c.has("--disable-sandbox") || c.has("-debug-info-format") {
					t.Errorf("%s call carries a sandbox flag: %q", c.kind(), c.args)
				}
			}
			if tc.install {
				installs(t, f, out)
			}
		})
	}
	t.Run("prep checks", func(t *testing.T) {
		t.Parallel()
		f := newSwiftSandboxFixture(t, true)
		writeBuildFixture(t, filepath.Join(f.dir, "Package.resolved"), []byte("{}\n"), 0o644)
		probe := "source ./build.sh\n_prep_validate_resolution\nrm Package.resolved\n_package_has_dependencies || true\n"
		cmd := exec.Command(bash5, "-c", probe)
		cmd.Dir = f.dir
		cmd.Env = f.env(sandboxMarker + "=seatbelt")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("prep checks failed: %v\n%s", err, out)
		}
		var kinds []string
		for _, c := range f.calls(t) {
			kinds = append(kinds, c.kind())
			if c.has("--disable-sandbox") {
				t.Errorf("prep %s call carries --disable-sandbox: %q", c.kind(), c.args)
			}
		}
		if !slices.Equal(kinds, []string{"resolve", "manifest"}) {
			t.Fatalf("prep check calls = %q, want resolve then manifest", kinds)
		}
	})
}

func TestSwiftBuildUnderSandboxMarkerStopsOnFailures(t *testing.T) {
	t.Parallel()
	t.Run("manifest check", func(t *testing.T) {
		t.Parallel()
		f := newSwiftSandboxFixture(t, true)
		out, err := f.run(t, []string{sandboxMarker + "=seatbelt", "FAKE_DUMP_RC=1"})
		if err == nil {
			t.Fatalf("build passed with a failing manifest check:\n%s", out)
		}
		heading, failure := strings.Index(out, sandboxHeading), strings.Index(out, "build: validate Package.swift")
		if heading < 0 || failure < 0 || heading > failure {
			t.Fatalf("heading does not precede the manifest error:\n%s", out)
		}
		var kinds []string
		for _, c := range f.calls(t) {
			if c.kind() != "version" {
				kinds = append(kinds, c.kind())
			}
		}
		if !slices.Equal(kinds, []string{"manifest"}) {
			t.Fatalf("calls after the failed manifest check: %q", kinds)
		}
		entries, err := os.ReadDir(f.tmp)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "govna-swift-build.") {
				t.Fatalf("failed build left scratch folder %s", e.Name())
			}
		}
	})
	t.Run("install folder inside the repository", func(t *testing.T) {
		t.Parallel()
		f := newSwiftSandboxFixture(t, true)
		out, err := f.run(t, []string{sandboxMarker + "=seatbelt", "SWIFT_BIN_HOME=" + filepath.Join(f.dir, "bin")})
		if err == nil || !strings.Contains(out, "Swift install directory resolves inside the repository") {
			t.Fatalf("build did not refuse an install folder inside the repository: %v\n%s", err, out)
		}
	})
	t.Run("install folder resolves to home", func(t *testing.T) {
		t.Parallel()
		f := newSwiftSandboxFixture(t, true)
		home := filepath.Join(t.TempDir(), "home")
		if err := os.MkdirAll(home, 0o755); err != nil {
			t.Fatal(err)
		}
		out, err := f.run(t, []string{sandboxMarker + "=seatbelt", "HOME=" + home, "SWIFT_BIN_HOME=" + home + "/missing/.."})
		if err == nil || !strings.Contains(out, "unsafe Swift install directory") {
			t.Fatalf("build did not refuse an install folder that resolves to home: %v\n%s", err, out)
		}
		if _, err := os.Lstat(filepath.Join(home, "missing")); !os.IsNotExist(err) {
			t.Fatalf("marked build created a folder under home: %v", err)
		}
	})
}

func TestSwiftBuildStopsWhenInstallFails(t *testing.T) {
	t.Parallel()
	f := newSwiftSandboxFixture(t, true)
	if err := os.MkdirAll(f.binHome, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(f.binHome, 0o755) })
	out, err := f.run(t, nil)
	if err == nil {
		t.Fatalf("build passed when its install failed:\n%s", out)
	}
	if !strings.Contains(out, "Swift install directory is not a writable directory") {
		t.Fatalf("build output lacks the install refusal:\n%s", out)
	}
}
