package canon

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

type instructionException struct {
	path   string
	text   string
	reason string
}

var secondAction = regexp.MustCompile(`(?i)\b(?:and|or)\s+(?:also\s+)?(?:add|adopt|allow|apply|ask|avoid|begin|capture|change|check|classify|complete|confirm|continue|create|define|delete|detect|draft|edit|emit|end|ensure|fail|follow|format|infer|install|keep|leave|limit|make|mark|move|omit|pass|place|prefer|preserve|prevent|prohibit|record|refresh|reject|remove|render|replace|require|reserve|resolve|restore|return|reuse|review|route|run|scan|set|skip|split|start|state|stop|synchronize|treat|update|use|validate|verify|wait|write)\b|\bpre-\s+and\s+post-`)
var acDocument = regexp.MustCompile(`^ac[0-9]+-`)

var instructionExceptions = []instructionException{
	{"AGENTS.md", "Ask the Director to narrow the task or split the AC before proposing delegation when the task exceeds practical inline capacity.", "one ask action offers two exclusive request objects"},
	{"govna/development-cycle.md", "Keep roadmap decisions and follow-on `IE<N>:` items in `plan.md`.", "one keep action applies to two object classes"},
	{"internal/canon/assets/overlays/code/files/govna/development-cycle.md.tmpl", "Keep roadmap decisions and follow-on `IE<N>:` items in `plan.md`.", "one keep action applies to two object classes"},
	{"internal/canon/assets/overlays/doc/files/govna/editing-cycle.md.tmpl", "Keep roadmap decisions and follow-on `IE<N>:` items in `plan.md`.", "one keep action applies to two object classes"},
	{"internal/canon/assets/base/AGENTS.md.tmpl", "Ask the Director to narrow the task or split the AC before proposing delegation when the task exceeds practical inline capacity.", "one ask action offers two exclusive request objects"},
	{"internal/canon/assets/overlays/doc/files/AGENTS.md.tmpl", "Ask the Director to narrow the task or split the AC before proposing delegation when the task exceeds practical inline capacity.", "one ask action offers two exclusive request objects"},
	{"internal/canon/assets/overlays/code/files/arch.md.tmpl", "storage, messaging, or state boundaries", "architecture-outline list item is not an instruction"},
}

type rewrittenInstructionReview struct {
	v032        string
	v033        string
	paths       []string
	disposition string
}

const (
	reviewClean            = "clean"
	reviewCorrectedStarter = "corrected non-imperative starter"
)

var rewrittenInstructionPaths = []string{
	"internal/canon/assets/profile/utilities/build-release.md",
	"internal/canon/assets/profile/go/build-release-prep.md",
	"internal/canon/assets/profile/rust/build-release-evidence.md",
	"arch.md",
	"AGENTS.md",
	"govna/audit.md",
	"govna/build-release.md",
	"govna/canon-spec.md",
	"govna/development-guidelines.md",
	"govna/roles.md",
	"internal/canon/assets/base/AGENTS.md.tmpl",
	"internal/canon/assets/overlays/code/files/govna/audit.md.tmpl",
	"internal/canon/assets/overlays/code/files/govna/build-release.md.tmpl",
	"internal/canon/assets/overlays/code/files/govna/development-guidelines.md.tmpl",
	"internal/canon/assets/overlays/code/files/govna/roles.md.tmpl",
	"internal/canon/assets/overlays/doc/files/AGENTS.md.tmpl",
	"internal/canon/assets/overlays/doc/files/govna/audit.md.tmpl",
	"internal/canon/assets/overlays/doc/files/govna/editing-guidelines.md.tmpl",
	"internal/canon/assets/overlays/doc/files/govna/roles.md.tmpl",
}

var (
	agentsRewrittenPaths = []string{
		"AGENTS.md",
		"internal/canon/assets/base/AGENTS.md.tmpl",
		"internal/canon/assets/overlays/doc/files/AGENTS.md.tmpl",
	}
	auditRewrittenPaths = []string{
		"govna/audit.md",
		"internal/canon/assets/overlays/code/files/govna/audit.md.tmpl",
		"internal/canon/assets/overlays/doc/files/govna/audit.md.tmpl",
	}
	buildReleaseRewrittenPaths = []string{
		"govna/build-release.md",
		"internal/canon/assets/overlays/code/files/govna/build-release.md.tmpl",
	}
	codeStacksRewrittenPaths = []string{
		"govna/canon-spec.md",
	}
	developmentRewrittenPaths = []string{
		"govna/development-guidelines.md",
		"internal/canon/assets/overlays/code/files/govna/development-guidelines.md.tmpl",
	}
	rolesRewrittenPaths = []string{
		"govna/roles.md",
		"internal/canon/assets/overlays/code/files/govna/roles.md.tmpl",
		"internal/canon/assets/overlays/doc/files/govna/roles.md.tmpl",
	}
	editingRewrittenPaths = []string{
		"internal/canon/assets/overlays/doc/files/govna/editing-guidelines.md.tmpl",
	}
	// canonMaintenancePaths holds the rules that only this repository follows.
	canonMaintenancePaths = []string{
		"AGENTS.md",
	}
	// utilityVersionPaths holds the version rules that render only for a
	// repository with an installable utility.
	utilityVersionPaths = []string{
		"govna/build-release.md",
		"internal/canon/assets/profile/utilities/build-release.md",
	}
	// goPrepPaths holds the checklist lines that render only for Go.
	goPrepPaths = []string{
		"govna/build-release.md",
		"internal/canon/assets/profile/go/build-release-prep.md",
	}
	// rustPrepPaths holds the checklist lines that render only for Rust.
	rustPrepPaths = []string{
		"internal/canon/assets/profile/rust/build-release-evidence.md",
	}
	archRewrittenPaths = []string{
		"arch.md",
	}
)

var rewrittenInstructionReviews = []rewrittenInstructionReview{
	{"Name the exact sections to change during every update.", "Name the exact sections to change during every update.", canonMaintenancePaths, reviewClean},
	{"Keep edits local during every update.", "Keep edits local during every update.", canonMaintenancePaths, reviewClean},
	{"Create files only after explicit user authorization — including draft files, scratch scripts, scaffolding, and config tweaks.", "Create files only after explicit user authorization — including draft files, scratch scripts, scaffolding, and config tweaks.", agentsRewrittenPaths, reviewClean},
	{"Make repository edits only after explicit user authorization.", "Make repository edits only after explicit user authorization.", agentsRewrittenPaths, reviewClean},
	{"Stop when a request lacks authorization, scope, or required context.", "Stop when a request lacks authorization, scope, or required context.", agentsRewrittenPaths, reviewClean},
	{"Ask for the missing authorization, scope, or context.", "Ask for the missing authorization, scope, or context.", agentsRewrittenPaths, reviewClean},
	{"Mark every temporary consumer mitigation explicitly.", "Mark every temporary consumer mitigation explicitly.", agentsRewrittenPaths, reviewClean},
	{"State every temporary consumer mitigation's removal condition.", "State every temporary consumer mitigation's removal condition.", agentsRewrittenPaths, reviewClean},
	{"Stop when a request is ambiguous or the change is hard to reverse.", "Stop when a request is ambiguous or the change is hard to reverse.", agentsRewrittenPaths, reviewClean},
	{"Ask for direction before proceeding.", "Ask for direction before proceeding.", agentsRewrittenPaths, reviewClean},

	{"Place the count paragraph first under `## Summary`.", "Place the count paragraph first under `## Summary`.", archRewrittenPaths, reviewClean},
	{"Start the count paragraph with `This adoption covers`.", "Start the count paragraph with `This adoption covers`.", archRewrittenPaths, reviewClean},
	{"Recompute the protected-region digest after adoption.", "Recompute the protected-region digest after adoption.", auditRewrittenPaths, reviewClean},
	{"Require the protected-region digest to match the emitted digest.", "Require the protected-region digest to match the emitted digest.", auditRewrittenPaths, reviewClean},

	{"Require `--version` to exit 0.", "Require `--version` to exit 0.", utilityVersionPaths, reviewClean},
	{"Require `--version` to print exactly `<utility-id> <MAJOR.MINOR.PATCH>` or `<utility-id> v<MAJOR.MINOR.PATCH>` plus its newline to stdout.", "Require `--version` to print exactly `<utility-id> <MAJOR.MINOR.PATCH>` or `<utility-id> v<MAJOR.MINOR.PATCH>` plus its newline to stdout.", utilityVersionPaths, reviewClean},
	{"Require `--version` to write nothing to stderr.", "Require `--version` to write nothing to stderr.", utilityVersionPaths, reviewClean},
	{"Run ordinary canonical pre-change validation for Go prep.", "Run ordinary canonical pre-change validation for Go prep.", buildReleaseRewrittenPaths, reviewClean},
	{"Run ordinary canonical post-change validation for Go prep.", "Run ordinary canonical post-change validation for Go prep.", goPrepPaths, reviewClean},
	{"Reserve validation-token evidence for Rust prep.", "Reserve validation-token evidence for Rust prep.", rustPrepPaths, reviewClean},
	{"Refresh validation-token evidence for Rust prep.", "Refresh validation-token evidence for Rust prep.", rustPrepPaths, reviewClean},
	{"Rebuild a release from its clean tagged commit before publication.", "Rebuild a release from its clean tagged commit before publication.", codeStacksRewrittenPaths, reviewClean},
	{"Install the rebuilt release before publication.", "Install the rebuilt release before publication.", codeStacksRewrittenPaths, reviewClean},

	{"Run ordinary canonical pre-change validation during Go release prep.", "Run ordinary canonical pre-change validation during Go release prep.", goPrepPaths, reviewClean},
	{"Run ordinary canonical post-change validation during Go release prep.", "Run ordinary canonical post-change validation during Go release prep.", goPrepPaths, reviewClean},
	{"Bump the root package version during release prep.", "Bump the root package version during release prep.", codeStacksRewrittenPaths, reviewClean},
	{"Refresh `Cargo.lock` during release prep.", "Refresh `Cargo.lock` during release prep.", codeStacksRewrittenPaths, reviewClean},
	{"Accept declared binary names for scoped builds.", "Accept declared binary names for scoped builds.", codeStacksRewrittenPaths, reviewClean},
	{"Preserve package-wide shared validation during scoped builds.", "Preserve package-wide shared validation during scoped builds.", codeStacksRewrittenPaths, reviewClean},
	{"Derive release versions from Git tags.", "Derive release versions from Git tags.", codeStacksRewrittenPaths, reviewClean},
	{"Leave `Package.swift` unchanged during release prep.", "Leave `Package.swift` unchanged during release prep.", codeStacksRewrittenPaths, reviewClean},
	{"Build only selected executable products during scoped builds.", "Build only selected executable products during scoped builds.", codeStacksRewrittenPaths, reviewClean},
	{"Install only selected executable products during scoped builds.", "Install only selected executable products during scoped builds.", codeStacksRewrittenPaths, reviewClean},

	{"Never assume old data fits new schemas.", "Verify old data compatibility with new schemas.", developmentRewrittenPaths, reviewCorrectedStarter},
	{"Write migration logic for old data.", "Write migration logic for old data.", developmentRewrittenPaths, reviewClean},
	{"Fail explicitly when migration logic is unavailable.", "Fail explicitly when migration logic is unavailable.", developmentRewrittenPaths, reviewClean},

	{"Run `./build.sh` when the change touches code or build-relevant files (skip for AC critique, doc-only review, design discussion).", "Run `./build.sh` when the change touches code or build-relevant files (skip for AC critique, doc-only review, design discussion).", rolesRewrittenPaths, reviewClean},
	{"Confirm that `./build.sh` passes when the change touches code or build-relevant files.", "Confirm that `./build.sh` passes when the change touches code or build-relevant files.", rolesRewrittenPaths, reviewClean},
	{"Run each acceptance test in the active AC when it can be exercised.", "Run each acceptance test in the active AC when it can be exercised.", rolesRewrittenPaths, reviewClean},
	{"Report the result of each exercised acceptance test.", "Report the result of each exercised acceptance test.", rolesRewrittenPaths, reviewClean},
	{"State explicitly why each unexercised acceptance test was only reasoned about.", "State explicitly why each unexercised acceptance test was only reasoned about.", rolesRewrittenPaths, reviewClean},
	{"Do not negotiate scope questions without the director in the loop.", "Do not negotiate scope questions without the director in the loop.", rolesRewrittenPaths, reviewClean},
	{"Do not resolve scope questions without the director in the loop.", "Do not resolve scope questions without the director in the loop.", rolesRewrittenPaths, reviewClean},

	{"Grep the repository for all references when renaming or moving a file.", "Grep the repository for all references when renaming or moving a file.", editingRewrittenPaths, reviewClean},
	{"Update every reference in the same pass.", "Update every reference in the same pass.", editingRewrittenPaths, reviewClean},
}

// retiredReviewedInstructions lists reviewed instructions whose current
// wording was later deleted because another governance file owns the rule.
var retiredReviewedInstructions = map[string]bool{
	"Report the result of each exercised acceptance test.":          true,
	"Run ordinary canonical pre-change validation for Go prep.":     true,
	"Make repository edits only after explicit user authorization.": true,
}

var currentInstructionReplacements = map[string]string{
	"State explicitly why each unexercised acceptance test was only reasoned about.":                                                             "State why an unexercised acceptance test was only reasoned about when its labels do not explain it.",
	"Require `--version` to print exactly `<utility-id> <MAJOR.MINOR.PATCH>` or `<utility-id> v<MAJOR.MINOR.PATCH>` plus its newline to stdout.": "Require `--version` to print exactly `<utility-id> v<MAJOR.MINOR.PATCH>` plus its newline to stdout.",
	"Place the count paragraph first under `## Summary`.":                                                                                        "Place the repository paragraph first under `## Summary`.",
	"Start the count paragraph with `This adoption covers`.":                                                                                     "Start the count paragraph with `Govna found`.",
	"Run `./build.sh` when the change touches code or build-relevant files (skip for AC critique, doc-only review, design discussion).":          "Run `./build.sh` only when required build evidence is missing or stale.",
	"Confirm that `./build.sh` passes when the change touches code or build-relevant files.":                                                     "Check that current evidence shows `./build.sh` passed when the change touches code or build-relevant files.",
	"Run each acceptance test in the active AC when it can be exercised.":                                                                        "Run each acceptance test in the active AC when its current disposition is unavailable.",
	"Report the result of each exercised acceptance test.":                                                                                       "Report each current acceptance-test disposition.",
	"Run ordinary canonical pre-change validation for Go prep.":                                                                                  "Use the successful final full build and clean Ratify review as current Package evidence.",
	"Run ordinary canonical post-change validation for Go prep.":                                                                                 "Keep Go prep free of canonical build, Go build, and Go dependency commands.",
	"Rebuild a release from its clean tagged commit before publication.":                                                                         "Require clean committed `HEAD` before release compilation.",
	"Install the rebuilt release before publication.":                                                                                            "Install every validated utility by atomic adjacent replacement.",
	"Run ordinary canonical pre-change validation during Go release prep.":                                                                       "Keep Go prep free of canonical build, Go build, and Go dependency commands.",
	"Run ordinary canonical post-change validation during Go release prep.":                                                                      "Keep Go prep free of canonical build, Go build, and Go dependency commands.",
}

func currentReviewedInstruction(review rewrittenInstructionReview) string {
	if current, ok := currentInstructionReplacements[review.v033]; ok {
		return current
	}
	return review.v033
}

type generatedInstructionTemplate struct {
	id   string
	text string
}

