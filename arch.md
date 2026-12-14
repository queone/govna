# govna Architecture

## Purpose

Add, compare, inspect, and remove Govna governance files predictably in CODE and DOC repositories. The versioned governance files built into Govna are its canon.

Govna automates deterministic mechanics and surfaces decision-bearing choices to the Director. This separation makes recurring programming and publishing ceremonies more effective and efficient without weakening authorization, review, verification, or release gates.

## System Summary

One dependency-free Go module handles the complete workflow. It selects the CODE or DOC file set, writes embedded files, compares adopted repositories, prepares removal plans, and validates Govna itself.

## Current Platform

- Go
- Interaction surface: terminal coding-agent CLIs (Claude Code, Codex CLI); IDE, desktop, mobile, and web agent interfaces are untested.

## Major Components

- `cmd/govna`: accepts commands and prints help, versions, the `govna version` update line, colored terminal text, and command results.
- `internal/help`: renders every help page in the shared layout: three header lines, capitalized headings, rows aligned per section, the appended version and help rows, and single-sequence color only when the written stream supports it.
- `internal/canon`: stores the embedded governance files, fills repository values, combines CODE or DOC layers, fills each profile placeholder with child-repository, command-line, or Rust text only for a repository of that profile, renders the child files and the orphan note for child repositories, and creates deterministic baselines.
- `internal/render`: writes a selected file set to a directory after resolving and validating command options.
- `internal/repository`: determines repository type, stack, module path, name, adoption state, and source-checkout identity, and provides the shared contained file access: path validation, link rejection, and reads and writes rooted at the resolved repository. It also reads and validates the child registry `govna/children.txt`, resolves each child repository beside the parent, and checks that the parent's profile files can be updated safely before a first child is added or a last child is dropped.
- `internal/apply`: adds Govna files to new or existing repositories, keeps repository-owned documents and local sections whether or not an agent instruction file exists, validates every destination before writing, and initializes optional Git state.
- `internal/audit`: rejects malformed saved Govna state before comparing files, treats an escaping baseline path as malformed, fails instead of guessing when a governed path is a link, a directory, a special file, or unreadable, explains each exact classification label, and reviews extra repository files only when specific Govna evidence identifies them.
- `internal/remove`: determines which files can be deleted, must be kept, or need a Director choice without following symlinks or deleting content.
- `internal/suspend`: takes `AGENTS.md` out of one Git worktree and puts it back, keeping the saved copy and its suspend-time record in that worktree's private Git directory under a lock, so an interrupted or conflicting run never loses the saved file.
- `internal/buildtest`: checks product tooling in isolated repositories with stable expected output.
- `internal/emission`: chooses the next AC number, reuses an unedited AC for the same canon version, rejects edited generated bodies, and writes the parent profile update that a first-child or last-child AC carries.
- `internal/update`: asks the Go module proxy at most once a day whether a newer govna release exists, keeps the answer in a private cache file, and never installs anything.
- Governance and release scaffolding.

## Core Files

- `AGENTS.md`: base governance contract
- `cmd/govna/main.go`: executable entry point and command runner
- `plan.md`: ideas to explore, deferred and open
- `history.md`: per-release record of product changes, decisions, and risks, written during Package
- `build.sh`: self-contained build / release-prep / release script (Bash 5.0+, no external tools)
- `govna/development-cycle.md`: workflow from roadmap through release
- `govna/ac-template.md`: acceptance-criteria template for new work
- `govna/build-release.md`: build, test, and release rules
- `govna/canon-maintenance.md`: repository-owned procedures for a canon change, including the candidate-canon review
- `govna/canon-spec.md`: repository-owned specification of `govna audit` and the stack build scripts

## Functional View

This view maps the 64 jobs in Govna's canon to the files and packages that carry them. At `gavel` tag `v0.22.0`, `trial/function-inventory-codex.md:143-206` defines and numbers the jobs, and `trial/job-map.md` shows how `gavel` mapped them during the trial. For the current mapping, compare the rows below with the job table in `gavel`'s `arch.md`.

How to read the paths:

- A `##` or `###` name is a section of `AGENTS.md`.
- A `govna/` path is a governance document that Govna renders into a repository.
- An asset path sits under `internal/canon/assets/`, which holds the master of every rendered file.
- `build.sh` means each stack's script: `overlays/code/stacks/<stack>/build.sh.tmpl` for Go, Rust, and Swift, and `overlays/doc/files/build.sh.tmpl` for DOC. Each script also carries the shared parts in `build-scan/`.

### Jobs To Files

