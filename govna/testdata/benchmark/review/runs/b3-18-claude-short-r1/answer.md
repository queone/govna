## AC113 review: F1 and F2 corrections

**Answer:** F1 and F2 are both fixed, and I found no regression from either fix. I found no Medium or higher issues. There are four Low findings and one Nit; all but F6 are implementation-only test or code fixes.

**F1 is fixed.** `_release_temp_root` (`release-core.sh:282-295`) resolves the worktree and each candidate temporary root to real paths, then skips any root inside the worktree. That covers absolute, relative and symlinked `TMPDIR`. A temporary root that contains the worktree (for example a repo under `/tmp` with `TMPDIR=/tmp`) is correctly allowed, because new directories are created beside the worktree, not in it.

Every prep and release entry point uses it: the shared wrappers, Go's `rel_run` and `prep_run`, and Rust's validation-token files. `TMPDIR` is set locally and exported in every caller, so it doesn't leak out of the function. `TestPrepAndReleaseKeepTemporaryStateOutsideWorktree` checks paths from the actual `mktemp` calls, not just variables. It also checks the local temporary root stays empty, and it covers success and a release refusal.

**F2 is fixed.** Each of the five corruptions in `release_core_test.go:19-23` fires only after the real Git step. Each one gets past every check except the one under test, so removing that check would make the test fail. Every case also requires no push attempt and no remote change. The DOC annotated-tag path is covered.

## Findings

**F3 [Low] — Retry refusals are untested in every stack.**
- **Evidence:** `release-core.sh:176-180` refuses a clean tree whose `HEAD` message differs. `release-core.sh:234-246` refuses a tree, `HEAD` or message change after approval on the retry path.
- No `*_test.go` contains any of these refusal messages. The binding at `build_test.go:180` claims "Reuse … **only when** …", but `TestReleaseCoreCandidateAndRetry` tests only the successful reuse.
- **Effect:** these are the checks that stop a clean, unrelated `HEAD` from being tagged and pushed, and they now apply to four more stacks. A regression in them would pass `./build.sh`. This is the same kind of gap F2 closed, but for the retry checks, which no acceptance test names.
- **Fix (tests only):** add a case per stack for:
  - a clean tree whose `HEAD` message differs from the release message;
  - a dirty tree, a new commit, or an amended message injected through the `read()` hook after approval.
  
  Each case should require its refusal message, no tag, and no push.

**F4 [Low] — Prep wrongly refuses non-ASCII paths.**
- **Evidence:** `release-core.sh:510` runs `git diff --name-only` with Git's default path quoting. Non-ASCII, `"` or `\` paths come back as quoted, escaped names. The planned paths built at `release-core.sh:370-391` are raw. `_prep_find_ac_files` (`ac-cleanup.sh:21`) accepts any AC file name slug.
- **Effect:** prep for an AC file like `govna/ac12-café.md` fails with `resulting paths differ from the planned transformations` after it has already written its changes. The same happens to a Terraform `.terraform.lock.hcl` in a non-ASCII module folder, which can't match `*/.terraform.lock.hcl`. Before AC113 only Go had this; Rust, Swift, Terraform and DOC newly have it.
- **Fix (code only):** use `git -c core.quotePath=false diff --name-only`. Add a test with a non-ASCII AC file name.

**F5 [Low] — Two newly stated spec claims have no working test.**
- **Evidence (Rust):** `build_test.go:168` ties "Accept a repository with no commits during release prep" to `TestPrepWithoutCommits` for every profile. That test skips Rust (`build_test.go:4024-4025`), yet the spec now says "Every stack accepts a repository with no commits."
- **Evidence (Swift):** "Accept only `y` or `Y` at the release approval prompt" has no binding and no test. Swift used to accept `yes`/`YES` (`review.diff:3646`).
- **Effect:** Rust prep with no commits, and Swift refusing `yes`, could regress without any test failing.
- **Fix (tests only):**
  - Add a Rust no-commit prep test with the same stubs `TestPrepOptionalLockfiles` uses (`_require_cargo`, `_build_all_phases`, `_prep_phase`).
  - Add a per-stack test that `yes\n` produces `release aborted` with Git state unchanged, plus its binding.

**F6 [Low] — The tag is compared with the current `HEAD`, not the verified commit.**
- **Evidence:** `release-core.sh:271` compares the tag with whatever `HEAD` is at that moment. Between the verification at `release-core.sh:263` and the tag, Go's compile and install step runs and can take a while.
- **Effect:** if anything moves `HEAD` in that window (a hook, an IDE, a concurrent commit), the check still passes, and the tag and branch push send a commit that was never verified.
- **Context:** this is Go's existing behaviour, not a regression. AC113 line 15 says "the tag to point at `HEAD`", while the spec bullet says "identify the verified commit".
- **Fix:** record the verified commit right after the verification (or retry checks), then require both `HEAD` and the tag to match it before pushing.
- **Director decision:** should the implementation be tightened to the spec's wording, or should the spec say `HEAD`?

**F7 [Nit] — An orphaned comment and extra blank lines.**
- In the Swift template, lines 963-965 (the comment for `_release_validate_prepared`) now sit above the new `_failure` at line 966.
- The Rust, Terraform and DOC hook blocks have doubled blank lines.
- **Fix:** move the Swift comment back above its function and drop the extra blank lines.

**Numbering clash:** AC113 lines 65-67 already record F3 and F4 as Director-approved corrections. I numbered these from F3 as you asked; you may want to renumber them (e.g. F5 onward) when recording. Your request also mentions two corrections while the AC lists F1–F4 as approved; I took the AC as the record.

The rest of the requested scope checks out:
- The `history.md` v0.90.0 correction is exact.
- Canon v0.128.0 is consistent across `canon.go`, `metadata.txt`, the baseline and the golden file.
- The root `build.sh` hash equals the Go render's.
- The `{{RELEASE_CORE}}` wiring and `_failure` definitions are correct in every stack.

## Verified
By reading only, not by running anything: everything above, plus:
- Each stack's hooks call `_release_core_run` correctly.
- Every changed spec claim is bound.

## Red-teamed
- **Temporary roots:** ancestor or descendant of the worktree, relative, symlinked, the `/tmp` and `/var/tmp` fallback, and `TMPDIR` scope after return.
- **Error handling:** the `|| rc=$?` call disables `set -e` inside the core, and every core call checks its result anyway.
- **Signals:** Rust and Swift `_run_isolated` clear the HUP/INT/TERM traps, but the EXIT cleanup stays in place.
- **Mutation tests:** the F2 mutations each pick out one check, and the wrapper can tell the temporary index apart from the real `git add`.
- **Other paths checked:** optional lockfile matching, the planned-paths logic when a version is already current, and dry runs that skip snapshots in all five stacks.

## Not checked
- Nothing was run.
- Signal cleanup during the short gap after Rust/Swift `_run_isolated` clears its traps, before `_prep_owned_close`, depends on Bash running the EXIT trap on a fatal signal. This is a residual risk, not tested.
- Path comparison on case-insensitive file systems.
- Rendered hashes were not recomputed.
- I only searched the root `build.sh` diff rather than reading it line by line.
- Real Swift and Terraform toolchains were not checked against the new prep snapshots.