var generatedInstructionManifest = []generatedInstructionTemplate{
	{"I01", "Verify AGENTS.md and govna/roles.md match their hashes in govna/canon-baseline.txt."},
	{"I02", "Verify each repository-owned section still holds this repository's own rules."},
	{"I03", "Verify CLAUDE.md no longer exists."},
	{"I04", "Verify CLAUDE.md is deleted or deliberately kept."},
	{"I05", "Resolve every Director choice in chat."},
	{"I06", "Leave this generated AC unchanged."},
	{"I07", "Create a temporary copy of the embedded Govna files with govna render."},
	{"I08", "Confirm each file selected for update exists in the selected CODE render."},
	{"I09", "Apply each Director choice only to its authorized file region."},
	{"I10", "Write govna/canon-baseline.txt from the scratch render only after every other applicable acceptance test and routing outcome passes and the resolved repository check succeeds or its Not applicable evidence holds."},
	{"I11", "Install <replacement> before retired-source routing for <path>."},
	{"I12", "Write govna/canon-baseline.txt from the final temporary render only after all other work is complete and the repository check succeeds."},
	{"I13", "Create govna/metadata.txt from the selected temporary render before govna/canon-baseline.txt installation."},
	{"I14", "Create <path> from the selected temporary render."},
	{"I15", "Verify every file selected for update except govna/canon-baseline.txt against the rendered Govna files and every preserved file against govna/preserve.txt."},
	{"I16", "Preserve the protected region in <path> from <boundary> through EOF with SHA-256 <hash> for any update choice."},
	{"I17", "Run <command> after the selected file updates and before govna/canon-baseline.txt installation (<evidence>)."},
	{"I18", "Verify the final file update installed govna/canon-baseline.txt from the same temporary render."},
	{"I19", "Create a temporary copy of the selected Govna files with <render-command>."},
	{"I20", "Preserve every file under Routing Decisions until the Director resolves it."},
	{"I21", "Apply each in-scope removal and Director choice."},
	{"I22", "Apply each in-scope removal."},
	{"I23", "Compare <path> with <diff-command>."},
	{"I24", "Choose what to remove from <path>: only its Govna-managed section, nothing, or the whole file."},
	{"I25", "Verify every resolved removal target under ## In Scope is absent."},
	{"I26", "Verify every file under Routing Decisions matches its Director-resolved action."},
	{"I27", "Verify every keep-local choice is applied before the final removal of govna/preserve.txt."},
	{"I28", "Choose the repository check in chat."},
	{"I29", "Verify the chosen repository check succeeds before govna/canon-baseline.txt installation."},
	{"I30", "Convert <phrases> into govna/preserve.txt for a conversion choice on <path>."},
	{"I31", "Verify every applicable marker-only AT for <path> before legacy-phrase cleanup."},
	{"I32", "Remove <phrases> from CHANGELOG.md after marker-only verification for <path>."},
	{"I33", "Convert <phrases> into govna/preserve.txt for a preserve choice on <path>."},
	{"I34", "Verify every applicable resolved-route AT for <path> before legacy-phrase cleanup."},
	{"I35", "Remove <phrases> from CHANGELOG.md after resolved-state verification for <path>."},
	{"I36", "Verify <path> remains byte-identical with SHA-256 <hash> for every marker-only choice."},
	{"I37", "Verify <path> remains absent for every marker-only choice."},
	{"I38", "Verify <path> occurs exactly once in govna/preserve.txt when its marker-only action is convert."},
	{"I39", "Verify <path> remains in govna/preserve.txt when its marker-only action is remove."},
	{"I40", "Verify <path> remains absent from govna/preserve.txt when its marker-only action is remove."},
	{"I41", "Verify every exact legacy phrase in <phrases> is absent from the Unreleased CHANGELOG Summary after the marker-only choice for <path>."},
	{"I42", "Verify <path> matches its applicable rendered canon region when its resolved action is sync."},
	{"I43", "Verify <path> is absent from govna/preserve.txt when its resolved action is sync."},
	{"I44", "Verify <path> remains present when its resolved action is preserve."},
	{"I45", "Verify <path> occurs exactly once in govna/preserve.txt when its resolved action is preserve."},
	{"I46", "Verify <path> is absent when its resolved action is delete."},
	{"I47", "Verify <path> is absent from govna/preserve.txt when its resolved action is delete."},
	{"I48", "Verify the Director response names a migration destination for <path> when its resolved action is migrate."},
	{"I49", "Verify <path> is absent unless the Director explicitly preserves it when its resolved action is migrate."},
	{"I50", "Verify any canon-backed migration destination for <path> matches its applicable rendered canon region."},
	{"I51", "Verify any repository-owned migration destination for <path> matches the Director-stated result."},
	{"I52", "Verify <path> is absent from govna/preserve.txt when its resolved action is a canon-backed migration."},
	{"I53", "Verify <replacement> matches its applicable rendered canon region before retired-source routing for <path>."},
	{"I54", "Verify legacy-phrase cleanup for <path> starts only after every applicable target-state and registry-state AT passes."},
	{"I55", "Verify every exact legacy phrase in <phrases> is absent from the Unreleased CHANGELOG Summary after the resolved action for <path>."},
	{"I56", "Verify every applicable direct-update AT for <path> before legacy-phrase cleanup."},
	{"I57", "Verify the Unreleased CHANGELOG Summary changes only through exact removal of <phrases> for <path>."},
	{"I58", "Verify every CHANGELOG line outside the Unreleased Summary remains byte-identical for <path>."},
	{"I59", "Use the same resolved Govna executable that emitted this AC."},
	{"I60", "Verify its detailed version output matches this AC's guarded marker."},
	{"I61", "Create one unique system-temporary scratch directory outside this repository."},
	{"I62", "Render the selected canon into that directory once with the resolved executable."},
	{"I63", "Verify the rendered govna/canon-baseline.txt canon version matches this AC's guarded marker."},
	{"I64", "Verify <path> is absent from the selected scratch render with <absence-command>."},
	{"I65", "Review the exact proposed rules."},
	{"I66", "Check rule overlap and placement."},
	{"I67", "Resolve every candidate reference."},
	{"I68", "Do not re-run govna audit as an implementation gate for the emitted AC."},
	{"I69", "Verify target-side acceptance evidence."},
	{"I70", "Keep this emitted AC and every consumer file unchanged."},
	{"I71", "Remove the exact scratch directory before reporting Audit completion or a blocker."},
	{"I72", "Use no JSON diff field as required review evidence."},
	{"I73", "Compare the canon zone of <path> above exact boundary <boundary> with <diff-command>."},
	{"I74", "Render the child files once into a second scratch directory with <render-command>."},
	{"I75", "Create a temporary copy of the child files with govna render --child."},
	{"I76", "Verify <path> keeps every row and passes the canonical CHANGELOG heading and two-column table shape."},
	{"I77", "Verify every written child file matches govna render --child for the <stack> stack."},
	{"I78", "Verify ./build.sh runs the build of <child> before its own steps."},
	{"I79", "Create the orphan note with govna render --orphan <orphan-scratch>."},
	{"I80", "Copy <orphan-scratch>/AGENTS.md to <path>."},
	{"I81", "Remove the <child> line from govna/children.txt."},
	{"I82", "Verify <path> matches govna render --orphan."},
	{"I83", "Verify govna/children.txt no longer lists <child>."},
	{"I84", "Copy <orphan-scratch>/AGENTS.md over each child AGENTS.md under ## In Scope."},
	{"I85", "Confirm each parent file selected for update exists in the selected CODE render."},
	{"I86", "Confirm each child file selected for update exists in the child render."},
	{"I87", "Run ./build.sh in <child> before the parent's next full build."},
	{"I88", "Plan follow-up child work as a second AC in the same release batch as this AC."},
	{"I89", "Move the replaced child AGENTS.md rules into this parent's AGENTS.md ## Project Rules under ### <name>."},
	{"I90", "Verify each rule from the replaced <child>/AGENTS.md is in this parent's ## Project Rules under ### <name> or was dropped on purpose."},
	{"I91", "Verify each updated parent file matches the temporary copy above its registered boundary."},
	{"I92", "Verify every line from the boundary heading down is unchanged in each updated parent file."},
	{"I93", "Verify each updated file's line in govna/canon-baseline.txt equals its line in the same temporary copy's baseline."},
	{"I94", "Apply each resolved routing action while leaving the emitted AC stub unchanged."},
	{"I95", "Preserve the boundary heading and every line below it as repo-owned content."},
	{"I96", "Resolve an unresolved emitted repository check in chat."},
	{"I97", "Cite repository evidence when choosing Not applicable for the repository check."},
}

var generatedSecondAction = regexp.MustCompile(`(?i)(?:\b(?:and|or|then)\s+(?:also\s+)?|;\s*|[.!?]\s+)(?:apply|choose|compare|create|install|leave|preserve|remove|render|resolve|satisfy|verify)(?:\s|$)|\b(?:before|after)\s+(?:apply|choose|compare|create|install|leave|preserve|remove|render|resolve|satisfy|verify|applying|choosing|comparing|creating|installing|leaving|preserving|removing|rendering|resolving|satisfying|verifying)(?:\s|$)`)

var (
	protectedRegionInstruction = regexp.MustCompile("^Preserve the protected region in `[^`]+` from `[^`]+` through EOF with SHA-256 `[^`]+` for any update choice\\.$")
	inferredCheckInstruction   = regexp.MustCompile("^Run `[^`]+` after the selected file updates and before `govna/canon-baseline.txt` installation \\([^)]*\\)\\.$")
	notApplicableInstruction   = regexp.MustCompile("^Verify the `Not applicable` evidence still holds after the selected file updates and before `govna/canon-baseline.txt` installation \\([^)]*\\)\\.$")
	renderRemovalInstruction   = regexp.MustCompile("^Create a temporary copy of the selected Govna files with `govna render --flavor (?:doc|code(?: --stack [^`]+)?) <scratch>`\\.$")
	compareRemovalInstruction  = regexp.MustCompile("^Compare `[^`]+` with `diff (?:-ru <scratch>/[^`]+ [^`]+|-u /dev/null <scratch>/[^`]+|-u <child-scratch>/[^`]+ [^`]+|-u /dev/null <child-scratch>/[^`]+)`\\.$")
	auditCanonZoneInstruction  = regexp.MustCompile("^Compare the canon zone of `[^`]+` above exact boundary `[^`]+` with `diff -u .+`\\.$")
	auditAbsentInstruction     = regexp.MustCompile("^Verify `[^`]+` is absent from the selected scratch render with `test ! -e <scratch>/[^`]+`\\.$")
	chooseRemovalInstruction   = regexp.MustCompile("^Choose what to remove from `[^`]+`: only its Govna-managed section, nothing, or the whole file\\.$")
	otherMigrationInstruction  = regexp.MustCompile("^Create `[^`]+` from the selected temporary render\\.$")
)

var generatedDynamicInstructions = []struct {
	pattern    *regexp.Regexp
	normalized string
}{
	{regexp.MustCompile("^Install `[^`]+` before retired-source routing for `[^`]+`\\.$"), "Install <replacement> before retired-source routing for <path>."},
	{regexp.MustCompile("^Convert .+ into `govna/preserve\\.txt` for a conversion choice on `[^`]+`\\.$"), "Convert <phrases> into govna/preserve.txt for a conversion choice on <path>."},
	{regexp.MustCompile("^Verify every applicable marker-only AT for `[^`]+` before legacy-phrase cleanup\\.$"), "Verify every applicable marker-only AT for <path> before legacy-phrase cleanup."},
	{regexp.MustCompile("^Remove .+ from `CHANGELOG\\.md` after marker-only verification for `[^`]+`\\.$"), "Remove <phrases> from CHANGELOG.md after marker-only verification for <path>."},
	{regexp.MustCompile("^Convert .+ into `govna/preserve\\.txt` for a preserve choice on `[^`]+`\\.$"), "Convert <phrases> into govna/preserve.txt for a preserve choice on <path>."},
	{regexp.MustCompile("^Verify every applicable resolved-route AT for `[^`]+` before legacy-phrase cleanup\\.$"), "Verify every applicable resolved-route AT for <path> before legacy-phrase cleanup."},
	{regexp.MustCompile("^Remove .+ from `CHANGELOG\\.md` after resolved-state verification for `[^`]+`\\.$"), "Remove <phrases> from CHANGELOG.md after resolved-state verification for <path>."},
	{regexp.MustCompile("^Verify `[^`]+` remains byte-identical with SHA-256 `[^`]+` for every marker-only choice\\.$"), "Verify <path> remains byte-identical with SHA-256 <hash> for every marker-only choice."},
	{regexp.MustCompile("^Verify `[^`]+` remains absent for every marker-only choice\\.$"), "Verify <path> remains absent for every marker-only choice."},
	{regexp.MustCompile("^Verify `[^`]+` occurs exactly once in `govna/preserve\\.txt` when its marker-only action is convert\\.$"), "Verify <path> occurs exactly once in govna/preserve.txt when its marker-only action is convert."},
	{regexp.MustCompile("^Verify `[^`]+` remains in `govna/preserve\\.txt` when its marker-only action is remove\\.$"), "Verify <path> remains in govna/preserve.txt when its marker-only action is remove."},
	{regexp.MustCompile("^Verify `[^`]+` remains absent from `govna/preserve\\.txt` when its marker-only action is remove\\.$"), "Verify <path> remains absent from govna/preserve.txt when its marker-only action is remove."},
	{regexp.MustCompile("^Verify every exact legacy phrase in .+ is absent from the Unreleased CHANGELOG Summary after the marker-only choice for `[^`]+`\\.$"), "Verify every exact legacy phrase in <phrases> is absent from the Unreleased CHANGELOG Summary after the marker-only choice for <path>."},
	{regexp.MustCompile("^Verify `[^`]+` matches its applicable rendered canon region when its resolved action is sync\\.$"), "Verify <path> matches its applicable rendered canon region when its resolved action is sync."},
	{regexp.MustCompile("^Verify `[^`]+` is absent from `govna/preserve\\.txt` when its resolved action is sync\\.$"), "Verify <path> is absent from govna/preserve.txt when its resolved action is sync."},
	{regexp.MustCompile("^Verify `[^`]+` remains present when its resolved action is preserve\\.$"), "Verify <path> remains present when its resolved action is preserve."},
	{regexp.MustCompile("^Verify `[^`]+` occurs exactly once in `govna/preserve\\.txt` when its resolved action is preserve\\.$"), "Verify <path> occurs exactly once in govna/preserve.txt when its resolved action is preserve."},
	{regexp.MustCompile("^Verify `[^`]+` is absent when its resolved action is delete\\.$"), "Verify <path> is absent when its resolved action is delete."},
	{regexp.MustCompile("^Verify `[^`]+` is absent from `govna/preserve\\.txt` when its resolved action is delete\\.$"), "Verify <path> is absent from govna/preserve.txt when its resolved action is delete."},
	{regexp.MustCompile("^Verify the Director response names a migration destination for `[^`]+` when its resolved action is migrate\\.$"), "Verify the Director response names a migration destination for <path> when its resolved action is migrate."},
	{regexp.MustCompile("^Verify `[^`]+` is absent unless the Director explicitly preserves it when its resolved action is migrate\\.$"), "Verify <path> is absent unless the Director explicitly preserves it when its resolved action is migrate."},
	{regexp.MustCompile("^Verify any canon-backed migration destination for `[^`]+` matches its applicable rendered canon region\\.$"), "Verify any canon-backed migration destination for <path> matches its applicable rendered canon region."},
	{regexp.MustCompile("^Verify any repository-owned migration destination for `[^`]+` matches the Director-stated result\\.$"), "Verify any repository-owned migration destination for <path> matches the Director-stated result."},
	{regexp.MustCompile("^Verify `[^`]+` is absent from `govna/preserve\\.txt` when its resolved action is a canon-backed migration\\.$"), "Verify <path> is absent from govna/preserve.txt when its resolved action is a canon-backed migration."},
	{regexp.MustCompile("^Verify `[^`]+` matches its applicable rendered canon region before retired-source routing for `[^`]+`\\.$"), "Verify <replacement> matches its applicable rendered canon region before retired-source routing for <path>."},
	{regexp.MustCompile("^Verify legacy-phrase cleanup for `[^`]+` starts only after every applicable target-state and registry-state AT passes\\.$"), "Verify legacy-phrase cleanup for <path> starts only after every applicable target-state and registry-state AT passes."},
	{regexp.MustCompile("^Verify every exact legacy phrase in .+ is absent from the Unreleased CHANGELOG Summary after the resolved action for `[^`]+`\\.$"), "Verify every exact legacy phrase in <phrases> is absent from the Unreleased CHANGELOG Summary after the resolved action for <path>."},
	{regexp.MustCompile("^Verify every applicable direct-update AT for `[^`]+` before legacy-phrase cleanup\\.$"), "Verify every applicable direct-update AT for <path> before legacy-phrase cleanup."},
	{regexp.MustCompile("^Verify the Unreleased CHANGELOG Summary changes only through exact removal of .+ for `[^`]+`\\.$"), "Verify the Unreleased CHANGELOG Summary changes only through exact removal of <phrases> for <path>."},
	{regexp.MustCompile("^Verify every CHANGELOG line outside the Unreleased Summary remains byte-identical for `[^`]+`\\.$"), "Verify every CHANGELOG line outside the Unreleased Summary remains byte-identical for <path>."},
	{auditAbsentInstruction, "Verify <path> is absent from the selected scratch render with <absence-command>."},
	{regexp.MustCompile("^Render the child files once into a second scratch directory with `govna render --child --stack [^`]+ <child-scratch>`\\.$"), "Render the child files once into a second scratch directory with <render-command>."},
	{regexp.MustCompile("^Verify `[^`]+` keeps every row and passes the canonical CHANGELOG heading and two-column table shape\\.$"), "Verify <path> keeps every row and passes the canonical CHANGELOG heading and two-column table shape."},
	{regexp.MustCompile("^Verify every written child file matches `govna render --child` for the [A-Za-z]+ stack\\.$"), "Verify every written child file matches govna render --child for the <stack> stack."},
	{regexp.MustCompile("^Verify `\\./build\\.sh` runs the build of `[^`]+` before its own steps\\.$"), "Verify ./build.sh runs the build of <child> before its own steps."},
	{regexp.MustCompile("^Copy `<orphan-scratch>/AGENTS\\.md` to `[^`]+`\\.$"), "Copy <orphan-scratch>/AGENTS.md to <path>."},
	{regexp.MustCompile("^Remove the `[^`]+` line from `govna/children\\.txt`\\.$"), "Remove the <child> line from govna/children.txt."},
	{regexp.MustCompile("^Verify `[^`]+` matches `govna render --orphan`\\.$"), "Verify <path> matches govna render --orphan."},
	{regexp.MustCompile("^Verify `govna/children\\.txt` no longer lists `[^`]+`\\.$"), "Verify govna/children.txt no longer lists <child>."},
	{regexp.MustCompile("^Run `\\./build\\.sh` in `[^`]+` before the parent's next full build\\.$"), "Run ./build.sh in <child> before the parent's next full build."},
	{regexp.MustCompile("^Move the replaced child `AGENTS\\.md` rules into this parent's `AGENTS\\.md` `## Project Rules` under `### [^`]+`\\.$"), "Move the replaced child AGENTS.md rules into this parent's AGENTS.md ## Project Rules under ### <name>."},
	{regexp.MustCompile("^Verify each rule from the replaced `[^`]+/AGENTS\\.md` is in this parent's `## Project Rules` under `### [^`]+` or was dropped on purpose\\.$"), "Verify each rule from the replaced <child>/AGENTS.md is in this parent's ## Project Rules under ### <name> or was dropped on purpose."},
}

