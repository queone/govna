## Findings

**F3 [Low], test only: on macOS the "outside the worktree" assertions can never fail**

Numbering note: you asked new findings to start at F3, but `govna/ac113-shared-release-core.md:65-67` already uses F3 and F4 for the Rust token and prep-refusal corrections. If this goes into the AC, it may need to be recorded as F5.

- **Evidence:**
  - `internal/buildtest/release_core_test.go:126-130` and `:178-181` decide whether each temporary directory is outside the worktree using `filepath.Rel(dir, owned)` and a `..` prefix check.
  - `dir` is the plain `t.TempDir()` path (`internal/buildtest/build_test.go:5083`, used through `changelogStacks()` at `changelog_test.go:125-133`). On macOS that path starts with `/var/folders/...`, which is a symlink to `/private/var/...`.
  - Every directory the wrappers create comes from `_release_temp_root`, which returns a fully resolved path (`pwd -P`, `release-core.sh:285-290`). Those paths start with `/private/var/...`.
  - So `filepath.Rel` always returns `../../…/private/var/…`, and every path passes as "external", even one physically inside `local-tmp`.
- **Concrete effect:**
  - Production code is not affected; this only weakens the tests.
  - The F1 test still catches a regression in other ways: line 92 checks `_release_temp_root prep` directly, and repository-local state would change the snapshot (unplanned prep paths, or "candidate tree changed after approval").
  - `TestPrepRefusalCleansTemporaryState` has no such backup. If a stack's prep put its scratch at a resolved path inside the worktree, the refusal path's EXIT cleanup would empty `local-tmp`, and the test would still pass on macOS. That is the platform the recorded evidence ran on.
- **Minimal correction (implementation only):** in both tests, resolve `dir` with `filepath.EvalSymlinks` (failing the test on error) before the `filepath.Rel` checks. Optionally also resolve `local` for the same comparison.

No other concrete defects or inadequate regressions found.

## F1 / F2 status

**F1: resolved, no regression.**
- `_release_temp_root` (`release-core.sh:282-295`) resolves both the worktree and each candidate temporary root, skips any root inside the worktree, and falls back to `/tmp` and then `/var/tmp`.
- It is used by:
  - the shared release and prep wrappers (`:301`, `:346`);
  - Go's own release and prep wrappers (`go/build.sh.tmpl:1045`, `:1283`, mirrored in root `build.sh:1081`, `:1319`);
  - Rust's validation-token files (`rust/build.sh.tmpl:841`).
- The release wrappers make `TMPDIR` local to the run. In the non-Go stacks, prep exports the resolved root over a `local TMPDIR` (Rust :1402, Swift :901, Terraform :398, DOC :280), so it doesn't leak to the caller. Later prep scratch (Rust `cargo-version`, Terraform `prep-bump`, Go `_tmp_root` users) therefore lands outside the worktree.
- The new HUP/INT/TERM traps are overwritten by Rust's and Swift's `_run_isolated`, but the EXIT trap stays in place, so cleanup still holds.

**F2: resolved, no regression.**
- Each of the five mutations in `release_core_test.go:19-23` reaches its own guard (`release-core.sh:257`, `:135`, `:139`, `:143`, `:271`).
- The test requires that guard's specific message, `UNEXPECTED PUSH` to be absent, and the remote to be unchanged.
- Removing any one guard either lets the run fall through to a different message or reaches push, so the test fails. That satisfies AT10.
- The parity bindings at `build_test.go:171-175` point at the adversarial test. The staged-tree binding names `_verify_release_commit`, which doesn't contain the staged-tree check, but the test itself covers that check, so this is not a defect.

## Spot checks with no issues
- The release core appears exactly once in each script, `_release_temp_root` is in the helper list (`build_test.go:450`), and DOC sets `_rel_tag_annotate=1` (`doc/files/build.sh.tmpl:17`) for its annotated tag.
- Terraform passes both lockfile patterns as optional (`:451-452`) and its comment is corrected.
- The `history.md` `## v0.90.0` correction is exact (lines 20-21).
- Canon v0.128.0 is consistent across `metadata.txt` and the baseline.
- `plan.md` was not touched.

## Ownership
- F3 is an implementation-only fix.
- There are no Director-owned decisions open. The settled choices (canon v0.128.0, optional lockfiles, Go's temporary-root correction, Ratify and Package pending) still hold.

Process note: this session had no write tool and no plan-approval tool, so I couldn't create the plan file or formally exit plan mode. Everything stayed read-only, and the review above is the whole deliverable.