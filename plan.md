# govna Plan

## Ideas To Explore

Ideas captured for future reference. [`govna/development-cycle.md`](govna/development-cycle.md) `## Notes`
holds the rules for these items.

Highest IE number used: 56

### Deferred

### Open

- IE29: Extend the contract benchmark in `govna/testdata/benchmark/` before trimming any rule. Add an unseen
  review and a realistic implementation task with a cross-session handoff and a release decision, run with
  Claude and Codex under no contract, a short contract, and the full contract. Then ablate only the contested
  rule groups, each as the full contract minus one group, on tasks that exercise it. Score failures, scope
  changes, rework, Director turns, time, and cost. The Director decides each trim from those results with the
  benchmark's diminishing-returns rule. `arch.md` Review-Depth Evidence reopens the review-pressure concerns
  only with this evidence. End with an assessment of all the benchmark results and a conclusion on Govna's
  direction, such as keeping, trimming, or reshaping the contract. The Director decides that direction. Status
  after v0.96.4: the Director ended the benchmark and cancelled the 18-attempt exchange matrix, the unseen
  review, and the rule-group ablations. No study showed the full contract doing better work than the short
  one, and the effort kept growing without a stop rule. The short form continues as a separate Govna-like
  tool, `gavel`, in its own repository, tested on `parle` in new Claude and Codex sessions. Govna stays the
  full contract for now. The Director ranks right and efficient behavior first and speed second; budget is
  secondary. Reopen only when real work shows a costly failure that one rule could prevent, with a goal and a
  run limit set first.

- IE38: Explore git branches for Govna work. Try one branch per direct batch, and test whether a pull request
  or issue can carry an AC's scope, decisions, and acceptance evidence in place of the AC document. Check
  whether that retires release-batch rules or adds branch, merge, and cleanup rules plus Director git
  commands. Measure it in the IE29 implementation task.

- IE55: Make the Swift build script pass inside the Codex sandbox on a Mac (`CODEX_SANDBOX=seatbelt`). The
  Go build passes there; the Rust build is handled apart from this item. A check on 2026-12-11 with Swift
  tools 6.4 found four blocked steps. First, the clang module cache in `~/.cache/clang/ModuleCache` is
  blocked, so the `Package.swift` check fails with a misleading tools-version message;
  `CLANG_MODULE_CACHE_PATH` inside the temporary folder gets past it. Second, the sandbox refuses SwiftPM's
  own nested sandbox; only `--disable-sandbox` on each `swift package`, `swift build`, and `swift test` call
  gets past it, and that is a security decision for the Director. Third, the release build fails at its dSYM
  step, while the debug build and the tests pass; `--build-system native` or `-debug-info-format none` gets
  past it. Fourth, the install into `$HOME/.local/bin` is blocked; the Go design of a temporary install
  folder with `not updated:` lines fits. Not checked: a package with remote dependencies, and other Swift or
  Xcode versions.

