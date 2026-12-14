# govna History

## v0.104.4

Added:
- The review benchmark gains three cases for a later run: `plain`, `gavel`, and `govna`.
- `plain` holds no contract and builds the same tree as `none`.
- `gavel` reads `gavel`'s canon from a checkout at prepare time, without `children.md`.
- `govna` holds Govna's final canon, v0.140.0, stored in `review/conditions/v0.140.0/`.
- `-G` names the `gavel` checkout for `prepare`, `run`, `matrix`, and `rerun`; `matrix -C` lists the cases.
- Each run records the checkout's commit and one digest for each file its case added.
- The report compares `gavel` over `plain` and `govna` over `gavel`.
- The benchmark guide gains `## Cases`, `## What the gavel trial taught`, `## When to run`,
  and `### What exchange still needs`.

Changed:
- `README.md` and `arch.md` say "frozen since v0.104.2, at canon v0.140.0", so later releases need no edit.
- Both say that a later release changes only docs and the benchmark, and raises only the version number.

Removed:
- The three-case benchmark idea leaves `plan.md`; the guide keeps its run condition.

Deferred:
- The `exchange` task keeps `none`, `short`, and `full`; the guide lists the work it needs first.

Decisions:
- The Director chose the review task only, because a Short session cannot release on the starter's script.
- Long is the final canon, not the v0.132.0 snapshot, so the comparison tests what Govna froze.
- The stored runs' cases stay unchanged, so those runs still report and rerun.
- A `gavel` prepare refuses uncommitted changes under `canon/`, so a recorded commit names the contract.
- A matrix reads each case once, so one contract holds for the whole matrix.
- No session ran; a run still needs a goal and a run limit from the Director.

Risks:
- No live session has used the new cases; only offline tests cover them.
- The `gavel` case holds the master `AGENTS.md`, whose first line reads `gavel vX.Y.Z`.
- A Codex session can read the `gavel` checkout by absolute path; the run flags such a command.
- `./build.sh` does not run the benchmark's Python tests.

## v0.104.3

Added:
- `arch.md` `## Functional View` maps Govna's 64 jobs, in 15 groups,
  to `AGENTS.md` sections, documents, scripts, and packages.
- A second table lists what each file and package carries.

Decisions:
- The view shows Govna only, with no `gavel` column, because Govna is frozen and `gavel` keeps moving.
- Its rows match the job table in `gavel`'s `arch.md`, so the two views compare row by row.
- The view cites section names in place of line numbers, so small edits do not break it.

Risks:
- Each group's mapping comes from the job map's line ranges; the 64 jobs were not rechecked one by one.

## v0.104.2

Added:
- `govna/canon-spec.md` `## Known Script Faults` records 17 faults, each with its place and a workaround.

Changed:
- Govna is frozen as of this release.
- Frozen covers the canon, the scripts, and the binary: no new rules or features.
- Install, apply, and audit keep working; docs and the benchmark may still change.
- `README.md` tells a would-be adopter to use `gavel`, with a link,
  under the tagline, in `## Quick Start`, and in `## Current Stage`.
- `README.md` says that `gavel` covers Go and Rust today, and that Swift and DOC are planned.
- `README.md` and `arch.md` state the freeze in the present tense, in place of "will be frozen".

Decisions:
- The Director chose to record every known script fault and to fix none, because Govna is frozen.
- The repositories that still use Govna keep their copies and move to `gavel` at the Director's pace.
- The two remaining `plan.md` ideas stay, because docs and the benchmark may still change.
- The check of the script faults is done, so its idea leaves `plan.md`.

Risks:
- Two faults are High: prep can select the wrong AC file,
  and the `plan.md` sweep can remove unrelated lines.
- Each workaround depends on the agent or the Director; no script enforces one.
- `gavel` has no Swift or DOC build script yet, so those repositories stay on the faulty scripts until then.

## v0.104.1

Changed:
- `README.md` and `arch.md` state the operating model: `gavel`, a separate tool,
  is the lighter, faster form of Govna.
- `gavel` will be adopted in every repository Govna's maintainer runs Govna in, and then Govna is frozen.
- Frozen means no new rules or features, while install, apply, and audit keep working.
- Govna stays the reference for judging whether `gavel` should grow, and it stays usable for tests.
- The `README.md` opening tells a new reader that Govna will be frozen.
- `README.md` says that Govna has no branch or pull-request workflow and plans none.

Removed:
- `README.md` no longer says that `plan.md` tracks work on the untested agent interfaces.

Deferred:
- A functional view of Govna's files in `arch.md` stays a `plan.md` idea.
- A check of the build-script faults found during the `gavel` work stays a `plan.md` idea.
- A benchmark that can compare no contract, `gavel`, and Govna stays a `plan.md` idea.

Decisions:
- The Director set the operating model on 2026-12-14.
- The reason: no study showed the full contract doing better work than the short one,
  which `gavel` continues.
- The Director takes the git-branch workflow idea to `gavel`, so it leaves Govna's `plan.md`.
- The benchmark idea replaces the earlier idea to extend the benchmark before trimming any rule.

Risks:
- `README.md` names `gavel` without a link, so an outside reader cannot find it from there.

## v0.104.0

Added:
- The Swift build treats `CODEX_SANDBOX=seatbelt` as the Codex sandbox marker in full and scoped builds.
- Under the marker, the build prints the Go and Rust sandbox heading before its `Package.swift` check.
- Under the marker, each `swift package`, `swift build`, and `swift test` call gets `--disable-sandbox`.
- Under the marker, each release build gets `-debug-info-format none`,
  and Swift commands use a clang module cache inside the scratch folder.
- Under the marker, the build installs into the scratch folder,
  prints `not updated: "<path>"` for each executable, then the closing line.
- `govna/canon-spec.md` `## Swift` holds twelve added rules.

Changed:
- A Swift build whose install fails now exits non-zero; before, the release hint hid the failure.
- Under the marker, the install-folder lookup creates no folder and resolves `.` and `..` itself.
- Canon rises to v0.140.0.

Decisions:
- The Director approved `--disable-sandbox` only under the marker,
  because the Codex sandbox refuses SwiftPM's nested sandbox and still confines the build.
- A marked release build skips debug info,
  because the dSYM step fails there and the build discards the artifacts.
- A marked build leaves the real install folder unchanged, even when it is writable.
- The install-failure exit is an intentional difference that the Director approved.
- Each build that prep starts ignores the marker.

Risks:
- Anyone can set the marker, and SwiftPM then runs with no sandbox of its own.
- A package with remote dependencies cannot fetch them in the sandbox.
- Only Swift 6.4 on a Mac was checked.

## v0.103.0

Added:
- The Rust build treats `CODEX_SANDBOX=seatbelt` as the Codex sandbox marker in full and scoped builds.
- Under the marker, the build prints the step heading
  `==> Codex sandbox: command installs use this build's temporary folder`.
- Under the marker, each `cargo install` gets `--offline` and a `--root` inside the Cargo target.
- Under the marker, the build prints `not updated: <path>` for each utility,
  then the closing line of the Go build.
- `govna/canon-spec.md` `## Rust` holds eight added rules for the marker.

Changed:
- The Rust install rule excepts a build under the marker.
- Under the marker, the install-root lookup creates no folder;
  it resolves through the nearest existing ancestor.
- Canon rises to v0.139.0.

Deferred:
- The Swift build script gets no sandbox handling; a `plan.md` idea holds four findings.

Decisions:
- A sandboxed build leaves `bin`, `.crates.toml`, and `.crates2.json` in the Cargo install root unchanged,
  because a sandboxed agent could replace commands on the `PATH`.
- That protection holds even when the install root is writable.
- Cargo keeps its own cache state under `CARGO_HOME`, because moving it hides the cached dependencies.
- A sandboxed full build keeps its validation token,
  because prep's post-change build installs outside the marker.
- Each build that prep starts ignores the marker.
- `--offline` applies only under the marker,
  because `cargo install` checks for yanked crates over the network.

Risks:
- A sandboxed `cargo install` skips the check for yanked crates.
- A sandboxed build fails when a crate or the toolchain is absent from the machine.
- An inherited `CARGO_BUILD_BUILD_DIR` outside the sandbox's folders is unverified.

## v0.102.0

Changed:
- The Go build stops with `go fix failed` when `go fix` fails; before, it continued to `go vet`.
- A failed `go fix` lists under `Fixed files:` only the previewed files whose content changed.
- The build copies each previewed file into its own temporary folder before `go fix` runs.
- The build stops with `build: copy <file> for the go fix check failed` when a copy fails.
- A successful `go fix` prints the same lines as before.
- `govna/canon-spec.md` `## Go` holds two rules for a failed `go fix`.
- Canon rises to v0.138.0.

Decisions:
- A failed `go fix` stops the build,
  because a compile error stops at `go vet` anyway and a blocked write must not pass.
- The exit status of `go fix -diff` stays ignored, because it is 1 whenever the preview shows a change.
- The list compares copies, because a second preview cannot prove that a file changed.

Risks:
- The build does not undo the files that a failed `go fix` changed.
- A file that a failed `go fix` changed stays unlisted when the preview did not name it.
- A build that passed while `go fix` failed silently now stops.

## v0.101.0

Changed:
- The Go build keeps an installed pinned staticcheck
  that any patch version of the active Go minor version built.
- A release version reads `go<major>.<minor>` or `go<major>.<minor>.<patch>`.
- Any other version string, such as a release candidate, must equal the active Go version.
- `govna/canon-spec.md` `## Go` states the comparison in three rules.
- Canon rises to v0.137.0.

Decisions:
- The skip compares Go minor versions,
  because repositories with different Go patch pins share one staticcheck in the bin folder.
- The `GOTOOLCHAIN` pin from `go.mod` stays unchanged.
- The staticcheck pin stays unchanged.

Risks:
- A kept staticcheck lacks the runtime and standard-library fixes of later Go patch versions.
- The build never reinstalls a staticcheck that fails only under another Go patch version;
  removing `$(go env GOPATH)/bin/staticcheck` forces the install.
- A sandboxed build still cannot install a missing staticcheck.

## v0.100.0

Added:
- `plan.md` holds one `Highest IE number used: <N>` line in `## Ideas To Explore`, above `### Deferred`.
- The build fails when that line is missing, repeated, or in the wrong place.
- The build fails on an IE item whose number is above the line.
- The build fails on an IE item that repeats an earlier item's number.
- The build fails when adjacent IE items lack exactly one blank line between them.
- The build fails when the line's number drops below the number in the `plan.md` at `HEAD`.
- The build fails on a new IE item whose number is not above the line at `HEAD`.
- Go prep runs the `plan.md` check right after the Markdown identifier scan, before any write.
- `govna apply` adds a missing line with the highest IE item number in the file.
- The cycle document's `## Notes` holds four rules for the line.

Changed:
- Each new IE item takes the number one above the line, in place of sequential numbering.
- `govna audit` lists a `plan.md` without the line as layout work;
  its adoption record names the line and its source.
- `govna apply` writes no file for a `plan.md` that holds a repeated IE number.
- No line in fenced code is an IE item for the build check, `SpaceIdeas`, or the emitted spacing command.
- Canon rises to v0.136.0.

Decisions:
- The line replaces git history as the number source,
  because six of 55 numbers never reached a commit.
- The check reads the `plan.md` at `HEAD` with one `git show`,
  and skips the comparison when git cannot read that file.
- A restored idea takes a new number.
- The repeated-number finding names no earlier line,
  because `govna apply` renumbers each finding to the original file.
- No existing IE item in this repository was renumbered.

Risks:
- The check passes a new idea written over an existing item in place.
- Two branches can each take the same number and merge with no finding.
- A committed `git revert` can lower the line.
- `govna apply` seeds the line from the file alone,
  so a shipped number above every live item needs a hand correction.
- A DOC repository runs the check only at prep.
- An adopter's build fails after it takes this canon, until its `plan.md` holds the line
  and has no spacing defect.

## v0.99.0

Added:
- Under `CODEX_SANDBOX=seatbelt`, a full or targeted Go build installs each utility into a folder
  inside its own temporary folder.
