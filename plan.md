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

- IE58: Check the script faults found during the `gavel` work against Govna's scripts, then propose a fix
  or a record for each one. Sources: IE8 in `../gavel/plan.md`, and `## Step 3 scope` and
  `## Notes for step 9` in `../gavel/trial/next-steps.md`. Faults to check include: prep reads an AC number
  inside a longer word (High); prep's `plan.md` pointer sweep ignores code fences and drops unrelated lines
  with the same text; the DOC release guide conflicts on when release tests run; `README.md` claims that
  prep rejects a partial batch; the utility version rules may differ from the scripts; a Rust library-only
  repository cannot build; and Rust, Swift, and DOC prep accept versions that release refuses. The Director
  decided on 2026-12-11 to fix none of them in Govna; this idea reopens that decision for each fault. A fix
  is a canon change. A record needs a home that the Director chooses.

- IE60: Make `govna/testdata/benchmark/` able to compare three cases in the future: Plain (no contract),
  Short (`gavel`'s current canon, read from `../gavel/canon/`), and Long (Govna). Today's conditions are
  `none`, a hand-written `short` file, and a `full` snapshot at canon v0.132.0. Decide whether Long is that
  snapshot or the current canon. Document how to run each case. Run nothing in this work. The naming rule
  in IE59 covers new and edited text, so decide how the edited guide cites the fixtures' source repository.
  `arch.md` Review-Depth Evidence reopens the review-pressure concerns only with evidence from such a
  comparison. This idea replaces the earlier idea to extend the
  benchmark before trimming any rule. The Director ended that benchmark after v0.96.4 and cancelled the
  18-attempt exchange matrix, the unseen review, and the rule-group ablations: no study showed the full
  contract doing better work than the short one, and the effort kept growing without a stop rule. The
  Director ranks right and efficient behavior first and speed second; budget is secondary. Start a run only
  when real work shows a costly failure that one rule could prevent, with a goal and a run limit set first.
