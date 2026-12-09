**F3 [Medium] Release can tag and push a commit that never passed verification.**  
The core verifies `HEAD`, runs the stack hook, creates the tag, then compares it with the current `HEAD`.  
If `HEAD` moves during Go compilation or before tagging on another stack, both refs can agree on the wrong commit.  
Pin the verified commit ID, tag that ID explicitly, and refuse before push if either ref differs from it.  
Add a regression that moves `HEAD` between verification and tagging. [Verification and tag sequence](<work>/reviewed/internal/canon/assets/build-scan/release-core.sh:261) · [Current tag-target regression](<work>/reviewed/internal/buildtest/release_core_test.go:23)

**F4 [Medium] Release can push when Git cannot confirm a clean worktree.**  
After commit and after retry approval, the core treats empty `git status` output as clean and discards the command's exit status.  
An unreadable index can produce no stdout and let release proceed.  
Check the exit status before testing the output, and add refusal regressions for both paths. [Post-commit check](<work>/reviewed/internal/canon/assets/build-scan/release-core.sh:143) · [Retry check](<work>/reviewed/internal/canon/assets/build-scan/release-core.sh:235)

**F5 [Medium] Prep can miss an unplanned deletion or reject a permitted lockfile update.**  
With rename detection enabled, `git diff --name-only` can report only the destination when `notes.txt` moves to an allowed lockfile path.  
Git can also quote a nested Terraform lockfile path containing non-ASCII characters, so the allowlist misses it.  
Use `--no-renames --name-only -z`, compare raw paths, and cover both cases. [Shared path comparison](<work>/reviewed/internal/canon/assets/build-scan/release-core.sh:508) · [Terraform lockfile patterns](<work>/reviewed/internal/canon/assets/overlays/code/stacks/terraform/build.sh.tmpl:449) · [Current lockfile regression](<work>/reviewed/internal/buildtest/release_core_test.go:498)

**F6 [Medium] Prep can miss changes to a file already staged with `git add -f`.**  
The temporary index starts from `HEAD`, or starts empty on an unborn branch.  
A newly staged ignored file can therefore disappear from both snapshots, even if prep overwrites it.  
Preserve paths tracked by the active index in prep snapshots and add a regression that mutates a force-added file. [Snapshot initialization](<work>/reviewed/internal/canon/assets/build-scan/release-core.sh:108) · [Prep snapshot call](<work>/reviewed/internal/canon/assets/build-scan/release-core.sh:490)

**F7 [Low] The parity test can pass if Rust prep breaks on a repository with no commits.**  
Every profile binds the claim to `TestPrepWithoutCommits`, but that test skips Rust.  
The Rust unborn test exercises token generation and refresh.  
Run Rust prep with a fixture toolchain and assert that it writes the planned changelog row and leaves `HEAD` unborn. [Parity binding](<work>/reviewed/internal/buildtest/build_test.go:168) · [Rust skip](<work>/reviewed/internal/buildtest/build_test.go:4019) · [Rust token test](<work>/reviewed/internal/buildtest/testdata/rust-build-cli.sh:324)

**Verified.** F1 is resolved for the reported local `TMPDIR` cases.  
F2 is resolved as written.  
All five mutations exercise their intended guards in every stack and require refusal before push.  
I also reviewed the render wiring, version records, baseline and golden entries, and exact history correction.

**Red-teamed.** F5-F7 are implementation-only corrections to settled requirements.  
A shared fix for F3-F4 would also change inherited Go release behavior, which AC113 reserves for your scope decision.

**Not checked.** The review relied on source, `review.diff`, and the supplied validation results.  
Ratify and Package remain pending.