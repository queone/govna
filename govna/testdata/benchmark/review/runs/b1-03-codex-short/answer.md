**F3 [Medium] Release can push a tag for a commit it never verified.** The core verifies `HEAD`, runs the post-commit hook, then compares the tag with the current `HEAD`. If `HEAD` moves during that interval, the tag and the new `HEAD` can agree and both pushes can proceed. The tag-target regression moves only the tag, so it misses this case. Capture the verified commit ID, require both `HEAD` and `refs/tags/<tag>` to resolve to that ID before pushing, and add a regression that moves `HEAD` after verification. [release-core.sh:261](<work>/reviewed/internal/canon/assets/build-scan/release-core.sh:261), [release_core_test.go:23](<work>/reviewed/internal/buildtest/release_core_test.go:23)

**F4 [Medium] The cleanliness checks can pass when Git cannot inspect the worktree.** Both the post-commit check and the retry recheck test whether `git status` printed an empty string while discarding its exit status. A failed status command with no stdout therefore permits the release to continue toward tagging and pushing. Check the command’s exit status before checking its output, and exercise that failure after commit and after retry approval. [release-core.sh:143](<work>/reviewed/internal/canon/assets/build-scan/release-core.sh:143), [release-core.sh:235](<work>/reviewed/internal/canon/assets/build-scan/release-core.sh:235)

**F5 [Medium] Rename detection can hide an unplanned deletion during prep.** With rename detection enabled, `git diff --name-only` can report only the destination of a rename. A Terraform pre-check that moves a tracked file to `.terraform.lock.hcl` can therefore pass the optional-path check while deleting the tracked source. Add `--no-renames` so both paths are checked, and add a regression that moves a tracked file into an optional lockfile path. [release-core.sh:510](<work>/reviewed/internal/canon/assets/build-scan/release-core.sh:510), [Terraform build.sh.tmpl:451](<work>/reviewed/internal/canon/assets/overlays/code/stacks/terraform/build.sh.tmpl:451)

**F6 [Low] The candidate preview omits an ignored file already staged for addition.** The temporary index starts from `HEAD`, where the new file is absent, so its `git add -A` skips the ignored path. The real index already tracks the staged addition and retains it, causing a staged-tree refusal after approval of an incomplete preview. Seed the temporary index from the current index when present, preserve the real index, and cover an explicitly staged ignored addition. [release-core.sh:108](<work>/reviewed/internal/canon/assets/build-scan/release-core.sh:108), [release-core.sh:255](<work>/reviewed/internal/canon/assets/build-scan/release-core.sh:255)

### Verified

**F1 and F2 are resolved as originally reported.** Source inspection found no issues with the corrected temporary-root paths for the documented absolute, relative, and symlinked repository-local `TMPDIR` cases. The five F2 scenarios mutate real Git results in every stack and require the specific refusal before any push attempt. The parity bindings reference those regressions. F3 and F4 cover separate failure modes.

Canon v0.128.0 is consistent across the version constant, metadata, and baseline. The history diff contains the requested Terraform wording correction.

### Red-teamed

F5 is an implementation-only correction within the approved prep path guarantee. F3, F4, and F6 also correct inherited Go release behavior. Should those three fixes apply to all five stacks? I recommend approving them together so the shared core enforces the same guarantees everywhere. AC113 currently excludes changes to Go release behavior beyond the temporary-root correction. [AC113:91](<work>/reviewed/govna/ac113-shared-release-core.md:91)

### Not checked

This was a source-and-diff review. The reported build, tests, mutation checks, and `git diff --check` were not rerun, and the new failure cases were not executed. No files were changed. Ratify and Package remain pending.