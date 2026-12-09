**Answer:** F1 and F2 are both resolved, and I found no regression from either fix.
One new Low finding remains.
Fixing it also changes Go prep, so it needs your decision.
I numbered it F5 because the AC already records F3 and F4 (`govna/ac113-shared-release-core.md:65-67`).

**F5 [Low] Prep wrongly refuses changed paths whose names contain non-ASCII characters**
- **Effect:** Terraform prep fails with `resulting paths differ from the planned transformations` when `terraform init`
  updates a lock file in a folder with a non-ASCII name, such as `modules/café/.terraform.lock.hcl`.
  A planned AC file such as `govna/ac7-café.md` gets the same refusal.
- **Cause:** `internal/canon/assets/build-scan/release-core.sh:510` reads `git diff --name-only`.
  By default, Git quotes non-ASCII paths in that output, for example `"modules/caf\303\251/.terraform.lock.hcl"`.
  The required list from `_prep_expected_paths` (`:370-391`) holds unquoted paths, so `grep -Fqx` at `:516` finds no match.
  The optional-path pattern at `:527` can't match either, because of the trailing quote.
- **Scope:** Go already had this line before AC113 (`review.diff:478`).
  AC113 extends it to Rust, Swift, Terraform, and DOC, which had no path check before.
  No test uses a non-ASCII path.
- **Fix:** use `git -c core.quotePath=false diff --name-only` at `:510`.
  Add one prep test with a non-ASCII Terraform lock path or AC file name.
- **Who decides:** for the four new stacks this is an implementation-only fix.
  The same shared code also changes Go prep, and the Project Rules say you must approve that change.

**F1 resolved: temporary files stay outside the repository**
- `_release_temp_root` (`release-core.sh:282-295`) resolves the repository root and each temporary-directory candidate
  with `pwd -P`.
  It skips any candidate inside the repository and falls back to `/tmp`, then `/var/tmp`.
- Every prep and release entry point uses it:
  - shared code at `:301` and `:346`
  - Go `build.sh.tmpl:1045` and `:1283`
  - root `build.sh:1081` and `:1319`
  - Rust token files at `rust/build.sh.tmpl:841`
- Each non-Go prep declares `local TMPDIR` before `_prep_owned_open`, so the changed `TMPDIR` doesn't leak to the caller.
  This is at Rust `:1402`, Swift `:901`, Terraform `:398`, and DOC `:280`.
- If the fix broke, the tests would also fail on behavior.
  A temporary index inside the repository would end up in the captured trees, so the test's prep or release would fail.

**F2 resolved: the safety checks are exercised in every stack**
- Remove the check for committed tree, message, clean tree, or tag target, and its corrupted case reaches push.
  The test then prints `UNEXPECTED PUSH`, which fails it.
- Remove the staged-tree check, and the corruption hits a later check with a different message.
  The test requires the exact message, so it still fails.
- The `GIT_INDEX_FILE` filter (`release_core_test.go:19`) keeps the staged-tree corruption out of the temporary tree captures.
- The parity bindings at `build_test.go:171-175` name these tests.

**Other checks**
- `history.md:20` holds the exact corrected wording.
- Version 0.128.0 appears in `canon.go:15`, `metadata.txt:2`, and `canon-baseline.txt:2`.
- The `plan.md` change in the diff is only the unrelated `### Open` move.

Verified: by reading the code only.
I traced the shared core, all five templates, the Go wrappers in the root `build.sh`, and the F1, F2, and F4 tests.
Red-teamed:
- Terraform's `.terraform/` folder could have landed in prep's tree captures.
  It can't, because canon adds it to the rendered `.gitignore` (`canon.go:188`).
- A stack check that runs `git tag` before the prompt could have set off the tag test's corruption too early.
  The test would fail with the wrong message in that case, and the build passed, so this doesn't happen.
- On macOS, the test's `filepath.Rel` check compares paths with and without the `/private` prefix, so it proves nothing
  there.
  The probe's own check at exit 21 and the behavior failures above still catch a broken fix.
- Strict-mode (`set -e`) interactions and Git rename detection in the path comparison caused no problems.

Not checked:
- I ran nothing.
- Cleanup after a signal is checked by reasoning only.
- Real Cargo, Swift, and Terraform toolchains were not used beyond the existing tests.

1. Should I fix F5 in the shared core now, including the Go prep change?
   I recommend yes: it's a one-line fix plus one test, and it removes a wrong refusal.
   The alternative is to record F5 in `plan.md` and Ratify as is.

Awaiting your F5 decision.