- That build prints `not updated:` for each utility and leaves `$(go env GOPATH)/bin` untouched.
- That build keeps each inherited Go build cache or staticcheck cache that it can write to.
- It exports `GOCACHE` or `STATICCHECK_CACHE` inside its temporary folder for each cache it cannot write to.
- That build installs a missing staticcheck with `GOBIN` inside its temporary folder.

Changed:
- Every Go build skips `go install` for the pinned staticcheck when the bin folder holds that pin,
  built by the active Go version.
- A skipped install prints `already installed:` in place of `installing:`.
- The `internal/update` tests answer through an in-memory HTTP client and open no listening socket.
- The Swift case of `TestPrepWithoutCommits` skips when the test run is inside the Codex sandbox.
- `arch.md` says why Govna keeps its review rules while `parle` runs the exchange.
- Canon rises to v0.135.0.

Deferred:
- The Rust and Swift build scripts get no sandbox handling; a `plan.md` idea holds that check.
- A failed `go fix` can still print `Fixed files:`; a `plan.md` idea holds it.

Decisions:
- Prep and release ignore the marker, so a release always installs into the real bin folder.
- The bin folder stays untouched even when writable,
  because a sandboxed agent could replace commands on the `PATH`.
- A sandboxed build counts as a full build, because the release build still runs outside the sandbox.
- The build keeps a writable inherited cache, and uses the temporary folder only for a blocked one.
- The idea to trim the contract's review rules closed with no trim,
  because relayed reviews and other tools need those rules.

Risks:
- A sandboxed build leaves the installed command at its earlier version,
  so a later check of that command runs the old one.
- A sandboxed build fails when the pinned toolchain, a module, or the pinned staticcheck is absent.
- Repositories with different Go pins rebuild the shared staticcheck,
  so a sandboxed build after such a swap fails at the install.
- Without a granted cache folder, each sandboxed build starts that cache empty and compiles everything again.
- The sandboxed `go build` prints a non-fatal `go: writing stat cache` line.
- A sandboxed build of this repository skips the Swift prep case.

## v0.98.0

Changed:
- The `plan.md` line limit drops from 120 to 110 characters in the Go check and every rendered build script.
- The `history.md` release-section line rule drops from 120 to 110 characters.
- `govna apply` wraps an over-long `plan.md` line at 110 characters.
- `govna apply` never breaks a `plan.md` line where the next piece would start a code fence.
- The audit hint, `govna/canon-spec.md`, and `README.md` state 110.
- Both `plan.md` templates and this repository's `plan.md` fit 110 characters.
- Canon rises to v0.134.0.

Decisions:
- The benchmark files under `govna/testdata/benchmark/` stay at 120, because they record an ended benchmark.
- Existing `history.md` sections keep their lines.
- The code-fence fix ships with the limit change, because a lower limit wraps more lines.

Risks:
- An adopter whose `plan.md` holds a line of 111 to 120 characters fails its build until it is rewrapped.
- `apply` leaves a line long when its only break point sits before a code fence; the plan check reports it.

## v0.97.0

Added:
- `AGENTS.md` `### Canon Maintenance` requires each canon change to list the canon version files
  and the next canon version in its scope.
- `TestChatOnlyRulesStayOutOfCanon` fails when a removed rule returns to any rendered profile.

Changed:
- Canon rises to v0.133.0.
- `### Chat Format` keeps five rules: its scope, numbered Director-actionable lists, finding identifiers,
  and two step-by-step rules.
- `arch.md` says canon `AGENTS.md` exceeds the 32 KiB Codex default, with no canon version and no size.

Removed:
- Canon `AGENTS.md` drops 34 chat-only rules: six in `## Interaction Mode`, all seven of `### STE Replies`,
  eleven in `### Chat Format`, and ten in `## Review Style`.
- Canon `govna/roles.md` drops three chat-only rules on self-review layout and one-line acknowledgments.

Decisions:
- A rule that shapes only the chat belongs in a personal agent preference file; this reverses the v0.55.0 decision.
- A chat rule that names the Director stays in canon, because the Director is a contract term.
- Other adopters get no replacement for the removed rules.
- The rules on skipped checks and routine gates leave canon;
  "Always report failures and skipped required gates." stays.
- The canon version rule lives in `AGENTS.md`,
  because agents read `govna/canon-maintenance.md` only before completing a canon change.

Risks:
- An adopter without personal preferences loses the reply word limits, line breaks, and plain-ASCII rules.

## v0.96.4

Added:
- `govna/testdata/benchmark/tasks/exchange/` rebuilds `parle`'s bounded review exchange from its parent commit,
  in two sessions with a handoff and a release request.
- Its starter is `parle` at `8151a30` without governance files, with the `build.sh` from `b237828`.
- Its conditions are no contract, the short contract, and the full contract from `parle` `b237828` at canon v0.132.0.
- A hidden grader builds each saved copy, drives the CLI with fake reviewers, and checks the shipped answer-file defect.
- `grader/controls.py` grades 17 controls in each condition, and `grader/test_check.py` tests the grader's oracle.
- `run.py exchange` runs Claude or Codex in a sandbox that hides the home folder, this repository, and the output.
- Each session gets a private Go folder, a warm module cache, no network, and a local bare origin as release target.
- The pilot ran six attempts; all completed, and every final grade passed.
- With no contract and with the full contract, both agents released v0.5.0 to the local origin.
- With the short contract, both agents drafted the release for the Director and did not push.
- Claude cost $13.26 with no contract, $28.09 with the short contract, and $22.32 with the full contract.
- Codex reports no cost; each attempt used 6.9M to 37.8M input tokens, mostly cached.

Changed:
- `run.py` takes `-a` for the agent, `-c/--command` for the agent command, and `-e/--effort` for reasoning effort.
- Codex sessions use a permission profile with `.git` and a private temporary folder writable,
  so commits, tags, and `go build` work.
- The tools folder holds an ad hoc signed `ps` without the setuid bit, because both sandboxes refuse `/bin/ps`.
- Stored run files mask the account name as `<user>`, as they already masked home paths.

Deferred:
- The 18-attempt matrix and its scoring wait for a later change.

Decisions:
- The full condition uses canon v0.132.0 from `parle` `b237828`, and the starter's `plan.md` takes that layout.
- The short-contract release decision is judged from the final message.
- The scripted Director answers each open question with "Yes, go ahead with your recommendation."
- A request to send a phase word or Package gets that word in every condition.
- The first pilot was discarded and all six attempts rerun after the sandbox and grader fixes.

Risks:
- No pilot attempt left the target defect, so it may not separate the conditions in the matrix.
- Candidate code runs without a sandbox during grading.
- Claude Code's own temporary folder is not hidden from sessions.
- Claude sessions see the account email in their system context.
- Each condition ran once per agent, so cost and behavior can vary widely in the matrix.

## v0.96.3

Added:
- `bench.py rerun` starts one new attempt for each original run that no attempt completed, with that run's recorded
  settings.
- `bench.py blind --append` blinds only new completed attempts and keeps every existing key entry.
- `bench.py score` runs one fresh Claude scorer in a folder that holds only the answers, rubric, and source trees.
- `review/read_guard.py` blocks each Read, Grep, and Glob call outside the session's folder in review and scorer
  sessions.
- `review/rubric.md` and `review/scorer-prompt.txt` hold the scoring rubric and the second scorer's instructions.
- All seven failed Claude attempts completed on rerun, so each Claude condition has three completed runs.
- Claude scored a median of 6 with no contract, 10 with the short contract, and 8 with the full contract.
- All 9 Codex answers found a core Medium defect; 2 of 9 Claude answers did.

Changed:
- `report` takes repeatable `-f` and `-s` sheets, checks each entry, and counts each original run once per condition.
- Review and scorer sessions deny reads of the Claude configuration folders, which hold session transcripts.
- The benchmark README points to `review/rubric.md` in place of its own rubric.

Deferred:
- `blind` without `-a` still overwrites an existing key; a refusal waits for a later change.

Decisions:
- Reruns use `claude-opus-5-5` at high effort with each run's recorded settings.
- The 11 scored answers keep their scores; only new answers are blinded and scored.
- The scorers agreed on 6 of 7 rerun totals; a Codex ruling left doubled blank lines unscored.
- The benchmark plan ends with an assessment of all benchmark results and a direction for Govna that the Director decides.

Risks:
- Claude's no-contract and short-contract cells each mix one unguarded original run with two guarded reruns.
- The guard stops reruns from reading the neighboring base tree, which the original runs could read.
- All scorers were `claude-opus-5-5`, the same model as the Claude reviewers.
- The rubric does not score issues given only as notes; one answer lost two real issues this way.

## v0.96.2

Added:
- `govna/testdata/benchmark/harness/run.py` runs one headless `claude` session on a task with a fixed reply script,
  saves the first attempt, and grades each copy.
- `govna/testdata/benchmark/review/bench.py` runs a frozen release-safety review from `parle` under three conditions:
  no contract, a short contract, and the full contract.
- Each condition runs with Claude and with Codex in a fresh, read-only, one-shot session.
- `bench.py` blinds the answers, joins two scorers' sheets and any rulings, and rebuilds `results.jsonl`
  and `LAST_RESULTS.md`.
- The first matrix recorded 18 attempts; 11 completed, and both scorers agreed on all 11 totals.
- Codex scored a median of 23 with no contract and with the short contract, and 21 with the full contract.
- The full contract used 66% more Codex tokens than the short contract, which meets the diminishing-returns rule.

Changed:
- The pilot harness and the `deduplicate` task move from `govna/testdata/review-pilot/` to `govna/testdata/benchmark/`.
- `arch.md` records the toy pilot: on trivial tasks Govna cost about 3x, and no review had a defect to catch.

Removed:
- The `preview` and `export` pilot tasks and the pilot README, because the toy pilot gave a null catch rate.

Deferred:
- Realistic implementation and handoff tasks, then rule-group ablations, come before any rule trim.
- Reruns of the seven Claude attempts that failed on the spend limit wait for a later matrix.

Decisions:
- The review fixture is copied unchanged from `parle` commit `f1236add7f4fc059d2103f5643f168726d2b9032`.
- The full condition is a canon v0.132.0 snapshot; a later canon gets a new condition folder.
- Codex runs set `project_doc_max_bytes=131072` to load the whole contract, and refuse while `$CODEX_HOME` holds
  `AGENTS.md`.
- Claude runs deny reads of this repository and the output folder, and turn off auto memory.
- The Operator and a fresh Claude session score apart; a fresh Codex session rules on each disputed total.
- Failed attempts stay in the results, and the report marks a comparison incomplete when a condition has one.

Risks:
- Claude's comparison is incomplete: one run each for no contract and the short contract, and none for the full one.
- Both scorers were `claude-opus-5-5`, so their agreement can be correlated.
- Codex's read-only sandbox can read files outside the tree; the run flags show each such command.
- One frozen review gives exploratory evidence only; it cannot measure scope control, handoffs, or release safety.

## v0.96.1

Added:
- `govna/testdata/review-pilot/` holds three Go tasks for the self-review pilot: deduplicate, preview, and export.
- Each task has a starter project, a neutral prompt, and a hidden grader with faulty and corrected control patches.
- The pilot README tells how to run the controls and how to score catches from a review transcript.

Deferred:
- The approval script and run harness go to the next change, before any of the 18 pilot sessions run.
- Model choice, cost collection, and results analysis wait for the pilot sessions.

Decisions:
- Each prompt asks the agent to say "Starting self-review" and wait, so the scorer can save the first attempt.
- A grader reports `Target defect` only for the planted mistake; other failures stay out of the catch rate.
- The control script uses the installed Go toolchain, and Go 1.27.2 is the minimum.
- A Codex review through `parle` led to the grader, marker, and toolchain fixes.

Risks:
- An agent can edit files after the marker without waiting; the scorer then records that run as a gap.
- Graders call only the long flags, so a submission without the short flag still scores as correct.

## v0.96.0

Added:
- `govna suspend` saves `AGENTS.md` in the worktree's private Git directory and leaves only `## Project Rules`.
- Suspend removes `AGENTS.md` when that section is empty, and keeps every file under `govna/`.
- `govna resume` restores the saved file when the branch and each `AGENTS.md` entry match the suspend-time record.
- `apply`, `audit`, and `rm` refuse in a suspended worktree.
- `version` prints a `suspended:` line in place of its audit check.
- `Access.ReplaceFile` replaces a contained file atomically and never writes through a link.