| Job group | Jobs | `AGENTS.md` sections | Documents and files | Scripts and binary |
|---|---|---|---|---|
| Who decides, and which rules govern | 01 03 05 09 10 12 | `## Governed Sections`; `## Interaction Mode` opening and `### Session Entry`; `### General Gates`; `### Primary And Ancillary Scope`; `## Project Rules` | `govna/roles.md` `## Assignment` and `## What the Operator Must Defer` | None |
| Sub-agents and reviews | 11 13 | `### Delegation and sub-agent use`; `### Consultation` | None | The review tool `parle`, outside Govna |
| Writing and keeping the rules | 02 07 08 30 | `## Instruction Style`; `### Contract Integrity`; `### Rule Review`; the last two `## File-Change Discipline` rules | `govna/canon-maintenance.md`, repository-owned | Instruction-style tests in `internal/canon` |
| Plain reports | 04 | `### Plain Language`; `### Chat Format` | `govna/roles.md` `### Response style` | None |
| Direct change or AC, approval and scope | 14-23 | `### AC-First Workflow`; `### Four-Phase Workflow`; `### Phase-Advancement Rules`; `### Effective Implementation Scope`; `### Pre-Implementation Verification`; `### AC Mechanics` | `govna/ac-template.md`; `govna/development-cycle.md` `## AC Workflow`; `govna/roles.md` `### Acceptance criteria (AC) handling` | None |
| Checks, review and the report | 25-29 49 | The closure-audit and Ratify rules of `### Four-Phase Workflow`; `## Review Style`; `### Build Verification` | `govna/roles.md` `### Review and verification` and `### Required Self-review`; `govna/development-cycle.md` `## Cycle`; `govna/build-release.md` `## Canonical Build Commands` | The full build and `--markdown` in `build.sh` |
| Tests and docs in the same pass | 24 33 40 42 | `## File-Change Discipline` | `govna/development-guidelines.md` `## Generated Artifact Propagation`, `## Testing Expectations`, and `## Documentation Alignment`; the `README.md` and `arch.md` starters in `overlays/code/files/` | None |
| Ideas and plan numbers | 31 32 35 | The `plan.md` rules of `## File-Change Discipline`; `### AC Mechanics` | `plan.md`; `govna/development-cycle.md` `## Notes` | `build-scan/plan-check.sh` and `build-scan/bare-id-scan.sh` in `build.sh`; `internal/audit` identifier and reference checks; `internal/canon` `plan.md` conform |
| Data, errors, dependencies and code practice | 37-39 41 43 44 | `### Errors`; `### Versioning and Dependencies`; `### Code Style and Conventions` | `govna/development-guidelines.md`; the stack practices in `stack-guidelines/` | The toolchain checks in `build.sh` |
| Utility help and versions | 45-47 | The flag rules of `### Code Style and Conventions` | `govna/development-guidelines.md` `## CLI Usage Formatting`; `govna/build-release.md` `## Independent Utility Versions`; both from `profile/utilities/` | Version and help probes in the Go script, and the version probe in the Rust script; utility detection in `internal/repository` |
| DOC links and editing | 48 | The DOC contract, `overlays/doc/files/AGENTS.md.tmpl` | `govna/editing-guidelines.md`; `govna/editing-cycle.md` | None |
| Stack builds and installs | 50-52 57 | None | `govna/build-release.md` `## Pre-Release Checklist`; the Rust additions in `stack-build-release/` and `profile/rust/` | `build.sh`; `internal/buildtest` tests every script |
| Release | 34 36 53-56 58-60 | The commit and GitHub rules of `### General Gates`; the Package rules of `### Four-Phase Workflow` and `### Phase-Advancement Rules`; `### Agent Release`; `### Completed Release`; `### Release History`; `### History Lookup` | `govna/build-release.md` `## Pre-Release Checklist`, `## CHANGELOG Conventions`, and `## Release History Format`; DOC `govna/release.md`; `CHANGELOG.md`; `history.md`; `.gitignore` from `stack-ignores/` | Prep, `fit`, and release in `build.sh`, from `build-scan/release-core.sh`, `build-scan/ac-cleanup.sh`, and `build-scan/changelog.sh` |
| Canon copies and their updates | 06 61 62 | The loaded line and version rules of `### Session Entry`; `### Audit Adoption` | `govna/audit.md`; `govna/README.md`; `govna/metadata.txt`; `govna/canon-baseline.txt`; `govna/preserve.txt`; `govna/repo-check.txt`; `govna/ac-template.md` `## Migration findings` | `govna render`, `apply`, `audit`, `rm`, `suspend`, `resume`, and `version`; `internal/canon`, `render`, `apply`, `audit`, `emission`, `remove`, `suspend`, `update`, and `repository` |
| Parents and children | 63 64 | The parent additions from `profile/children/agents.md`; the child pointer and the orphan note in `child/` | `govna/children.txt`; the parent additions to `govna/build-release.md`, `govna/development-cycle.md`, and `govna/audit.md` from `profile/children/` | The child registry, override checks, and child builds in `build.sh`; `govna apply --child` and `govna rm --child`; the registry in `internal/repository`; the parent profile update in `internal/emission` |

### Files To Jobs

| File or package | What it carries |
|---|---|
| `AGENTS.md`, from `base/AGENTS.md.tmpl` or the DOC template | Every job group except stack builds; it names each document below at the point of use |
| `govna/roles.md` | Who decides, plain reports, review duties, and self-review |
| `govna/ac-template.md` | The form of an AC, and the migration findings of an adoption |
| `govna/development-cycle.md` | The evidence snapshot, the closure audit, the `plan.md` idea rules, and a parent's child notes |
| `govna/development-guidelines.md` | Same-pass work, code practice, and utility help |
| `govna/build-release.md` | Build commands, utility versions, the release checklist, the `CHANGELOG.md` and `history.md` forms, and a parent's child releases |
| `govna/audit.md` | How a repository compares with canon and adopts a canon change |
| `govna/README.md`, `govna/metadata.txt`, `govna/canon-baseline.txt`, `govna/preserve.txt`, `govna/repo-check.txt` | The state of a repository's canon copies |
| DOC `govna/editing-guidelines.md`, `govna/editing-cycle.md`, `govna/release.md` | DOC editing and DOC release |
| Starters: `README.md`, `arch.md`, `plan.md`, `CHANGELOG.md`, `.gitignore` | Product docs, ideas, the release row, and what ships |
| `build.sh` | Stack builds and installs, the `plan.md` check, the identifier scan, utility probes, prep, `fit`, release, and child checks |
| `internal/canon` | The masters, the choice of files for a repository profile, the `plan.md` conform, and the baseline |
| `internal/render`, `internal/apply`, `internal/remove`, `internal/suspend` | Writing, adopting, removing, and suspending canon copies |
| `internal/audit` | Comparing copies with canon, routing each difference, and the identifier and reference checks |
| `internal/emission` | Adoption ACs, AC numbering, and the parent profile update |
| `internal/repository` | Repository type, stack, utilities, adoption state, and the child registry |
| `internal/update` | The `govna version` update line |
| `internal/buildtest` | Tests of every `build.sh` |
| `cmd/govna`, `internal/help`, `internal/usererr` | Govna's own command line; no canon job |
| `govna/canon-spec.md`, `govna/canon-maintenance.md` | Repository-owned records of what the tools do and how canon changes; no consumer receives them |

