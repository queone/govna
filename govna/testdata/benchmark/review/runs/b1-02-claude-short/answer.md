**Answer:** F1 and F2 are both fixed, and I found no regression in shipped behavior. I found one Low problem, and it is only in the tests. No file edits, builds, tests or other commands were run.

## Findings

**F3 [Low, test-only] — On macOS, the Go-side check that temporary folders are outside the worktree can never fail.**
- **Evidence:**
  - `internal/buildtest/release_core_test.go:127-129` and `:179` call `filepath.Rel(dir, owned)`.
  - `dir` comes from `t.TempDir()` and keeps its unresolved path. On macOS's default temporary location that path goes through the `/var` → `/private/var` link.
  - The recorded `owned` paths always come from `_release_temp_root`, which resolves the real path with `pwd -P` (`internal/canon/assets/build-scan/release-core.sh:287,290`). They start with `/private/...`.
  - So `Rel` returns `../../…private/…` for every path, including one that really is inside `dir/local-tmp`.
- **Effect:** The F1 summary says the test "verifies they are external", but on a system like the one these results came from, that assertion carries no weight.
  - It does **not** reopen F1.
  - The shell probe's `exit 21` check (`release_core_test.go:92`) compares real paths against the shared `_release_temp_root`, and Go's wrappers call the same function (`go/build.sh.tmpl:1045,1283`).
  - A temporary folder placed inside the worktree would also break the before/after snapshot checks in prep and the candidate/clean-tree checks in release.
  - On Linux, where the temporary root is not a link, the `Rel` check works.
- **Minimal fix:** in both tests, resolve `dir` with `filepath.EvalSymlinks` before calling `filepath.Rel`. This is an implementation-only fix within AC113's test scope, so no Director decision is needed.

No other issues found.

## F1 / F2 status
- **F1: fixed.**
  - `_release_temp_root` rejects any resolved temporary root inside the resolved worktree and falls back to `/tmp` or `/var/tmp`.
  - Every place that creates prep or release temporary folders uses it: the shared `_release_core_main` and `_prep_owned_open`, Go's `rel_run` and `prep_run` (`go/build.sh.tmpl:1042-1062,1281-1299`), and Rust's `_validation_fingerprints` (`rust/build.sh.tmpl:841`).
  - Each of those wrappers points `TMPDIR` at the resolved root while it runs. That covers later uses of the raw `TMPDIR`: Rust's `_replace_cargo_version`, Terraform's `prep-bump`, Go's `_tmp_root` helpers, and the compiler's temporary folder.
  - The test with a release refusal really does exercise cleanup. The tag-exists refusal happens inside `_release_core_main` / Go's `rel_run`, after the folder is created, which is why the `>= 4` count works.
- **F2: fixed.**
  - Each of the five mutations reaches its own check in every stack (`allReleaseProfiles()` covers all five).
  - Removing any one check makes the test fail, either by reaching the push (marked `UNEXPECTED PUSH`) or by hitting a different refusal message.
  - The tag-target case still works with DOC's `tag -a`, because the test intercepts on `$1 = tag`.
  - The parity bindings in `build_test.go:171-175` name `TestReleaseCoreRejectsCorruptedResults`, and `goRegressions` now includes `release_core_test.go`.

## Verified (by reading the code)
- The release core lives in one block that is placed into every template and root `build.sh` (`canon.go` `{{RELEASE_CORE}}`).
- The release flow follows the AC:
  - candidate → recheck → staging check → commit check → tag check → push;
  - retry rules and the unborn-repository path;
  - only `y`/`Y` accepted.
- Prep's start/check points:
  - Rust: before the fallback build and after the post-change build, with `Cargo.lock` optional.
  - Swift: before dependency resolution.
  - Terraform: before the pre-check build, with `.terraform.lock.hcl` and `*/.terraform.lock.hcl` optional.
  - DOC: before the first write.
- The `history.md` v0.90.0 wording fix matches the AC exactly. The canon version is 0.128.0 in `canon.go`, `metadata.txt` and `canon-baseline.txt`.

## Red-teamed (residual risks, not findings)
- **Swift signal traps:** Swift prep runs `build_main` in the same process. Its `_run_isolated` (`swift/build.sh.tmpl:691-695`) ends with `trap - HUP INT TERM`, which removes prep's `_prep_signal_exit` traps for the rest of prep. Cleanup on HUP/INT/TERM after the first build then depends on Bash running the EXIT trap when a signal kills it. I expect Bash does, but no test covers it. If the Director wants explicit handlers, the fix is to re-arm prep's traps after each in-process build (implementation-only).
- **Test fixtures without a package:** `changelogStacks()` uses fixtures with no package for Go, Rust and Swift. So the temporary-folder tests never run Swift's or Rust's in-process builds under a repository-local `TMPDIR`. Those builds use their own outside-the-repo scratch logic (`swift:281-320`, `rust:176-219`), and `TestRustBuildTokenStaysCurrentWithRepositoryLocalTMPDIR` covers the Rust build.
- **Error handling in Swift's `prep_main`:** after the owned folder is opened, its failure paths (`:909`, `:925-928`) depend on `set -e`. `main` calls `prep_main` unconditionally (`:1257,1265`), so this holds in production, but not in test probes that call it inside `||`.

## Not checked
- I did not run or re-run any validation, as instructed. I did not confirm the baseline or golden hashes, or whether root `build.sh` matches the rendered Go template byte for byte.
- I did not check whether the spec claim "Accept only `y` or `Y`" has its own parity binding or a Swift test that `yes` is refused.

Plan mode asked for a plan file, but the file-writing tool wasn't available in this session, so this review is the deliverable.