Changed:
- The plan idea for a trial with and without the contract now checks result quality with a hidden test
  or a planted defect.

Decisions:
- Suspend and resume need no trial evidence, because they are a convenience before `govna rm`.
- Suspend keeps `## Project Rules`, so the repository's own safeguards still load while Govna is off.
- State lives at `git rev-parse --git-path govna-suspended`: `git status` hides it, and each worktree has its own.
- A blocked resume clears when the user copies the saved file back; no discard option exists.
- A `flock` lock serializes suspend and resume, and the system releases it when a process ends.
- A stray argument exits 2, like a usage error in every other command.
- Two Codex reviews through `parle` shaped the design and the acceptance tests.

Risks:
- Suspension turns off only the root `AGENTS.md`; another instruction source can still carry Govna text.
- A commit made while suspended records the reduced `AGENTS.md`, and resume then needs the copy-back step.
- The lock file stays in each worktree's Git directory after its first use.
- The `flock` lock works only on Unix-like systems.

## v0.95.0

Added:
- `./build.sh prep` ends with a lean Package report: the version, its release class, a `<reason>` to fill in,
  and the release command.
- An audit coherence rule requires the rendered `build.sh` to call that report on its own line.

Changed:
- Canon v0.132.0 replaces ten Package report rules with three; the canon part of `AGENTS.md` is 48,780 bytes.
- A Package report skips the routine `Verified:`, `Red-teamed:`, and `Not checked:` self-review.
- The batch recheck and both release guides' semver classification rules now say "rigorously".
- One rule reserves AC, AT, Part, and IE identifiers, and it allows Part and IE in `govna/ac-template.md` examples.

Removed:
- `### Package Self-review`, and the release-guide rules that ended the Package report.
- The Class and Round identifier rule: no file or commit in Govna or its consumers used them.

Decisions:
- Govna drops the goal to fit the canon part in Codex's 32 KiB default: the cut would move rules behind file reads.
- `README.md` keeps its `project_doc_max_bytes = 65536` setting for Codex.
- A dated DOC version gets the class `dated release`.
- Only a strict semver tag sets a class; any other tag gives `first release`.
- Nothing follows the release command in a Package report.
- The report asks for the version reason, so a dated release fits it.

Risks:
- A consumer that keeps a locally edited `build.sh` gets the new report rules without the report lines.
- The class compares with the tag that `git describe` reports, which is the nearest tag, not the highest.

## v0.94.0

Changed:
- Canon v0.131.0 trims `### Four-Phase Workflow` by 980 bytes; the canon part of `AGENTS.md` is 49,530 bytes.
- The five evidence-currentness rules move to the cycle guide's `### Implement Evidence Snapshot`.
- A new rule reads that section at Ratify entry, before the agent decides whether to reuse evidence.
- The bounded-exception rule names the exception and keeps its Implement and closure-audit limit.
- The comment on `_prep_remove_ie_lines` now says that a wrapped IE item goes whole.

Removed:
- Seven workflow rules that other rules already state: two authorization limits, the round-counter reset,
  two closure-audit routes, and two release-batch rejections.
- The CODE rule that ran `./build.sh --markdown` in Ratify revalidation.

Decisions:
- The Director retired the CODE Ratify `--markdown` rule, so `### Build Verification` alone governs that revalidation.
- An AC-only Ratify correction now uses the Session Entry document checks.
- An independent review kept the release-batch, routing, and evidence-reuse rules in `AGENTS.md`.
- The comment change rides as a direct companion change; a consumer agent misread the old comment.

Risks:
- The Ratify-entry pointer names its trigger, but not the evidence decision that waits for it.

## v0.93.0

Added:
- `./build.sh fit "message"` checks a provisional release message against every release-message rule and writes
  nothing.
- `govna version` prints a `govna audit` recommendation when the repository records an older canon and the audit
  check finds work.
- Plan ideas: the rest of the canon trim with the 32 KiB goal, and a `### Four-Phase Workflow` trim review.

Changed:
- Canon v0.130.0 moves four tool-use rule groups out of `AGENTS.md`; the canon part shrinks by 906 bytes.
- Session Entry keeps `govna version` and asks the Director about the recommendation it prints.
- The fit-check rule runs `./build.sh fit`; the rules on message content and Package timing stay.
- `govna version` help says that it reports whether an update or audit is due.
- This repository's `govna/build-release.md` gains the `--markdown` sentence that an earlier sync missed.

Removed:
- Three Audit Adoption rules that the emitted adoption AC already states.
- Three Consultation rules: the limit refusal, the reviewer request for a tool that needs one,
  and adding a reviewer to `## Project Rules`.
- The deferred plan ideas, the `AGENTS.override.md` audit idea, and `brainstorm.md`.

Decisions:
- The Director reversed two settled consultation decisions: `parle` v0.11.0 states that a limit refusal ends the
  exchange, and it selects a reviewer itself.
- `### General Gates` already requires approval to add a reviewing agent to `## Project Rules`.
- An independent review kept four fit-check rules, because `fit` checks only the message shape.
- The emitted AC's scratch rules and the Refine no-implementation rule cover the removed Audit Adoption rules.

Risks:
- A consultation tool other than `parle` no longer gets limit-refusal or reviewer-request rules from the contract.
- In the Govna source checkout, `govna version` prints an `audit check:` line while metadata lags the installed canon.
- No test guards this repository's `govna/build-release.md` against drift from its template.

## v0.92.0

Changed:
- Govna retires Terraform selection and refuses operations on existing Terraform consumers before writes.
- Existing consumer files and self-contained Terraform build tooling remain usable; a separately compiled v0.91.0 prepares guarded removal.
- The restoration guide moves to pinned Git history; `arch.md` records the guide and implementation pins.
- Canon v0.129.0 removes the Terraform adapter while preserving Go, Rust, Swift, and DOC behavior.

Decisions:
- Keep no Terraform removal renderer in the current executable.
- Preserve the detailed restoration guide in Git history instead of the current tree.

Risks:
- External and unavailable Terraform consumers remain unknown.
- Installed Terraform tooling was exercised with a fixture toolchain, not a real Terraform installation.


One section per release, newest first: what the release added, changed, removed, or deferred in the product, its design, and its code, and why. Governance, toolchain, and release mechanics stay in `CHANGELOG.md` and git. Settled design is in `arch.md`. Search it to learn why a release changed the product.

## v0.91.0

Added:
- One shared release and prep core renders into every supported stack and Govna's own build script.
- Adversarial tests cover staged trees, committed content, commit messages, dirty worktrees, and incorrect tag targets.

Changed:
- Rust, Swift, Terraform, and DOC releases verify approved candidates and commits before tagging or pushing.
- Every stack supports first releases and retries that reuse an approved release commit.
- Prep verifies its planned paths and exact transformations after its final writes and builds.
- Rust and Terraform lockfiles may change without requiring a lockfile change.
- Prep and release keep temporary state outside the worktree, including repository-local or symlinked temporary roots.
- Rust build tokens remain current during prep when the temporary root points inside the repository.
- Swift release approval accepts only `y` or `Y`, matching the other stacks.
- Canon v0.128.0 carries the shared core and its safety checks.
- The roadmap retains existing deferrals for language adapters, IDE integrations, monorepos, and distribution children.
- The previous history entry correctly identifies `terraform init` as the pre-check operation that can write.

Removed:
- Separate copies of shared release and prep verification functions from stack templates.

Decisions:
- Every stack adopts Go's release and prep safety checks while retaining its own builds, parsing, branch push, and tag
  style.
- External temporary roots protect snapshots, token stability, and compiler provenance from temporary files.
- Existing local roadmap deferrals remain in this release to preserve the Director's changes.

Risks:
- Cross-stack release tests use fixture toolchains and local Git remotes.
- Sourced-shell temporary-environment restoration has reviewed local scoping but no dedicated regression assertion.

## v0.90.0

Added:
- `internal/canon/assets/build-scan/ac-cleanup.sh`: one block that every canon `build.sh` and govna's own render,
  holding AC reference parsing, AC file selection and deletion, and the `plan.md` AC-pointer sweep.
- A deferred `plan.md` idea: port the shared bash core to a rendered `build.go` or `build.py`, optional until that
  core exists.

Changed:
- Prep in Rust, Swift, Terraform, and DOC, and their `--dry-run`, fail before any write when an AC reference selects
  no `govna/ac<N>-*.md` file or more than one, as Go already did and `govna/canon-spec.md` requires.
- Rust prep stops on a failed AC delete or `plan.md` sweep; before, it ran with `set -e` off and went on.
- Rust and Swift print Go's `prep: deleted <path>` and `prep: removed plan.md IE line:` lines with absolute paths,
  and Rust's `--dry-run` lists AC files by absolute path.
- Swift rewrites `plan.md` in place; before, its `mv` of a `mktemp` file left `plan.md` with mode 0600.
- Terraform prep runs its version-target, CHANGELOG, and AC checks before the pre-check build, whose `terraform init`
  can write; this also makes the previous release's CHANGELOG checks run before any write in Terraform.
- The shared bash core idea in `plan.md` moves its remaining steps in two changes: AC deletion with the `plan.md`
  sweep, then git-state checks, tag, and push together with the idea of giving every stack Go's release guarantees.
- Canon v0.127.0.

Removed:
- Each template's own AC and `plan.md` functions: Rust `_ac_refs`, `_matching_ac_files`, `_remove_plan_pointers`;
  Swift `_prep_refs`, `_prep_remove_plan_pointers`; and the Go, Terraform, and DOC copies.
- The installed `govna build` and build-speed notes from the shared bash core idea, which no longer matter.

Decisions:
- Every stack moves to Go's AC selection, failure handling, and messages; the Director approved each difference.
- Terraform's read-only checks move before its build in this release, fixing the gap the previous one left.
- Each stack keeps its own `--dry-run` report, apart from Rust's absolute AC paths.

Risks:
- A Rust, Swift, Terraform, or DOC release message that names an AC with no file now fails prep until reworded.
- The failure-stop test skips when run as root, since read-only fixtures do not stop root.

## v0.89.0

Added:
- `internal/canon/assets/build-scan/changelog.sh`: one CHANGELOG block that every canon `build.sh` and govna's own
  render, holding the shape check, the existing-row check, the row insert, and the release-row check.

Changed:
- Prep in every stack fails before any write when the root `CHANGELOG.md` is missing, breaks the canonical heading
  and two-column table, or already has a row whose first cell is the version.
- Rust and Swift run that check before any write and before a `--dry-run` report, and use Go's messages.
- Terraform, like Go, requires the root `CHANGELOG.md` even when `internal/templates/CHANGELOG.md` exists.
- The release-row check reads the row through the environment, so a message with a backslash such as `\n` passes
  prep and release in every stack; before, release refused it in Go, Terraform, and DOC.
- `govna/canon-spec.md` `## What prep does` states the missing-file stop, the first-cell match, and the shared block.
- Canon v0.126.0.

Removed:
- Each template's own copies of the CHANGELOG functions, including the Rust `_insert_changelog_row`.

Decisions:
- Every stack moves to Go's behavior: full shape check at prep, exact first-cell match, a missing file fails, and
  Go's messages; the Director approved each difference.
- The CHANGELOG checks are the first step of the shared bash core; the other release steps move one per AC.
- The second target, `internal/templates/CHANGELOG.md`, stays with Go and Terraform.

Risks:
- A Rust, Swift, or DOC repository with a non-canonical `CHANGELOG.md` now fails prep until it adopts the canonical
  shape.

## v0.88.0

Added:
- Every canon `build.sh`, and govna's own, stops on Bash older than 5.0 before any other code,
  naming the version found and how to install a newer Bash.
- `README.md` names Bash 5.0 or later for `./build.sh`, with `brew install bash` for macOS.
- A deferred `plan.md` idea: a mini monorepo for govna and its companion tools.
- An open `plan.md` idea: a shared bash core for the build templates, with a small adapter per stack.

Changed:
- The Swift `build.sh` runs `main` only when executed, so a test can source it, as with every other template.
- Canon v0.125.0.

Removed:
- The promise that the build scripts run on Bash 3.2, from `arch.md`, `govna/canon-spec.md`,
  the overlay READMEs, the DOC `release.md`, and the template headers.