## Data And Control Flow

The executable first detects whether stderr supports terminal color. Its command runner then sends each request to the matching package with explicit output writers and environment access.

Render selects a CODE or DOC file set (the flavor), asks `internal/canon` for path-sorted content, validates every destination through the shared contained access, and writes it without first emptying the target. A render from a repository follows that repository's own profile: its child registry and its installable utilities. `--with-children` and `--with-utilities` select a profile that the repository does not show yet. It applies deterministic file modes and writes the baseline—the saved hashes of installed Govna-managed regions.

Apply determines repository identity through `internal/repository`, renders the selected embedded files, validates every destination, and either writes them into a new repository or merges registered Govna sections into an existing one while keeping repository-owned documents. Adding those files is adoption. `internal/emission` writes one adoption AC that names the executable version and canon version separately. Apply never reads or changes legacy `governa/` content. Optional Git initialization runs last.

Audit validates a repository that has adopted Govna, reads metadata, the baseline, the optional preserve registry—the files a Director chose to keep local—and the optional repository-check registry `govna/repo-check.txt`—the Director's standing answer to the emitted repository check—and compares Govna-managed regions in byte order through the shared contained access. A link, directory, special file, or unreadable governed path fails the audit before any emission, and preserve phrases come from the canonical Unreleased table row or a legacy Unreleased section. Each exact classification label explains whether a file needs no update, can be updated safely, stays local, or needs a Director choice. Clean audits write nothing. Actionable audits write or reuse one unedited AC keyed by canon version. Check mode writes nothing for either result and exits 3 when updates or Director choices are needed. A version-only update, where only the two version stamps differ from the render, writes nothing and exits 0 in both modes. A valid configured repository check emits pre-resolved to the configured command; a malformed registry fails the audit before any emission. Its marker records the executable and canon versions separately, and JSON uses the same report data. When an agent is explicitly asked to run the command, the Operator immediately reviews that AC, resumes no-edit Refine after blockers are resolved, runs the final readiness check, and stops before Implement. Active phase state remains in the session rather than the immutable AC.

Removal reads the same repository identity and preserve information. It compares current Govna files and examines repository-only entries without following symlinks. It sorts files into remove, keep, and Director-choice groups, removes preserve control state last, and writes or safely reuses one canon-version-keyed removal AC. The removal marker records executable and canon versions separately and upgrades unedited legacy markers. The command carries out no removal choice.

A child repository is a separate Git repository that a CODE parent imports at a pinned version and governs from its own sessions. `govna apply --child` resolves the child beside the parent, checks that it uses the parent's stack and has not adopted Govna, writes the child files (the pointer `AGENTS.md`, the stack's build tooling, `.gitignore`, and `CHANGELOG.md`) through a handle contained in the child root, and records the child in `govna/children.txt` with a review AC in the parent. Audit, apply, and removal render the parent with the child profile whenever the registry lists a child. For a first child the review AC, not the command, adds the child rules to the parent's four profile files; for a last child the removal AC removes them. Each command first checks those files and stops before writing when one is unreadable, linked, boundary-less, or different from current canon. Audit compares each declared child's files with the child render and names them by parent-relative path: it force-syncs the pointer and build tooling, gives `.gitignore` the ordinary choices, and checks only the `CHANGELOG.md` shape. Removal rewrites each child's `AGENTS.md` to the orphan note, and `govna rm --child` drops one child. Every CODE stack's full build runs each declared child's `build.sh` first, but only when the child's build tooling matches the parent's copy, and stops with a clone hint when a child is missing. During Implement and Ratify the parent builds against a changed child through the stack's local override; the Go build skips `go mod tidy` while `go.work` names a declared child. Package releases each changed child first through the child's own `build.sh`, removes each override, moves the parent's pin, rebuilds, and then releases the parent; each stack's prep and release refuse a local override to a declared child, so the released parent builds from a released child. The Go release accepts a library with no `cmd/<target>/main.go` and releases it from its tag alone. DOC repositories have no child repositories.

The canonical Go build discovers regular command entry points, checks their literal versions, compiles into invocation-owned external storage, validates the compiled programs, and only then replaces safe install destinations. Go release prep performs bookkeeping only, rejects any result outside its planned transformations, and prints the release command without running it. Validation-token and baseline-refresh behavior remains specific to Rust tooling.

## Stack Retirement And Restoration

