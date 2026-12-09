## Findings

1. **F3 [Medium] — Release can push after a failed cleanliness check.** `release-core.sh:143` and `:235` test only the output of `git status`. If Git fails without stdout, for example because the index became unreadable after commit or after retry approval, the empty output passes as clean. Check the command’s exit status before testing its output, and add a refusal-before-push case for both paths. `internal/canon/assets/build-scan/release-core.sh:143`, `:235`

2. **F4 [Medium] — The tag guard can accept an unverified commit.** The core verifies the release commit, runs the stack’s post-commit step, then compares the tag to the current `HEAD`. If `HEAD` moves before tagging, both resolve to the replacement commit and the push proceeds. This is especially relevant during Go’s compile and install step. Carry the verified commit ID through the post-commit step, tag that ID explicitly, and require both `HEAD` and the peeled tag to match it before pushing. Add a regression that moves `HEAD` after verification. `internal/canon/assets/build-scan/release-core.sh:261`, `:267`, `:271`

3. **F5 [Medium] — Prep can miss an unplanned deletion when Git detects a rename.** The path comparison uses `git diff --name-only` with rename detection enabled. If a Terraform pre-check moves a tracked file unchanged to a new `.terraform.lock.hcl`, Git can report only the destination. The optional lockfile rule then accepts it, and prep can print a release command despite the unplanned deletion. Add `--no-renames` and a regression that moves a tracked file to an allowed lockfile path. `internal/canon/assets/build-scan/release-core.sh:510`, `:520`; `internal/canon/assets/overlays/code/stacks/terraform/build.sh.tmpl:451`

4. **F1 [Low] — The three covered `TMPDIR` forms are corrected, but containment still depends on lossy path capture.** Bash command substitution strips trailing newlines from the resolved worktree path. A checkout whose name ends in a newline can therefore be mistaken for an existing sibling without that newline, allowing invocation scratch under the real checkout. Preserve path bytes during resolution and add a fixture with that checkout name and a repository-local `TMPDIR`. `internal/canon/assets/build-scan/release-core.sh:284`, `:289`; `internal/buildtest/release_core_test.go:62`

5. **F6 [Low] — The exact-message check ignores extra trailing blank lines.** Command substitution strips the trailing newlines from `%B`, so a commit hook that leaves an extra blank line in the stored message can still pass the release and retry comparisons. Compare the stored message with its canonical terminating newline preserved, and add a mutation that changes only the trailing blank lines. `internal/canon/assets/build-scan/release-core.sh:139`, `:177`, `:243`

**F2 is resolved as originally reported.** The five cross-stack mutations exercise the intended guards, require the specific refusal, and detect any push attempt. The parity bindings point to those regressions. F3, F4, and F6 cover additional failure modes. `internal/buildtest/release_core_test.go:15`; `internal/buildtest/build_test.go:171`

## Verified

By source and diff inspection, the render wiring, v0.128.0 metadata, baseline and golden entries, and exact Terraform history correction agree. The findings are implementation and regression-test fixes within AC113. Ratify and Package remain Director-owned.

## Red-teamed

Traced the five F2 mutations, the new-commit and retry paths, temporary-root resolution, and prep’s optional lockfile comparison.

## Not checked

No builds, tests, or validation commands were run, and no files were edited. The reported passing build and acceptance tests remain prior evidence. The failure cases above were assessed statically.