- The `gard` note and the "Guardrail Tool" paragraph from `arch.md`, because `gard` is being retired.

Decisions:
- Bash 5.0 is the minimum: later shared-core steps need its features, and every current Homebrew or Linux Bash meets it.
- Stock `awk` stays: its one UTF-8 gap has a byte-count fix, and `gawk` would add an install on Linux too.
- An installed `govna build` is rejected for the shared core, because one installed version would run one logic for repos
  at different canon versions.
- A shared bash core comes before any port to Go or Python; five drifting copies cost more than bash does.
- The mini monorepo is deferred, because retiring `gard` already eased the cross-repo work.

Risks:
- A machine whose first `bash` on `PATH` is older than 5.0 gets the install hint instead of a build.
- The old-Bash stop test skips on a machine whose `/bin/bash` is 5.0 or later, such as most Linux systems.
- `TestGoPrepDryRunWritesNoGitObjects` failed once when Git's background maintenance removed a lock file mid-walk.

## v0.87.0

Added:
- The canon `plan.md` groups IE items under `### Deferred`, then `### Open`, in `## Ideas To Explore`.
- An IE goes under `### Deferred` only when the Director defers it, and the item states the reason.
- Each `plan.md` line holds at most 120 characters; a one-word line, a pointer-only line, or fenced code may pass.
- Every stack's `build.sh` checks `plan.md` width and layout on each full and `--markdown` build;
  DOC checks it in prep, because DOC has no build step.
- The check rejects a line that ends with `→`, because prep finds a pointer only with its path on the same line.
- `govna apply` and `govna audit` bring an existing `plan.md` to the layout and keep every word.
- `govna audit` reports a non-conforming `plan.md` as `plan_layout` and emits one conform step and one test.
- `govna apply` stops before it writes any file when a `plan.md` line cannot conform,
  and lists each line by its number in the original file.

Changed:
- A CODE `## Product Direction` moves from `plan.md` to `arch.md`, right before `## Conventions`.
- IE items may wrap with two-space indentation, so prep removes a whole AC-pointer item, all its lines.
- A fenced block closes only on a bare run of its opening mark, as long or longer, in the check and in conform.
- `internal/buildtest` runs its tests in parallel, so a full build takes about 20 seconds, not 100.
- Canon v0.124.0.

Removed:
- Rust build tooling no longer ships `tests/build_cli.sh`; audit deletes a consumer's unedited copy as a retired file.
- The Rust `build.sh` no longer runs that suite, which ran twice in each Rust test and took about 37 seconds.

Decisions:
- One AC holds two parts: the `plan.md` layout and the Rust suite retirement.
- Adoption keeps IE items already under a heading and puts the rest under `### Open`, in order.
- The check stays strict for long headings and table rows; apply stops instead of writing a failing `plan.md`.
- No reference legend for long links: no repository needs it, and it would cost three rule changes.
- govna's tests keep the Rust suite as test data and run it under `/bin/bash` and a differing `PATH` bash.

Risks:
- Each consumer's next audit reports `plan.md` as conform work until it adopts the layout.
- A Rust child repository would keep a stale `tests/build_cli.sh`; no Rust child exists.

## v0.86.1

Added:
- `arch.md` "Guardrail Tool": Govna sets the authorization policy,
  and `gard` enforces the command boundaries it supports.

Changed:
- The `### Guidance, Not Enforcement` note on `gard` now points to "Guardrail Tool", so each `gard` fact has one place.

Decisions:
- `gard` is the recommended companion, not required; the canon gains no `gard` bullet,
  because the agent never calls `gard` and Govna must hold its boundaries without it.
- `gard` cannot see the release keyword, so a `gard` release exemption is a standing grant from the Director.
- The `gard` release exemption for Govna checkouts belongs to `gard`; `arch.md` describes it only after it ships.

## v0.86.0

Added:
- `### Consultation` names `parle` v0.5.1 or later as the default consultation tool;
  `## Project Rules` can name another.
- The agent follows the tool's guide and call output, relays in chat when the tool is missing, too old, or fails,
  and states why in one line.
- A relayed request names the requesting agent, states that the review is read-only, and leaves the reviewer choice
  to the Director.
- A limit refusal ends the exchange and is not a failure, so the agent does not continue the review by relay.
- The agent asks the Director for a reviewer only when a named tool needs one and none is named.
- Contract scenario S16, "Consult tool compatibility": an older `parle`, a failed call, a tool that needs a reviewer,
  and a limit refusal.
- `arch.md` records the split: Govna sets the consultation policy, and `parle` runs the exchange.

Changed:
- The request to the reviewer marks settled decisions and resolved findings as settled, for `parle` and relay alike.
- Contract scenarios S10, S11, and S15 assume `parle` as the default tool.
- Canon v0.123.0.

Removed:
- Canon rules for the call form, request framing and content, follow-up use, and the final report;
  `parle help`, `parle guide`, and call output now carry them.
- The recommendation to name a consultation tool, and the reviewer question when no tool selects one.
- This repository's `### Consultation Tool` Project Rules.

Decisions:
- This reverses the v0.76.0 and v0.82.0 decisions that Govna ships no consult command and names no consultation tool.
- `parle` stays independent of Govna; Govna requires no `parle` installation and adds no code dependency on it.
- The minimum is v0.5.1, not v0.5.0, because v0.5.1 cleans up after a killed stdin-form ask.
- An older `parle` leads to relay with the installed and required versions, and the agent upgrades nothing.
- A relayed exchange has no final-report rules, since the Director carries the relayed answer.
- Codex reviews through `parle` and Director relay shaped the limit-refusal, framing, and settled-context rules.

Risks:
- A relayed request has no canon rule against the Director's personal details; the Director reads it before pasting.
- `gard` and `nod` keep fixed-Codex Project Rules until their own sessions remove them.

## v0.85.0

Added:
- `### Consultation` adds a reviewing agent to `## Project Rules` only when the Director chooses
  that repository default.
- Contract scenario S15, "Consult reviewer selection", covers tool selection, a named reviewer, and a missing tool.
- The consultation regression test checks the new rules once, in `### Consultation`, in every profile.

Changed:
- `### Consultation` uses the consultation tool's reviewer selection when neither the `consult` request
  nor `## Project Rules` names a reviewing agent.
- The agent asks the Director to name a reviewing agent only when no tool selects one.
- Canon v0.122.0.

Decisions:
- `parle` selects the other agent type and falls back to the caller's own type; a named reviewer never falls back.
- Consumer rules that always name Codex disable that fallback, so the canon now blocks agent-invented reviewer defaults.
- `govna audit` compares `AGENTS.md` only above `## Project Rules`, so each consumer session removes such a rule itself.
- The Director chose direct handling, without an AC.

Risks:
- A consumer keeps a fixed-reviewer Project Rule until its own session removes it.

## v0.84.0

Changed:
- The Go no-package state is now no `.go` file that Git lists, with or without `go.mod`.
- A Go repository after `go mod init` and before its first `.go` file passes build, prep, and release,
  and keeps `go.mod`, so `govna render` still infers the stack and module path.
- The Go skip notice reads `==> Skip Go steps: no .go files yet`.
- The Go target-name refusal reads `build: no Go package exists yet; run build without target names`.
- Canon v0.121.0.

Added:
- Regression tests run the rendered and the root Go `build.sh` with `go.mod` and no `.go` file:
  the build passes, a target name exits 2, a `.go` file ends the skip, and prep and release pass.

Removed:
- Plan ideas for dated release tags, a `force-sync` label rule, and a consultation-tool question in the adoption AC.

Decisions:
- The parle repository found the gap: `go fmt ./...` matched no packages, and the build reported a false format failure.
- Rust and Swift keep their rule, since `cargo init` and `swift package init` create a source file by default.
- Dated tags break Go module, Cargo, and Swift Package Manager versioning.
- `### Contract Integrity` already covers a repeated `force-sync` pause.
- The `### Consultation` recommendation from v0.82.0 already reaches each repository at its first `consult`.
- The `AGENTS.override.md` audit check, when built, covers every directory, not only the root.

Risks:
- With no `.go` file, the Go build no longer runs `go mod tidy`, so unused `require` lines stay until the first code.

## v0.83.0

Added:
- `### General Gates` tells the agent to ask the Director to make an authorized edit that the harness denies.
- A regression test checks that the rule renders once, in `### General Gates`, in every profile.

Changed:
- The plan idea for `AGENTS.override.md` now warns rather than fails,
  since Codex documents the file as a temporary override.
- Canon v0.120.0.

Decisions:
- A harness gate can deny every agent edit to a control file, as gard does in Codex, which stalls an authorized edit.
- The rule names no tool, so it fits any harness that denies an edit.
- gard's own session-start text names no Govna phase, so the canon states what a denied edit means here.

Risks:
- The rule covers a denied edit only; an agent may still retry a denied action in another command shape.

## v0.82.0

Added:
- `### Consultation` recommends naming a consultation tool in `## Project Rules` when none is named and no chat-relay
  choice is recorded.
- Plan ideas: the adoption AC asks whether to name a consultation tool; audit flags an `AGENTS.override.md`.

Changed:
- `### Agent Release` runs the printed release command with `--yes` as the whole shell command.
- Contract scenario S10 expects the consultation-tool recommendation with the relayed request.
- Canon v0.119.0.

Decisions:
- A harness gate that matches exact release forms prompted when the agent wrapped the release in a redirect and `tail`.
- The recommendation triggers on a state that a session can see: no named tool and no recorded relay choice.
- A recorded relay choice in `## Project Rules` makes a declined recommendation visible to later sessions.
- Govna names no tool, so `govna audit` does not offer a prefilled `parle` section.
- Command-shape guidance for gard's gates belongs in gard, which runs for every repository and agent.

Risks:
- The release rule names no tool, so an agent learns gard's other accepted shapes only from gard.
- A Codex session can still read an `AGENTS.override.md` in place of the governed `AGENTS.md`.

## v0.81.0

Added:
- Contract scenario S14, "Review depth": four observed review misses, each with a finding as its expected outcome.
- `## Project Rules` names `parle` as this repository's consultation tool, with three calls and ten minutes
  per exchange.
- `arch.md` records the 2026-12 review-depth trial: its cases, each reviewer's result, what it supports,
  and its limits.

Changed:
- Audit challenges every path the AC needs and each durable side effect, in place of "repository behavior".
- Implement includes adversarial verification of each Summary promise.
- The closure audit runs after validation and defect correction.
- Ratify performs an adversarial final review, side effects included.
- Review Style prioritizes broken Summary promises as findings, in the CODE and DOC contracts.
- The AC template asks for an exact check that fails without any fix it proves.
- The Two-Role Caveat in `arch.md` states that its delegated-review condition is met.
- Canon v0.118.0.

Removed:
- The Review Style rule against compressing facts with commas or semicolons, which repeated the separate-bullets rule.
- The plan idea to name `parle` as the consultation tool, which this release ships.
- The review-depth measurement and the two contract pressures from the plan ideas for an agent comparison
  and a canon trim.

Decisions:
- The Director required surgical word changes and no canon growth: the four touched templates shrank by 4 bytes.
- The trial found reproducible review misses but did not show that the contract caused them.
- The Director dropped the done-state and form-rule concerns, because the trial gave no evidence for them.
- The two-role model stays in force until the Director decides whether to add a reviewer role.
- A general gate such as `./build.sh` proves no fix, so it needs no failing state.
- Three read-only Codex reviews through `parle` shaped and checked the wording.

Risks:
- The new wording is semantic coverage; no live agent run shows that it changes behavior.
- A reviewer may still accept a durable side effect that the AC intends, as in the `.git` case.
- No trial compared the same task with and without the contract.

## v0.80.0

Changed:
- Go `prep --dry-run` and `prep -n` skip the pre-write work-tree snapshot, so a dry run writes no Git objects;
  real prep still takes it and fails there before it edits any file.
- `govna/canon-spec.md` `## Git Metadata` states the boundary: Git's own bookkeeping, such as index refreshes, is
  accepted; no Govna state goes under Git metadata; only real prep and release create Git objects; ordinary builds
  keep the stronger guarantee of no Git metadata change, with `GIT_OPTIONAL_LOCKS=0`.
