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

- IE30: Explore a larger canon trim: move the rules that guide one tool's use into that tool's output, as the adoption AC that audit emits already carries its own rules, and retire each matching `AGENTS.md` rule; start from the 2026-11 finding that rules added after an agent miss were broken again within two days, while a tool that refuses held; weigh which rules an agent needs before the first tool call, and measure the contract size before and after; investigation only, with no implementation authorized.

- IE31: Explore one `### Audit Adoption` rule: label a `force-sync` change that loosens an approval boundary, and do not treat it as a Director decision; in one 2026-12 funf audit the agent paused on the synced `### Agent Release` rules although the Director had nothing to choose; the label rule and the defer list already cover this, so act only if the extra pause recurs, which makes it a repeated workflow loop under `### Contract Integrity`.

- IE32: Explore how to skip the full `./build.sh` for a Markdown-only change pass without skipping a check that reads the changed file; `### Build Verification` exempts only an active AC document, so a one-line `plan.md` idea entry in 2026-12 ran the full Go build and tests although only the bare-identifier scan reads that file. Weigh a rule that names each exempt file, one at a time with evidence, against a fast docs-only mode in `build.sh`; in this repository Go tests read `AGENTS.md` and `govna/*.md`, and the set of files that tests read differs across repositories and grows with new tests, so a fixed docs-only list can drift and pass an edit that the full build rejects. Find a way for the build to know which checks read which files, so the exemption cannot fall behind.

- IE33: Explore an optional enforcement layer beside the agent-neutral canon, linked to IE30, from the mud agent's 2026-12-02 proposal: keep canon text agent-neutral; start with a coverage matrix that maps each canon hard gate (commits, GitHub writes, direct validation, delegation, session-entry facts, freeze) to its Claude Code and Codex backstop (agent version, hook event, covered tools, failure behavior, bypasses, recovery), then shrink each enforced rule to one line naming its backstop; weigh three configuration layers (public canon, repo guardrails, a private encrypted store such as gkit `lockbox`), a nod Touch ID signed-request gate that gkit `approval` checks under both CLIs (not trusted until the key binds to nod's code identity), approval hooks that deny on their own deadline and block on failure where the agent allows it, the `consult` cross-CLI review protocol as neutral canon with the script as adapter, and one shared map of the Claude and Codex user-level rules; bring two Director decisions: reopening `arch.md` `### Guidance, Not Enforcement` "Write no harness permission settings from any Govna command" if Govna would install hooks, and porting `consult`; investigation only, with no implementation authorized.
