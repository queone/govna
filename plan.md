# govna Plan

## Ideas To Explore

Ideas captured for future reference. [`govna/development-cycle.md`](govna/development-cycle.md) `## Notes` holds the
rules for these items.

### Deferred

- IE47: Explore a mini monorepo that holds govna and its companion tools, such as `parle`, as independent
  `cmd/<tool>` utilities, like gkit; each tool keeps its own version line, `arch.md`, `CHANGELOG.md`, `history.md`,
  `plan.md`, and `README.md`; the canon would render the per-tool rules only into repos with more than one
  `cmd/*/main.go`; gkit runs 31 utilities under one repo tag, so per-tool tags and records would be new; settle the Go
  module layout first: nested modules tagged `cmd/<tool>/vX.Y.Z` make each version real for `go install`, while one
  module makes per-tool tags labels only; a move changes each tool's install path and needs a final release in the old
  repo that points to the new one; unlike IE7, which shares one `AGENTS.md` across projects, each tool stays its own
  product; deferred by the Director because retiring `gard` already eased the cross-repo work.

### Open

- IE1: Add complete canonical build adapters for Java, Node, and Python before making those CODE stacks selectable
  again; a child repository on those stacks may also need a registry publish step for npm, PyPI, or Maven Central, which
  no stack has today.

- IE3: Explore adopting, loading, reviewing, and removing Govna through IDE extensions and the vendors' desktop, mobile,
  and web agent apps; support stays limited to the Claude Code and Codex CLIs until then.

- IE7: Explore a monorepo version of Govna: one root `AGENTS.md` holding the canon once, and each project directory with
  its own `AGENTS.md` holding only its project rules; weigh the alternatives and whether Sapling, Jujutsu, Josh, or
  git's own subtree, sparse checkout, and worktrees help; research in `brainstorm.md`.

- IE19: Explore distribution child repositories, such as a Homebrew tap, a GitHub Action, or a docs site, which use the
  parent's release and so release after it with no pin; most have no govna stack and so no canonical `build.sh`;
  research in `brainstorm.md`.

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

- IE41: Explore giving Rust, Swift, and Terraform release the same guarantees as Go: prep changes only the files and
  content it planned, release detects changes between the approval prompt and staging, and the commit matches the
  captured candidate; Go has them only because Govna added them there first; assess each stack's validation and release
  sequence, and keep dry runs free of Git objects and Govna state.

- IE44: Make `govna audit` warn about an `AGENTS.override.md` in an adopted repository, not fail: Codex reads it in
  place of `AGENTS.md` in the same directory, so a repository can pass audit while Codex follows other rules; the Codex
  docs present the file as a legitimate temporary override, so the Director may keep one on purpose; decide whether to
  check only the repository root or every directory.

- IE48: Explore a shared bash core for the canon `build.sh` templates, with a small adapter per stack, so one copy
  of the release flow replaces five; open with a bash 5 requirement through a version gate with an install hint,
  ending the Bash 3.2 promise in `arch.md`, `govna/canon-spec.md`, and the templates, and keep stock `awk`, whose one
  UTF-8 gap a byte-count trick covers; the five templates hold about 8,000 lines of bash in 367 functions, mostly
  separate implementations of one flow: of the four CODE templates' function names, 122 appear in one template and 30
  in all four, and the copies drift, as IE41 shows; render the core into every template like the `plan.md` check, so
  each repo keeps one self-contained, canon-pinned `build.sh`; move one step per AC (CHANGELOG insert, AC deletion,
  `plan.md` sweep, git-state checks, tag, push) and keep observable behavior unless the Director approves a difference,
  such as giving other stacks Go's snapshot checks; make every template sourceable with a guard around `main`, so tests
  call core functions directly against a stub adapter; a later port of the core to a rendered `build.go` or `build.py`
  stays optional; an installed `govna build` is rejected, because it runs one logic for repos at different canon
  versions; speed is not the reason, since parallel tests cut a full build from about 101 to about 20 seconds.