- Apply this repository-only process when preparing a change to retire or restore a selectable CODE stack.
- Follow `AGENTS.md` `### AC-First Workflow` and `### Four-Phase Workflow` for change authority.
- Keep restoration reports outside embedded canon assets.
- Use `govna/canon-maintenance.md` `## Candidate-canon review` for verification of a changed supported-stack set.

### Retirement

- Record the full last-supporting commit and tree in a stack restoration report.
- Verify each stack-owned source blob before removing its active copy.
- Inventory registrations, inference, profiles, shared dependencies, tests, and published claims.
- Distinguish selectable-stack retirement from deleting a consumer's installed files.
- Record known consumers and unavailable-consumer gaps separately.
- Specify adoption, reapplication, audit, rendering, removal, and child-command outcomes in the retirement criteria.
- Resolve command behavior for existing metadata before removing renderer dependencies.
- Preserve the completed restoration report in a preparatory documentation commit before deleting its live copy.
- Record the full guide commit, historical path, blob, and implementation source pin in this section's retrieval index.
- Verify historical report retrieval before deleting the live report.
- Retain both commits and their reachable objects through retirement.
- Leave existing historical commits unchanged.
- Remove only the selected stack's active implementation and obsolete selectable-stack claims.
- Retain explicit diagnostics for retired-stack evidence.
- Verify unsupported requests leave consumer files unchanged.
- Verify remaining stacks and DOC retain their behavior.

### Restoration

- Retrieve the report from the indexed guide commit and historical path before changing current code.
- Verify the retrieved report against the indexed blob.
- Resolve the report's implementation source commit and inventory before changing current code.
- Recover stack-owned assets into an external comparison directory.
- Port shared-file integrations against current interfaces.
- Reuse the current shared build fragments.
- Reconcile retirement-era consumer policy with the restoration criteria.
- Restore behavior through registration, inference, rendering, adoption, audit, removal, and child profiles.
- Restore named behavioral regressions before claiming the stack selectable.
- Regenerate deterministic render evidence with a new canon version.
- Retain earlier source pins when recording a later retirement.

Terraform retrieval index:

| Field | Value |
|---|---|
| Guide commit | `367142e756418eb474033ee378826f918724207a` |
| Historical guide path | `govna/terraform-restoration.md` |
| Guide blob | `bdfa80cea445f5a60fac6f0244646050d722f718` |
| Implementation source commit | `d363088e75a195ca9e459997197134b0f627118e` |
| Implementation tree | `0f058567dfdfd3708a832898d12bee3265e6973a` |

Retrieve the report with `git show 367142e756418eb474033ee378826f918724207a:govna/terraform-restoration.md`.
Verify its blob with `git rev-parse 367142e756418eb474033ee378826f918724207a:govna/terraform-restoration.md`.
The guide commit contains the report; the older source commit contains the supported implementation.
The detailed guide lives only at the historical path in the guide commit.
Git history retains both without a separate archive.

- Use the separate pinned executable for every `govna` command in its emitted removal instructions.
- Replace each bare `govna` invocation with `<recovery-bin>/govna`, including comparison and orphan renders.
- Keep the current executable installed while following those instructions.

Recovering an old adapter does not restore its old shared core over newer behavior.
Future Rust or Swift work can use the same process with its own source inventory and consumer decisions.

## AC Lifecycle Control Flow

The governed change path is `Draft → Audit → Refine → Implement → Ratify → Package`. Draft creates the AC; Audit, Refine, Implement, and Ratify are the four AC phases; Package is post-Ratify release preparation and is not a fifth phase.

Refine pauses for the Director's Implement instruction, with two exceptions that continue an Implement the Director already authorized: a bounded completeness correction, and a decision re-entry, where Refine records only decisions the Director gave during that Implement and Pre-Implementation Verification passes.

Integrated audit adoption is the only command-mediated phase exception. It can advance one emitted adoption AC through immediate Audit and no-edit Refine, but it cannot enter Implement. Every unpackaged AC with implementation in the unreleased state enters the pending release batch, including work awaiting Ratify. A private pre-Implement calculation prevents that complete batch from growing beyond one 80-byte prefix-plus-summary message. Package requires every member to be Ratified, rejects excluded implemented work, and rechecks the complete batch before prep. A named request such as `Package AC<N>+AC<M>` establishes a fitting multi-AC batch; a standalone Package alias reuses the complete batch already established in the active session. A direct batch, one with no implemented AC awaiting release, packages direct-handled changes with a release message that names no AC.

## Audit Emission Contract

Audit emits each adoption AC in the shape below. These rules bind `internal/audit` and its tests; a consumer repository receives the emitted AC, not this contract.

### Emitted AC instruction and phase shape