var generatedProseStarters = func() map[string]bool {
	words := strings.Fields("Add Adopt Allow Apply Ask Avoid Begin Capture Change Check Choose Classify Compare Complete Confirm Continue Create Define Delete Detect Do Draft Edit Emit End Ensure Extricate Fail Follow Format Infer Install Keep Leave Limit Make Mark Move Omit Pass Place Plan Prefer Preserve Prevent Prohibit Record Refresh Reject Remove Render Replace Require Reserve Resolve Restore Return Reuse Review Route Run Satisfy Scan Set Skip Split Start State Stop Synchronize Treat Update Use Validate Verify Wait Write Implement")
	starters := make(map[string]bool, len(words))
	for _, word := range words {
		starters[word] = true
	}
	return starters
}()

func TestGeneratedInstructionManifest(t *testing.T) {
	if len(generatedInstructionManifest) != 97 {
		t.Fatalf("generated instruction manifest has %d entries, want 97", len(generatedInstructionManifest))
	}
	seenText := map[string]string{}
	for index, instruction := range generatedInstructionManifest {
		wantID := fmt.Sprintf("I%02d", index+1)
		if instruction.id != wantID {
			t.Errorf("generated instruction ID %q at index %d, want %q", instruction.id, index, wantID)
		}
		if instruction.text == "" {
			t.Errorf("generated instruction %s is empty", instruction.id)
			continue
		}
		if prior, exists := seenText[instruction.text]; exists {
			t.Errorf("generated instruction %s duplicates %s: %s", instruction.id, prior, instruction.text)
		}
		seenText[instruction.text] = instruction.id
		if normalized := normalizeGeneratedInstruction(instruction.text); normalized != instruction.text {
			t.Errorf("manifest instruction %s is not normalized: %q -> %q", instruction.id, instruction.text, normalized)
		}
		if err := validateGeneratedInstruction(instruction.text); err != nil {
			t.Errorf("generated instruction %s is invalid: %v", instruction.id, err)
		}
	}
}

func TestGeneratedDynamicInstructionManifestCoverage(t *testing.T) {
	if len(generatedDynamicInstructions) != 42 {
		t.Fatalf("dynamic generated instruction normalizers=%d, want 42", len(generatedDynamicInstructions))
	}
	manifest := generatedManifestByText(t)
	seen := map[string]bool{}
	for _, candidate := range generatedDynamicInstructions {
		if candidate.pattern == nil || candidate.normalized == "" {
			t.Fatalf("incomplete dynamic generated instruction normalizer: %+v", candidate)
		}
		if seen[candidate.normalized] {
			t.Errorf("duplicate dynamic generated instruction normalization: %s", candidate.normalized)
		}
		seen[candidate.normalized] = true
		if manifest[candidate.normalized] == "" {
			t.Errorf("dynamic generated instruction is outside the manifest: %s", candidate.normalized)
		}
	}
}

func TestGeneratedInstructionStarters(t *testing.T) {
	for _, text := range []string{
		"Director reads AGENTS.md.",
		"Removed files no longer exist.",
		"Every preserve decision is applied.",
		"When a path is synced, preserve its tail.",
		"Never assume generated prose is valid.",
		"Always run the command.",
		"CLAUDE.md remains a regular file.",
	} {
		if generatedImperativeStarter(text) {
			t.Errorf("accepted invalid generated instruction starter: %s", text)
		}
	}
	seen := map[string]bool{}
	for _, instruction := range generatedInstructionManifest {
		starter := firstInstructionWord(instruction.text)
		if seen[starter] {
			continue
		}
		seen[starter] = true
		if !generatedImperativeStarter(instruction.text) {
			t.Errorf("rejected manifest starter %s: %s", starter, instruction.text)
		}
	}
}

func TestGeneratedInstructionAtomicity(t *testing.T) {
	for _, text := range []string{
		"Verify the path and Remove the legacy phrase.",
		"Verify the path; Remove the legacy phrase.",
		"Verify the path. Remove the legacy phrase.",
		"Verify the path then Remove the legacy phrase.",
		"Compare the path before choosing its route.",
		"Verify the path after applying the route.",
	} {
		if !generatedSecondAction.MatchString(text) {
			t.Errorf("did not reject generated compound action: %s", text)
		}
		if err := validateGeneratedInstruction(text); err == nil {
			t.Errorf("generated instruction gate accepted compound action: %s", text)
		}
	}
	for _, instruction := range generatedInstructionManifest {
		if generatedSecondAction.MatchString(instruction.text) {
			t.Errorf("rejected atomic manifest instruction %s: %s", instruction.id, instruction.text)
		}
	}
}

func TestGeneratedGoldenInstructionGate(t *testing.T) {
	expected := map[string]map[string]int{
		"internal/apply/testdata/fresh-code-golden.md": {"I01": 1},
		"internal/apply/testdata/fresh-doc-golden.md":  {"I01": 1},
		"internal/apply/testdata/existing-golden.md":   {"I01": 1, "I02": 1, "I04": 1},
		"internal/audit/testdata/actionable-golden.md": {
			"I05": 1, "I06": 1, "I07": 1, "I08": 1, "I09": 1, "I10": 1, "I94": 1, "I95": 1, "I96": 1, "I97": 1, "I68": 1, "I15": 1, "I17": 1, "I18": 1, "I23": 2,
			"I44": 1, "I45": 1, "I46": 1, "I47": 1, "I48": 1, "I49": 1, "I50": 1, "I51": 1, "I52": 1,
			"I59": 1, "I60": 1, "I61": 1, "I62": 1, "I63": 1, "I64": 1, "I65": 1, "I66": 1, "I67": 1,
			"I69": 1, "I70": 1, "I71": 1, "I72": 1,
		},
		"internal/audit/testdata/unresolved-validation-golden.md": {
			"I05": 1, "I06": 1, "I07": 1, "I08": 1, "I09": 1, "I10": 1, "I94": 1, "I95": 1, "I96": 1, "I97": 1, "I68": 1, "I15": 1, "I16": 1, "I18": 1, "I23": 2, "I28": 1, "I29": 1,
			"I42": 1, "I43": 1, "I44": 1, "I45": 1, "I46": 1, "I47": 1, "I48": 1, "I49": 1, "I50": 1, "I51": 1, "I52": 1,
			"I59": 1, "I60": 1, "I61": 1, "I62": 1, "I63": 1, "I65": 1, "I66": 1, "I67": 1, "I69": 1,
			"I70": 1, "I71": 1, "I72": 1, "I73": 1,
		},
		"internal/remove/testdata/removal-golden.md": {
			"I05": 1, "I19": 1, "I20": 1, "I21": 1, "I23": 2, "I24": 2, "I25": 1, "I26": 1, "I27": 1,
		},
		"internal/apply/testdata/child-golden.md":          {"I77": 1, "I78": 1, "I87": 1, "I88": 1, "I91": 1, "I92": 1, "I93": 1},
		"internal/remove/testdata/child-removal-golden.md": {"I79": 1, "I80": 1, "I81": 1, "I82": 1, "I83": 1},
		"internal/audit/testdata/child-golden.md": {
			"I05": 1, "I06": 1, "I07": 1, "I09": 1, "I10": 1, "I94": 1, "I95": 1, "I96": 1, "I97": 1, "I68": 1, "I15": 1, "I17": 1, "I18": 1, "I23": 3,
			"I42": 1, "I43": 1, "I44": 1, "I45": 1, "I46": 1, "I47": 1, "I48": 1, "I49": 1, "I50": 1, "I51": 1, "I52": 1,
			"I59": 1, "I60": 1, "I61": 1, "I62": 1, "I63": 1, "I65": 1, "I66": 1, "I67": 1, "I69": 1,
			"I70": 1, "I71": 1, "I72": 1, "I74": 1, "I75": 1, "I76": 1, "I85": 1, "I86": 1,
		},
	}
	manifest := generatedManifestByText(t)
	root := filepath.Join("..", "..")
	for path, want := range expected {
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]int{}
		for _, instruction := range extractGeneratedInstructions(string(content)) {
			if err := validateGeneratedInstruction(instruction); err != nil {
				t.Errorf("%s: %v", path, err)
				continue
			}
			normalized := normalizeGeneratedInstruction(instruction)
			got[manifest[normalized]]++
		}
		if !equalInstructionCounts(got, want) {
			t.Errorf("%s instruction occurrences=%v want=%v", path, got, want)
		}
	}
}

func TestGeneratedInstructionDocumentation(t *testing.T) {
	expectations := map[string][]string{
		"README.md": {
			"executable version—the version of the installed `govna` program—separately from the canon version",
			"stub filenames remain keyed by canon version",
			"legacy canon-only marker upgrades in place",
			"language checks run separately from byte-for-byte fixture comparisons",
		},
		"arch.md": {
			"executable version and canon version separately",
			"one unedited AC keyed by canon version",
			"marker records the executable and canon versions separately",
			"one canon-version-keyed removal AC",
		},
	}
	root := filepath.Join("..", "..")
	for path, required := range expectations {
		content, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		for _, phrase := range required {
			if !strings.Contains(string(content), phrase) {
				t.Errorf("%s omits generated-emission documentation %q", path, phrase)
			}
		}
	}
}

func TestPlainLanguageContractAndMirrors(t *testing.T) {
	root := filepath.Join("..", "..")
	paths := []string{
		"AGENTS.md",
		"internal/canon/assets/base/AGENTS.md.tmpl",
		"internal/canon/assets/overlays/doc/files/AGENTS.md.tmpl",
	}
	required := []string{
		"### Plain Language\n\n- Apply plain-language rules to responses, ACs, findings, completion reports, and release summaries.\n- Lead with the concrete problem, effect, or decision in plain language.\n- Pair each necessary Govna label with its plain-language meaning at first use in a document.",
		"- Treat changed-content integrity, AC-template structure, Plain Language, Instruction Style, and applicable Pre-Implementation Verification as the tests-in-the-same-pass gate when a change pass creates or edits only an active AC document.",
		"- Confirm the AC title and Summary lead with the concrete outcome in plain language.",
	}
	for _, path := range paths {
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		for _, text := range required {
			if strings.Count(string(content), text) != 1 {
				t.Errorf("%s requires one occurrence of %q", path, text)
			}
		}
	}
}

// TestPartAndIdeaIdentifiersAllowedInActiveACDocuments checks that AC, AT,
// Part, and IE identifiers share one reservation rule that allows active AC
// documents, and that the unused Class and Round identifiers have no rule.
func TestPartAndIdeaIdentifiersAllowedInActiveACDocuments(t *testing.T) {
	const rules = "- Reserve bare AC, AT, Part, and IE identifiers for CHANGELOG rows, commit messages, active `govna/ac<N>-<slug>.md` documents, literal examples in `govna/ac-template.md`, and `Historical:` comments.\n" +
		"- Allow bare IE identifiers anywhere in `plan.md`.\n" +
		"- Treat root `AGENTS.md`, `README.md`, %s`plan.md`, %s`CHANGELOG.md`, and every Markdown file under `govna/` as governed Markdown.\n" +
		"- Treat every other bare AC, AT, Part, or IE identifier in governed Markdown as out of bounds.\n" +
		"- Apply no bare-identifier rule to any other Markdown file.\n"
	contracts := map[string]string{"AGENTS.md": readSourceForLanguageTest(t, "AGENTS.md")}
	for name, config := range map[string]Config{
		"rendered CODE AGENTS.md": {Flavor: Code, RepoName: "widget", Stack: "Go", ModulePath: "example.com/widget"},
		"rendered DOC AGENTS.md":  {Flavor: Doc, RepoName: "handbook"},
	} {
		files, err := Render(config)
		if err != nil {
			t.Fatal(err)
		}
		contracts[name] = fileText(t, files, "AGENTS.md")
	}
	for name, content := range contracts {
		// DOC has no arch.md or history.md, so its rule names neither.
		want := fmt.Sprintf(rules, "`arch.md`, ", "`history.md`, ")
		if name == "rendered DOC AGENTS.md" {
			want = fmt.Sprintf(rules, "", "")
		}
		if strings.Count(content, want) != 1 {
			t.Errorf("%s requires one occurrence of the identifier rules:\n%s", name, want)
		}
		for _, retired := range []string{"Reserve bare Class, Part, and Round identifiers", "Class and Round identifiers", "Reserve bare AC and AT identifiers", "Reserve bare Part and IE identifiers"} {
			if strings.Contains(content, retired) {
				t.Errorf("%s keeps the retired identifier rule %q", name, retired)
			}
		}
	}
}

// TestRetiredReminderRulesStayOutOfEveryContract checks that no contract carries
// a reminder that restated another rule, an agent tool habit, or a check of AC
// size by the agent that drafted the AC, and that the rules those reminders
// restated are still present once.
func TestRetiredReminderRulesStayOutOfEveryContract(t *testing.T) {
	retired := []string{
		"Remove each AC passage that fails the sizing rules",
		"Report the AC word count",
		"stale or repeated wording",
		"Never leave a half-migrated state.",
		"Run every required validation gate.",
		"### Tool Use",
		"Send independent shell calls",
		"Reuse content from files already in conversation context.",
		"Reach for `Read`",
	}
	kept := []string{
		"- Size each AC to its change by the rules in `govna/ac-template.md`.\n",
		"testability, and restated or oversized AC text during Audit.\n",
		"- Complete every mid-implementation decision change in one pass across files",
		"- Always report failures and skipped required gates.\n",
	}
	contracts := map[string]string{"AGENTS.md": readSourceForLanguageTest(t, "AGENTS.md")}
	for name, config := range map[string]Config{
		"rendered CODE AGENTS.md": {Flavor: Code, RepoName: "widget", Stack: "Go", ModulePath: "example.com/widget"},
		"rendered DOC AGENTS.md":  {Flavor: Doc, RepoName: "handbook"},
	} {
		files, err := Render(config)
		if err != nil {
			t.Fatal(err)
		}
		contracts[name] = fileText(t, files, "AGENTS.md")
	}
	for name, content := range contracts {
		for _, text := range retired {
			if strings.Contains(content, text) {
				t.Errorf("%s still carries the retired rule %q", name, text)
			}
		}
		for _, text := range kept {
			if strings.Count(content, text) != 1 {
				t.Errorf("%s requires one occurrence of %q", name, text)
			}
		}
	}
}

