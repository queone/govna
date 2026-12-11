# govna Plan

## Ideas To Explore

Ideas captured for future reference. [`govna/development-cycle.md`](govna/development-cycle.md) `## Notes`
holds the rules for these items.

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

- IE52: Stop reused IE numbers and missing blank lines in `plan.md`. In the Notes of
  `govna/development-cycle.md`, replace "Number IE items sequentially" with a rule that names the source:
  one above the highest IE number in the file's git history, `git log --all -p -- plan.md`. A shipped item
  leaves the file, so the file alone hides the highest number; here it shows IE38 while history reached
  IE51. Then make the `plan.md` build check fail on an IE number that history already used for another
  item, and on an IE item with no blank line before it. Seen in `parle` on 2026-12-11: three items with no
  blank line, and a new idea that took the number of one shipped the same day.
  → govna/ac126-plan-number-spacing-check.md

- IE54: Make the Go build report a failed `go fix`. Today the script discards that failure and lists the
  files from the `go fix -diff` preview, so a failed `go fix` can still print `Fixed files:`. Found on
  2026-12-11 in a review of the Codex sandbox build change.

- IE55: Check the Rust and Swift build scripts inside the Codex sandbox on a Mac (`CODEX_SANDBOX=seatbelt`).
  The Go build script now passes there. Find each write that the sandbox blocks in the other two scripts, and
  decide whether each needs the same temporary-folder design.
