# govna Plan

## Ideas To Explore

Ideas captured for future reference. [`govna/development-cycle.md`](govna/development-cycle.md) `## Notes` holds the
rules for these items.

### Deferred

### Open

- IE29: Explore whether the Govna contract weakens an agent's review of its own work, with a controlled pilot:
  3 tasks, each with a hidden test or a planted defect fixed before the run, and 3 headless runs of each task with
  and without the contract files, 18 sessions in all. Give both arms one neutral task prompt and the same user-level
  settings, and give the Govna arm a fixed approval script. Run the pilot in a consumer-shaped scratch repository, so
  no Govna wording leaks into the plain arm. Record whether each run catches the defect, plus tokens, turns, time,
  and unrequested writes. `arch.md` Review-Depth Evidence reopens the review-pressure concerns only with this trial;
  a mode that only tells the agent to ignore the contract is not a true comparison.