// chatFormatRules lists, in order, the AGENTS.md chat rules that stay in
// canon because each one numbers or paces what the Director acts on.
var chatFormatRules = []string{
	"Apply these rules to chat replies only.",
	"Number the items of each list that the Director may act on, such as questions, options, findings, and decisions.",
	"Use the `## Review Style` finding identifiers instead of list numbers wherever Review Style assigns them.",
	"Give one step per reply when the Director asks to go step by step.",
	"Wait for the Director's result before giving the next step.",
}

// acGroupingRules keeps related straightforward work in one AC.
const acGroupingRules = "- Keep related straightforward changes together in one AC.\n" +
	"- Recommend an AC split only when the parts have independent objectives, risks, or release timing, or exceed practical inline capacity.\n"

func TestChatFormatFollowsPlainLanguage(t *testing.T) {
	group := "- Pair each necessary Govna label with its plain-language meaning at first use in a document.\n\n" +
		"### Chat Format\n\n- " + strings.Join(chatFormatRules, "\n- ") + "\n\n### Session Entry\n"
	codeNonTrivial := "- Treat every non-trivial change as AC-first work unless the Director explicitly overrides it.\n"
	nonTrivial := map[string]string{
		"AGENTS.md": codeNonTrivial,
		"internal/canon/assets/base/AGENTS.md.tmpl":               codeNonTrivial,
		"internal/canon/assets/overlays/doc/files/AGENTS.md.tmpl": "- Treat every non-trivial change outside a content entry as AC-first work unless the Director explicitly overrides it.\n",
	}
	for _, path := range agentsRewrittenPaths {
		content := readSourceForLanguageTest(t, path)
		if count := strings.Count(content, "### Chat Format\n"); count != 1 {
			t.Errorf("%s chat-format group count=%d, want 1", path, count)
		}
		if !strings.Contains(content, group) {
			t.Errorf("%s does not carry exactly the kept chat-format rules between Plain Language and Session Entry", path)
		}
		if count := strings.Count(content, nonTrivial[path]+acGroupingRules); count != 1 {
			t.Errorf("%s AC grouping rules count=%d, want 1 directly after the non-trivial-change rule", path, count)
		}
	}
	for _, rule := range chatFormatRules {
		if !focusedImperativeStarter(rule) {
			t.Errorf("chat-format rule lacks an imperative starter: %s", rule)
		}
		if secondAction.MatchString(rule) {
			t.Errorf("chat-format rule contains a second action: %s", rule)
		}
	}
}

// chatOnlyRulesOutOfCanon lists, by owning file, the rules that shape only a
// chat reply and that personal agent preferences now carry instead of canon.
var chatOnlyRulesOutOfCanon = map[string][]string{
	"AGENTS.md": {
		"Open each response with the answer, finding, open question, or one-sentence note on what you're about to do.",
		"Use terse flat bullets.",
		"Skip preambles, recaps, and implication walk-throughs.",
		"Never paste a structured deliverable's full body in chat.",
		"Quote at most short, targeted snippets from a written file when discussing a specific change.",
		"Place any summary after the literal output instead of in its place.",
		"Apply these limits to chat replies only.",
		"Use one term for each concept.",
		"Use the active voice.",
		"Use the passive voice only when the actor is unknown or unimportant.",
		"Keep each sentence that tells the reader to act to 20 words or fewer.",
		"Keep every other sentence to 25 words or fewer.",
		"Exempt code, commands, paths, identifiers, quoted text, and fixed lines that other AGENTS.md rules require from these limits.",
		"Start each prose sentence on a new line.",
		"Keep each prose line to about 120 characters or fewer.",
		"Break a longer prose sentence at a clause boundary within the limit, such as after a comma, semicolon, or colon.",
		"Break a longer prose sentence at the last space within the limit when no clause boundary fits.",
		"Indent each later line of a list item to the item's text.",
		"Restart list numbers in each reply.",
		"Leave narrative bullets unnumbered.",
		"Use plain ASCII characters.",
		"Show a status as `pending`, `done`, `blocked`, `-`, `[x]`, or `[ ]` instead of a decorative glyph or emoji.",
		"Extend the `### STE Replies` exemptions to these rules.",
		"Exempt tables, headings, and URLs from these rules too.",
		"Suppress routine repository labels, phase labels, phase mechanics, expected skips, duplicated status, and expected no-action confirmations.",
		"Report suppressed workflow details only when exceptional or actionable.",
		"Keep independently useful results, corrections, findings, and risks in separate bullets.",
		`Skip "What's in it", "Main conclusion", and "Next steps" headers unless asked.`,
		"Skip settled repo mechanics in completions, including governance structure and contract conventions.",
		"Default to plain text.",
		"Use tables or richer structure only when content clearly benefits.",
		"Note skipped checks only when the omission is unusual or affects confidence.",
		"Report successful routine gates only when they materially affect confidence.",
		"Color `Verified:`, `Red-teamed:`, and `Not checked:` cyan only when the response channel explicitly supports native color or ANSI color and color is enabled.",
	},
	"govna/roles.md": {
		"Place a sole self-review item on its heading line.",
		"Use terse flat bullets for multiple self-review items.",
		"Use one-line acknowledgments for trivial signals.",
	},
}

// chatOnlyTextOutOfCanon lists the heading and notes that left canon with the
// chat-only rules.
var chatOnlyTextOutOfCanon = []string{
	"### STE Replies",
	"Note: these limits borrow from Simplified Technical English",
	"Note: an agent cannot see the terminal width",
}

// chatRulesKeptInCanon lists, by owning file, the reply rules that stay in
// canon because they name the Director, carry workflow evidence, or point at
// the owning sections.
var chatRulesKeptInCanon = map[string][]string{
	"AGENTS.md": append([]string{
		"Report each written deliverable with a one-paragraph chat summary plus the file path.",
		"Paste the literal output in a code block when the Director asks to see a file or command output.",
		"Always report failures and skipped required gates.",
	}, chatFormatRules...),
	"govna/roles.md": {
		"Follow `AGENTS.md` `## Review Style` and `## Interaction Mode`.",
	},
}

func TestChatOnlyRulesStayOutOfCanon(t *testing.T) {
	for _, p := range dedupProfiles() {
		t.Run(p.name, func(t *testing.T) {
			files, err := Render(p.config)
			if err != nil {
				t.Fatal(err)
			}
			for path, rules := range chatOnlyRulesOutOfCanon {
				content := fileText(t, files, path)
				for _, rule := range rules {
					if strings.Contains(content, rule) {
						t.Errorf("%s still carries the chat-only rule %q", path, rule)
					}
				}
				for _, text := range chatOnlyTextOutOfCanon {
					if strings.Contains(content, text) {
						t.Errorf("%s still carries the chat-only text %q", path, text)
					}
				}
			}
			for path, rules := range chatRulesKeptInCanon {
				content := fileText(t, files, path)
				for _, rule := range rules {
					if count := countRuleInstruction(content, rule); count != 1 {
						t.Errorf("%s kept rule count=%d, want 1: %s", path, count, rule)
					}
				}
			}
		})
	}
	if strings.Contains(readSourceForLanguageTest(t, "AGENTS.md"), "### STE Replies") {
		t.Error("AGENTS.md keeps a local reply-limits copy")
	}
}

func TestPlainLanguageFirstUseExplanations(t *testing.T) {
	root := filepath.Join("..", "..")
	checks := map[string][]string{
		"README.md": {
			"That embedded file set is the canon.",
			"Adding Govna's governance files to a repository is adoption.",
			"selected CODE or DOC file set (the flavor)",
			"executable version—the version of the installed `govna` program—separately from the canon version",
			"baseline, the saved hashes of Govna-managed file regions previously installed there",
			"preserve registry, the list of files a Director chose to keep local",
			"classification, which is the exact result label explaining its state",
			"routing decision: a Director choice to update, keep, migrate, or remove the file",
			"repository check, meaning the command to run after updates or the reason no command applies",
			"This temporary copy is a scratch render",
			"A consumer repository is any repository that has adopted Govna.",
		},
		"arch.md": {
			"A contract-integrity finding reports a proven governance-rule problem rather than an implementation bug.",
			"A rule-review checks whether new rules duplicate, hide, misplace, or crowd out existing rules.",
			"final read-only closure audit",
			"final AC wording and scope check called Pre-Implementation Verification",
		},
	}
	for path, phrases := range checks {
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		for _, phrase := range phrases {
			if !strings.Contains(string(content), phrase) {
				t.Errorf("%s omits first-use explanation %q", path, phrase)
			}
		}
	}
	for _, path := range []string{
		"govna/audit.md",
		"internal/canon/assets/overlays/code/files/govna/audit.md.tmpl",
		"internal/canon/assets/overlays/doc/files/govna/audit.md.tmpl",
	} {
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(content), "- Run the chosen repository command after all selected sync, migration, and deletion work.") != 1 {
			t.Errorf("%s requires one occurrence of the repository-command ordering rule", path)
		}
	}
}

func TestScopedPlainLanguageReplacements(t *testing.T) {
	type replacement struct {
		path, legacy, current string
	}
	checks := []replacement{
		{"arch.md", "Place the count paragraph first under `## Summary`.", "Place the repository paragraph first under `## Summary`."},
		{"arch.md", "Start the count paragraph with `This adoption covers`.", "Start the count paragraph with `Govna found`."},
		{"arch.md", "Start the Summary sentences with `This audit adoption synchronizes`", "Start the repository paragraph with `This AC updates`."},
		{"arch.md", "Audit surfaced", "Follow it with `The result label (classification)`."},
		{"internal/audit/audit.go", " Audit v", "Adopt Govna Governance Files v%s"},
		{"internal/audit/audit.go", "Review Govna File Updates", "Adopt Govna Governance Files v%s"},
		{"internal/audit/audit.go", "This adoption covers", "Govna found %s, %s, %s, and %s."},
		{"internal/audit/audit.go", "This audit adoption synchronizes", "This AC updates"},
		{"internal/audit/audit.go", "Per-file inspection uses rendered canon", "The result label (classification) beside each path explains why Govna can update it"},
		{"internal/audit/audit.go", "Validation disposition", "**Repository check**"},
		{"internal/audit/audit.go", "Which outcome applies after selected work", "Which command should run after the selected file updates"},
		{"internal/audit/audit.go", "Resolve the validation disposition in chat.", "Choose the repository check in chat."},
		{"internal/audit/audit.go", "Satisfy the resolved validation disposition", "Verify the chosen repository check succeeds"},
		{"internal/audit/audit.go", "Satisfy validation disposition", "Run `./build.sh` after the selected file updates"},
		{"internal/audit/audit.go", "Verify every direct-sync and canon-backed migration path", "Confirm each file selected for update exists in the selected CODE render."},
		{"internal/remove/remove.go", "Govna Removal from", "Review Removal of Govna Files"},
		{"internal/remove/remove.go", "This removal AC was emitted by govna executable", "Govna executable v%s created this removal plan from its embedded governance files"},
		{"internal/remove/remove.go", "It removes Govna canon from this consumer repository", "This AC removes Govna-managed content without deleting repository-owned content."},
		{"internal/remove/remove.go", "Director-resolved routing protects every review path", "Files needing a choice stay unchanged until the Director decides what to do."},
		{"internal/remove/remove.go", "routing-pending path", "file under Routing Decisions"},
		{"internal/remove/remove.go", "mixed canon-shape and consumer content", "contains both Govna-managed and repository-owned content"},
		{"internal/remove/remove.go", "consumer-edited canon file", "Govna-managed file has local edits"},
		{"internal/remove/remove.go", "byte-equal govna canon", "matches the current Govna file exactly"},
		{"internal/remove/remove.go", "target-only repo-owned file", "repository-owned file with no matching entry in Govna's current canon"},
		{"internal/remove/remove.go", "repo-owned govna-adjacent content", "a repository-owned planning file that Govna never manages"},
		{"internal/remove/remove.go", "Choose one route for", "Choose what to remove from"},
		{"internal/apply/apply.go", "repo-shape", "repository type"},
		{"internal/apply/apply.go", "signals: code=", "type evidence: CODE score="},
		{"internal/apply/apply.go", "existing-artifacts", "existing files"},
		{"internal/apply/apply.go", "overwrite-risk", "risk of replacing content"},
		{"internal/apply/apply.go", "existing governance files detected; apply will overwrite them", "existing governance files detected; Govna will report whether each file is written, merged, or preserved"},
		{"internal/apply/apply.go", "canon zone merged, existing tail preserved", "updated Govna-managed section; kept repository-owned section"},
		{"internal/apply/apply.go", "existing content preserved — manual boundary migration required", "kept existing file; add the missing Govna/local boundary and merge the Govna-managed section manually"},
		{"internal/apply/apply.go", "written — no boundary found, blind overwrite", "replaced whole file because the Govna/local boundary was missing"},
		{"internal/apply/apply.go", "existing content preserved for manual migration", "kept the existing file; add the named boundary and merge the Govna-managed section manually"},
		{"internal/apply/apply.go", "overwriting whole file", "replacing the whole file because the named Govna/local boundary is missing"},
		{"internal/apply/apply.go", "Govna Apply", "Review Files Added by Govna"},
		{"internal/apply/apply.go", "applied embedded canon", "added its embedded governance files"},
		{"internal/apply/apply.go", "Every file listed below is consumer-owned", "The list below records whether each file was written, merged, or preserved."},
		{"internal/help/help.go", "Repo governance templates", "Add and maintain Govna governance files"},
		{"cmd/govna/main.go", "apply governance template to a repo", "add Govna governance files to a repository"},
		{"cmd/govna/main.go", "drift scan an adopted repo against govna canon", "check a repository with Govna for updates and local changes"},
		{"cmd/govna/main.go", "emit cleanup AC for removing govna canon", "write a reviewable AC for removing Govna files"},
		{"cmd/govna/main.go", "render flavor-specific canon files into a target directory", "write the selected built-in Govna files to a directory"},
		{"cmd/govna/main.go", "print binary and embedded canon versions", "print versions and whether an update or audit is due"},
		{"internal/help/help.go", "print binary version", "print executable version"},
		{"cmd/govna/main.go", "govna binary:", "govna v%s\\nEmbedded governance-file version"},
		{"cmd/govna/main.go", "embedded canon:", "Embedded governance-file version (canon version):"},
		{"cmd/govna/main.go", "Scan an adopted-govna repo against canon.", "Compare a repository's Govna files with the files built into this executable."},
		{"cmd/govna/main.go", "Emits an AC stub under govna/.", "Writes a reviewable"},
		{"cmd/govna/main.go", "Apply governance template to the current directory", "Add Govna governance files to the current directory."},
		{"cmd/govna/main.go", "Detects repo state, resolves missing parameters", "Govna identifies the"},
		{"cmd/govna/main.go", "Render canon files into <target>/", "Write the selected built-in Govna files to TARGET/"},
		{"internal/remove/remove.go", "Emit a Director-reviewed cleanup AC", "Write an AC that lists which Govna files can be removed"},
		{"internal/audit/audit.go", "clean (%s); no AC emitted", "No Govna updates or Director choices found"},
		{"internal/audit/audit.go", "wrote %s (%s)", "Wrote %s for review"},
		{"internal/audit/audit.go", "byte-equal with embedded canon", "matches the embedded Govna file"},
		{"internal/audit/audit.go", "target missing; compare embedded canon", "repository is missing"},
		{"internal/audit/audit.go", "inspect target-only file", "because it is not in the selected embedded Govna files"},
		{"internal/audit/audit.go", "compare embedded canon with target", "compare the embedded Govna file with the repository file"},
		{"internal/repository/repository.go", "conflicting flavor signals", "Govna found both CODE and DOC evidence"},
		{"internal/repository/repository.go", "could not infer flavor", "Govna could not determine whether this is a CODE or DOC repository"},
		{"internal/repository/repository.go", "repository has no govna adoption signal", "Govna could not find the files that confirm Govna was added to this repository"},
		{"internal/render/render.go", "conflicting flavor signals", "Govna found both CODE and DOC evidence"},
		{"internal/render/render.go", "could not infer flavor", "Govna could not determine whether this is a CODE or DOC repository"},
		{"internal/audit/audit.go", "canon-coherence precondition failed", "embedded Govna files disagree with each other"},
		{"internal/emission/emission.go", "multiple emitted AC stubs", "Govna found more than one generated"},
		{"internal/emission/emission.go", "audit: multiple matching audit stubs", "Rename extra files so only one matches before retrying"},
		{"internal/canon/canon.go", "compose stack build/release guidance", "Govna could not load the Rust build and release guidance"},
		{"internal/canon/canon.go", "compose stack guidelines: ## Project Practices boundary not found", "Govna could not add stack guidance because the ## Project Practices boundary is missing"},
		{"internal/canon/canon.go", "render baseline:", "Govna could not build the baseline for"},
		{"arch.md", "strict durable-state parsing", "rejects malformed saved Govna state before comparing files"},
		{"arch.md", "bounded target-only evidence", "reviews extra repository files only when specific Govna evidence identifies them"},
		{"arch.md", "guarded stem/version-keyed stub reuse with body-hash edit detection", "reuses an unedited AC for the same canon version"},
		{"arch.md", "dual-axis and legacy-upgrade behavior", "records executable and canon versions separately and upgrades unedited legacy markers"},
		{"arch.md", "deterministic fallout", "one directly broken supporting file with only one valid correction"},
		{"arch.md", "Evidence-triggered reporting distinguishes contract defects", "A contract-integrity finding reports a proven governance-rule problem rather than an implementation bug."},
		{"arch.md", "Atomicity reduces dropped qualifiers", "A rule-review checks whether new rules duplicate, hide, misplace, or crowd out existing rules."},
		{"arch.md", "the three-round limit returns repeated or decision-bearing churn", "The Operator may correct at most three missed paths or instructions before asking the Director again."},
	}
	root := filepath.Join("..", "..")
	for _, check := range checks {
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(check.path)))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(content), check.legacy) {
			t.Errorf("%s retains scoped legacy wording %q", check.path, check.legacy)
		}
		if !strings.Contains(string(content), check.current) {
			t.Errorf("%s omits scoped replacement %q", check.path, check.current)
		}
	}
	if !strings.Contains(readSourceForLanguageTest(t, "internal/audit/audit.go"), "validationDisposition") {
		t.Error("path-specific checks must permit the unchanged internal validationDisposition identifier")
	}
}

