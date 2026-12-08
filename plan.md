# govna Plan

## Ideas To Explore

Ideas captured for future reference. [`govna/development-cycle.md`](govna/development-cycle.md) `## Notes` holds the
rules for these items.

### Deferred

### Open

- IE29: Explore measuring an agent with and without Govna on the same prompts in one repository: two worktrees at one
  commit, one with the contract files removed; compare tokens, turns, time, diff, build result, and unrequested writes.
  Use the data to decide between a physical `govna suspend` and `govna resume` pair and a lighter lane that keeps the
  approval boundaries and drops AC ceremony; a contract mode that only tells the agent to ignore the contract is not a
  true comparison.

- IE50: Explore the rest of the canon trim: `./build.sh prep` prints the Package completion report skeleton in place
  of the Package report and Package Self-review rules, and the bare-identifier scan error names the allowed places in
  place of the `### AC Mechanics` scope lists; then weigh getting the canon part of `AGENTS.md` under Codex's 32 KiB
  `project_doc_max_bytes` default, so `README.md` no longer asks Codex users to raise it; the canon part is 51,416
  bytes at canon v0.129.0; the rejected 2026-11 trial reached 31,859 bytes by moving 298 rules behind file reads and
  dropped safeguards; its lessons hold: a rule that decides whether an action applies loads before that decision, and
  a read trigger names a state the agent can recognize.

- IE51: Review a trim of `AGENTS.md` `### Four-Phase Workflow`, the largest canon section at 108 lines: find repeated,
  merged, or mechanically enforceable rules under `### Rule Review`, and keep every authorization boundary.
