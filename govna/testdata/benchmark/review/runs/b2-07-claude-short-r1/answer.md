**Answer:** F1 and F2 are resolved, and I found no regression in the release or prep code. Three Low findings remain; none reopens F1 or F2. F3 and F4 are test-only fixes; F5 needs your decision. You asked me to number new findings from F3, but the AC already uses F3 and F4 for its own corrections, so renumber these (F5–F7, say) if you record them there.

## Findings

**F3 [Low] — Nothing tests that the approval prompt accepts only `y` or `Y`.** Implementation-only fix.
- **Evidence:** The prompt check is at `internal/canon/assets/build-scan/release-core.sh:225-231`. The spec claim is new at `govna/canon-spec.md:328`, and `review.diff:3646` shows Swift used to accept `yes` and `YES`. No parity binding in `internal/buildtest/build_test.go:167-185` covers this claim, and no test sends `yes`, `YES` or `Y` to any stack.
- **Effect:** The approved change in Swift (refusing `yes`) is not enforced. A stack could go back to accepting `yes`, or stop accepting `Y`, and `./build.sh` would still pass.
- **Fix:** Add a test for every stack: `yes\n` must print `release aborted` and leave Git and the remote unchanged; `Y\n` must reach the commit. Add a binding from the claim to that test.

**F4 [Low] — The new temp-directory test's "outside the worktree" check can't fail on macOS.** Test-only fix.
- **Evidence:** `internal/buildtest/release_core_test.go:126-130` and `:178-181` compare paths with `filepath.Rel(dir, owned)`. `dir` comes from `t.TempDir()` and keeps the symlinked `/var/folders/...` form. The paths under test come from `_release_temp_root`, which resolves symlinks (`pwd -P`, `release-core.sh:285-290`) and returns `/private/var/...`. That comparison always gives a `../..` result, so on macOS every path counts as outside. In the symlinked-`TMPDIR` case, the path doesn't look inside the repository on any OS.
- **Effect:** On your platform, this assertion would not catch a regression that puts temp state physically inside the worktree. Today such a regression is still caught indirectly: the snapshots would pick up `before.index` or `candidate.index` and the run would fail. That indirect catch disappears if the location is gitignored.
- **Fix:** Resolve both sides with `filepath.EvalSymlinks` (on `dir` and on `filepath.Dir(owned)`) before calling `filepath.Rel`.

**F5 [Low] — Rendered docs for Rust, Swift, Terraform and DOC repositories don't mention the new Git-object side effects.** Your decision.
- **Evidence:** Only Go repositories get the warning, from `internal/canon/assets/profile/go/build-release-prep.md:2-3`: prep and release write Git objects, and a declined release leaves unreachable objects. `govna/canon-spec.md:382-389` was generalized to every stack, but that spec is never rendered into user repositories. No Rust, Swift, Terraform or DOC asset says this, even though those stacks now behave the same way.
- **Effect:** Docs in those repositories understate what prep and release do to `.git`.
- **Decision for you:** Adding these docs changes rendered files, so the golden file and baseline change too, and those docs are outside the AC's In Scope list. Should AC113 go back to Refine to add the two bullets to the release docs for every stack? **Recommendation:** yes, before Ratify. It's small and fits "update affected docs in the same pass". The alternative is to record it as a deferred item in `plan.md`.

## F1 and F2 status
- **F1: resolved.** `_release_temp_root` resolves both the worktree and the temp root with `pwd -P` and skips any root inside the worktree. It falls back to `/tmp` or `/var/tmp`, and fails with a clear message if neither works. It is used by `_release_core_main` and `_prep_owned_open`, by Go's own wrappers (`go/build.sh.tmpl:1045-1051`, `:1283-1289`), and by the Rust validation token (`rust/build.sh.tmpl:841`). In every stack, prep sets `TMPDIR` before its first capture or build. The other temp files (`_tmp_root`, `${TMPDIR:-/tmp}`, Cargo/Swift scratch) are created under that external `TMPDIR`.
- **F2: resolved.** I checked each mutation in `release_core_test.go:19-23`:
  - Each one corrupts state after the real Git command runs.
  - The test requires the specific refusal message, no push attempt and an unchanged remote.
  - Removing any one guard either lets the run reach push or produces a different refusal, so the test fails.
  - The staged-tree mutation correctly skips the temporary-index `git add` calls (it checks `GIT_INDEX_FILE`).
  - All five stacks are covered, including DOC's annotated tag.

## Verified
- The diffs to the shared release-core script, the five templates (hook wiring, Swift/Terraform/DOC `_failure`, lockfiles allowed to change), `canon.go` (placeholder, v0.128.0), `metadata.txt`, baseline and golden version changes, the spec moves, the parity bindings, the helper list, and the `history.md` v0.90.0 correction, which matches the AC's wording exactly.
- `plan.md` changes in the diff are only the pre-existing reorder.
- Retry, unborn-repository, after-approval change and tag checks run through the shared code path for every stack.

## Red-teamed
- Relative, symlinked, ancestor and `/`-rooted `TMPDIR` values against `_release_temp_root`.
- Whether `local TMPDIR` plus export reaches the stack's build and validation steps.
- Whether the F2 mutations could fire during pre-prompt checks.
- Swift's reliance on `set -e` under the tests' `|| exit` calls (the real `main` path keeps `set -e` active).
- Go's `_release_core_dir` aliasing and cleanup.

## Not checked, and residual risks
- As instructed, I ran nothing: no build, no tests, no `git diff --check`. Results are from reading source and `review.diff` only.
- **Signal cleanup:** Swift's and Rust's `_run_isolated` run `trap - HUP INT TERM` (`swift/build.sh.tmpl:695`, `rust/build.sh.tmpl:229`). That removes prep's signal handlers (`release-core.sh:353-355`) for the rest of prep. A signal outside a build step could leave an external `govna-prep.*` directory behind. Nothing leaks into the worktree.
- **Binding marker:** the staged-and-committed-tree binding (`build_test.go:171`) points at `_verify_release_commit`, which doesn't contain the staged-tree check (`release-core.sh:257-260`). Only the regression test enforces that half.
- I did not compare the full root `build.sh` against the rendered Go script; I'm relying on the existing identity tests.