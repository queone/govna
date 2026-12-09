F1 and F2 are resolved, and I found no regressions.
Two small items remain: a Low test-precision gap and a Nit.
Both are implementation-only fixes, and neither needs a decision from you.
I numbered the new findings F5 and F6 rather than starting at F3.
The AC already uses F3 and F4 for two other corrections it records as fixed, so reusing those numbers would cause confusion.

**F5 [Low]** - On macOS, the "temporary directory is outside the worktree" check in two tests can never fail.
- Effect: a regression that creates prep or release scratch inside the worktree and then deletes it would still pass this check on darwin, which you are running on.
- Cause: `internal/buildtest/release_core_test.go:127-129` and `:179` compare paths with `filepath.Rel(dir, owned)`.
  `dir` comes from `t.TempDir()`, which is under `/var/folders/...`, and `/var` is a symlink.
  `owned` comes from `_release_temp_root`, which resolves symlinks with `pwd -P`, so it is under `/private/var/...`.
  The result always starts with `../`, so every path counts as outside the worktree.
- Backstops that still work: the `exit 21` check in the probe (`:92`) compares two resolved paths.
  On success, a candidate or prep index inside the worktree would change the captured tree, so the release or prep would refuse.
- No backstop in `TestPrepRefusalCleansTemporaryState`: the injected refusal comes before the second tree capture.
  The cleanup then empties `local-tmp`, so the empty-directory check passes too.
- Fix: resolve `dir` with `filepath.EvalSymlinks` before calling `filepath.Rel`, in both tests.

**F6 [Nit]** - In Swift, the new `_failure` function took over another function's doc comment.
- Where: `internal/canon/assets/overlays/code/stacks/swift/build.sh.tmpl:963-969`.
  `_failure` was inserted between `_release_validate_prepared`'s comment and the function itself.
  The comment "Refuse a release that prep did not prepare..." now sits above `_failure`, and `_release_validate_prepared` (`:992`) has none.
- Fix: move `_failure` and its own comment above line 963, then regenerate the render golden file.

**F1 check**
- `_release_temp_root` (`release-core.sh:282-295`) resolves the worktree and each candidate directory through symlinks.
  It rejects a temporary root equal to or inside the worktree, using a quoted pattern.
  It then falls back to `/tmp` or `/var/tmp`.
- It is used by `_release_core_main` (`:301`), `_prep_owned_open` (`:346`), Go `rel_run` and `prep_run` (go template `:1045`, `:1283`), and Rust's validation-token code (rust template `:841`).
- Rust, Swift, Terraform, and DOC set `local TMPDIR` before calling `_prep_owned_open`, so its export does not leak past prep.
- Rust's Cargo version replacement (`:1248`) and Terraform's version-bump step (`:620`) still read `TMPDIR` directly.
  Both run only after prep has switched `TMPDIR` to the outside directory, so they are safe.
- Rust's `_run_isolated` replaces prep's signal traps, but its handler calls `exit`, so the EXIT trap still deletes the prep directory.
- No stack sets an EXIT trap that `_release_core_main` would overwrite or clear.

**F2 check**
- Each of the five corruptions triggers exactly one guard:
  - staged tree: the test skips its own temporary-index `git add` calls.
  - committed tree: the commit is amended with the same message.
  - commit message: the tree stays the same.
  - post-commit dirt: the committed tree and message stay valid.
  - tag target: the tag is moved to the previous commit.
- Removing any single guard makes its test fail.
  Without the staged-tree guard, the committed-tree guard fires with a different message, so the exact-message check fails.
  Without any of the other four guards, the release reaches push and prints `UNEXPECTED PUSH`.
- The parity bindings at `build_test.go:171-175` name this regression test.
- I found no Swift or DOC regressions from removing the old release copies.
  The `history.md` line now reads "`terraform init` can write", matching the AC.

**Verified** (by reading only): the shared release core, all five templates, the F1/F2/F4 tests, the parity bindings, and the `history.md`, `canon.go`, and version changes.

**Red-teamed**: whether each guard's test fails when only that guard is removed, symlinked and relative temp paths, trap overrides, and how the macOS test paths resolve.

**Not checked**:
- I ran nothing, as you asked.
- The F1 tests and the Rust token test use fixtures with no package.
  So Rust's Cargo version bump and lockfile refresh, and Swift's package build, are safe with a repository-local `TMPDIR` only by design, not by a test.
- The retry-path guards (`release-core.sh:235-246`) have no corruption tests.
  They are outside F2's five guards, so I did not raise them as a finding.