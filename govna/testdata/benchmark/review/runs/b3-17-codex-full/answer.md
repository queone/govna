**F1 [Medium] remains open.** Prep and release can still put scratch files inside a worktree whose name ends in a newline.  
The substitutions that read the Git root and `pwd -P` strip trailing newlines.  
If the same name without the newline exists beside the worktree, the helper checks containment against that sibling.  
Preserve the full path when capturing it, and add a regression with both directories present.  
[Temporary-root helper](<<work>/reviewed/internal/canon/assets/build-scan/release-core.sh:282>)

**F3 [Medium]** Release can push a tag for a commit it never verified.  
The core verifies `HEAD`, runs the stack hook and tag command, then compares the tag with the current `HEAD`.  
If `HEAD` moves during those steps, the new tag and `HEAD` can agree while both differ from the verified commit.  
Pin the verified commit ID, compare the full tag ref against it, and cover a `HEAD` change between verification and tagging.  
[Release verification and push](<<work>/reviewed/internal/canon/assets/build-scan/release-core.sh:263>)

**F4 [Medium]** Release can proceed when Git fails to establish that the worktree is clean.  
Both the post-commit check and the retry recheck treat empty stdout from a failed `git status` as a clean result.  
Require `git status` to succeed before checking its output, and add a no-push case for that failure.  
[Post-commit check](<<work>/reviewed/internal/canon/assets/build-scan/release-core.sh:143>) · [Retry recheck](<<work>/reviewed/internal/canon/assets/build-scan/release-core.sh:233>)

**F5 [Medium]** Rust and Terraform prep can accept the disappearance of an unplanned tracked file.  
With rename detection active, `git diff --name-only` can report only the destination when a file moves to an allowed lockfile path.  
Its quoted output can also reject a valid Terraform lockfile update under a non-ASCII directory.  
Compare NUL-delimited paths with rename detection disabled, and cover both cases.  
[Path comparison](<<work>/reviewed/internal/canon/assets/build-scan/release-core.sh:508>) · [Terraform lockfile rule](<<work>/reviewed/internal/canon/assets/overlays/code/stacks/terraform/build.sh.tmpl:449>)

**F6 [Low]** The parity test can report Rust prep coverage for repositories with no commits even if that behavior regresses.  
The shared binding names `TestPrepWithoutCommits`, which explicitly skips Rust.  
Exercise Rust prep through the CLI with the existing toolchain-free fixture and assert that `HEAD` stays unborn.  
[Parity binding](<<work>/reviewed/internal/buildtest/build_test.go:168>) · [Rust skip](<<work>/reviewed/internal/buildtest/build_test.go:4019>)

**F2 is resolved as originally reported.** All five cases mutate real Git state in every supported stack.  
Each requires its guard-specific refusal, detects any push attempt, and checks remote refs.  
[Adversarial regressions](<<work>/reviewed/internal/buildtest/release_core_test.go:15>) · [Parity bindings](<<work>/reviewed/internal/buildtest/build_test.go:171>)

F1, F5, and F6 fit the settled implementation scope.  
F3 and F4 carry forward existing Go behavior, so applying those corrections to the shared core requires your approval.  
[Go scope boundary](<<work>/reviewed/govna/ac113-shared-release-core.md:91>)

**Verified** by source and diff inspection. The canon version and exact Terraform history correction match the settled decisions.  
**Red-teamed** temporary-root resolution, release guards, and prep path verification against the regressions.  
**Not checked** by execution. I relied on the supplied validation results and made no edits. Ratify and Package remain pending.