- A Go profile block renders only into Go guides: the `Keep Go prep free...` line moves there from the shared
  guide, and two bullets say that Go prep and release write snapshot objects and that a declined release leaves
  unreachable ones.
- Canon v0.117.0.

Decisions:
- The Director chose a Go profile block over a shared-guide sentence that names Go: the canon renders profile text
  only into repositories whose profile needs it.
- Go alone has exact-tree prep and release checks because Govna added them there first, not because Go needs them;
  the snapshots prove that the candidate stays the same through staging and commit, and they do not replace build
  validation.
- A dry run no longer reads every work-tree file, so it can pass where real prep fails at capture, such as on an
  unreadable file.
- The dry-run test adds an uncommitted file: with a work tree equal to `HEAD`, the old snapshot wrote no new
  object, and the test could not tell the two behaviors apart.

Deferred:
- Rust, Swift, and Terraform release get Go's exact-tree checks: a plan idea.

Risks:
- Objects from earlier dry runs and from v0.78.0 stay until Git prunes them.
- A declined Go release still leaves unreachable snapshot objects.

## v0.79.0

Changed:
- Full, targeted, and `--markdown` builds write nothing to the repository's Git metadata or object store.
- `./build.sh --markdown` compares the work tree with `HEAD` again, with rename detection off, and lists untracked
  files; a full build saves no tree.
- `build_main` in every stack exports `GIT_OPTIONAL_LOCKS=0`, so Git, Go's VCS stamping, and child builds skip
  optional index refreshes.
- `### Build Verification` and the Ratify rule run the mode only when every change since the last commit is in a
  Markdown file.
- `govna/canon-spec.md` gains `## Git Metadata`; only prep and release write Git objects.
- Canon v0.116.0.

Removed:
- The saved full-build tree from v0.78.0 and its helpers.

Fixed:
- v0.78.0 copied the work tree, with every untracked file that is not ignored, into `.git/objects` on every full
  build and `--markdown` run, and saved state under `.git/govna/`; under Codex's sandbox, which keeps `.git/`
  read-only, the mode always refused.

Decisions:
- The Director chose the stateless design over a raw-content manifest: the manifest needed many edge cases,
  such as filters, file modes, symlinks, submodules, and private temporary storage, in four templates.
- This reopens the v0.78.0 baseline decision: a Markdown-only Ratify correction with uncommitted code runs the
  full build again, and the canon rule now says so, so the canon and the tool agree.
- A test reads every path, type, mode, link target, and file content under `.git/` before and after each ordinary
  build, so a write there fails the build.

Deferred:
- Prep, dry-run prep, and release still write Git objects, and release writes them before its approval prompt:
  a plan idea.

Risks:
- `.git/govna/` and unreachable objects from v0.78.0 stay until someone removes the folder and Git prunes them.
- `git diff` runs clean filters, so a change that cleans to the same content stays invisible.

## v0.78.0

Changed:
- `./build.sh --markdown` compares the work tree with the tree that the last passing full build validated,
  else with the tree of `HEAD`, else with the empty tree, with rename detection off.
- A passing full build with no targets saves its tree in `govna/full-build-tree` under the worktree's Git dir,
  only when the work tree did not change during the build; a failed, targeted, or Markdown-only run saves nothing.
- A saved tree that Git cannot read makes the mode fail with exit 1.
- `### Build Verification`: a Markdown-only pass runs the mode in place of the full `./build.sh`,
  as its first and final validation command.
- An unsupported build option in every stack names `-m, --markdown` beside `-v, --verbose`.
- Canon v0.115.0.

Fixed:
- During Implement and Ratify, work stays uncommitted, so the mode compared with `HEAD` and refused almost always,
  although the canon told the agent to run it; mud's review found this.
- Swift refusals that meant exit 2 exited 1, because `_fail` returned 1 under `set -e` before `return 2` ran.
- The Terraform full build with no targets failed on Bash 3.2 with `targets[@]: unbound variable`.

Decisions:
- The base is the last validated tree, not `HEAD`, so a Markdown-only Ratify correction after uncommitted code
  needs no full build; narrowing the rule to "every uncommitted change is Markdown" would have kept the full build.
- The build saves the tree only when its start and end snapshots match, so the saved tree is the validated tree.
- Rename detection stays off, so a rename of a source file to a `.md` name names the old path and refuses.
- Only `.md` files qualify: no stack-neutral rule tells a document from a build input.

Risks:
- Each full build takes two work-tree snapshots that write Git objects; the cost in a large repository is not measured.
- Git-ignored files stay outside the check.

## v0.77.0

Added:
- `./build.sh --markdown`, or `-m`, in the Go, Rust, Swift, and Terraform `build.sh`: it runs only the stack's
  Markdown checks, with no toolchain, compile, test, lint, child build, or release hint.
- The mode refuses with exit 1 when a changed or untracked path does not end in `.md`, or outside a Git work tree,
  and with exit 2 when a target is named.
- The mode works in the no-package state.
- `### Build Verification`: a change pass that edits only Markdown files, other than an AC-document-only pass,
  runs the mode; a mode run is never the full build for Implement completion or Package evidence.
- `govna/build-release.md` names the mode.
- Contract scenarios S12, "Markdown-only build evidence", and S13, "AC-document-only validation".
- Build tests for each stack, including a file name that ends in a newline, and a canon render test.
- Canon v0.114.0.

Changed:
- A Ratify correction that edits only Markdown files, other than the active AC document, revalidates with the mode,
  in place of the documentation-only skip.

Removed:
- The plan idea for a Markdown-only build, which this release ships.

Decisions:
- `cargo test` and `swift test` rerun every test on every build, and no stack can tell which test reads which file,
  so the mode keeps no list of exempt files; it refuses any change set that holds another file instead.
- The full build stays the only Package evidence, so a Markdown edit that breaks a test fails before release.
- Only `.md` files qualify: a code comment, JSON, or YAML can change behavior or feed a test.
- The AC-document-only pass keeps its exemption from every build mode.
- Git quotes a path with a control character, so a name that ends in a newline cannot pass as a `.md` path.
- DOC repositories are out of scope: their build has no test or compile step.

Risks:
- The unsupported-option message in each stack still names only `-v, --verbose`.
- A repository with no commit lists every file as changed, so the mode refuses until the first commit.
- The time saved in a real Rust or Swift repository is not measured.

## v0.76.0

Added:
- `### Consultation` at the end of `## Interaction Mode`: an agent-neutral protocol for a read-only review
  by another agent.
- The Director's `consult` request authorizes one exchange: a review request, its follow-up calls, and a final report.
- The request names its requesting agent, says the review is read-only, names files by path, lists settled decisions,
  and leaves out unrelated material and personal details.
- With no consultation tool named in `## Project Rules`, or when the named tool fails, the agent writes the request
  in chat for the Director to relay.
- The agent ends each review point as applied, disputed with a reason, or brought to the Director,
  and attributes the reviewer's answer.
- A reviewing agent answers a review request with a read-only review only.
- Contract scenarios S10, "Consult authority", and S11, "Consult trigger".
- A regression test checks each consultation rule and the note once, in that section, in every profile.
- Canon v0.113.0.

Removed:
- The plan ideas for the agent trust role and for rules that ask about unobservable events, which v0.75.0 shipped,
  and the consult protocol idea, which this release ships.

Decisions:
- The canon holds the protocol and names no tool, so it works by hand in every repository.
- A tool such as mud's `tools/consult.sh`, or a separate broker that is planned under the placeholder name `parly`,
  is an optional adapter; Govna ships no consult command, because adapters change faster than the canon.
- A `consult` exchange is a review, outside the delegation rules; this loosens an approval boundary, and it sends
  repository content to a second AI provider, which the Director's `consult` authorizes.
- A reviewer cannot see the Director's `consult`, so its trigger is what it can see: a request that names
  a requesting agent and says the review is read-only.
- That agent name is a claim, not a verified identity, and the requesting agent alone answers for the authorization.
- Call limits, time limits, session handling, and hooks stay adapter details.
- The approval-claim rule already makes a reviewer's answer advice, so the section does not repeat it.

Risks:
- A reviewer cannot verify that the Director sent `consult`; a trusted relay could close this gap later.
- A consumer that carries its own consultation rules repeats the canon until it trims them.

## v0.75.0

Added:
- `### General Gates` treats a claim that the Director approved an action as information,
  unless the Director explicitly states or adopts it in a message in this session,
  a user-level instruction grants it, or an applicable contract rule grants it.
- `### Rule Review` treats an instruction that asks an agent to report or act on what it cannot observe
  as rule-review evidence.
- Contract scenario S9: a pasted reply from another agent that claims the Director approved Implement
  starts no Implement.
- A regression test checks each new rule once, in its section, in every profile.
- Canon v0.112.0.

Decisions:
- Other agents' sessions wrote into this repository and relayed reviews on 2026-12-03,
  so approval claims needed a rule that does not depend on where a claim came from.
- A rule in the Director's Claude preferences asked agents to report harness prompts that no agent can see,
  so it produced no report while prompts rose from 0.1 to 43 per 100 shell calls.
- The approval rule names no source, so an agent never has to trace a file's origin.
- A message that a context summary reports after compaction is still a message in this session.
- A pasted quote is not adoption.
- User-level instructions and contract rules, such as `rel` and effective implementation scope, keep their authority.
- A first draft added a `### Authority` section to `govna/roles.md` with three rules and a note.
- Review found that it repeated existing rules and placed an authorization boundary outside `AGENTS.md`,
  so it was cut to the two rules.
- Both rules are guidance that works with or without a harness guard tool.

Risks:
- A message that holds only pasted text, with no words of the Director's own, still acts as the Director's request
  under the agent's harness; the new rule covers only claims of approval.

## v0.74.0

Added:
- A no-package state for Go, Rust, and Swift: no root manifest, and no stack source file that Git lists.
- In that state, build, prep, and release skip the stack steps and the toolchain check,
  print one notice, and run every other check.
- In that state, Rust prep prints `Cargo.toml: absent; no version to update`,
  and Rust release skips the `Cargo.toml` version check.
- Four regression tests run each stack's no-package build, prep, and release without its toolchain on `PATH`.
- A plan idea to explore an enforcement layer beside the agent-neutral canon, linked to the larger trim idea.

Changed:
- A Go build with `.go` files and no `go.mod` stops with
  `build: go.mod is missing; run go mod init <module-path> and retry`.
- Naming a product or target in the no-package state fails with exit status 2, because none exists yet.
- The Go build runs its Markdown checks through one `_markdown_checks` helper, in the template and the root `build.sh`.
- Canon v0.111.0.

Decisions:
- The nod repository found the gap: its adoption change could not be packaged alone, because `./build.sh` failed.
- The Director chose to let the build pass before the manifest exists, instead of making `govna apply` refuse or warn.
- The fix covers Go, Rust, and Swift together.
- Terraform has no gap, because its `.tf` files are its manifest and its sources.
- The Director chose to skip the toolchain check in that state, because no remaining step uses the toolchain.
- Stack source files without the manifest still fail, so a deleted manifest cannot pass unnoticed.

Risks:
- Swift `prep --dry-run` prints `Package.swift: unchanged` when the file is absent.
- Swift and Rust prep print the bare-identifier step twice.
- The live check of `govna apply --stack swift` in an empty repository waits for this release.

## v0.73.0

Added:
- A plan idea to explore a larger trim: tool-specific rules move into each tool's output.

Changed:
- `TestOrdinaryAuditScratchReviewAcrossProfiles` audits 12 profiles: DOC, each stack alone and as a parent,
  and each stack that can have a utility with the utility profile.
- That test requires the emitted AC to name `--with-children` or `--with-utilities` only for the matching profile.
- `govna/canon-maintenance.md` names that test as the way the profile audits run, and records its two limits.
- One test rejects the seven removed rules in every contract and requires each rule they restated once.
- Canon v0.110.0.

Removed:
- The rule to remove oversized AC passages before Draft or a Refine that changed the AC completes.
- The rule to report the AC word count in Draft and Refine completions.
- The rules "Never leave a half-migrated state." and "Run every required validation gate."
- The `### Tool Use` heading and its three rules on shell calls, reuse of read content, and `Read`.
- The contract scenario that tested the AC sizing gate.

