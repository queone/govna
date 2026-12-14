# govna Plan

## Ideas To Explore

Ideas captured for future reference. [`govna/development-cycle.md`](govna/development-cycle.md) `## Notes`
holds the rules for these items.

Highest IE number used: 60

### Deferred

### Open

- IE57: Give `arch.md` a clear functional view of Govna's files: which file or package carries which job.
  Use the 64-job map in `../gavel/trial/job-map.md` as the source, with its 23 groups and its footprint
  tables. Cover the contract, the governance docs, each stack's `build.sh`, the canon assets, and the
  binary's packages. Decide whether the view also shows where each job lives in `gavel`.

- IE60: Make `govna/testdata/benchmark/` able to compare three cases in the future: Plain (no contract),
  Short (`gavel`'s current canon, read from `../gavel/canon/`), and Long (Govna). Today's conditions are
  `none`, a hand-written `short` file, and a `full` snapshot at canon v0.132.0. Decide whether Long is that
  snapshot or the current canon. Document how to run each case. Run nothing in this work. The naming rule
  in `AGENTS.md` `## Project Rules` covers new and edited text, so decide how the edited guide cites the
  fixtures' source repository.
  `arch.md` Review-Depth Evidence reopens the review-pressure concerns only with evidence from such a
  comparison. This idea replaces the earlier idea to extend the
  benchmark before trimming any rule. The Director ended that benchmark after v0.96.4 and cancelled the
  18-attempt exchange matrix, the unseen review, and the rule-group ablations: no study showed the full
  contract doing better work than the short one, and the effort kept growing without a stop rule. The
  Director ranks right and efficient behavior first and speed second; budget is secondary. Start a run only
  when real work shows a costly failure that one rule could prevent, with a goal and a run limit set first.