func TestManualACTitleAndSummaryScenario(t *testing.T) {
	legacy := "gate audit validation on stack manifest reachability"
	want := "avoid invalid repository checks when required project files are missing"
	if legacy == want || !strings.HasPrefix(want, "avoid invalid repository checks") {
		t.Fatalf("manual AC title scenario was not replaced: %q", want)
	}
	content := readSourceForLanguageTest(t, "govna/ac-template.md")
	for _, requirement := range []string{
		"Use a kebab-case slug and a `# AC<N> Title` heading that names the concrete outcome.",
		"Lead with the concrete outcome in one short paragraph.",
		"Explain each necessary Govna label before relying on it.",
	} {
		if !strings.Contains(content, requirement) {
			t.Errorf("manual AC gate omits %q", requirement)
		}
	}
}

func TestEfficiencyPurposeSourceCoverage(t *testing.T) {
	for _, path := range []string{"arch.md"} {
		content := readSourceForLanguageTest(t, path)
		if count := strings.Count(content, efficiencyPurposeDefinition); count != 1 {
			t.Errorf("%s purpose definition count=%d, want 1", path, count)
		}
		if count := strings.Count(content, efficiencyGateBoundary); count != 1 {
			t.Errorf("%s gate-boundary count=%d, want 1", path, count)
		}
	}

	checks := map[string][]string{
		"README.md": {
			"make programming and publishing ceremonies",
			"Efficient programming ceremonies depend partly on how quickly an Operator can understand, change, and verify the code. Language and stack choices therefore affect workflow efficiency, not just implementation style.",
		},
		"arch.md": {
			"Make recurring programming and publishing ceremonies more effective and efficient by preserving Director-owned choices and automating settled mechanics.",
			"Govna automates deterministic mechanics and surfaces decision-bearing choices to the Director.",
		},
		"govna/README.md": {
			"the contract makes programming and publishing ceremonies more effective and efficient",
		},
		"internal/canon/assets/overlays/code/files/govna/README.md.tmpl": {
			"the contract makes programming and publishing ceremonies more effective and efficient",
		},
		"internal/canon/assets/overlays/doc/files/govna/README.md.tmpl": {
			"the contract makes publishing ceremonies more effective and efficient",
		},
		"internal/canon/assets/overlays/code/files/README.md.tmpl": {
			"Govna makes recurring programming ceremonies more effective and efficient",
		},
		"internal/canon/assets/overlays/doc/files/README.md.tmpl": {
			"Govna makes recurring publishing ceremonies more effective and efficient",
		},
		"govna/development-cycle.md": {
			"The lifecycle makes recurring programming checkpoints and their settled context reusable across phases and sessions.",
		},
		"internal/canon/assets/overlays/code/files/govna/development-cycle.md.tmpl": {
			"The lifecycle makes recurring programming checkpoints and their settled context reusable across phases and sessions.",
		},
		"internal/canon/assets/overlays/doc/files/govna/editing-cycle.md.tmpl": {
			"The lifecycle makes recurring publishing checkpoints and their settled context reusable across phases and sessions.",
		},
		"govna/ac-template.md": {
			"An AC records settled intent, scope, and proof once so later review, implementation, and verification can reuse the same context instead of reconstructing it.",
		},
		"internal/canon/assets/overlays/code/files/govna/ac-template.md.tmpl": {
			"An AC records settled intent, scope, and proof once so later review, implementation, and verification can reuse the same context instead of reconstructing it.",
		},
		"internal/canon/assets/overlays/doc/files/govna/ac-template.md.tmpl": {
			"An AC records settled intent, scope, and proof once so later review, editing, and verification can reuse the same context instead of reconstructing it.",
		},
	}
	for path, required := range checks {
		content := readSourceForLanguageTest(t, path)
		for _, fragment := range required {
			if strings.Count(content, fragment) != 1 {
				t.Errorf("%s requires one occurrence of %q", path, fragment)
			}
		}
	}

	for _, path := range []string{
		"AGENTS.md",
		"internal/canon/assets/base/AGENTS.md.tmpl",
		"internal/canon/assets/overlays/doc/files/AGENTS.md.tmpl",
	} {
		if content := readSourceForLanguageTest(t, path); strings.Contains(content, "programming and publishing ceremonies") {
			t.Errorf("%s carries purpose rationale into the imperative rule contract", path)
		}
	}
}

func TestEfficiencyPurposePreservesLanguageRanking(t *testing.T) {
	readme := readSourceForLanguageTest(t, "README.md")
	last := -1
	for _, marker := range []string{
		"| 1    | Go",
		"| 2    | TypeScript (strict)",
		"| 3    | Rust",
		"| 4    | Python",
		"| 5    | JavaScript",
		"| 6    | Java / C#",
		"| 7    | C",
		"| 8    | C++",
	} {
		index := strings.Index(readme, marker)
		if index <= last {
			t.Fatalf("README language ranking omits or reorders %q", marker)
		}
		last = index
	}
}

func readSourceForLanguageTest(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestGeneratedInstructionExtractionRejectsHiddenImperative(t *testing.T) {
	body := "## Summary\n\nEvery file listed below is consumer-owned. Delete unrelated content.\n\n### Routing Decisions\n\n1. **`local.md`**: Which outcome applies: sync or preserve?\n\n### Removal Instructions\n\n- Apply each in-scope removal.\n\n## Status\n\n`PENDING` — removal emission; awaiting explicit Director Audit.\n"
	instructions := extractGeneratedInstructions(body)
	if len(instructions) != 2 {
		t.Fatalf("extracted instructions=%v, want hidden and section instructions", instructions)
	}
	valid, invalid := 0, 0
	for _, instruction := range instructions {
		if err := validateGeneratedInstruction(instruction); err != nil {
			invalid++
		} else {
			valid++
		}
	}
	if valid != 1 || invalid != 1 {
		t.Fatalf("hidden imperative disposition valid=%d invalid=%d instructions=%v", valid, invalid, instructions)
	}
}

func validateGeneratedInstruction(instruction string) error {
	normalized := normalizeGeneratedInstruction(instruction)
	semantic := strings.ReplaceAll(strings.TrimSpace(normalized), "`", "")
	if !generatedImperativeStarter(semantic) {
		return fmt.Errorf("generated instruction lacks an allowed imperative starter: %s", instruction)
	}
	if generatedSecondAction.MatchString(semantic) {
		return fmt.Errorf("generated instruction contains a second action: %s", instruction)
	}
	for _, expected := range generatedInstructionManifest {
		if normalized == expected.text {
			return nil
		}
	}
	return fmt.Errorf("generated instruction is outside the settled manifest: %s", instruction)
}

func generatedImperativeStarter(instruction string) bool {
	starter := firstInstructionWord(instruction)
	for _, expected := range generatedInstructionManifest {
		if starter == firstInstructionWord(expected.text) {
			return true
		}
	}
	return false
}

func firstInstructionWord(instruction string) string {
	fields := strings.Fields(strings.TrimSpace(instruction))
	if len(fields) == 0 {
		return ""
	}
	return strings.Trim(fields[0], "`*_.,:;!?")
}

func normalizeGeneratedInstruction(instruction string) string {
	trimmed := strings.TrimSpace(instruction)
	for _, candidate := range generatedDynamicInstructions {
		if candidate.pattern.MatchString(trimmed) {
			return candidate.normalized
		}
	}
	normalized := strings.ReplaceAll(trimmed, "`", "")
	switch {
	case normalized == "Write govna/canon-baseline.txt from the final temporary render only after all other work is complete and the repository check succeeds.":
		return normalized
	case normalized == "Create govna/metadata.txt from the selected temporary render before govna/canon-baseline.txt installation.":
		return normalized
	case protectedRegionInstruction.MatchString(trimmed):
		return "Preserve the protected region in <path> from <boundary> through EOF with SHA-256 <hash> for any update choice."
	case inferredCheckInstruction.MatchString(trimmed):
		return "Run <command> after the selected file updates and before govna/canon-baseline.txt installation (<evidence>)."
	case notApplicableInstruction.MatchString(trimmed):
		return "Verify the chosen repository check succeeds before govna/canon-baseline.txt installation."
	case renderRemovalInstruction.MatchString(trimmed):
		return "Create a temporary copy of the selected Govna files with <render-command>."
	case compareRemovalInstruction.MatchString(trimmed):
		return "Compare <path> with <diff-command>."
	case auditCanonZoneInstruction.MatchString(trimmed):
		return "Compare the canon zone of <path> above exact boundary <boundary> with <diff-command>."
	case chooseRemovalInstruction.MatchString(trimmed):
		return "Choose what to remove from <path>: only its Govna-managed section, nothing, or the whole file."
	case otherMigrationInstruction.MatchString(trimmed):
		return "Create <path> from the selected temporary render."
	default:
		return normalized
	}
}

func extractGeneratedInstructions(content string) []string {
	section := ""
	var instructions []string
	for line := range strings.SplitSeq(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") || strings.HasPrefix(trimmed, "### ") {
			section = trimmed
			continue
		}
		if strings.HasPrefix(trimmed, "**AT") {
			if _, instruction, ok := strings.Cut(trimmed, " — "); ok {
				instructions = append(instructions, instruction)
			}
			continue
		}
		if after, ok := strings.CutPrefix(trimmed, "- "); ok {
			instruction := after
			if instruction == "None." {
				continue
			}
			if section == "### Audit Review" || section == "### Adoption Instructions" || section == "### Removal Instructions" || section == "### Follow-up" || section == "## Migration findings" || section == "### Routing Decisions" && strings.HasPrefix(line, "   - ") {
				instructions = append(instructions, instruction)
			}
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "<!--") || strings.HasPrefix(trimmed, "`") || trimmed[0] >= '0' && trimmed[0] <= '9' {
			continue
		}
		for _, sentence := range splitGeneratedSentences(trimmed) {
			if generatedProseStarters[firstInstructionWord(sentence)] {
				instructions = append(instructions, sentence)
			}
		}
	}
	return instructions
}

func splitGeneratedSentences(line string) []string {
	replacer := strings.NewReplacer(". ", ".\n", "? ", "?\n", "! ", "!\n")
	var sentences []string
	for sentence := range strings.SplitSeq(replacer.Replace(line), "\n") {
		if trimmed := strings.TrimSpace(sentence); trimmed != "" {
			sentences = append(sentences, trimmed)
		}
	}
	return sentences
}

func generatedManifestByText(t *testing.T) map[string]string {
	t.Helper()
	manifest := make(map[string]string, len(generatedInstructionManifest))
	for _, instruction := range generatedInstructionManifest {
		if _, exists := manifest[instruction.text]; exists {
			t.Fatalf("duplicate generated instruction: %s", instruction.text)
		}
		manifest[instruction.text] = instruction.id
	}
	return manifest
}

func equalInstructionCounts(got, want map[string]int) bool {
	if len(got) != len(want) {
		return false
	}
	for id, count := range want {
		if got[id] != count {
			return false
		}
	}
	return true
}

func TestInstructionStyleAtomicityGate(t *testing.T) {
	exceptions := make(map[string]instructionException, len(instructionExceptions))
	for _, exception := range instructionExceptions {
		if exception.path == "" || exception.text == "" || exception.reason == "" {
			t.Fatalf("incomplete instruction exception: %+v", exception)
		}
		key := exception.path + "\x00" + exception.text
		if prior, exists := exceptions[key]; exists {
			t.Fatalf("duplicate instruction exception for %s: %q and %q", exception.path, prior.reason, exception.reason)
		}
		exceptions[key] = exception
	}

	used := map[string]bool{}
	for path, content := range governanceCorpus(t) {
		for line := range strings.SplitSeq(content, "\n") {
			instruction, ok := ruleInstruction(line)
			if !ok || !secondAction.MatchString(instruction) {
				continue
			}
			key := path + "\x00" + instruction
			if _, allowed := exceptions[key]; !allowed {
				t.Errorf("%s: compound-action candidate requires a split or exact exception: %s", path, instruction)
				continue
			}
			used[key] = true
		}
	}
	for key, exception := range exceptions {
		if !used[key] {
			t.Errorf("%s: stale instruction exception: %s", exception.path, exception.text)
		}
	}
}

func TestCompoundActionDetection(t *testing.T) {
	for _, text := range []string{
		"Place the count paragraph first and start it with the required text.",
		"Reserve validation evidence and refresh it for Rust prep.",
		"Run ordinary canonical pre- and post-change validation.",
	} {
		if !secondAction.MatchString(text) {
			t.Errorf("did not reject compound action: %s", text)
		}
	}
	for _, text := range []string{
		"Reject missing, malformed, duplicate, or unsafe targets.",
		"Use `--dry-run` or `-n` to inspect without writes.",
		"Start the sentences with A, B, and C in that order.",
	} {
		if secondAction.MatchString(text) {
			t.Errorf("rejected compound object, alias, or result: %s", text)
		}
	}
}