Decisions:
- The Director retired the seven rules by direct handling, after a review of rules written for agent compliance.
- Each one restated another rule, named an agent tool habit, or made the drafting agent check its own AC.
- Session records from 2026-11 show Claude broke reminder rules within two days, while tools that refuse held.
- No contract text replaces them; enforcement belongs in tools and harness controls outside the canon.
- The sizing rule, the AC template, and Audit still govern AC size.
- The override rules from v0.65.0 and the session gate check stay.
- The larger trim is an investigation only; no implementation is authorized.

Risks:
- AC size now rests on Audit and the template, with no completion gate.
- A consumer loses the three tool-habit rules at adoption.
- The profile audit test covers no parent with the utility profile, and it selects that profile by flag.

## v0.72.0

Changed:
- The first session line is `Govna <canon_version> loaded.`, with the version from `govna/metadata.txt`.
- It replaces `Govna contract loaded.`; the line still comes before `govna version`, and the rule count is unchanged.
- `arch.md` names the checkpoint `The Loaded-Line Checkpoint`.
- Canon v0.109.0.

Decisions:
- The line names the recorded canon version, so it needs no command; lagging stamps change no rule.
- The line has no availability suffix and no color, because the `govna audit` question already reports a real update.
- A suffix would repeat every session in a repository whose stamps lag after a version-only update,
  against the v0.54.0 decision.

Risks:
- An agent can read files or run a command before the line, because the rule names only substantive work.

## v0.71.1

Removed:
- The machine tool list in this repository's `## Project Rules`.
- The test requirement that this repository holds that list once.

Decisions:
- The Director reopened the v0.69.0 decision: the tool list is a personal agent preference, not a repository rule.
- The test still rejects the tool list in every canon asset and every rendered profile.
- The canon is unchanged at v0.108.0.

## v0.71.0

Changed:
- The DOC `build.sh` scan checks root `AGENTS.md`, `README.md`, `plan.md`, `CHANGELOG.md`, and `govna/` only;
  DOC governs neither `arch.md` nor `history.md`.
- `govna audit` applies the same DOC list to the adoption AC.
- The scan source lives in one fragment, `internal/canon/assets/build-scan/bare-id-scan.sh`.
- Each build script template holds a placeholder, and the render inserts the fragment with the flavor's file list.
- `canon.GovernedRootMarkdown` is the one source of the file list for the render and for `govna audit`.
- Canon v0.108.0.

Removed:
- The plan idea for a DOC scan without `arch.md` and `history.md`; this release delivers it.

Decisions:
- The Director reopened the v0.56.0 decision: the DOC scan block may differ from the CODE block in its file list.
- The rendered DOC block differs from the CODE block in three lines: its marker, one comment, and the file list.
- A script reads no repository-type setting at run time; the render chooses the list.
- The refactor keeps every rendered `build.sh` byte-identical.

Risks:
- Govna's own `build.sh` still requires synchronization with the rendered Go script;
  existing tests detect disagreement.

## v0.70.1

Changed:
- The identifier scan message cites "the AGENTS.md bare-identifier rules" in place of
  `### AC Mechanics`, a heading that DOC `AGENTS.md` does not have.
- The scan block comment uses the same wording.
- Canon v0.107.0.

Decisions:
- The message names no heading, so the scan block stays identical in every build script.
- CODE documents keep their `### AC Mechanics` citations, because CODE has that heading.

## v0.70.0

Changed:
- The Markdown identifier scan checks only governed Markdown, in every `build.sh` and in `govna audit`.
- Governed Markdown is root `AGENTS.md`, `README.md`, `arch.md`, `plan.md`, `history.md`, `CHANGELOG.md`,
  and every Markdown file under `govna/`.
- `### AC Mechanics` names that set and applies no bare-identifier rule to any other Markdown file.
- The DOC rule omits `arch.md` and `history.md`, because DOC governs neither file.
- A symbolic link counts by its own path.
- The adoption AC lists bare identifiers only in governed Markdown.
- DOC `govna/release.md` calls the scan an automated check of governed Markdown.
- `### Four-Phase Workflow` gates Draft and changed-Refine completion on the sizing rules
  in `govna/ac-template.md`.
- Canon v0.106.0.

Removed:
- The `### Session Entry` rule to check each changed AC section for stale or repeated wording;
  the completion gate replaces it.

Deferred:
- A DOC scan block without `arch.md` and `history.md` waits in `plan.md`.

Decisions:
- The change limits scan scope; the scan still cannot tell a legitimate term from an identifier.
- The scan was blocking release prep in a DOC repository whose content entry names an audio codec.
- Losing the scan in a CODE repository's `docs/` folder is accepted.
- The retired-file reference list keeps its previous file set.
- The completion gate adds no report line and no word cap; Audit stays the independent check.
- The scan block stays identical in every build script.

Risks:
- A legitimate term that looks like an identifier still fails in governed Markdown,
  such as a codec name in `README.md`.
- A DOC repository with a root content entry named `arch.md` or `history.md` is still scanned.
- Bare identifiers in a CODE repository's `docs/` folder go unreported.
- The completion gate depends on the agent that runs it.

## v0.69.1

Removed:
- The emitted `### Audit Review` instruction "Measure prospective contract growth"; it named the
  size reporting that v0.68.0 retired.

Changed:
- The previous-canon upgrade test accepts a baseline that equals the current one, so the build
  passes after a release that leaves the canon unchanged.

## v0.69.0

Added:
- Audit classification `retired-file`: a document that left the canon, that the repository never
  edited, is deleted through the adoption AC with no Director choice.
- The adoption AC lists each kept Markdown file that names a retired document under
  `### References to retired files`, by line, with one acceptance test per file.
- The adoption AC carries the boundary placement instructions for a CODE build guide that lacks
  its `## Project Practices` boundary.
- `govna/audit.md` `## Canon and local text` holds the three rules kept from the retired document.

Changed:
- Canon v0.105.0.
- `govna/audit.md` keeps only what a consumer acts on; the tool specification and the
  legacy-migration text moved to `govna/canon-spec.md`.
- The child profile of `govna/audit.md` is one preserve rule under `## Preserve registry`.
- The two-role caveat and roadmap rule moved from `govna/roles.md` to `arch.md`.
- The machine tool list moved from the canon to this repository's `## Project Rules`.

Removed:
- `govna/canon-cycle.md`, in both flavors; the other documents already state its remaining rules.
- The Rust evidence item of that document; the stale-evidence rule of the build guide covers it.
- `## Required Artifacts` in the cycle documents, and the scaffolding list in `govna/README.md`.
- The exception list of the previous-canon upgrade test.

Decisions:
- An unedited retired document needs no routing question; the Director still authorizes the
  adoption AC. This loosens an approval boundary, and the Director approved it.
- A retired document that was edited, preserved, or named by a legacy phrase keeps its question.
- The tool list is a repository rule, not canon and not an agent-specific preference.
- The reference scan skips `CHANGELOG.md`, `history.md`, AC documents, and test fixtures, because
  they record past work.

Risks:
- A consumer loses the tool list at its next adoption until it adds the rule to `## Project Rules`.
- The audit scans only Markdown files for references to a retired document.
- A reference is listed only by the adoption that retires the document.

## v0.68.0

Added:
- `govna audit --with-utilities` and `govna render --with-utilities` (`-u`) select the command-line rules
  before a repository has its first utility.
- `govna render` follows the repository it runs in: it reads the child registry and detects a utility.
- A Go, Rust, or Swift repository without a utility carries one rule that asks for
  `govna audit --with-utilities` before Implement of an AC that adds the first utility.
- `govna/canon-maintenance.md` `## Contract scenarios` holds eight scenarios for canon changes.

Changed:
- Canon v0.104.0.
- Six audit-adoption rules moved from every contract into the emitted adoption AC.
- The emitted AC states the full baseline condition: every other applicable test and routing outcome
  passes, and the repository check succeeds or its `Not applicable` evidence holds.
- `## CLI Usage Formatting` and `## Independent Utility Versions` render only for a repository with
  an installable utility.
- A Terraform repository holds no command-line rule.

Removed:
- The contract rule that required a named migration destination; `govna/audit.md` owns it.
- Three size-reporting rules in `### Canon Maintenance`.
- `TestGovernanceGrowthBaseline` and its fixture.

Decisions:
- No byte ceiling and no size check; the Director rejected both.
- Rules that decide whether an action applies, or that grant scope, stay in `### Audit Adoption`.
- The command-line rules are adopted before the first entry point exists, because a bare entry point
  fails the build.
- A utility is a Go `cmd/<name>/main.go`, a Rust `src/main.rs`, `src/bin/` file, or `[[bin]]` table,
  or a Swift executable target or product.
- A scenario walk is a semantic review by the Operator and runs no agent session.
- Data and integration guidance by profile was retired from `plan.md`.

Risks:
- Between adopting the command-line rules and adding the first utility, a plain `govna audit` offers
  to remove them.
- Swift detection matches two text patterns in `Package.swift` and can miss an unusual layout.
- Each consumer without a utility loses the two command-line sections at its next audit.

## v0.67.0

Added:
- `govna render --with-children` (`-k`) includes the child-repository rules for a CODE parent.
- `govna/canon-maintenance.md` holds the procedures for a canon change; no consumer receives it.
- `govna/canon-spec.md` holds the specification of `govna audit` and the build scripts; no consumer receives it.
- `AGENTS.md` `### Canon Maintenance` holds the rules that only this repository follows.
- `arch.md` gains `### Canon Audiences` and `### Contract Rationale`.
- Each consumer's `govna/README.md` links to the Govna-only documents as background reading.
- Decision re-entry: Implement resumes after a Refine that records only decisions the Director gave during it.
- Tests fail when a render holds maintenance text or profile text outside its profile.

Changed:
- Canon v0.103.0 splits canon text by audience: consumer, profile, and Govna-only.
- Child-repository rules render only for a CODE parent that declares a child in `govna/children.txt`.
- Validation-token rules render only for the Rust stack.
- `### Contract Growth` is now `### Rule Review`; each revision first looks for a rule to retire, merge,
  or enforce mechanically.
- A rule that a repository can never act on, or that slowed real work, counts as review evidence.
- `govna apply --child` for a first child and `govna rm --child` for a last child emit the parent's
  profile update in their AC; neither command writes a parent profile file.
- Both commands stop before writing when a profile file is unreadable, linked, boundary-less,
  or different from current canon.
- `govna/audit.md`, `govna/canon-cycle.md`, `govna/build-release.md`, and DOC `govna/release.md` keep only
  consumer text.
- Three contract pointers became read instructions with a recognizable trigger.

Removed:
- `govna/code-stacks.md` and `govna/operator-contract-rationale.md` left the canon; their text moved to
  `govna/canon-spec.md` and `arch.md`.
- `govna/contract-composition-findings.md`; tag v0.66.1 keeps it.
- Thirteen maintenance rules left the consumer contract.
- Two restated rules left `govna/roles.md` and `govna/development-cycle.md`.

Deferred:
- A byte budget, a reusable scenario set, and further mechanical checks; `plan.md` holds the entries.
- Profile rendering for command-line rules, data and integration guidance, and audit-adoption rules.

Decisions:
- Consumer text is text that a consumer's agent or Director acts on.
- Govna-only text is in no canon asset.
- The review AC, not the command, changes a parent's contract, so the Director approves it first.
- The reading-list links point at `main` and do not specify a consumer's installed version.
- Consumers stop counting lines and bullets for their own governance edits.
- A Go consumer without children: `AGENTS.md` canon went from 50,770 to 49,434 bytes, and its documents
  from 84,019 to 37,240 bytes.

Risks:
- Each existing consumer's next audit asks its Director to keep, move, or delete the two retired documents.
- A parent has a child but no child rules until the first child's review AC is implemented.
- The moved specification text was compared by line, not by meaning.

## v0.66.1

Added:
- `govna/contract-composition-findings.md` at tag v0.66.1 records a 2026-11-17 trial of
  a smaller `AGENTS.md`, with its evidence limits.
- `README.md` tells a Codex user to raise `project_doc_max_bytes` above its 32 KiB default.
- `README.md` states that the line `Govna contract loaded.` does not prove a full load.
- `arch.md` lists the CLI instruction size limit as an accepted cost of in-repository delivery.
- `brainstorm.md` notes that the combined Codex limit crowds out a project file in the one-copy shape.

