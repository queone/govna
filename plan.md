# govna Plan

## Ideas To Explore

Ideas captured for future reference. [`govna/development-cycle.md`](govna/development-cycle.md) `## Notes` holds the
rules for these items.

### Deferred

### Open

- IE29: Extend the contract benchmark in `govna/testdata/benchmark/` before trimming any rule. Add an unseen review
  and a realistic implementation task with a cross-session handoff and a release decision, run with Claude and Codex
  under no contract, a short contract, and the full contract. Then ablate only the contested rule groups, each as the
  full contract minus one group, on tasks that exercise it. Score failures, scope changes, rework, Director turns,
  time, and cost. The Director decides each trim from those results with the benchmark's diminishing-returns rule.
  `arch.md` Review-Depth Evidence reopens the review-pressure concerns only with this evidence. End with an assessment
  of all the benchmark results and a conclusion on Govna's direction, such as keeping, trimming, or reshaping the
  contract. The Director decides that direction.
  Status after v0.96.4: the Director ended the benchmark and cancelled the 18-attempt exchange matrix, the unseen
  review, and the rule-group ablations. No study showed the full contract doing better work than the short one, and
  the effort kept growing without a stop rule. The short form continues as a separate Govna-like tool, `gavel`, in
  its own repository, tested on `parle` in new Claude and Codex sessions. Govna stays the full contract for now.
  The Director ranks right and efficient behavior first and speed second; budget is secondary.
  Reopen only when real work shows a costly failure that one rule could prevent, with a goal and a run limit set
  first.

- IE38: Explore git branches for Govna work. Try one branch per direct batch, and test whether a pull request or
  issue can carry an AC's scope, decisions, and acceptance evidence in place of the AC document. Check whether that
  retires release-batch rules or adds branch, merge, and cleanup rules plus Director git commands. Measure it in the
  IE29 implementation task.

- IE39: Lower the line limit from 120 to 110 characters in every place that states or checks it. The places are
  the `AGENTS.md` templates under `internal/canon/assets/`, the `plan.md` check in
  `internal/canon/assets/build-scan/plan-check.sh` and the rendered `build.sh`, the release-section and `plan.md`
  rules in the `build-release.md`, `development-cycle.md`, and `editing-cycle.md` templates,
  `govna/canon-spec.md`, the layout hint in `internal/audit/audit.go`, the tests that quote the rule text, and the
  benchmark starter files. Rewrap each governed file that then fails the check. Consumers get the limit from
  their next render. The Director asked for it on 2026-12-10, to be built after the gavel trial ends.

- IE41: Trim the contract's review rules once `parle` does their work by default. `parle` v0.17.0 puts fixed,
  strict review rules in every request header. Planned next are a form of `ask` that attaches the working tree's
  diff, one that attaches the plan with default questions, and a report of changed agent memory files. After
  those ship, list each rule that only repeats what `parle` now does, and remove it or point it at `parle`. Look
  first at `### Consultation`, the adversarial review rules of Audit, Implement, and Ratify, and the self-review
  rules in `govna/roles.md`. Keep each rule that decides whether a review happens, and each rule for a
  repository whose `## Project Rules` names another tool. Gavel plans the same trim of its own review rules.