func TestAtomicInstructionCorrections(t *testing.T) {
	want := map[string][]string{
		"govna/audit.md": {
			"- Recompute the protected-region digest after adoption.",
			"- Require the protected-region digest to match the emitted digest.",
			"- Run the ordinary agent-mediated audit without `--json`.",
			"- Follow `AGENTS.md` `### Audit Adoption` for every phase entry, pause, and exit of this review.",
			"- Create exactly one unique system-temporary scratch directory outside the consumer repository.",
			"- Render the selected canon into that scratch directory once with the resolved executable.",
			"- Compare every actionable path through the emitted `### Audit Review` instructions.",
		},
		"govna/build-release.md": {
			"- Keep Go prep free of canonical build, Go build, and Go dependency commands.",
			"- Apply this checklist only to an explicit Director Package instruction for an established Ratified release batch or direct batch.",
		},
		"internal/canon/assets/profile/rust/build-release-evidence.md": {
			"- Reserve validation-token evidence for Rust prep.",
			"- Refresh validation-token evidence for Rust prep.",
		},
		"govna/canon-spec.md": {
			"- Bump the root package version during release prep.",
			"- Refresh `Cargo.lock` during release prep.",
			"- Build only selected executable products during scoped builds.",
			"- Install only selected executable products during scoped builds.",
		},
		"govna/development-guidelines.md": {
			"- Verify old data compatibility with new schemas.",
			"- Write migration logic for old data.",
			"- Fail explicitly when migration logic is unavailable.",
		},
		"govna/roles.md": {
			"- Run each acceptance test in the active AC when its current disposition is unavailable.",
			"- State why an unexercised acceptance test was only reasoned about when its labels do not explain it.",
		},
		"AGENTS.md": {
			"- Name the exact sections to change during every update.",
			"- Keep edits local during every update.",
			"- Stop when a request lacks authorization, scope, or required context.",
			"- Ask for the missing authorization, scope, or context.",
			"- Apply integrated audit adoption only when the Director explicitly requests govna audit.",
			"- Exempt integrated audit adoption, eligible automatic Refine entry, and an eligible bounded completeness correction from a fresh Refine action instruction.",
			"- Exempt only an eligible bounded completeness correction and an eligible decision re-entry from a fresh Implement action instruction.",
			"- Require the release-message AC-reference set to equal the established release batch before Package runs prep.",
		},
	}
	corpus := governanceCorpus(t)
	for path, instructions := range want {
		content, ok := corpus[path]
		if !ok {
			t.Fatalf("governance corpus omits %s", path)
		}
		for _, instruction := range instructions {
			if !strings.Contains(content, instruction+"\n") {
				t.Errorf("%s omits atomic instruction %q", path, instruction)
			}
		}
	}
}

func TestCycleDocumentsDoNotRestatePhaseSteps(t *testing.T) {
	paths := []string{
		"govna/development-cycle.md",
		"internal/canon/assets/overlays/code/files/govna/development-cycle.md.tmpl",
		"internal/canon/assets/overlays/doc/files/govna/editing-cycle.md.tmpl",
	}
	restated := []string{
		"2. **Audit.**",
		"3. **Refine.**",
		"Review the AC for missing scope, unsafe assumptions, and untestable requirements without editing it.",
		"Keep an audit-emitted AC unchanged.",
	}
	corpus := governanceCorpus(t)
	for _, path := range paths {
		content := corpus[path]
		for _, phrase := range restated {
			if strings.Contains(content, phrase) {
				t.Errorf("%s restates an AGENTS.md phase step: %s", path, phrase)
			}
		}
	}
}

func TestCandidateCanonAndPackageInstructions(t *testing.T) {
	want := map[string][]string{
		"AGENTS.md": {
			"Run the consumer-equivalent candidate-canon review in `govna/canon-maintenance.md` before completing any canon change.",
		},
		"govna/build-release.md": {
			"Classify the AC scope rigorously under semver.",
		},
		"govna/canon-maintenance.md": {
			"Render DOC and every registered CODE stack.",
			"Exercise every rendered profile through ordinary non-JSON `govna audit` at least once.",
			"Complete one bounded scratch review for every actionable emitted AC.",
			"Compare every actionable path without JSON diff fields.",
			"Exercise an oversized projected batch before another Implement.",
			"Exercise oversized, partial, and partly unaccepted batches before Package prep.",
			"Verify 80-byte acceptance with ASCII and multibyte messages.",
			"Map every provided command or executable artifact to its governing claims.",
			"Map every governing claim to a named behavioral regression.",
			"Verify every supported profile provides its required canonical command implementation.",
			"Block Implement completion on any unresolved Govna-canon finding.",
		},
		"govna/canon-spec.md": {
			"Use only Go, Rust, or Swift as selectable CODE stacks.",
		},
		"internal/canon/assets/overlays/code/files/govna/build-release.md.tmpl": {
			"Classify the AC scope rigorously under semver.",
		},
		"internal/canon/assets/overlays/doc/files/govna/release.md.tmpl": {
			"Classify a semver change set rigorously as PATCH for formatting, fixes, or user-invisible refactors.",
			"Classify a semver change set rigorously as MINOR for user-visible structure, navigation, or schema changes.",
		},
	}
	corpus := governanceCorpus(t)
	for path, instructions := range want {
		content, ok := corpus[path]
		if !ok {
			t.Fatalf("governance corpus omits %s", path)
		}
		for _, instruction := range instructions {
			if count := countRuleInstruction(content, instruction); count != 1 {
				t.Errorf("%s instruction count=%d, want 1: %s", path, count, instruction)
			}
			if !focusedImperativeStarter(instruction) {
				t.Errorf("%s instruction lacks an imperative starter: %s", path, instruction)
			}
			if secondAction.MatchString(instruction) {
				t.Errorf("%s instruction contains a second action: %s", path, instruction)
			}
		}
	}
}

func TestRewrittenInstructionManifest(t *testing.T) {
	if len(rewrittenInstructionReviews) != 45 {
		t.Fatalf("rewritten instruction manifest has %d entries, want 45", len(rewrittenInstructionReviews))
	}
	if len(rewrittenInstructionPaths) != 19 {
		t.Fatalf("rewritten instruction path inventory has %d entries, want 19", len(rewrittenInstructionPaths))
	}

	expectedPaths := make(map[string]bool, len(rewrittenInstructionPaths))
	for _, path := range rewrittenInstructionPaths {
		if path == "" {
			t.Fatal("rewritten instruction path inventory contains an empty path")
		}
		if expectedPaths[path] {
			t.Fatalf("rewritten instruction path inventory duplicates %s", path)
		}
		expectedPaths[path] = true
	}

	corpus := governanceCorpus(t)
	archContent, err := os.ReadFile(filepath.Join("..", "..", "arch.md"))
	if err != nil {
		t.Fatal(err)
	}
	corpus["arch.md"] = string(archContent)
	coveredPaths := map[string]bool{}
	beforeSeen := map[string]bool{}
	afterSeen := map[string]bool{}
	currentReplacementsSeen := map[string]bool{}
	corrected := 0
	for index, review := range rewrittenInstructionReviews {
		if review.v032 == "" || review.v033 == "" || review.disposition == "" || len(review.paths) == 0 {
			t.Fatalf("incomplete rewritten instruction review at index %d: %+v", index, review)
		}
		if beforeSeen[review.v032] {
			t.Fatalf("duplicate v0.32 instruction review: %s", review.v032)
		}
		beforeSeen[review.v032] = true
		if afterSeen[review.v033] {
			t.Fatalf("duplicate v0.33 instruction review: %s", review.v033)
		}
		afterSeen[review.v033] = true
		if !focusedImperativeStarter(review.v033) {
			t.Errorf("v0.33 instruction lacks a focused imperative starter: %s", review.v033)
		}
		current := currentReviewedInstruction(review)
		if !focusedImperativeStarter(current) {
			t.Errorf("current instruction lacks a focused imperative starter: %s", current)
		}
		if current != review.v033 {
			currentReplacementsSeen[review.v033] = true
		}

		switch {
		case review.v032 == review.v033 && review.disposition != reviewClean:
			t.Errorf("unchanged instruction has disposition %q: %s", review.disposition, review.v032)
		case review.v032 != review.v033 && review.disposition != reviewCorrectedStarter:
			t.Errorf("corrected instruction has disposition %q: %s", review.disposition, review.v032)
		case review.v032 != review.v033:
			corrected++
		}

		recordPaths := map[string]bool{}
		for _, path := range review.paths {
			if recordPaths[path] {
				t.Errorf("instruction review duplicates path %s: %s", path, review.v032)
				continue
			}
			recordPaths[path] = true
			if !expectedPaths[path] {
				t.Errorf("instruction review uses unexpected path %s: %s", path, review.v032)
				continue
			}
			coveredPaths[path] = true
			content, ok := corpus[path]
			if !ok {
				t.Errorf("governance corpus omits reviewed path %s", path)
				continue
			}
			if retiredReviewedInstructions[review.v033] {
				if countRuleInstruction(content, current) != 0 {
					t.Errorf("%s retains retired instruction: %s", path, current)
				}
				continue
			}
			if countRuleInstruction(content, current) != 1 {
				t.Errorf("%s does not contain exactly one current instruction: %s", path, current)
			}
			if review.v032 != review.v033 && countRuleInstruction(content, review.v032) != 0 {
				t.Errorf("%s unexpectedly retains replaced instruction: %s", path, review.v032)
			}
			if current != review.v033 && countRuleInstruction(content, review.v033) != 0 {
				t.Errorf("%s unexpectedly treats historical v0.33 text as current: %s", path, review.v033)
			}
		}
	}
	if corrected != 1 {
		t.Errorf("rewritten instruction manifest has %d corrected dispositions, want 1", corrected)
	}
	for path := range expectedPaths {
		if !coveredPaths[path] {
			t.Errorf("rewritten instruction manifest does not cover %s", path)
		}
		if _, ok := corpus[path]; !ok {
			t.Errorf("governance corpus omits expected path %s", path)
		}
	}
	for historical := range currentInstructionReplacements {
		if !currentReplacementsSeen[historical] {
			t.Errorf("current instruction replacement is not tied to v0.33 history: %s", historical)
		}
	}
}

func TestFocusedInstructionStarter(t *testing.T) {
	for _, text := range []string{
		"Never assume old data fits new schemas.",
		"Always run the canonical build.",
		"When changing a file, update its references.",
		"",
	} {
		if focusedImperativeStarter(text) {
			t.Errorf("accepted invalid instruction starter: %q", text)
		}
	}
	for _, text := range []string{
		"Verify old data compatibility with new schemas.",
		"Re-read AGENTS.md before reporting completion.",
		"Do not publish without authorization.",
	} {
		if !focusedImperativeStarter(text) {
			t.Errorf("rejected valid instruction starter: %q", text)
		}
	}
}

func TestAffectedInstructionSectionEnvelopes(t *testing.T) {
	corpus := governanceCorpus(t)
	for _, path := range rolesRewrittenPaths {
		content := corpus[path]
		if !strings.Contains(content, "### Required Self-review\n\n- Re-read `AGENTS.md` and the active AC before reporting completion.\n") {
			t.Errorf("%s omits the required self-review section opening", path)
		}
		if strings.Contains(content, "### Self-review (mandatory)") {
			t.Errorf("%s retains the parenthetical self-review heading", path)
		}
	}

	const phaseHeading = "### Phase-Advancement Rules\n"
	const refineException = "- Exempt integrated audit adoption, eligible automatic Refine entry, and an eligible bounded completeness correction from a fresh Refine action instruction."
	const implementException = "- Exempt only an eligible bounded completeness correction and an eligible decision re-entry from a fresh Implement action instruction."
	const retiredException = "Exempt only an eligible bounded completeness correction under `### Four-Phase Workflow` from a fresh Refine or Implement action instruction."
	for _, path := range agentsRewrittenPaths {
		content := corpus[path]
		_, after, ok := strings.Cut(content, phaseHeading)
		if !ok {
			t.Errorf("%s omits the phase-advancement section", path)
			continue
		}
		section := after
		if end := strings.Index(section, "\n### "); end >= 0 {
			section = section[:end]
		}
		for _, instruction := range []string{refineException, implementException} {
			if count := strings.Count(section, instruction); count != 1 {
				t.Errorf("%s phase-exception count=%d, want 1: %s", path, count, instruction)
			}
		}
		if strings.Contains(section, retiredException) {
			t.Errorf("%s retains the combined phase exception", path)
		}
	}

	const first = "Apply this checklist only to an explicit Director Package instruction for an established Ratified release batch or direct batch."
	checklistRules := []string{first}
	checklistOpening := "- " + strings.Join(checklistRules, "\n- ") + "\n"
	codeOpening := "## Pre-Release Checklist\n\n" + checklistOpening + "\nNote: the operator flow has two steps. Prep stops on a bare AC, AT, or IE identifier that `AGENTS.md` `### AC Mechanics` does not allow.\n\n1. **Run prep.**\n"
	for _, path := range buildReleaseRewrittenPaths {
		content := corpus[path]
		if !strings.Contains(content, codeOpening) {
			t.Errorf("%s omits the required CODE checklist opening", path)
		}
		if strings.Contains(content, "## Pre-Release Checklist (`Package`, `package`, `pack`, or `prep`)") ||
			strings.Contains(content, "Do not start this checklist unless") ||
			strings.Contains(content, "The operator flow is two steps:") {
			t.Errorf("%s retains an obsolete checklist envelope", path)
		}
	}

	const docPath = "internal/canon/assets/overlays/doc/files/govna/release.md.tmpl"
	docOpening := "## Pre-Release Checklist\n\n" + checklistOpening + "\n1. **Verify completion.**\n"
	doc := corpus[docPath]
	if !strings.Contains(doc, docOpening) {
		t.Errorf("%s omits the required DOC checklist opening", docPath)
	}
	if strings.Contains(doc, "Note: the operator flow has two steps.") ||
		strings.Contains(doc, "## Pre-Release Checklist (`Package`, `package`, `pack`, or `prep`)") ||
		strings.Contains(doc, "Do not start this checklist unless") {
		t.Errorf("%s retains an obsolete or CODE-only checklist envelope", docPath)
	}
}

func focusedImperativeStarter(instruction string) bool {
	fields := strings.Fields(strings.TrimSpace(instruction))
	if len(fields) == 0 {
		return false
	}
	starter := strings.Trim(fields[0], "`*_")
	switch starter {
	case "Never", "Always", "When":
		return false
	default:
		return true
	}
}

func countRuleInstruction(content, instruction string) int {
	want := "- " + instruction
	count := 0
	for line := range strings.SplitSeq(content, "\n") {
		if strings.TrimSpace(line) == want {
			count++
		}
	}
	return count
}