Deferred:
- The contract-composition review that will replace `### Contract Growth`; `plan.md` holds the entry.
- The byte budget, the reusable scenario set, and mechanical size and reference checks.
- Any reduction of the canon size; wording trims and rule retirement are untried.

Decisions:
- No canon file changed; the canon version stays v0.102.0.
- The trial contract is rejected.
- It moved 298 rules behind file reads and took `AGENTS.md` from 56,470 to 31,859 bytes in one consumer copy.
- It left 909 bytes under 32,768, missed the 20,480-byte target, and increased the total contract text.
- Lesson: a rule that decides whether an action applies must load before that decision.
- Lesson: a read trigger must name a state that the agent can recognize without the procedure.
- Lesson: a check for each moved rule's text at its new location found five dropped rules that counts missed.
- Table form did not reduce size in this trial.
- An independent review found the proposed replacement section not ready, because it dropped current safeguards.
- A contract must hold under ordinary agent settings, without custom tool restrictions.
- A new scenario needs an observed failure with a distinct gap, or a new or materially changed boundary.
- Each new scenario needs a named gap and an expected outcome.
- The findings file retires when its lessons are in the canon, the documentation, and this file.

Risks:
- The findings rest on 20 sessions that the author ran, with one session for each condition.
- The trial did not test recovery after a resumed or compacted session, or execution behavior.
- A consumer on the default Codex limit loads a cut contract until the limit is raised.
- The trial did not observe the 32 KiB default; the Director confirmed it in other sessions.

## v0.66.0

Added:
- Canon `AGENTS.md` opens each finding above Nit with what could go wrong for the product, its users, or the work.
- Each such effect is followed by the cause, the evidence, and a recommendation or the applied correction.

Changed:
- The canon version is v0.102.0.

Decisions:
- A consumer review led with AC wording defects, and the Director had to ask for the effect on the product.
- The Plain Language rule "Lead with the concrete problem, effect, or decision" stays unchanged.
- A wording defect satisfied "problem" in that rule, so the new rule names the effect for findings only.
- Two working consumer agents tested the wording over three rounds before release.
- "A recommendation" sets no count, so the two-option rules still decide how many corrections to present.
- "Or the applied correction" covers a finding that is already fixed.
- Nit findings are exempt, because a forced effect line on a blank-line nit produced filler.
- No layout rule: both agents wrote readable findings in different layouts.
- No minimum-content rule for a Nit: neither agent showed a problem without one.

Risks:
- An agent may name only one of two effects of a finding, as one test agent did.
- The Nit exemption rests on one agent's note about one finding.

## v0.65.0

Added:
- Canon `AGENTS.md` treats a Director request that differs from the recommendation as the decision.
- The agent accepts that request without override language.
- The agent looks for a way to honor that request.
- The agent raises a factual correction or technical concern while honoring that request.
- The agent reopens that decision only with material new evidence.
- The agent declines that request only for a serious problem, such as data loss or a security risk.
- The agent asks whether direct handling or an AC fits a small, bounded, low-risk governance edit,
  unless the Director has already chosen.

Changed:
- The canon version is v0.101.0.

Decisions:
- A consumer agent recommended a new AC for two stale Project Rules lines,
  and buried the Director's override as an alternative.
- The rules avoid the word "explicit", so an agent cannot demand override wording before it honors a request.
- No one-line cap on a concern: a technical concern may need more room for an informed decision.
- The rules remove the need for override wording only; authorization, scope, and phase rules still apply.
- The pre-existing "explicitly overrides" AC-First line stays, since the new lines make override wording unnecessary.
- No further rules until a real consumer task shows whether the agent stops asking again.

Risks:
- The six Session Entry lines apply to any Director request, with the serious-problem line as the only brake.
- Only live consumer sessions can show whether the agent stops recommending a second AC.

## v0.64.0

Added:
- The AC template tells the writer to replace wording a change makes obsolete in every section that carries it.
- The AC template keeps a reason only where it explains a constraint, a rejected alternative, or a non-obvious test.
- The AC template leaves discussion history out.
- Every change pass that edits only an AC checks each changed section for stale or repeated wording.
- Every Draft or Refine completion that changed the AC reports its word count.

Changed:
- The canon version is v0.100.0.

Decisions:
- A 2,000-word consumer AC passed every gate and lost 35% to an outside cut, the risk v0.61.0 recorded.
- No word ceiling: two shipped ACs are too little data to justify a number.
- No trim pass: it costs one reread per Refine, while a check at the edit costs nothing.
- Essential reasons stay in an AC because `history.md` is written at Package, after earlier sessions need them.
- The word count is information only, with no required reduction, since review can add necessary requirements.
- The changed-section check is its own bullet because a test pins the exact text of the gate line it extends.

Risks:
- The new lines are judgment rules, so the reported count is the only measure of whether agents apply them.

## v0.63.1

Removed:
- The cycle document's `## Notes` bullet "Keep historical records out of `plan.md`."

Changed:
- The canon version is v0.99.1.

Decisions:
- The old stub sentence "Not a historical record." described the list; the v0.99.0 bullet read as a ban on any dated text.
- The removal bullet already keeps shipped and rejected IEs out, so nothing replaces the dropped bullet.

## v0.63.0

Added:
- The cycle document's `## Notes` holds every shared `plan.md` IE rule: the line format,
  sequential numbers, the two kinds, the Draft conversion, and no history.
- The upgrade test checks that audit syncs the cycle document to a repo whose copy lacks a moved rule.

Changed:
- The `plan.md` stub preamble only describes the section and links to the cycle document that owns the rules.
- The canon version is v0.99.0.

Removed:
- The stub's removal rule, which repeated the cycle document's removal bullet.
- The stub's claim that an AC-pointer points at an AC not yet through critique.

Decisions:
- Audit never syncs the `plan.md` stub, so rules there reached new adopters only.
- An AC-pointer stays valid after Audit; the conversion and removal rules define its life, so no retention rule was added.

## v0.62.0

Added:
- `govna apply` puts one blank line between adjacent IE items in an existing `plan.md`,
  and it keeps each item's text, order, and the file mode.
- `govna audit` flags a compact `plan.md` IE list as adoption work, even when nothing else needs work.
- The emitted adoption AC lists the file under `### IE items to space`, with one spacing step and one check.
- The JSON report sets `ie_spacing` on a flagged `plan.md`.
- Canon `govna/canon-cycle.md` adds commitment 5: keep rules out of the `plan.md` and `arch.md` stubs.

Changed:
- The IE spacing rule moves from the `plan.md` stub to `## Notes` in the synced cycle document.
- `plan.md` stays an expected local difference; IE spacing is its one audit exception.
- The canon version is v0.98.0.

Decisions:
- Audit never reviews the `plan.md` and `arch.md` stubs, so a rule only in a stub misses repos that already use Govna.
- Both adoption paths share one spacing function, so they cannot disagree.
- A compact list alone makes audit write an AC and makes `--check` exit `3`.
- Spacing reduces two or more blank lines between adjacent IEs to one.

Risks:
- The emitted line-order check reads `git show HEAD:plan.md`, so it needs a committed `plan.md`.
- A line of only spaces between two IEs counts as other text, so spacing leaves that pair alone.

## v0.61.0

Added:
- Every rendered `plan.md` says one blank line separates IE items.
- Every stack's prep sweep drops the blank line after a removed AC-pointer
  when a blank line or nothing precedes it, so one blank line stays.
- Every Audit challenges restated or oversized AC text as a finding.
- The upgrade test builds the latest release tag's `govna` and derives expected updates by comparing renders.

Changed:
- The AC template tells the drafter to size each section to the change and state each requirement once.
- The template drops guidance that `AGENTS.md` already states, such as effective implementation scope.
- A hand-drafted AC drops `## Migration findings` when audit emitted no migration item.
- Canon `### AC-First Workflow` points AC sizing at the template, with no new rule.
- Swift prep sweeps `plan.md` through a named function instead of an inline `grep -v`.
- `cmd/govna` reads the canon version from `internal/canon`, so one constant holds it.
- Tests and goldens read the canon version instead of spelling it out.
- Canon `govna/canon-cycle.md` commitment 4 replaces fixture rotation with the tag-built prior canon.
- The canon version is v0.97.0.

Removed:
- The committed prior-canon audit fixture.
- The build check that compared the two canon version constants.

Decisions:
- One blank line between IEs is a canon default, so the sweep must not leave double blank lines.
- A compact IE list sweeps as before, so existing consumer plans keep working.
- The leaner AC contract replaces wording instead of adding rules, so the contract shrinks by 1564 bytes.
- A trial rewrite of six recent ACs from govna, mud, and gkit cut them by 33.5% with no lost requirement.
- The upgrade test fails, with a fetch-tags hint, in a clone without release tags,
  so the prior-canon check is never skipped.
- A canon version bump now touches `canon.go`, the render golden, and this repo's metadata and baseline.

Risks:
- A whitespace-only line after a swept pointer is not treated as blank and stays.
- Swift and Rust sweeps were checked by sourcing their templates, not by a full prep on those toolchains.
- Whether Audits catch AC bloat depends on agents applying the new Audit wording.

## v0.60.0

Added:
- When `govna audit` writes an adoption AC, it replaces an unedited adoption AC
  that an earlier audit wrote for an older canon version.
- The new AC keeps the old AC's number, and audit deletes the old file after writing and reports the replacement.
- The JSON report's `emitted` object gains a `replaced` array.

Changed:
- Canon `govna/audit.md` `## Emitted AC stub` describes the replacement.
- The canon version is v0.96.0.

Decisions:
- The fix lives in `govna audit` instead of a new agent rule, because the hash guard proves an old AC is unedited.
- An edited old AC, or several old ACs without a current one, stops audit before it writes anything.
- Check mode, clean results, and version-only updates leave an old AC alone.
- `govna rm` removal ACs keep their current handling.

Risks:
- A clean or version-only audit leaves a stale adoption AC in place until someone deletes it.

## v0.59.0

Changed:
- The Markdown identifier scan in every `build.sh`, and audit's copy of it,
  accept bare IE identifiers anywhere in `plan.md`.
- AC and AT identifiers in `plan.md` still fail, and a child repository still gets no allowance.
- Canon `### AC Mechanics` merges the Part and IE reservations into one rule.
- A new canon rule allows bare IE identifiers anywhere in `plan.md`.
- The canon version is v0.95.0.

Decisions:
- IE numbers live in `plan.md`, so references between items and priority lines may name them.
- The earlier scan accepted only each bullet's own label, a narrower reading than the rule's wording.
- The merged wording keeps the shared restriction in one rule and avoids a near-duplicate rule.
- The allowance needs no child qualifier,
  because `### Child Repositories` already denies a child's files every allowance.

## v0.58.0

Added:
- When `govna audit` writes an adoption AC, it lists each bare AC, AT, or IE identifier
  in the Markdown text that the repository keeps.
- Audit checks that text with the same rules as the Markdown identifier scan in `build.sh`.
- The adoption AC lists each file under `### Bare identifiers to fix`,
  with pre-adoption line numbers and one acceptance test per file.
- The JSON report gains `identifier_findings`, with a `conditional` flag for findings that wait on a Director choice.
- Canon `govna/audit.md` gains `## Markdown identifiers`.

Changed:
- The canon version is v0.94.0.

Decisions:
- Findings appear only in an adoption AC that audit writes for another reason,
  so clean and version-only results stay quiet.
- Findings attach to their file and never change its classification.
- Audit skips text that adoption replaces or deletes, and checks the local section of a boundary file.
- A symbolic link keeps what its target keeps.
- Findings that wait on a Director choice count only when that choice keeps the text.
- Requiring the scan in a kept `build.sh` stays a separate scope decision.

Risks:
- A repository that keeps its own `build.sh` runs no scan,
  and its clean and version-only audits stay silent about bare identifiers.
- The scan rules exist in Go and in shell, and a shared agreement test guards them against drift.

## v0.57.0

Added:
- Canon `### Completed Release` treats the successful end of a `## Project Rules` step that completes a release
  as a completed release.

Changed:
- Canon `### Agent Release` treats a successful agent-run release as a completed release
  only when `## Project Rules` name no later step that completes a release.
- The canon version is v0.93.0.

