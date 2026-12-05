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

- IE30: Explore a larger canon trim: move the rules that guide one tool's use into that tool's output, as the adoption AC that audit emits already carries its own rules, and retire each matching `AGENTS.md` rule; start from the 2026-11 finding that rules added after an agent miss were broken again within two days, while a tool that refuses held; weigh which rules an agent needs before the first tool call, and measure the contract size before and after; keep each canon rule complete without any harness tool, and name no tool in the canon; investigation only, with no implementation authorized.

- IE31: Explore one `### Audit Adoption` rule: label a `force-sync` change that loosens an approval boundary, and do not treat it as a Director decision; in one 2026-12 funf audit the agent paused on the synced `### Agent Release` rules although the Director had nothing to choose; the label rule and the defer list already cover this, so act only if the extra pause recurs, which makes it a repeated workflow loop under `### Contract Integrity`.

- IE41: Explore giving Rust, Swift, and Terraform release the same guarantees as Go: prep changes only the files and content it planned, release detects changes between the approval prompt and staging, and the commit matches the captured candidate; Go has them only because Govna added them there first; assess each stack's validation and release sequence, and keep dry runs free of Git objects and Govna state.

- IE42: Make the Go `build.sh` take its no-package path when `go.mod` exists but no `.go` file does, as after `go mod init` before the first code; `_no_package` in `internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl` requires `go.mod` to be absent, so the build runs the Go steps, `go fmt ./...` prints `matched no packages` to stderr, and the build stops with the false message `go fmt found files that need formatting`, while `go vet` and `go test` would also exit 1; parle met this on 2026-12-04 and deleted its `go.mod` until its first code AC; without `go.mod`, `govna render` also cannot infer the stack or module path, so the audit review there needed `--stack go --module-path github.com/queone/parle`.

- IE43: Explore letting the adoption AC that `govna audit` emits ask whether to name a consultation tool in `## Project Rules`, without naming a tool, so a repository chooses before its first `consult`; the emitted AC cannot change, so emit the conditional scope up front or require a new emission; a prefilled `parle` section would reopen the v0.76.0 decision that Govna names no tool, since adapters change faster than the canon.

- IE44: Make `govna audit` warn about an `AGENTS.override.md` in an adopted repository, not fail: Codex reads it in place of `AGENTS.md` in the same directory, so a repository can pass audit while Codex follows other rules; the Codex docs present the file as a legitimate temporary override, so the Director may keep one on purpose; decide whether to check only the repository root or every directory.
