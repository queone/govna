# govna Plan

## Product Direction

Maintain govna as deterministic, dependency-free governance tooling with package-owned behavior tests and self-contained product tooling. Make recurring programming and publishing ceremonies more effective and efficient by preserving Director-owned choices and automating settled mechanics.

## Ideas To Explore

Ideas captured for future reference. [`govna/development-cycle.md`](govna/development-cycle.md) `## Notes` holds the rules for these items.

- IE1: Add complete canonical build adapters for Java, Node, and Python before making those CODE stacks selectable again; a child repository on those stacks may also need a registry publish step for npm, PyPI, or Maven Central, which no stack has today.

- IE3: Explore adopting, loading, reviewing, and removing Govna through IDE extensions and the vendors' desktop, mobile, and web agent apps; support stays limited to the Claude Code and Codex CLIs until then.

- IE7: Explore a monorepo version of Govna: one root `AGENTS.md` holding the canon once, and each project directory with its own `AGENTS.md` holding only its project rules; weigh the alternatives and whether Sapling, Jujutsu, Josh, or git's own subtree, sparse checkout, and worktrees help; research in `brainstorm.md`.

- IE14: Explore dated `vYY.MM.DDa` release tags for CODE repositories, as DOC already allows, with the MAJOR/MINOR/PATCH judgment kept in the CHANGELOG or `history.md` instead of the version; weigh that Go modules need semver tags, a major version above 1 needs a `/vN` module path, and the `a` suffix is not valid semver, so `go install`, the module proxy, and the `govna version` update check would break, and Cargo and Swift Package Manager expect semver too.

- IE19: Explore distribution child repositories, such as a Homebrew tap, a GitHub Action, or a docs site, which use the parent's release and so release after it with no pin; most have no govna stack and so no canonical `build.sh`; research in `brainstorm.md`.

- IE29: Explore measuring an agent with and without Govna on the same prompts in one repository: two worktrees at one commit, one with the contract files removed; compare tokens, turns, time, diff, build result, and unrequested writes. Use the data to decide between a physical `govna suspend` and `govna resume` pair and a lighter lane that keeps the approval boundaries and drops AC ceremony; a contract mode that only tells the agent to ignore the contract is not a true comparison.

- IE30: Explore a larger canon trim: move the rules that guide one tool's use into that tool's output, as the adoption AC that audit emits already carries its own rules, and retire each matching `AGENTS.md` rule; start from the 2026-11 finding that rules added after an agent miss were broken again within two days, while a tool that refuses held; weigh which rules an agent needs before the first tool call, and measure the contract size before and after; keep each canon rule complete without any harness tool: a rule may add a note naming the tool's gate, but the note never replaces the rule; investigation only, with no implementation authorized.

- IE31: Explore one `### Audit Adoption` rule: label a `force-sync` change that loosens an approval boundary, and do not treat it as a Director decision; in one 2026-12 funf audit the agent paused on the synced `### Agent Release` rules although the Director had nothing to choose; the label rule and the defer list already cover this, so act only if the extra pause recurs, which makes it a repeated workflow loop under `### Contract Integrity`.

- IE37: Explore Govna's side of the split the Director chose on 2026-12-03: a separate guard tool owns the enforced gate list, the guard code that both Claude and Codex call in every repository, the prompt report and budget, and the coverage matrix, and macfit only distributes its files; Govna keeps its process rules and may note which canon rules expect a harness gate, as information only; when the tool is installed, `govna audit` may read its coverage output and report canon gates that nothing enforces, as information and never as a failure, and the read stays optional and silent when the tool is absent; Govna never requires the tool, never reads its policy to decide anything, and writes no harness settings, so Govna alone, the tool alone, both, and neither each work; record the tool in `arch.md` `### Guidance, Not Enforcement` once it has a name; investigation only, with no implementation authorized.
