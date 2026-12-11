# govna Plan

## Ideas To Explore

Ideas captured for future reference. [`govna/development-cycle.md`](govna/development-cycle.md) `## Notes`
holds the rules for these items.

Highest IE number used: 56

### Deferred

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

### Open

- IE38: Explore git branches for Govna work. Try one branch per direct batch, and test whether a pull request
  or issue can carry an AC's scope, decisions, and acceptance evidence in place of the AC document. Check
  whether that retires release-batch rules or adds branch, merge, and cleanup rules plus Director git
  commands. Run it as a standalone trial on one direct batch, and measure Director turns, rework, and added
  rules and commands.