func governanceCorpus(t *testing.T) map[string]string {
	t.Helper()
	corpus := map[string]string{}
	root := filepath.Join("..", "..")
	paths, err := filepath.Glob(filepath.Join(root, "govna", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		name := filepath.Base(path)
		if acDocument.MatchString(name) {
			continue
		}
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		corpus[filepath.ToSlash(filepath.Join("govna", name))] = string(content)
	}
	if err := fs.WalkDir(assets, "assets", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		profile := strings.HasPrefix(path, "assets/profile/") && strings.HasSuffix(path, ".md")
		if entry.IsDir() || (!strings.HasSuffix(path, ".md.tmpl") && !profile) {
			return nil
		}
		content, err := fs.ReadFile(assets, path)
		if err != nil {
			return err
		}
		// A profile placeholder shares a line with the rule that follows it.
		corpus["internal/canon/"+path] = profilePlaceholder.ReplaceAllString(string(content), "")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	agents, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	corpus["AGENTS.md"] = string(agents)
	return corpus
}

func ruleInstruction(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "- ") {
		return "", false
	}
	return strings.TrimPrefix(trimmed, "- "), true
}

func TestGovernanceCorpusOrder(t *testing.T) {
	paths := make([]string, 0, len(governanceCorpus(t)))
	for path := range governanceCorpus(t) {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	if len(paths) == 0 || paths[0] != "AGENTS.md" {
		t.Fatalf("unexpected governance corpus: %v", paths)
	}
}

func TestInteractionSurfaceDocumentation(t *testing.T) {
	root := filepath.Join("..", "..")
	checks := map[string][]string{
		"README.md": {
			"Those CLIs are Govna's primary and only tested interaction target.",
			"**Not yet tested or supported:** the VS Code and JetBrains extensions of either agent, the Claude and ChatGPT desktop apps on Windows and macOS, their iOS and Android apps, and the web or cloud versions of either agent.",
			"### Try it in place with an instant Git revert",
			"**`govna rm` writes a removal plan; it deletes nothing and cannot restore files that `apply` overwrote.**",
		},
		"arch.md": {
			"Interaction surface: terminal coding-agent CLIs (Claude Code, Codex CLI)",
		},
	}
	for path, phrases := range checks {
		content, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		for _, phrase := range phrases {
			if !strings.Contains(string(content), phrase) {
				t.Errorf("%s omits interaction-surface statement %q", path, phrase)
			}
		}
	}
}

// stateEachRuleOnceRules lists every rule that the one-owner and terse-reply
// change adds or rewrites, keyed by the rendered file that owns it.
var stateEachRuleOnceRules = map[string][]string{
	"AGENTS.md": {
		"Report Package with the lines that `./build.sh prep` prints, with `<reason>` replaced by the version reason.",
		"Add a line before `Run below to release:` only for a change after the Package evidence beyond Package's own writes, or for a check that needs the Director.",
		"Add nothing after the release command in a Package report.",
		"Treat the Director's `shipped` as a completed release.",
		"Treat the successful end of a `## Project Rules` step that completes a release as a completed release.",
		"Run no git or gh command to confirm a completed release.",
		"Acknowledge a completed release in one line.",
		"Name the next one to three `plan.md` items after that line.",
		"Recommend one of those items.",
		"Report each automatic phase transition in one line of the next completion report.",
		"Report each failed, pending, manual, or unexercised acceptance test in the Implement completion report.",
		"Cover every passing automated acceptance test in one line of that report.",
		"Keep the closure-audit working record out of chat replies.",
		"Report a clean checklist in one line.",
		"Pair each necessary Govna label with its plain-language meaning at first use in a document.",
		"Check the gate set silently before any primary-repository file change: AC status, explicit authorization, scoped edits, tests in the same pass, and no agent-run commits outside `### Agent Release`.",
		"Paste the literal output in a code block when the Director asks to see a file or command output.",
		"Add no attribution trailer to a drafted or agent-run commit or release message.",
		"Exclude wording preferences, raw size, speculative maintainability concerns, speculative conflicts, and disagreement with a settled Director decision.",
		"Treat any repeated rule, misplaced procedural detail, excessive flat density with operational effect, or demonstrated retrieval or execution impairment as rule-review evidence.",
		"Keep each rule in exactly one governance file.",
		"Reference the owning section by heading instead of restating its rule.",
		"Cite file paths, line numbers, and concrete behavior.",
		"Open each finding above Nit with what could go wrong for the product, its users, or the work.",
		"Follow each such effect with the cause, the evidence, and a recommendation or the applied correction.",
		"Remain in Refine when the checklist finds a gap.",
		"Keep related straightforward changes together in one AC.",
		"Recommend an AC split only when the parts have independent objectives, risks, or release timing, or exceed practical inline capacity.",
	},
	"govna/roles.md": {
		"Verify changed scope, behavior, content, claims, references, structure, terminology, and tests against governing contracts.",
		"Run a check before reporting instead of listing it under `Not checked` when current authorization allows it.",
		"List under `Not checked` only a check that needs a Director action or a new Director authorization.",
		"Name that Director action or authorization in each `Not checked` item.",
		"State why an unexercised acceptance test was only reasoned about when its labels do not explain it.",
		"Omit a self-review section that has no items.",
		"Check that current evidence shows `./build.sh` passed when the change touches code or build-relevant files.",
		"Do not set product vision.",
		"Do not set backlog priority.",
		"Do not approve the roadmap.",
	},
	"govna/audit.md": {
		"Require `AGENTS.md` to carry the integrated-audit Refine-entry exemption and pre-Implement stop.",
	},
}

// stateEachRuleOnceRetired lists wording the one-owner change deletes from
// every rendered governance file.
var stateEachRuleOnceRetired = []string{
	"Report each automatic phase transition and its evidence.",
	"Report every acceptance-test disposition in the Implement completion report.",
	"State zero unresolved implementation findings in the Implement completion report before Ratify.",
	"Report added, removed, and net AGENTS.md line and rule-shaped-bullet counts.",
	"List ✓ for each check.",
	"Exempt the terse status bullets that `## Review Style` requires from the complete-sentence limit.",
	"Treat an explicit valid Package instruction for an established Ratified release batch as the trigger for release-prep bookkeeping.",
	"Treat an explicit valid Package instruction for an established direct batch as the same trigger.",
	"Start `Package` only after an explicit Director request.",
	"Report implementation readiness only when that verification passes.",
	"Report implementation readiness only when Pre-Implementation Verification passes.",
	"Act as the Operator automatically and without announcement.",
	"Present release commands for the Director.",
	"Cite findings by file and line.",
	"Confirm scope, claims, citations, reference integrity, structure, terminology, and tests for every code change.",
	"Red-team assumptions and underspecified behavior.",
	"Report each current acceptance-test disposition.",
	"Cite non-trivial findings.",
	"Explain each necessary Govna workflow label after that plain result.",
	"Summarize ACs rather than reproduce them in chat.",
	"Apply the Package gates in `AGENTS.md` `### Four-Phase Workflow` and `### Phase-Advancement Rules` before prep.",
	"Validate every compiled binary before release-metadata writes.",
	"Audit every actionable emitted AC immediately.",
	"Skip an immediate audit rerun.",
	"Check rule overlap and placement.",
	"Measure prospective contract growth.",
	"## Director Responsibilities (reference)",
	"Record an authorized correction in the governance document that owns the topic.",
	"Continue prohibiting memory entries",
	"Wait for explicit user confirmation that the AC is implementation-ready before starting implementation.",
	"### AC Critique Gate",
	"Apply the effective-scope exception in `### Effective Implementation Scope`",
	"Continue Director-authorized Implement authority",
	"section below to every new or rewritten instruction in this file.",
	"Prefer instruction wording that is easiest for an LLM to follow",
	"Skip preamble summaries.",
	"Never infer a shell command from an action name.",
	"Reject a named release batch that contains a non-Ratified AC.",
	"Keep the current task strictly within its authorized scope.",
	"Prefer targeted edits over broad rewrites.",
	"Make repository edits only after explicit user authorization.",
	"Default to plain text and simple bullets.",
	"Preserve plain-text self-review headings when response color is unavailable or disabled.",
	"harmless redundancy",
}

func TestStateEachRuleOnceRules(t *testing.T) {
	type profile struct {
		name      string
		config    Config
		cyclePath string
	}
	profiles := []profile{{name: "DOC", config: Config{Flavor: Doc, RepoName: "handbook"}, cyclePath: "govna/editing-cycle.md"}}
	for _, stack := range Stacks() {
		config := Config{Flavor: Code, RepoName: "widget", Stack: stack}
		if stack == "Go" {
			config.ModulePath = "example.com/widget"
		}
		profiles = append(profiles, profile{name: "CODE/" + stack, config: config, cyclePath: "govna/development-cycle.md"})
	}
	for _, p := range profiles {
		t.Run(p.name, func(t *testing.T) {
			files, err := Render(p.config)
			if err != nil {
				t.Fatal(err)
			}
			rules := map[string][]string{}
			for path, list := range stateEachRuleOnceRules {
				rules[path] = append(rules[path], list...)
			}
			rules["AGENTS.md"] = append(rules["AGENTS.md"], chatFormatRules...)
			rules[p.cyclePath] = append(rules[p.cyclePath], "Apply `AGENTS.md` `### Four-Phase Workflow`, `### Phase-Advancement Rules`, and `### Audit Adoption` to this cycle.")
			release := "govna/release.md"
			if p.config.Flavor == Code {
				release = "govna/build-release.md"
				rules["govna/canon-spec.md"] = append(rules["govna/canon-spec.md"], "Reject a Rust or Swift release whose tag, message, or CHANGELOG row prep did not prepare in the current repository before the approval prompt.")
			}
			rules["AGENTS.md"] = append(rules["AGENTS.md"], "Follow the Pre-Release Checklist in `"+release+"` during Package.")
			for path, list := range rules {
				content := ruleHome(t, files, path)
				for _, rule := range list {
					if count := countRuleInstruction(content, rule); count != 1 {
						t.Errorf("%s rule count=%d, want 1: %s", path, count, rule)
					}
					if !focusedImperativeStarter(rule) {
						t.Errorf("%s rule lacks an imperative starter: %s", path, rule)
					}
					if secondAction.MatchString(rule) {
						t.Errorf("%s rule contains a second action: %s", path, rule)
					}
				}
			}
			if count := strings.Count(fileText(t, files, "AGENTS.md"), "Follow existing repo patterns unless an approved improvement says otherwise."); count != 1 {
				t.Errorf("AGENTS.md repo-patterns rule count=%d, want 1", count)
			}
			for _, file := range files {
				if strings.HasSuffix(file.Path, "-guidelines.md") {
					if _, tail, _ := strings.Cut(string(file.Content), "## Project Practices\n"); strings.TrimSpace(tail) != "" {
						t.Errorf("%s seeds its repo-owned tail: %s", file.Path, tail)
					}
				}
				if file.Path != "AGENTS.md" && !strings.HasPrefix(file.Path, "govna/") {
					continue
				}
				for _, retired := range stateEachRuleOnceRetired {
					if strings.Contains(string(file.Content), retired) {
						t.Errorf("%s retains deleted wording: %s", file.Path, retired)
					}
				}
			}
		})
	}
}

// agentReleaseRules lists every rule that the agent-run release keyword adds
// or rewrites, keyed by the rendered file that owns it.
var agentReleaseRules = map[string][]string{
	"AGENTS.md": {
		"**Leave every `git commit` for the user to execute, except under `### Agent Release`.**",
		"Leave every GitHub write for the Director to execute, except the release push under `### Agent Release`.",
		"Present the exact GitHub write command in chat for the Director to run, except under `### Agent Release`.",
		"Interpret `release` or `rel`, standalone or with a named batch, only as Package plus an agent-run release under `### Agent Release`.",
		"Require explicit operational wording such as `run ./build.sh` before executing a repository command outside an authorized phase action or `### Agent Release`.",
		"Accept only Package, `release`, or `rel` followed by a plus-joined list of uppercase AC<number> references as the named-batch form.",
		"Apply these rules when the Director sends `release` or `rel`, standalone or with a named batch.",
		"Treat standalone `release` or `rel` as authorization for Package plus one agent-run release.",
		"Apply standalone `release` or `rel` to the same release batch as standalone Package.",
		"Treat `release` or `rel` followed by a named batch as Package of that batch plus one agent-run release.",
		"Stop before the release when Package fails or needs a Director decision.",
		"Run the printed release command with `--yes` appended as the whole shell command.",
		"Retry nothing after a release failure.",
		"Report the failure output and the printed recovery command to the Director.",
		"Report Package and the release result in one completion report.",
		"Replace `Run below to release:` and the release command with the release result in that report.",
		"Treat a successful agent-run release as a completed release under `### Completed Release` unless `## Project Rules` name a later step that completes a release.",
	},
}

// childReleaseRules lists every rule that releasing changed children before
// their CODE parent adds or rewrites, keyed by the rendered file that owns it.
var childReleaseRules = map[string][]string{
	"AGENTS.md": {
		"Exempt each child release from the `### Agent Release` limit on other git writes.",
		"Build the parent against each child that the active AC changes through the stack's local override during Implement and Ratify validation.",
		"Treat a Package request as authorization for each child prep, local-override removal, and parent pin update.",
		"Release each changed child before the parent's pin update.",
		"Run each child's printed release command with `--yes` appended under `release` or `rel`.",
		"Stop before the parent's pin update when a child release fails.",
		"Fix a failure after a published child tag forward with a child patch release.",
		"Keep every published child tag unchanged.",
		"Record each child version change in the parent's `history.md` section.",
		"Follow `govna/build-release.md` `## Child Releases` for the two Package stages.",
	},
	"govna/build-release.md": {
		"Apply this section when `govna/children.txt` declares a child.",
		"Treat a child as changed when its working tree or commits differ from its latest tag, or when it has no tag.",
		"Run stage 1 when any declared child is changed.",
		"Choose each changed child's version by semver from that child's own changes.",
		"Write each child release message in plain words without AC identifiers.",
		"Run each changed child's prep in that child.",
		"End plain Package stage 1 by presenting each child's release command.",
		"Start the stage 1 report with the plain line `Package paused for child releases.`.",
		"Continue to stage 2 after the child releases under `release` or `rel`.",
		"Run stage 2 when no declared child is changed.",
		"Remove each local override that resolves to a declared child.",
		"Move each child pin to that child's latest tag with the pin command at the end of this section.",
		"Run the full build only after every override is removed and every pin is moved.",
		"Write the `history.md` section after that full build passes.",
		"Run the parent's prep after the `history.md` section.",
		"List each child release before the parent's release in the Package completion report.",
		"List every `go.mod` change beyond the child pin lines in a Go parent's Package completion report.",
		"State the fix-forward recovery in every report of a failure after a published child tag.",
	},
	"govna/canon-spec.md": {
		"Stop prep and release when a local override resolves to a declared child.",
		"Name the child, the override, and the pin update that removes it in that message.",
		"Accept a local override to a declared child during a full build.",
		"Accept every local override that resolves outside every declared child.",
		"Clone each declared child at its registry path before a full build, including in CI.",
		"Run a scoped build in a clone that lacks its children.",
		"Release a repository with no `cmd/<target>/main.go` from its tag alone, without compiling or installing a utility.",
		"Skip `go mod tidy` in a full build only while that workspace names a declared child.",
		"Print one line that names the child when the build skips `go mod tidy`.",
	},
}

// childAdoptionRules lists every rule that guiding a new child's adoption adds,
// keyed by the rendered CODE file that owns it.
var childAdoptionRules = map[string][]string{
	"AGENTS.md": {
		"Record a child's own rules in the parent's `## Project Rules` under a `###` heading named for the child.",
	},
	"govna/development-cycle.md": {
		"Make a new child pass its own `./build.sh` before the parent's next full build.",
		"Plan follow-up child work after `govna apply --child` as a second AC in the same release batch as the apply-child AC.",
	},
}

// childReleaseRetired lists wording that the child release chain deletes from
// every rendered CODE governance file.
var childReleaseRetired = []string{
	"Leave each child release for the Director",
	"Ignore the registry during prep and release.",
}

// agentReleaseRetired lists wording that the phase-action and agent-release
// exception deletes from every rendered AGENTS.md.
var agentReleaseRetired = []string{
	"before executing a repository command.\n",
}

func TestAgentReleaseRulesFollowInstructionStyle(t *testing.T) {
	for _, p := range dedupProfiles() {
		t.Run(p.name, func(t *testing.T) {
			files, err := Render(p.config)
			if err != nil {
				t.Fatal(err)
			}
			rules := map[string][]string{}
			for path, list := range agentReleaseRules {
				rules[path] = append(rules[path], list...)
			}
			rules["AGENTS.md"] = append(rules["AGENTS.md"], "Run no other git or GitHub write under the keyword.")
			if p.config.Children {
				for path, list := range childReleaseRules {
					rules[path] = append(rules[path], list...)
				}
				for path, list := range childAdoptionRules {
					rules[path] = append(rules[path], list...)
				}
				for path, content := range map[string]string{
					"AGENTS.md":                  fileText(t, files, "AGENTS.md"),
					"govna/build-release.md":     fileText(t, files, "govna/build-release.md"),
					"govna/development-cycle.md": fileText(t, files, "govna/development-cycle.md"),
					"govna/canon-spec.md":        repoFile(t, "govna/canon-spec.md"),
				} {
					for _, retired := range childReleaseRetired {
						if strings.Contains(content, retired) {
							t.Errorf("%s retains retired child release wording: %q", path, retired)
						}
					}
				}
			}
			if p.config.Flavor == Code {
				rules["govna/build-release.md"] = append(rules["govna/build-release.md"], "Append `--yes` or `-y` to skip that prompt only for an agent-run release under `AGENTS.md` `### Agent Release`.")
				rules["govna/canon-spec.md"] = append(rules["govna/canon-spec.md"],
					"Accept `--yes` or `-y` after the two release arguments in every stack.",
					"Print the same candidate files and release sequence under `--yes` as the interactive release.",
					"Skip only the approval prompt under `--yes`.",
					"Keep `--yes` out of the printed release command.")
			}
			for path, list := range rules {
				content := ruleHome(t, files, path)
				for _, rule := range list {
					if count := countRuleInstruction(content, rule); count != 1 {
						t.Errorf("%s rule count=%d, want 1: %s", path, count, rule)
					}
					if !focusedImperativeStarter(rule) {
						t.Errorf("%s rule lacks an imperative starter: %s", path, rule)
					}
					if secondAction.MatchString(rule) {
						t.Errorf("%s rule contains a second action: %s", path, rule)
					}
				}
			}
			agents := fileText(t, files, "AGENTS.md")
			for _, retired := range agentReleaseRetired {
				if strings.Contains(agents, retired) {
					t.Errorf("AGENTS.md retains deleted wording: %s", retired)
				}
			}
		})
	}
}

// shorterReportRules lists every rule that the shorter-report change adds or
// rewrites, keyed by the rendered file that owns it.
var shorterReportRules = map[string][]string{
	"AGENTS.md": {
		"Report a clean Ratify as its outcome sentence and the `Awaiting` line.",
		"Add only new findings, corrections, and residual risks to that report.",
		"Keep completions terse with flat bullets and a final `Awaiting <specific Director-initiated next>.` line.",
		"Summarize the settled AC scope in at most one line of an Implement completion report.",
		"Report every change that differs from or adds to the settled AC.",
		"Include the three-part self-review structure (Verified / Red-teamed / Not checked) defined in `govna/roles.md` in every substantial completion report except a clean Ratify report and a Package report.",
		"Record each effective-scope path, triggering in-scope change, and eligibility rule in the closure-audit working record.",
		"Name each effective-scope path in one line of the applicable Implement or Ratify completion report.",
	},
	"govna/roles.md": {
		"Report each of `Verified`, `Red-teamed`, and `Not checked` that has items as a distinct completion section.",
		"Omit a self-review section that has no items.",
	},
}

// shorterReportRetired lists wording the shorter-report change deletes from
// every rendered governance file.
var shorterReportRetired = []string{
	"Keep each paragraph to six sentences or fewer.",
	"Give one instruction per sentence.",
	"Start each warning with the command or the condition.",
	"Keep each noun cluster to three words or fewer.",
	"Write complete sentences without dropping articles or verbs.",
	"Exempt chat bullets from the complete-sentence limit.",
	"Write `None` on the heading line of a self-review section with no findings.",
	"Keep completions terse with changed items,",
	"in the applicable Implement or Ratify completion report.\n- Record the same evidence in the closure-audit record when applicable.",
	"in every substantial completion report, even when the default is terse.",
}

func TestShorterReportRulesFollowInstructionStyle(t *testing.T) {
	for _, p := range dedupProfiles() {
		t.Run(p.name, func(t *testing.T) {
			files, err := Render(p.config)
			if err != nil {
				t.Fatal(err)
			}
			for path, list := range shorterReportRules {
				content := fileText(t, files, path)
				for _, rule := range list {
					if count := countRuleInstruction(content, rule); count != 1 {
						t.Errorf("%s rule count=%d, want 1: %s", path, count, rule)
					}
					if !focusedImperativeStarter(rule) {
						t.Errorf("%s rule lacks an imperative starter: %s", path, rule)
					}
					if secondAction.MatchString(rule) {
						t.Errorf("%s rule contains a second action: %s", path, rule)
					}
				}
			}
			for _, file := range files {
				if file.Path != "AGENTS.md" && !strings.HasPrefix(file.Path, "govna/") {
					continue
				}
				for _, retired := range shorterReportRetired {
					if strings.Contains(string(file.Content), retired) {
						t.Errorf("%s retains deleted wording: %s", file.Path, retired)
					}
				}
			}
		})
	}
}

// sessionEntryAuditRules lists, in order, the Session Entry rules that relay
// the govna audit recommendation that govna version prints.
var sessionEntryAuditRules = []string{
	"Run `govna version` once per session, right after the `Govna <canon_version> loaded.` line.",
	"Ask the Director about the `govna audit` recommendation that `govna version` prints, at the end of the same response, before any final `Awaiting` line.",
}

// sessionEntryAuditRationale is the checkpoint paragraph that explains the
// session-entry audit suggestion.
const sessionEntryAuditRationale = "Right after the checkpoint, the agent runs `govna version`. When the repository's `govna/metadata.txt` records an older canon than the installed one, `govna version` runs the audit check itself and prints a `govna audit` recommendation only when that check finds real updates, so a release that changes nothing in the repository's own profile stays quiet. Session entry is when a stale repository matters most, because every later rule comes from the adopted canon. The comparison reads two local values, the check writes nothing, and the release check behind `govna version` runs at most once a day with a two-second limit, so session entry stays fast. The question waits until the end of the response, so it never blocks the requested work. `govna version` runs the installed govna, not a repository command, so the explicit-wording rule for repository commands does not apply to it."

func TestSessionEntryAuditRulesFollowInstructionStyle(t *testing.T) {
	placement := "- State `Govna <canon_version> loaded.` from `govna/metadata.txt` before the first substantive govna-governed action of a session, and only after internalizing AGENTS.md.\n- " +
		strings.Join(sessionEntryAuditRules, "\n- ") + "\n"
	check := func(t *testing.T, agents, rationale string) {
		t.Helper()
		for _, rule := range sessionEntryAuditRules {
			if count := countRuleInstruction(agents, rule); count != 1 {
				t.Errorf("AGENTS.md rule count=%d, want 1: %s", count, rule)
			}
			if !focusedImperativeStarter(rule) {
				t.Errorf("AGENTS.md rule lacks an imperative starter: %s", rule)
			}
			if secondAction.MatchString(rule) {
				t.Errorf("AGENTS.md rule contains a second action: %s", rule)
			}
		}
		_, session, ok := strings.Cut(agents, "\n### Session Entry\n")
		if !ok {
			t.Fatal("AGENTS.md omits Session Entry")
		}
		session, _, _ = strings.Cut(session, "\n### ")
		if !strings.Contains(session, placement) {
			t.Error("Session Entry does not list the audit-suggestion rules in order after the loaded-line rule")
		}
		if strings.Contains(agents, "Govna contract loaded") {
			t.Error("AGENTS.md still names the retired Govna contract loaded. line")
		}
		_, checkpoint, ok := strings.Cut(rationale, "\n**The Loaded-Line Checkpoint.** ")
		if !ok {
			t.Fatal("rationale omits the loaded-line checkpoint")
		}
		checkpoint, _, _ = strings.Cut(checkpoint, "\n**")
		if !strings.Contains(checkpoint, "\n"+sessionEntryAuditRationale+"\n") {
			t.Error("checkpoint section omits the session-entry audit rationale")
		}
		if strings.Contains(rationale, "works offline") {
			t.Error("rationale still says the session-entry check works offline")
		}
	}
	for _, p := range dedupProfiles() {
		t.Run(p.name, func(t *testing.T) {
			files, err := Render(p.config)
			if err != nil {
				t.Fatal(err)
			}
			check(t, fileText(t, files, "AGENTS.md"), readSourceForLanguageTest(t, "arch.md"))
		})
	}
	t.Run("root", func(t *testing.T) {
		check(t, readSourceForLanguageTest(t, "AGENTS.md"), readSourceForLanguageTest(t, "arch.md"))
	})
}

// releaseHistoryRules lists, in order, the CODE Package rules that write a
// history.md section for each release.
var releaseHistoryRules = []string{
	"Apply these rules during Package.",
	"Treat a Package request as authorization to write `history.md`.",
	"Write one `history.md` section for the release before prep runs.",
	"Skip the section when the release has no product, design, or code fact.",
	"Create `history.md` from `govna/build-release.md` `## Release History Format` when it is absent.",
	"Record what the release added, changed, removed, and deferred, with the reason for each.",
	"Record each Director decision and residual risk of the release.",
	"Record only the product, its design, and its code in `history.md`.",
	"Follow the section format in `govna/build-release.md` `## Release History Format`.",
}

// releaseHistoryFormatRules lists, in order, the history.md format rules in the
// CODE build-release document.
var releaseHistoryFormatRules = []string{
	"Apply this format to every `history.md` section that Package writes.",
	"Start a new `history.md` with the heading `# <repository name> History` and the paragraph below.",
	"Head each release section `## vMAJOR.MINOR.PATCH`, newest release first.",
	"Order the labels `Added:`, `Changed:`, `Removed:`, `Deferred:`, `Decisions:`, `Risks:`.",
	"Write each label on its own line, followed by its bullets.",
	"Omit an empty label.",
	"Write condensed Simplified Technical English.",
	"Keep one fact per bullet.",
	"Keep each bullet to at most 25 words.",
	"Keep each line of a release section to about 120 characters or fewer.",
	"Break a longer bullet at a clause boundary within the limit, such as after a comma, semicolon, or colon.",
	"Break a longer bullet at the last space within the limit when no clause boundary fits.",
	"Keep each path, URL, identifier, command, and exact quoted output unbroken and unchanged.",
	"Let a line pass the limit only when a path, URL, identifier, command, or exact quoted output cannot fit within it.",
	"Indent each later line of a bullet by two spaces.",
	"Start at the first release after adoption.",
	"Skip back-filling earlier releases.",
}

// releaseHistoryHeader is the paragraph that opens a new history.md.
const releaseHistoryHeader = "> One section per release, newest first: what the release added, changed, removed, or deferred in the product, its design, and its code, and why. Governance, toolchain, and release mechanics stay in `CHANGELOG.md` and git. Settled design is in `arch.md`. Search it to learn why a release changed the product."

// govnaHistoryRule is the govna-only Project Rules line that counts canon
// changes as product facts.
const govnaHistoryRule = "Treat canon changes as product facts in `history.md`."

func TestReleaseHistoryRulesFollowInstructionStyle(t *testing.T) {
	group := "### Versioning and Dependencies\n\n" +
		"- Follow semver with PATCH for invisible changes and MINOR for user-visible changes.\n" +
		"- Batch PATCH-level changes.\n" +
		"- Pin dependencies to explicit versions.\n" +
		"- Document every reason to stay on an older dependency version.\n\n" +
		"### Release History\n\n- " + strings.Join(releaseHistoryRules, "\n- ") + "\n\n### History Lookup\n"
	format := "## Release History Format\n\n- " + strings.Join(releaseHistoryFormatRules, "\n- ") + "\n\n" +
		releaseHistoryHeader + "\n\n## Project Practices\n"
	checkRules := func(t *testing.T, path, content string, rules []string) {
		t.Helper()
		for _, rule := range rules {
			if count := countRuleInstruction(content, rule); count != 1 {
				t.Errorf("%s rule count=%d, want 1: %s", path, count, rule)
			}
			if !focusedImperativeStarter(rule) {
				t.Errorf("%s rule lacks an imperative starter: %s", path, rule)
			}
			if secondAction.MatchString(rule) {
				t.Errorf("%s rule contains a second action: %s", path, rule)
			}
		}
	}
	check := func(t *testing.T, agents, release string) {
		t.Helper()
		checkRules(t, "AGENTS.md", agents, releaseHistoryRules)
		checkRules(t, "govna/build-release.md", release, releaseHistoryFormatRules)
		if !strings.Contains(agents, group) {
			t.Error("AGENTS.md does not carry Release History after Versioning and Dependencies")
		}
		if !strings.Contains(release, format) {
			t.Error("govna/build-release.md does not carry the Release History Format section before Project Practices")
		}
	}
	for _, p := range dedupProfiles() {
		t.Run(p.name, func(t *testing.T) {
			files, err := Render(p.config)
			if err != nil {
				t.Fatal(err)
			}
			agents := fileText(t, files, "AGENTS.md")
			if strings.Contains(agents, govnaHistoryRule) {
				t.Error("rendered AGENTS.md carries the govna-only history rule")
			}
			if p.config.Flavor == Doc {
				for _, file := range files {
					if file.Path != "AGENTS.md" && file.Path != "govna/release.md" {
						continue
					}
					if strings.Contains(string(file.Content), "history.md") || strings.Contains(string(file.Content), "Release History") {
						t.Errorf("DOC %s mentions the CODE release history", file.Path)
					}
				}
				return
			}
			check(t, agents, fileText(t, files, "govna/build-release.md"))
			if !strings.Contains(fileText(t, files, "arch.md"), "\n- `history.md`: per-release record of product changes, decisions, and risks, written during Package\n") {
				t.Error("arch.md does not list history.md under Core Files")
			}
		})
	}
	t.Run("root", func(t *testing.T) {
		agents := readSourceForLanguageTest(t, "AGENTS.md")
		check(t, agents, readSourceForLanguageTest(t, "govna/build-release.md"))
		_, projectRules, ok := strings.Cut(agents, "\n## Project Rules\n")
		if !ok {
			t.Fatal("AGENTS.md omits the Project Rules boundary")
		}
		if count := countRuleInstruction(projectRules, govnaHistoryRule); count != 1 {
			t.Errorf("Project Rules govna-only history rule count=%d, want 1", count)
		}
	})
}

// historyLookupRules lists, in order, the CODE rules that search history.md
// before AC work.
var historyLookupRules = []string{
	"Apply these rules before drafting, auditing, or refining an AC.",
	"Skip these rules when `history.md` is absent.",
	"Search `history.md` for the paths, commands, and terms the AC touches.",
	"Read only the matching sections.",
}

// settledHistoryRule is the CODE Session Entry rule that keeps recorded
// history.md decisions settled.
const settledHistoryRule = "Treat each recorded `history.md` decision as settled until the Director reopens it."

func TestHistoryLookupRulesFollowInstructionStyle(t *testing.T) {
	group := "- Follow the section format in `govna/build-release.md` `## Release History Format`.\n\n" +
		"### History Lookup\n\n- " + strings.Join(historyLookupRules, "\n- ") + "\n\n### Errors\n"
	session := "- Follow an explicit Director workflow override without requiring contract-amendment language.\n- " + settledHistoryRule + "\n"
	check := func(t *testing.T, agents string) {
		t.Helper()
		for _, rule := range append(append([]string{}, historyLookupRules...), settledHistoryRule) {
			if count := countRuleInstruction(agents, rule); count != 1 {
				t.Errorf("AGENTS.md rule count=%d, want 1: %s", count, rule)
			}
			if !focusedImperativeStarter(rule) {
				t.Errorf("AGENTS.md rule lacks an imperative starter: %s", rule)
			}
			if secondAction.MatchString(rule) {
				t.Errorf("AGENTS.md rule contains a second action: %s", rule)
			}
		}
		if !strings.Contains(agents, group) {
			t.Error("AGENTS.md does not carry History Lookup directly after Release History")
		}
		_, entry, ok := strings.Cut(agents, "\n### Session Entry\n")
		if !ok {
			t.Fatal("AGENTS.md omits Session Entry")
		}
		entry, _, _ = strings.Cut(entry, "\n### ")
		if !strings.Contains(entry, session) {
			t.Error("Session Entry does not carry the settled-decision rule after the workflow-override rule")
		}
	}
	for _, p := range dedupProfiles() {
		t.Run(p.name, func(t *testing.T) {
			files, err := Render(p.config)
			if err != nil {
				t.Fatal(err)
			}
			agents := fileText(t, files, "AGENTS.md")
			if p.config.Flavor == Doc {
				if strings.Contains(agents, "### History Lookup") || strings.Contains(agents, settledHistoryRule) {
					t.Error("DOC AGENTS.md carries the CODE history lookup rules")
				}
				return
			}
			check(t, agents)
		})
	}
	t.Run("root", func(t *testing.T) {
		check(t, readSourceForLanguageTest(t, "AGENTS.md"))
		history := readSourceForLanguageTest(t, "history.md")
		if !strings.Contains(history, "\n"+strings.TrimPrefix(releaseHistoryHeader, "> ")+"\n") {
			t.Error("history.md header paragraph does not match the canon header")
		}
	})
}

// ruleHome returns the text that may own a rule listed for path: the rendered
// file when the render carries it, plus the repository-owned documents that
// hold Govna-only text.
func ruleHome(t *testing.T, files []File, path string) string {
	t.Helper()
	text := ""
	for _, file := range files {
		if file.Path == path {
			text = string(file.Content)
		}
	}
	return text + "\n" + repoFile(t, "govna/canon-spec.md") + "\n" + repoFile(t, "govna/canon-maintenance.md")
}
