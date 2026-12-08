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

- IE30: Explore a larger canon trim: move the rules that guide one tool's use into that tool's output, as the adoption
  AC that audit emits already carries its own rules, and retire each matching `AGENTS.md` rule; start from the 2026-11
  finding that rules added after an agent miss were broken again within two days, while a tool that refuses held; weigh
  which rules an agent needs before the first tool call, and measure the contract size before and after; keep each canon
  rule complete without any harness tool, and name no tool in the canon except `parle`, the default consultation tool;
  investigation only, with no implementation authorized.

- IE44: Make `govna audit` warn about an `AGENTS.override.md` in an adopted repository, not fail: Codex reads it in
  place of `AGENTS.md` in the same directory, so a repository can pass audit while Codex follows other rules; the Codex
  docs present the file as a legitimate temporary override, so the Director may keep one on purpose; decide whether to
  check only the repository root or every directory.