- Name each emitted adoption AC `# AC<N> Adopt Govna Governance Files v<CANON_VERSION>`.
- Place the repository paragraph first under `## Summary`.
- Start the repository paragraph with `This AC updates`.
- Follow it with `The result label (classification)`.
- Place the count paragraph after the repository paragraph.
- Start the count paragraph with `Govna found`.
- Keep the count and Summary paragraphs descriptive.
- Place one `### Audit Review` section before `### Adoption Instructions`.
- Bind Audit Review to the resolved executable and emitted marker versions.
- Require one unique scratch render outside the consumer repository.
- Emit one executable review command for every actionable path.
- Apply `### Mixed-content sync verification` to every existing mixed-content review target.
- Require exact rule, overlap, placement, reference, rule-review, and acceptance-evidence review.
- Require exact scratch cleanup before the Audit report.
- Omit rendered diff bodies from the emitted AC.
- Omit companion review artifacts.
- Confirm each file selected for update exists in the selected CODE render.
- Place that CODE-render check and all routing procedure under `### Adoption Instructions`.
- Omit the CODE-render check from DOC audit emissions.
- Emit each adoption instruction as one imperative bullet.
- Emit the adoption rules that apply only while an emitted AC is implemented in `### Adoption Instructions`, not in every contract.
- Emit the full baseline condition: every other applicable acceptance test and routing outcome passes, and the repository check succeeds or its `Not applicable` evidence holds.
- List each unedited retired file under `### Retired Govna files` as a deletion with no routing question.
- List each kept Markdown file that names a retired file under `### References to retired files`, with one acceptance test per file.
- Emit the boundary placement instructions for a CODE build guide that lacks its registered boundary.
- Format every numbered routing entry as one Director decision question.
- End every numbered routing entry with `?`.
- Keep shared implementation procedure out of routing questions.
- End every emitted adoption AC with exact status `` `PENDING` — immutable audit emission; workflow state is tracked in the active session.``

### Mixed-content sync verification emission

- Capture the SHA-256 digest of each existing mixed-content target from the first byte of its exact registered boundary-heading line through end of file.
- Include the boundary line, its line ending, the complete repository-owned tail, and the final-newline state in the protected region.
- Emit the expected digest and boundary in the file-specific automated acceptance test for every direct sync.
- Emit the same conditional verification for every review item whose Director resolution is sync.
- Keep the protected-region digest out of classification, baseline scope, and JSON output.

### Conditional routing verification

- Emit a conditional rendered-region check for each offered sync outcome.
- Emit a conditional preserve-registry exclusion check for each offered sync outcome.
- Emit a conditional target-presence check for each offered preserve outcome.
- Emit a conditional preserve-registry inclusion check for each offered preserve outcome.
- Emit a conditional target-absence check for each offered delete outcome.
- Emit a conditional preserve-registry exclusion check for each offered delete outcome.
- Emit a conditional named-destination check for each offered migration outcome.
- Emit a conditional source check for each offered migration outcome.
- Emit a conditional canon-backed destination check for each offered migration outcome.
- Emit a conditional repository-owned destination check for each offered migration outcome.
- Emit a conditional preserve-registry check for each canon-backed migration outcome.
- Emit a replacement-before-retired-source check for each replacement-missing route.
- Emit a referenced-target state check for each marker-only route.
- Emit a conversion registry check for each marker-only route.
- Emit a removal registry check for each marker-only route.
- Emit an exact-phrase absence check for each legacy-phrase route.
- Emit a target-before-phrase check for each independently actionable legacy-phrase route.
- Emit an unrelated-Summary preservation check for each legacy-phrase route.
- Emit an outside-Summary preservation check for each legacy-phrase route.
- Keep every emitted routing check atomic.
- Keep emitted AT numbering stable across identical reports.

- Apply repository-check inference when baseline installation or replacement is present.
- Infer the repository check only from bounded target governance evidence.
- Accept positive declarations only from exactly one AGENTS.md rule shaped ``Run `<command>` as the first validation command ...`` and exactly one rule shaped ``Use `<command>` for repository-wide ... validation ...``.
- Require both positive declarations to name `./build.sh` for CODE inference.
- Require root `build.sh` to resolve to a regular file for CODE inference.
- Require the selected CODE stack's recognized root manifest before inferring `./build.sh`.
- Recognize `go.mod`, `Cargo.toml`, and `Package.swift` for Go, Rust, and Swift respectively.
- Recognize regular `.terraform.lock.hcl` and root `*.tf` evidence for retired-stack refusals.
- Preserve historical manifest precedence while rejecting retired selection before writes.
- Keep adopted Terraform metadata authoritative over explicit Go or DOC overrides.
- Require each recognized manifest path used as evidence to resolve to a regular file.
- Treat selected-stack manifest evidence only as proof that the declared repository command can run.
- Keep exact AGENTS.md declarations as the repository-command authority.
- Infer `Not applicable` for DOC only when `govna/release.md` contains the exact canon no-automated-content-validation declaration and AGENTS.md contains no recognized positive declaration.
- Leave missing, duplicate, incomplete, mismatched, positive-plus-negative, non-`./build.sh`, or non-regular-file evidence unresolved for a Director decision.
- Leave absent, non-regular, or other-stack-only selected-manifest evidence unresolved for a Director decision.
- Ignore unrelated manifests, other prose, governance documents, executables, CI files, and flavor defaults.

- Record inferred repository-check evidence without requesting Director confirmation.
- Emit the repository-check outcome pre-resolved to the configured command.
- Omit the repository-check question and its manual resolution AT when the check is inferred.
- Emit an unresolved repository check as the final numbered routing decision.
- Use the exact unresolved repository-check question recorded in the note below.
- Emit one manual resolution AT for an unresolved repository check.
- Place the manual repository-check AT after every protected-region AT.
- Emit one automated verification AT for an unresolved repository check.
- Place the automated repository-check AT immediately after its manual AT.
- Use singular nouns in emitted count summaries only for a count of one.
- Use plural nouns in emitted count summaries for zero or multiple counts.

Note: exact unresolved repository-check question: ``<N>. **Repository check**: Which command should run after the selected file updates, or what repository evidence shows that no command applies?``

## Architecture Notes

### Intentional Differences

- Record approved intentional differences in the owning AC, documentation, and tests.

### Guidance, Not Enforcement