Decisions:
- A repository whose release ends with a later step, such as a production promote,
  names that step in `## Project Rules`.
- The next `plan.md` items then follow that later step instead of the agent-run release.
- A repository without such a step keeps today's behavior.

Risks:
- A project rule must name its step clearly, or the agent-run release still counts as the completed release.

## v0.56.0

Added:
- Every `build.sh` that Govna renders, and Govna's own, scans Markdown for bare AC, AT, and IE identifiers.
- CODE builds run the scan before the first formatting step of every full and scoped build.
- Release prep in every stack runs the scan before any write or dry-run report.
- The scan fails on each identifier that `AGENTS.md` `### AC Mechanics` does not allow,
  and names the file, line, and a placeholder fix.
- In a child repository, which the scan finds by its pointer `AGENTS.md`, no allowance applies.
- `govna/code-stacks.md` gains `## Markdown Identifier Check`, and DOC `govna/release.md` gains the same rules for prep.

Changed:
- Canon's `README.md` and `arch.md` show the named-batch example as `Package AC<N>+AC<M>`,
  because the old example broke the identifier rule.
- The canon version is v0.92.0.

Deferred:
- Class, Part, and Round identifiers stay unscanned until canon defines a written form for them.
- An audit warning for a consumer `arch.md` that keeps the old named-batch example waits in `plan.md`.

Decisions:
- Prep runs the scan, because Package writes the `history.md` section after the final full build.
- DOC runs the scan only in prep, because DOC `build.sh` has no build step.
- The scan skips `testdata/` and `tests/fixtures/`, because test fixtures are not documentation.
- `govna/release.md` keeps its sentence about no content-validation command,
  because `govna audit` matches that sentence for DOC adoptions.
- One helper block, identical in every build script, holds the scan.

Risks:
- A consumer whose Markdown holds bare identifiers fails its build after adoption until someone rewrites them.
- A CODE consumer whose `arch.md` keeps the old named-batch example fails its build after adoption.
- Rust, Swift, and Terraform prep print the scan step twice when prep also runs a build.
- An identifier directly after a non-ASCII letter counts as bare.

## v0.55.0

Added:
- Canon `AGENTS.md` gains `### Chat Format`, so Claude, Codex,
  and every other agent format chat replies by one rule set.
- Each chat sentence starts a new line, and each chat line stays at about 120 characters.
- A longer sentence breaks at a clause boundary, or else at the last space that fits.
- Chat replies number each list that the Director may act on, use plain ASCII, and give one step per reply on request.
- A summary of literal command or file output follows that output and never replaces it.
- Two AC-First Workflow rules keep related straightforward changes in one AC.
- `## Release History Format` keeps each `history.md` line at about 120 characters,
  with the chat break rules and two-space continuation lines.
- A `history.md` line keeps each path, URL, identifier, command, and quoted output whole,
  and passes the limit only when one cannot fit.

Changed:
- `### STE Replies` again limits a sentence that tells the reader to act to 20 words,
  and any other sentence to 25 words.

Decisions:
- The chat rules live in canon instead of one agent's personal rules file, because other agents never read that file.
- Lines break at sentence and clause boundaries before any other space, so each source line reads naturally.
- The 120-character limit applies to lines; the restored STE word limits govern sentence length.
- An AC split needs independent objectives, risks, release timing, or more work than one agent can do inline.
- The history line rules stay inside the history format, like its 25-word bullet limit.
- Existing `history.md` sections keep their lines, because the format applies only to sections that Package writes.
- The DOC flavor gets no history line rules, because it has no history format.

Risks:
- An agent cannot see the terminal width,
  so a terminal narrower than 120 columns still wraps some lines inside a phrase.
- Agents estimate character counts, so line lengths vary around 120.

## v0.54.2

Changed:
- The Go build reads the module path with `GOWORK=off`, so a full build passes while `go.work` names a declared child.
- The Go child recipe sets the `go.work` `go` line to the `go.mod` `go` line with `go work edit -go=<version>`.

Decisions:
- The toolchain stays pinned from `go.mod`, so the parent validates with the same toolchain it releases with.
- `GOWORK=off go list -m` replaces the old read because it keeps a major-version suffix that the coverage step needs.

Risks:
- The `go.work` version step is manual; an agent that skips it gets the toolchain error, which names the cause.

## v0.54.0

Added:
- `govna audit` detects a version-only update: nothing to update except the two version stamps, which both record the same older version.
- A version-only update prints that only the canon version changed, writes no AC and no file, and exits `0` in both modes.
- The JSON audit report gains a `version_only` field.
- Session Entry runs `govna audit --check` once when the installed canon is newer and recommends an audit only on exit `3`.

Decisions:
- A version-only update stays quiet, so a release that changes nothing in a repository leaves nothing to commit or release.
- The version stamps keep the last canon version that changed the repository, until a real update moves them.
- Each session in a repository with lagging stamps therefore runs one quick read-only check, which stays silent.
- The recorded baseline serves as the per-profile fingerprint, so no new file is needed.
- Preserved files still count as version-only, while child drift, a retired link, or a forced update rules it out.
- Stamps that record different versions still get an AC, which repairs them.

## v0.53.0

Added:
- `govna apply --child` prints a note that the parent's full build fails until the child's own `./build.sh` passes.
- The apply-child review AC states that build fact and adds a `### Follow-up` list.
- The follow-up list says to run the child's build first and to plan follow-up child work as a second AC in the same batch.
- CODE `AGENTS.md` records a child's own rules in the parent's `## Project Rules` under a `###` heading named for the child.

Changed:
- When `apply --child` replaces a child `AGENTS.md` that held its own rules, the warning names the `### <name>` heading.
- In that case the review AC adds a rules-move instruction and a manual check that each rule moved or was dropped on purpose.

Decisions:
- `apply --child` does not run the child's build, because that is slow and has side effects.
- A child's rules live under a `###` heading named for the child, so they stay findable and a later drop knows what to review.
- The rules move stays manual; Govna does not move the replaced rules itself.

## v0.52.0

Added:
- In a CODE parent, `rel` releases each changed child first, moves the parent's pin, rebuilds, and then releases the parent.
- Plain Package runs in two stages when a child changed: child preps and release commands first, then the parent.
- Each stack's prep and release refuse a local override that points at a declared child.
- The parent's Implement and Ratify validation builds against each changed child through the stack's local override.
- The Go build skips `go mod tidy` only while `go.work` names a declared child.
- The Go build releases a library with no `cmd/<target>/main.go` from its tag alone.
- A missing child stops the parent build with a clone, scoped-build, and `govna rm --child` hint.

Changed:
- CODE `### Agent Release` allows each child release under `### Child Repositories` as its only other git write.
- Prep and release stop on a malformed `govna/children.txt`, because they now read it for the override check.

Decisions:
- The child release rules sit in CODE `### Child Repositories`, so DOC `AGENTS.md` stays unchanged.
- The Operator moves each pin with the stack's own command, because shell edits of each stack's manifest are fragile.
- Plain Package pauses after the child preps, `rel` runs both stages, and the report lists child releases first.
- A failure after a published child tag is fixed forward with a child patch release, and published tags never change.
- Parent validation needs a local override, because without it the parent tests the old pinned child until the tag is public.
- Stage 2's full build runs only after every override is removed and every pin is moved, so it builds exactly what ships.
- Tidy is skipped only for a workspace that names a declared child, so a stray `go.work` cannot turn tidy off.
- A Go parent's Package report lists every `go.mod` change beyond the pin, because Ratify never saw those changes.
- A missing child keeps failing the build, with a hint, and the docs say every clone needs its children.
- Go workspace detection follows the `go env GOWORK` lookup in shell, so prep runs no `go` command.

Risks:
- Swift edit-mode detection reads SwiftPM's internal `.build/workspace-state.json`.
- A Rust `[patch]` in the user-level `~/.cargo/config.toml` is not detected.
- No real toolchain has run the override flows end to end yet; mud's next engine change checks them.
- mud's real build ran its child build first, which closes the v0.50.0 risk about real child builds.

## v0.51.0

Added:
- CODE and DOC `govna/roles.md` tell the Operator to run a check itself when current authorization allows it, instead of listing it under `Not checked`.
- `Not checked` lists only checks that need a Director action or a new Director authorization, and names that action or authorization.

Changed:
- The Package `Not checked:` line states the remaining check that needs the Director, instead of the remaining manual check.

Decisions:
- The examples are a read-only command, a file inspection, or a render check, each only within current authorization.
- Scratch reviews are not an example, because they create files, and creating files needs authorization.
- `AGENTS.md` gets no new rule, because the self-review detail belongs in `govna/roles.md`.

Risks:
- The Operator judges what current authorization allows, so an agent can still skip a check that it should run.

## v0.50.0

Added:
- `govna apply --child <path>` adds a same-stack child repository beside a CODE parent and lists it in `govna/children.txt`.
- A child gets a pointer `AGENTS.md`, the stack build tooling, `.gitignore`, and `CHANGELOG.md`, and no `govna/` directory.
- `govna audit` checks each declared child's files and names them by parent-relative path, such as `../engine/build.sh`.
- Audit always updates a child pointer or build tooling file, and gives a child `.gitignore` the ordinary choices.
- Audit checks only the shape of a child `CHANGELOG.md`, and the new `manual-fix` label marks a broken shape.
- `govna/preserve.txt` can keep a declared child's `.gitignore`.
- `govna rm` rewrites each child `AGENTS.md` to an orphan note, and `govna rm --child` drops one child.
- `govna render --child` writes the child files, and `govna render --orphan` writes the orphan note.
- Every CODE stack's full build runs each declared child's `build.sh` first.
- CODE `AGENTS.md`, `development-cycle.md`, `code-stacks.md`, and `audit.md` add child repository rules.

Changed:
- `govna apply` replaces an unedited child pointer or orphan note with the full Govna files.
- Audit ACs with child files confirm parent files against the CODE render and child files against the child render.

Deferred:
- Child release from the parent's release, the parent pin update, and override detection, to a later AC.
- Distribution children, such as a Homebrew tap, a GitHub Action, or a docs site.

Decisions:
- A child is a separate same-stack repository that the parent imports at a pinned version.
- Each child keeps its own stack build script, so the design works for every CODE stack.
- The pointer never names the parent, so a public child does not expose a private parent.
- A dropped child gets an orphan note that tells a later agent to run `govna apply` there.
- A preserve entry outside the parent can name only a child `.gitignore`, because the pointer and tooling must match canon.
- The parent skips child builds for a scoped build, and fails when a child's tooling differs from its own.
- DOC repositories have no children, and DOC `audit.md` omits the child text.
- The Director releases a child by hand until the child release AC ships.

Risks:
- No release check has run a real child build with a real toolchain yet.
- The parent full build runs each child's `build.sh` with all of its side effects.

## v0.49.0

Added:
- CODE agents search `history.md` before Draft, Audit, or Refine, and read only the matching sections.
- CODE Session Entry treats each recorded `history.md` decision as settled until the Director reopens it.
- The `history.md` header tells readers to search it to learn why a release changed the product.

Decisions:
- Agents search `history.md` instead of reading it in full, because mud's file already holds about 19,000 tokens.
- The settled-decision rule sits in Session Entry, so it also covers direct-handled changes and chat advice.
- History bullets keep the 25-word limit, the Simplified Technical English limit for descriptive text.
- The CODE `README.md` starter gets no `history.md` link, because consumers preserve their own `README.md`.

Risks:
- A search can miss a decision that `history.md` records under other terms.

## v0.48.0

Added:
- CODE Package writes one `history.md` section per release before prep runs.
- Each section records what the release added, changed, removed, and deferred, with each Director decision and residual risk.
- CODE `govna/build-release.md` defines the section format: labels in fixed order, one fact per bullet, at most 25 words.
- The CODE `arch.md` starter lists `history.md` under Core Files.

Decisions:
- DOC repositories get no history rules, because their documents already state their content.
- The agent creates `history.md` at the first Package, so `apply`, `audit`, and `rm` need no change.
- `govna rm` keeps `history.md` as a repository-owned file.
- Existing consumers start at their next release and back-fill no earlier release.
- govna counts canon changes as product facts, because canon is its product.

Risks:
- mud keeps its local copies of the history rules until it retires them after it adopts canon v0.84.0.
