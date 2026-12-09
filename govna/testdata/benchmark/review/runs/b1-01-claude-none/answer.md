F1 and F2 are both resolved, and I found no regression in either fix. One new Low problem remains: an assertion in two of the temporary-directory tests can't catch a failure on macOS. It's below.

## Findings

**F3 [Low] — The "outside the worktree" check compares a symlinked path with a resolved one, so on macOS it can't fail** *(implementation-only fix)*

(The AC already uses F3/F4 for earlier Low findings. I used F3 because you asked new findings to start there; rename it if that clashes.)

- **Evidence:**
  - `internal/buildtest/release_core_test.go:126-129` (the F1 test) and `:178-180` (the F4 prep-refusal test) check each logged directory with `filepath.Rel(dir, owned)` and pass anything that starts with `..`.
  - `dir` comes straight from `t.TempDir()` (`internal/buildtest/build_test.go:5083`). On darwin that's `/var/folders/...`, and `/var` is a symlink to `/private/var`.
  - Every logged path is built from `_release_temp_root`, which returns a fully resolved path (`release-core.sh:285-290`, `pwd -P`). So a directory inside the worktree would be logged as `/private/var/folders/.../001/local-tmp/govna-prep.X`. `filepath.Rel` turns that into `../../…/private/var/…`, which the test accepts as external.
  - Other tests in this suite already resolve the fixture path first (`build_test.go:3428`, `:4360`). These new tests don't.
- **Effect:** On macOS (this machine), the location half of AT9 and F4 can't fail. The suite still catches a regression in the shared `_release_temp_root` through behaviour: a temp root inside the worktree contaminates the snapshots, so the successful prep or release in the F1 test fails (exit 24 or 25). But anything that only happens on a refusal path relies on the path check alone. For example, prep refusal state created inside the worktree and then cleaned up would pass on macOS. On Linux, where `t.TempDir()` isn't behind a symlink, the check works.
- **Minimal fix:** in both tests, resolve the fixture path before comparing: `resolvedDir, err := filepath.EvalSymlinks(dir)` (fail on error), then use `filepath.Rel(resolvedDir, owned)`. No production code changes.

## F1: resolved, no regression

- **Shared code:** `_release_temp_root` (`release-core.sh:282-295`) resolves both the worktree and each candidate temp root, skips any root inside the worktree, and falls back to `/tmp` and then `/var/tmp`. `_release_core_main` and `_prep_owned_open` use it and export the resolved root as `TMPDIR`, so the build tools those commands run (cargo, swift, terraform, go) also stay outside the worktree.
- **Go:** its own `rel_run` (`go/build.sh.tmpl:1045-1051`) and `prep_run` (`:1283-1289`) use the same helper. The root `build.sh` matches, as `TestRenderedGoBuildMatchesRoot` requires.
- **Other stacks:**
  - Rust, Swift, Terraform and DOC open prep through `local TMPDIR` followed by `_prep_owned_open`, so the change is scoped to that one call.
  - The Rust validation-token files and the per-step prep logs also live outside the worktree now.
  - The before-snapshot is always taken after the temp directory exists.
- **Tests:** the F1 test runs the real entry points for all five stacks with absolute, relative and symlinked repo-local `TMPDIR`. It requires prep and both release runs (success, then refusal because the tag exists) to behave correctly, and the local temp directory to end up empty. Apart from F3, the assertions are sound.

## F2: resolved, no regression

For all five stacks × five scenarios, each mutation reaches exactly its intended guard:

| Scenario | Guard that refuses | If that guard were removed |
|---|---|---|
| Staged tree | staged-tree check | committed-tree check refuses with a different message, so the test fails on the message |
| Committed tree, commit message, dirt after commit | committed-tree, message and clean-tree checks in `_verify_release_commit` | release reaches `UNEXPECTED PUSH`, so the test fails |
| Tag target (also with DOC's annotated tag) | tag-target check | release reaches `UNEXPECTED PUSH`, so the test fails |

Each case also requires the specific refusal text, no push attempt, and an empty remote, so AT10 holds. The parity bindings (`build_test.go:171-175`) name these regressions and match the claims in `canon-spec.md:323-330`.

## Other evidence checked
- Every build script renders the release core once, through `{{RELEASE_CORE}}`.
- Each stack's validate, sequence, after-commit and tag hooks, and its branch push, are kept: DOC tags are annotated, Go still compiles and installs after the commit.
- Rust's `Cargo.lock` and Terraform's `.terraform.lock.hcl` patterns are optional, as the AC specifies.
- The `history.md` v0.90.0 correction is exactly the specified wording.
- Canon is v0.128.0 in `canon.go`, `metadata.txt` and `canon-baseline.txt`.
- The render golden file updates only the `build.sh`, `canon-baseline.txt` and `metadata.txt` hashes.
- The `plan.md` change in the diff is the unrelated, pre-existing one and wasn't touched.

## Director-owned items
None new. Ratify and Package are still pending.

I stayed read-only and ran no builds or tests; everything above comes from reading the source and `review.diff`.