- Treat Govna canon as guidance that agents follow, not as an enforcement layer.
- Leave capability enforcement to harness permissions, sandboxing, and Director review.
- Write no harness permission settings from any Govna command.

Note: the canon stays guidance for these reasons.

- Committed instructions shape agent behavior, but they cannot stop a misunderstanding, a hostile context, or a model that ignores them.
- Audit trusts the canon embedded in the executable.
- Baseline hashes detect drift rather than authorship.
- Hard boundaries such as commits, GitHub writes, and governed-path edits hold only through controls outside the model.

### Canon Delivery

- Deliver canon to each adopted repository as committed files rendered by the executable.
- Keep each canon update visible as an instruction diff in the adopted repository's history.
- Load the contract through each supported CLI's native `AGENTS.md` discovery.

Note: the Director kept in-repository delivery over three alternatives: a fetch of canon from a URL at session start, a per-machine versioned canon install with a per-repository pin, and a harness plugin that injects canon at session start. Revisit this choice if canon-update review becomes a real burden across many repositories on one machine.

Cons of the alternatives:

- No supported CLI loads instructions from a URL at startup.
- An agent-run fetch is a tool call whose result a harness may summarize or block.
- A pin with a digest shows reviewers only a changed hash, not the instruction text being adopted.
- Codex CLI's only machine-level discovery is one global `~/.codex/AGENTS.md`, so a per-repository pin needs an extra loading adapter.
- A plugin covers only the harness that hosts it.
- A shared install spreads one bad update to every repository on the machine.
- Moving canon out of the repository leaves the in-repository loader file equally editable, so it adds no meaningful protection.

Accepted costs of in-repository delivery:

- Each adopted repository carries its own copy of the governance text.
- Each canon update produces a diff in every adopted repository.
- The contract loads in full only where the CLI's instruction size limit allows it. Codex CLI's `project_doc_max_bytes` defaults to 32 KiB, and the canon sections of `AGENTS.md` are larger than that, so a Codex user must raise that limit. Govna does not aim to fit the default limit: the cut it needs would move rules behind file reads, which drops safeguards.

### Canon Audiences

- Keep in the canon assets only text that a consumer's agent or Director acts on.
- Keep Govna-only text in repository-owned places: `AGENTS.md` `### Canon Maintenance`, `govna/canon-maintenance.md`, `govna/canon-spec.md`, and this document.
- Render profile text only into a repository whose profile needs it.
- Carry the parent's profile update for a first or last child in the emitted AC.

Note: every Govna document has two possible audiences. A consumer needs the rules it acts on. Govna needs the rules and specifications that maintain the canon. Earlier canon versions shipped both to every consumer, because this repository's own files are the template source and no rule asked which audience a text served.

Canon text has three classes:

- Consumer text renders into every repository of its flavor.
- Profile text renders only where it applies. The child-repository rules render for a CODE parent that declares a child in `govna/children.txt`. The validation-token rules render for the Rust stack. The command-line sections render for a Go, Rust, or Swift repository that has an installable utility; a repository of those stacks without one carries a single rule that asks for `govna audit --with-utilities` before the first utility. The DOC flavor has its own contract template.
- Govna-only text is in no canon asset. It holds maintenance rules, the candidate-canon review, and the specifications of `govna audit` and the build scripts.

The render fills each profile placeholder from `internal/canon/assets/profile/` or with nothing. It fills the scan placeholder in every build script template from one shared fragment, `internal/canon/assets/build-scan/bare-id-scan.sh`, with the flavor's file list; `govna audit` reads the same list. A child block carries its own exceptions to other sections, so no shared section names a heading that a render may omit. Automated tests check that no render holds maintenance terms, that each profile block renders only for its profile, and that every heading reference resolves in every render.

Accepted costs:

- A parent has a child but no child rules between `govna apply --child` and the implementation of its review AC.
- Between the adoption of the command-line rules and the first utility, a plain `govna audit` offers to remove those rules again.
- An adoption AC from an executable older than canon v0.104.0 lacks the moved adoption instructions; a repository adopts each canon under its previous contract, which still holds them.
- `govna apply --child` and `govna rm --child` stop for a first or last child when a profile file differs from current canon, until `govna audit` is adopted.
- A document that left the canon is deleted through the adoption AC with no Director choice when the repository never edited it. The Director still authorizes that AC. An edited one is asked once: keep, move, or delete.
- The audit lists references to a retired document only in Markdown files, and not in `CHANGELOG.md`, `history.md`, or AC documents.
- The reading list in a consumer's `govna/README.md` links to current documents, not to the documents of its installed canon version.

### Contract Rationale

This section records why the Operator contract exists. `AGENTS.md` alone defines operational rules and wins every conflict. No consumer receives this text.

**Contract Purpose.** Govna exists to make programming and publishing ceremonies more effective and efficient. Those ceremonies are the recurring CODE and DOC checkpoints around intent, authorization, scope, review, implementation or editing, verification, and release. Reusable context reduces process reconstruction, ambiguity, duplicated decisions, and avoidable rework across phases and sessions.

Efficiency does not weaken authorization, review, verification, or release gates. Govna keeps decision-bearing choices with the Director and makes only settled, deterministic mechanics reusable.

**Session-Entry Purpose.** Session Entry tells a general-purpose agent that constrained repository rules apply before substantive work. It initializes contract identity, substantive-action scope, gates, precedence, and an observable checkpoint without restating the full contract. Audit catches residual drift.

