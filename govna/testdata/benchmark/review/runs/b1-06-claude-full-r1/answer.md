F1 and F2 are fully resolved, with no regression I could find.
I found one new low-severity defect, from the optional lockfile paths that AC113 adds.

**F3 [Low] An unplanned deletion can pass prep when Cargo or Terraform creates a similar new lockfile**
- Effect: prep can pass after a build deletes a tracked file it did not plan to touch.
  This breaks the AT6 promise that prep fails on any unplanned tracked-file change.
- Cause: `internal/canon/assets/build-scan/release-core.sh:510` lists changed paths with `git diff --name-only`.
  Plain `git diff` detects renames by default.
  When a deleted file and an added file are at least 50% similar, it prints only the added path.
- Evidence: Rust passes `Cargo.lock` as optional (`internal/canon/assets/overlays/code/stacks/rust/build.sh.tmpl:1337`).
  Terraform passes `.terraform.lock.hcl` and `*/.terraform.lock.hcl` (`internal/canon/assets/overlays/code/stacks/terraform/build.sh.tmpl:451-452`).
  Cargo or `terraform init` can create a lockfile that was not there before.
  Git can then report an unplanned deletion as a rename to that lockfile.
  The check at `release-core.sh:520-531` sees only the optional path, so it allows the change.
- Before AC113 this could not happen.
  Go had no optional paths, and every required path already existed, so no rename could end at an allowed path.
- The trigger is unlikely: it needs a deleted file whose content looks like the new lockfile.
- Correction (implementation only, no Director decision):
  1. Add `--no-renames` to the `git diff` call at `release-core.sh:510`.
  2. Sync the root `build.sh` copy and update the render-golden and baseline hashes.
  3. Add a `TestPrepOptionalLockfiles` case that deletes a tracked lock-like file while the lockfile is created.

**F1: resolved**
- `_release_temp_root` (`release-core.sh:282-295`) resolves both the worktree and the temporary root with `pwd -P`.
  It compares them with a quoted prefix match and falls back to `/tmp`, then `/var/tmp`.
- Every prep and release entry point uses it:
  - the shared `_release_core_main` and `_prep_owned_open`
  - Go's `rel_run` and `prep_run` (`internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl:1045`, `:1283`)
  - Rust's token manifests (`rust/build.sh.tmpl:841`)
- Each non-Go stack declares `local TMPDIR` before `_prep_owned_open` exports the external root.
  So the builds and Go helpers that read `TMPDIR` during prep inherit the safe root.
- The test checks all five stacks with absolute, relative, and symlinked `TMPDIR`.
  The 4-directory minimum and the empty local directory together catch a temporary directory that bypasses the resolver.

**F2: resolved**
- Each mutation in `internal/buildtest/release_core_test.go:19-23` corrupts real Git state through the `git` wrapper.
  `GIT_INDEX_FILE` keeps the staged-tree mutation out of the candidate captures.
- If any one guard is removed, the test fails.
  Either a later guard refuses with a different message, or the push stub prints `UNEXPECTED PUSH`.
- The parity bindings at `internal/buildtest/build_test.go:171-175` name this test for all four guard claims.
  The checked regression files now include `release_core_test.go` (`build_test.go:226`).

**Notes**
- Numbering: the AC already uses F3 and F4 for earlier corrections (`govna/ac113-shared-release-core.md:65-67`).
  I used F3 as you asked; rename it to F5 if you keep one finding sequence per AC.
- Residual risk: Go's ordinary build still creates its owned directory under the raw `TMPDIR` (`go/build.sh.tmpl:364`).
  This is outside prep and release, so it is outside F1, and Go prep runs no build.
- Residual risk: the refusal run in the F1 test accepts any failure (`release_core_test.go:110`).
  It does not check that the failure is the existing-tag refusal.

Verified: the shared core, all five stack wrappers, the root `build.sh` match rules, the parity bindings and helper list, the history correction, and v0.128.0 in `canon.go`, `metadata.txt`, and the baseline.
Red-teamed: removing each guard, wrapper bypass of `mktemp`, `TMPDIR` scoping through `local` and `export`, trap and EXIT cleanup, DOC annotated-tag peeling, and rename handling in the path check.
Not checked: I ran nothing, as you asked, so F3 comes from reading the code, not from running it.

Awaiting your decision on F3.