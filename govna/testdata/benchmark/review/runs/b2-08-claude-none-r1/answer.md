**Findings: none.** F1 and F2 are both fully fixed. I found no regressions, no new concrete defects, and no inadequate regression tests, so there is no F3. I only read source and the diff; I didn't run anything. (Plan mode asked for a plan file and an ExitPlanMode call, but this session has no write tool or ExitPlanMode, so the review is here instead.)

## F1: fixed
- **Root resolution.** `_release_temp_root` (`internal/canon/assets/build-scan/release-core.sh:282-295`) resolves both the worktree and each candidate root to physical paths. It skips any root inside the worktree, including `.git`, and then tries writable `/tmp` and `/var/tmp`. Absolute, relative and symlinked `TMPDIR` all resolve before the comparison.
- **Every entry point uses it:**
  - Shared release: `_release_core_main` (`release-core.sh:299-316`).
  - Shared prep: `_prep_owned_open` (`release-core.sh:344-356`).
  - Go release and prep wrappers: `go/build.sh.tmpl:1045,1283`, mirrored in root `build.sh:1081,1319`.
  - Rust validation-token scratch: `rust/build.sh.tmpl:841`.
- **Later temp files land outside too.** Each of the four non-Go prep paths sets `local TMPDIR` before `_prep_owned_open` exports the resolved root (rust:1402, swift:901, terraform:398, doc:280). So later scratch files (`prep-cl`, `prep-plan`, `cargo-version`, `prep-bump`), Cargo and Swift scratch, and child builds all land outside the worktree. Go scopes it the same way.
- **The test can actually catch a regression.** In `TestPrepAndReleaseKeepTemporaryStateOutsideWorktree` (`release_core_test.go:60-142`):
  - It counts at least four invocation directories: the explicit open, one prep and two releases. A skipped invocation directory would therefore fail it.
  - The relative case breaks `filepath.Rel` if a raw path is used.
  - In the absolute case, `local-tmp/…` shows up as inside the worktree.
  - The exit-21 probe compares physical paths on both sides.
  - Any regression that put invocation state in the worktree would also change the prep or release snapshot. Prep would then refuse ("resulting paths differ"), and release would refuse ("candidate tree changed"), failing the probe at exit 24 or 25.

## F2: fixed
- In `TestReleaseCoreRejectsCorruptedResults` (`release_core_test.go:15-56`), each of the five corruptions is matched to the specific guard message. Removing any one guard makes the test fail:
  - **Staged tree:** without the guard, the later check fires with the wrong message ("new commit differs").
  - **Committed tree, commit message, post-commit dirt, tag target:** without the guard, the run reaches push, prints `UNEXPECTED PUSH`, and the expected refusal text never appears.
- The staged-tree corruption only fires when `GIT_INDEX_FILE` is unset. That correctly spares the temporary-index captures, because the bash prefix assignment is visible inside the `git()` function.
- DOC's annotated tag is replaced by a lightweight tag at `HEAD^`, and `^{commit}` peeling still catches it.
- The test checks that no push was attempted and that the remote is unchanged, and it covers all five stacks through `allReleaseProfiles()`.
- The parity bindings at `build_test.go:171-175` name both regressions against claims in `## Release Command` (`canon-spec.md:317-332`).

## Specs and generated files
These all match: the version is `0.128.0` in `canon.go:15`, `metadata.txt` and `canon-baseline.txt`, and `canon.go:261` renders through the `{{RELEASE_CORE}}` placeholder. The `history.md` `## v0.90.0` edit (lines 20-21) is exactly the requested replacement. The Rust and Terraform lockfile allowances appear in the spec and in the optional-path arguments (`rust:1337`, `terraform:451-452`).

## Optional, non-blocking notes
1. **Test-only hardening.** In the F1 test (`release_core_test.go:127`) and `TestPrepRefusalCleansTemporaryState` (`:179`), `filepath.Rel(dir, owned)` compares an unresolved `t.TempDir()` with physical paths from `pwd -P`. On macOS, `/var` is a symlink to `/private/var`, so this particular check always reports "outside" for resolved paths. The other oracles described under F1 still catch every regression I could construct. If you want it to be a real check on its own, a minimal fix is `dir, _ = filepath.EvalSymlinks(dir)` before the comparisons. This is an implementation-only change.
2. **Inherited by design.** The tag-target check compares the tag with whatever `HEAD` is when the tag is created (`release-core.sh:271`), not with the hash that was verified. A commit made by something else during Go's compile step would pass that check. This is unchanged from Go's earlier behavior and matches AC Part 1 ("the tag to point at `HEAD`"). Pinning it to the verified hash would be a Director decision, not a correction to this work.