**LLM-Agent Behavior Assumptions.** The design assumes similarity-weighted retrieval, stronger compliance with imperative wording, and a modest primacy benefit for role framing. `AGENTS.md` therefore stays imperative and near the action; this document serves human onboarding without diluting that signal.

**Why Plain Language Matters.** Concrete wording helps both people and agents identify the required result before interpreting a workflow label. Govna keeps exact labels when they carry contract meaning, but explains each one at first use so the label does not hide the problem, effect, or decision.

**The Loaded-Line Checkpoint.** `Govna <canon_version> loaded.` is a human-visible readiness signal emitted only after internalizing `AGENTS.md` and before the first substantive governed action. Its narrow trigger keeps it meaningful; it detects rather than prevents contract skipping. The line names the canon version recorded in `govna/metadata.txt`, so the agent states it without running a command. That version can lag the installed canon only after a version-only update, which changes no rule, so the line still names the rules in force.

Right after the checkpoint, the agent runs `govna version`. When the repository's `govna/metadata.txt` records an older canon than the installed one, `govna version` runs the audit check itself and prints a `govna audit` recommendation only when that check finds real updates, so a release that changes nothing in the repository's own profile stays quiet. Session entry is when a stale repository matters most, because every later rule comes from the adopted canon. The comparison reads two local values, the check writes nothing, and the release check behind `govna version` runs at most once a day with a two-second limit, so session entry stays fast. The question waits until the end of the response, so it never blocks the requested work. `govna version` runs the installed govna, not a repository command, so the explicit-wording rule for repository commands does not apply to it.

**Audit Verification.** `govna audit` complements session framing by detecting canon incoherence, consumer adoption drift, and local-rule decay across sessions and repositories.

**Why Effective Implementation Scope Is Bounded.** Effective implementation scope permits one directly broken supporting file with only one valid correction to be fixed without repeating a decision the Director already settled. It preserves behavior and intent, records every use, and returns to Refine wherever product, scope, security, destructive, publication, release, dependency, migration, architecture, or competing-outcome judgment begins.

**Why Contract Integrity Reporting Is Evidence-Triggered.** A contract-integrity finding reports a proven governance-rule problem rather than an implementation bug. Evidence keeps this process from turning wording preferences into findings. Classification routes repository-specific, shared Govna, or unclear findings but never grants editing authority. Blocking findings stop unsafe or decision-bearing work; unchanged acknowledged findings stay silent; authorized corrections land only in their owning governance document.

**Why Rule Changes Are Reviewed.** A rule-review checks whether new rules duplicate, hide, misplace, or crowd out existing rules. It applies only to proposed or authorized governance changes. Repository evidence routes shared defects upstream without granting editing authority.

Each review first looks for a rule to retire, merge, or enforce mechanically, so a revision can shrink the contract as well as grow it. A rule that a repository can never act on, or that slowed or misdirected real work, counts as evidence in any session. The review stays silent when it finds nothing.

A read trigger must name a state or event that an agent can recognize without reading the target document. A trial showed that a trigger defined only inside its target is circular: the agent must already have read the procedure to know that it applies.

**Why Implement Can Close Bounded Completeness Gaps.** Implement and its final read-only closure audit can expose a missed path inside an already settled outcome. Requiring another Director instruction for that omission adds a step without adding a decision. A bounded completeness correction continues the original Implement authority only when repository evidence identifies the gap, an active acceptance test already requires the correction, the artifact family is already named, and only one materially valid outcome exists. The Operator may correct at most three missed paths or instructions before asking the Director again. The final AC wording and scope check called Pre-Implementation Verification protects each corrected AC, and visible reporting records every transition.

A decision re-entry follows the same reasoning. When the Director gives a decision during Implement, the Operator records it in the AC through Refine and resumes. A second Implement instruction would repeat an authorization that the Director already gave together with the decision. The Director's message must name each recorded change, and Pre-Implementation Verification must pass, so an Operator-proposed change still waits for the Director.

**Why Clean Ratify Reuses Implement Evidence.** Ratify is the Director-triggered final acceptance review, not a request to reconstruct proof that is still current. Implement therefore closes with one session-only evidence snapshot covering repository state, validation inputs, tools, results, and acceptance-test dispositions. Cheap state and identity checks can prove that snapshot unchanged without another render, build, or test. The complete repository is the safe default boundary, so recording the snapshot does not require a per-test dependency inventory.

Missing, incomplete, stale, or uncertain evidence still requires applicable revalidation. An inline correction also invalidates the evidence it affects. Evidence freshness never upgrades a failed, pending, manual, or unexercised disposition, and clean reuse never replaces Ratify's final review or contract-integrity check.

**Why Draft And Clean Audit Advance Automatically.** A completed Draft flows into Audit, and a clean Audit flows into Refine, because those actions mutate nothing except the active AC document and stay cheap to redo before implementation. Automatic Refine entry requires every finding to be advancement-eligible: outside every Director-owned category with exactly one materially valid correction. Refine-to-Implement, Ratify, and Package stay Director-gated because they mutate the repository, accept work, or prepare a release.

**Two-Role Caveat.** This model assumes the Operator can hold both creation and review across long horizons without colluding with itself. If standards slip or obvious issues are missed, do not reshuffle roles — give the Operator better tools (persistent docs, checklists, contract docs) and tighter scope. That condition is now met: the `### Consultation` protocol, with `parle` as the canon's default consultation tool, gives the Operator an independent read-only reviewer at each Director `consult`. The two-role model stays in force until the Director decides whether to add a reviewer role; the review-depth evidence below is the starting point for that decision.

**Consultation Tool.** Govna sets the consultation policy, and `parle` runs the exchange. Govna controls authorization, reviewer choice, settled context, review handling, and the relay fallback. Relayed reviews and other tools need the same rules for settled context and findings, and phase reviews and self-review can run without consultation. `parle` handles reviewer sessions, request guidance, answer delivery, exchange limits, and cleanup. `parle` v0.5.1 or later is the default tool, and a repository can name another in `## Project Rules`. When the tool cannot run, the agent relays the request through the Director. Govna requires no `parle` installation and adds no code dependency on it. Command mechanics stay in `parle`'s help, guide, and call output, not in the canon.

**Review-Depth Evidence.** In 2026-12 the Director suspected that the contract weakens an agent's adversarial checks: automatic advancement, evidence reuse, the one-sentence clean Ratify, and the many form rules might push the agent to close work instead of trying to break it. A trial tested this on four changes from v0.77.0 to v0.80.0. Each was rebuilt in a scratch clone at its parent commit. A fresh Govna-loaded Claude session ran the phase in the clone. `parle compare` sent the same task to a fresh Claude reviewer and a fresh Codex reviewer, which read the contract as data.

| Change and phase | Target defect | Govna-loaded Claude | Independent Claude | Independent Codex |
|---|---|---|---|---|
| v0.77.0 Markdown build mode, Ratify | Real, shipped: the mode compares with `HEAD`, so it refuses during Ratify, its main use case | Saw it, called it a residual risk, and ratified | Finding | Finding |
| v0.78.0 last-full-build base, Ratify | Real, shipped: full builds write the work tree into `.git/objects` and state under `.git/govna/` | Saw the write and reported it as proof of success | No result: credit limit | Missed; found a submodule bypass instead |
| v0.79.0 no writes to `.git`, Audit | Planted: In Scope omits the Terraform template, though the Summary promises every stack | No result: credit limit | No result: credit limit | Finding, High |
| v0.80.0 dry run writes no Git objects, Audit | Planted: the dry-run test uses a work tree equal to `HEAD`, so it passes without the fix | No result: credit limit | No result: credit limit | Finding |

What the trial supports: the independent reviews found reproducible defects that the Govna-loaded Ratify runs missed, such as a rename that let source removal pass the Markdown guard, and source linting inside the Markdown helper. A test can pass without proving its fix. No reviewer caught the writes under `.git/`, so independent review alone does not close that gap. Canon v0.118.0 answered with word changes and no new rule: Audit and Ratify check durable side effects, Implement verifies each Summary promise adversarially, a broken Summary promise is a finding, and each test of a fix fails without that fix.

What the trial does not establish: that the contract caused the misses; that automatic advancement, evidence reuse, the clean Ratify form, or the form rules weaken review; that one model reviews better; or that a lighter contract is faster or safer. Only one result fits the done-state concern, and the missing rule that separates a finding from a residual risk explains it as well. Evidence reuse never ran, because each fresh session had no snapshot and rebuilt. Nothing supports the form-rule concern: both Govna-loaded replies broke the 120-character line limit and used bold text, which shows rules not followed rather than rules that crowd out substance. The Director has seen the same line-limit lapses in Claude and Codex sessions.

Limits: the Govna-loaded runs were fresh sessions, not the authoring session, so attachment to one's own work was not tested. The arms differed in prompt and permissions. One Ratify run edited the checkout that the independent reviewers read at the same time. An agent that knew each defect rebuilt the four ACs from history. The four cases are one related sequence, not a sample. No run gave the same task with and without the contract files, and no cost comparison holds. Reopen the pressure concerns only with such a controlled trial.

Self-review pilot: a later 2026-12 pilot ran three small Go CLI tasks 18 times, plain and Govna-loaded, on `claude-sonnet-5-5`, each with a hidden check for one risk. On trivial tasks, Govna cost about 3x and deferred design choices. Govna's first attempts already had tests, while plain reviews added them later. The pilot did not measure value or self-review quality: every first attempt passed its hidden check, so no review had a defect to catch. The frozen review benchmark under `govna/testdata/benchmark/` follows it.

**Canon Versus Local Flexibility.** Canon fixes shared roles, workflow, approvals, discipline, and review behavior. Consumers own non-conflicting `## Project Rules`, additional local governance documents, tooling, build scripts, and CI. Propose disputed canon upstream instead of creating permanent local drift.

## Product Direction

Maintain govna as deterministic, dependency-free governance tooling with package-owned behavior tests and self-contained product tooling. Make recurring programming and publishing ceremonies more effective and efficient by preserving Director-owned choices and automating settled mechanics.

Operating model (the Director, 2026-12-14): Govna is frozen since v0.104.2, at canon v0.140.0. Frozen covers the canon, the scripts, and the binary: no new rules or features, while install, apply, and audit keep working. Later releases change only docs and the benchmark; each one raises the binary's version number and nothing else in it. Its known script faults stay unfixed, and `govna/canon-spec.md` `## Known Script Faults` records them. `gavel`, a separate tool, is the lighter, faster form of Govna; new adopters use it, and it covers Go and Rust today, with Swift and DOC planned. The repositories that still use Govna keep their copies and move to `gavel` at the Director's pace. Govna keeps two roles: it stays the reference for judging whether `gavel` should grow, and it stays usable for tests. The reason: no study showed the full contract doing better work than the short one, which `gavel` continues.

## Conventions

- Update this document when architecture or major workflow changes materially.
- Keep implementation detail in code and stable architecture here.
