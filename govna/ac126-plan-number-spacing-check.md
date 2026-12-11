# AC126 plan.md records its highest IE number; build fails on a reused number or missing blank line

## Summary

`plan.md` now carries a `Highest IE number used: N` line, and each new item raises it, so a new idea cannot take a number that an earlier idea used.
The build fails when an item's number is above the line, when two items share a number, when an uncommitted new item's number is not above the committed line, and when two adjacent items lack exactly one blank line between them.
An IE item is one numbered idea entry in `plan.md`.
Canon is the set of governance files that Govna installs in each repository.
Audit and apply add the line for adopters.

The line replaces git history as the number source.
In this repository, five of 51 item numbers were filed and shipped in one uncommitted batch, so no commit ever held them.

## In Scope

### The line

- `internal/canon/assets/overlays/code/files/plan.md.tmpl` and `internal/canon/assets/overlays/doc/files/plan.md.tmpl`: add `Highest IE number used: 0` in `## Ideas To Explore`, above `### Deferred`.
- `plan.md`: add `Highest IE number used: 53` in the same place.
  IE52 points to this AC, and prep removes that item.

### Notes rules

- `internal/canon/assets/overlays/code/files/govna/development-cycle.md.tmpl`, `internal/canon/assets/overlays/doc/files/govna/editing-cycle.md.tmpl`, and `govna/development-cycle.md`: in `## Notes`, replace `- Number IE items sequentially.` with the four rules below.
  Each rule is consumer text, because every adopting repository's agent numbers IE items.

```
- Write one `Highest IE number used: <N>` line in `## Ideas To Explore`, above `### Deferred`.
- Number each new IE item one above the `Highest IE number used` number.
- Raise the `Highest IE number used` number to each new IE item's number.
- Keep the `Highest IE number used` number when an IE item leaves `plan.md`.
```

### Build check

- `internal/canon/assets/build-scan/plan-check.sh`, and the same block in root `build.sh`: add the findings below in the existing `plan.md:<line>: <problem>; <recovery>` form.
  - Line: fail when `## Ideas To Explore` does not hold exactly one `Highest IE number used: <N>` line above `### Deferred`.
  - Above the line: fail on an IE item whose number is above the line's number.
  - Duplicate: fail on an IE item whose number an earlier item in the file holds.
  - Spacing: fail on an IE item that lacks exactly one blank line between it and the adjacent item above.
    `govna/canon-spec.md` `## IE spacing` defines an item and an adjacent pair.
  - Lowered: fail when the line's number is below the number of the line in the `plan.md` at `HEAD`.
  - Reuse: fail on an IE item whose number the `plan.md` at `HEAD` lacks, unless the number is above the number of the line at `HEAD`.
    The recovery says to number the item one above the line and to raise the line.
- Read the file at `HEAD` with one `git show HEAD:./plan.md`, with lazy fetching disabled through `GIT_NO_LAZY_FETCH=1`.
- Skip the lowered and reuse findings, with no git error in the output, outside a git work tree, when git cannot read the file at `HEAD`, and when that file holds no line.
- Treat no line in fenced code as an IE item or as the line.
- Pass a `plan.md` that holds the line and no IE item.
- Keep the step heading, the pass line, and every existing finding unchanged.
- `internal/canon/assets/overlays/code/stacks/go/build.sh.tmpl` and root `build.sh`: Go prep runs the `plan.md` check right after the Markdown identifier scan, before any write, including under `--dry-run`.

### Audit and apply

- `internal/canon/plan.go`: `PlanProblems` gains the line, above-the-line, and duplicate findings with the build check's text, so audit flags them as `plan_layout` and apply stops before it writes a `plan.md` with a duplicate number.
  `ConformPlan` adds a missing line above `### Deferred` with the highest IE item number in the file, or `0` with no item.
- `internal/canon/ideas.go`: `SpaceIdeas` treats no line in fenced code as an IE item.
- `internal/audit/audit.go`: the `### plan.md layout to conform` item and its acceptance test name the added line, its source, and the new number for the later item of each duplicate number.
  `ideaSpacingCheck` treats no line in fenced code as an IE item.
- `internal/canon/assets/overlays/code/files/govna/audit.md.tmpl`, `internal/canon/assets/overlays/doc/files/govna/audit.md.tmpl`, and `govna/audit.md`: add the four rules below after the `### plan.md layout to conform` rule, and except the added line and a renumbered label from the keep-every-word rule.
  Each rule is consumer text, because every adopting repository's agent runs the adoption step.

```
- Add a missing `Highest IE number used` line to that `plan.md`, above `### Deferred`.
- Set that line's number to the highest IE number in `plan.md` or in `git log --all -m -p -- plan.md`.
- Renumber the later item of each duplicate IE number one above that line's number.
- Raise that line's number to each renumbered item's number.
```

### Intentional differences

- Each adopter's next audit reports `plan.md` as conform work until it holds the line.
- An adopter whose `plan.md` holds a duplicate number must renumber one item: apply writes no file, and the adoption step names the renumber.
- An adopter whose committed `plan.md` holds a spacing defect fails its build after it takes this canon; audit lists that defect as adoption work.
- A restored idea, removed in an earlier commit, takes a new number.
- Apply no longer adds blank lines between IE-shaped lines inside fenced code.

### Known limits

- The check passes a new idea written over an existing item in place.
- Two branches can each take the same number and merge with no finding.
- A committed `git revert` can lower the line.
- `govna apply` seeds the line from the file alone, so a shipped number above every live item needs a hand correction.
- A DOC repository runs the check only at prep, so a number reused in a commit made before prep passes when the line was not raised.

### Documents

- `govna/canon-spec.md`: `## plan.md Check` gains one rule for each new finding, the `HEAD` read, the skip cases, and the fenced-code rule.
  `## plan.md layout` narrows its trigger to a finding other than IE spacing or a comparison with `HEAD`, and says that conforming adds the line.
  `## IE spacing` says that no line in fenced code is an IE item.
  `## What prep does` says that Go prep runs the `plan.md` check after the identifier scan.
- `README.md`: the apply and audit paragraphs name the added line, and the audit sentence on the `plan.md` check takes the narrowed trigger.

### Tests

- `internal/buildtest/plan_check_test.go`: the build check and Go prep cases in `## Acceptance Tests`; every existing fixture gains the line.
- `internal/buildtest/build_test.go`: one binding in `TestSupportedProfileCommandParity` for each new `## plan.md Check` rule and for the Go prep rule.
- `internal/canon/plan_test.go` and `internal/canon/ideas_test.go`: the Go check, conform, and fenced-code cases.
- `internal/canon/canon_test.go` and `internal/audit/audit_test.go`: `movedPlanRules` carries the four rules.
- `internal/audit/plan_layout_test.go` and `internal/apply/apply_test.go`: the audit and apply cases.

### Canon version v0.135.0

- `internal/canon/canon.go`, `govna/metadata.txt`, `govna/canon-baseline.txt`, and `internal/canon/testdata/render-golden.txt`.

## Out Of Scope

- `internal/apply/apply.go` keeps its code: its pre-write stop already acts on every `PlanProblems` finding.
- Prep's sweep keeps its behavior: it removes shipped items and leaves the line.
- Rust and Swift prep keep their steps: each runs the check through its build.
- The frozen cycle-document copies under `govna/testdata/benchmark/` keep the old rule.
- No existing IE item in this repository is renumbered.

## Acceptance Tests

**AT1** [Automated] [Pre-release gate] — Every profile's rendered cycle document holds each of the four rules once under `## Notes`: `TestRenderedIESpacingRuleLivesInSyncedFiles` passes with them in `movedPlanRules`, and `rg -F "Number IE items sequentially" internal/canon/assets govna/development-cycle.md` prints nothing.

**AT2** [Automated] [Pre-release gate] — Every profile's rendered `plan.md` holds `Highest IE number used: 0` above `### Deferred` and passes its own build check: a render test in `internal/canon`, and the rendered-stub pass case in `TestRenderedPlanCheckPerStack`.

**AT3** [Automated] [Pre-release gate] — Every stack's full build, `--markdown` build, and DOC prep fail on each defect below. Each case is a `plan.md` with only that defect, and the test asserts the finding's line number and problem text: no line; two lines; an item above the line; two items with one number; adjacent items with no blank line; adjacent items with two blank lines.

**AT4** [Automated] [Pre-release gate] — The same runs pass on: adjacent items with one blank line; the line with no item; two adjacent IE-shaped lines inside fenced code.

**AT5** [Automated] [Pre-release gate] — A new per-stack test commits a `plan.md` with line number 3 and items 1 and 2, then checks uncommitted changes. A new item 3 fails with the reuse finding. A new item 4 with the line raised to 4 passes. The line lowered to 2 fails with the lowered finding. Item 1 reworded passes. Item 2 removed, with the line kept, passes.

**AT6** [Automated] [Pre-release gate] — In the same test, a `plan.md` with a new item passes outside a git work tree and in a repository whose committed `plan.md` holds no line, and neither output holds `fatal:`.

**AT7** [Automated] [Pre-release gate] — Go `prep --dry-run`, in the rendered Go script and root `build.sh`, fails on an item above the line with that finding and writes no file.

**AT8** [Automated] [Pre-release gate] — `PlanProblems` reports the line, above-the-line, and duplicate findings with the same text as the build check for the same input. `ConformPlan` adds the line with the highest item number, or `0` with no item, above `### Deferred`, and its output has no finding.

**AT9** [Automated] [Pre-release gate] — `govna apply` writes no file for a `plan.md` with a duplicate number and names that line, and it adds the line to an existing `plan.md` that lacks one.

**AT10** [Automated] [Pre-release gate] — `govna audit` reports a `plan.md` without the line as `plan_layout`, and the emitted AC names the added line, its source, and the duplicate renumber.

**AT11** [Automated] [Pre-release gate] — `SpaceIdeas` returns a `plan.md` with two adjacent IE-shaped lines in fenced code unchanged, and `ideaSpacingCheck` exits `0` on it.

**AT12** [Automated] [Pre-release gate] — Every rendered build script and root `build.sh` carry the same check block: `TestPlanCheckIsSharedByEveryScript` passes.

**AT13** [Automated] [Pre-release gate] — `TestSupportedProfileCommandParity` fails when the spec lacks any new binding's claim, the rendered script lacks its implementation text, or its named regression test is absent.

**AT14** [Automated] [Pre-release gate] — `./build.sh` passes in this repository with canon v0.135.0 in `internal/canon/canon.go`, `govna/metadata.txt`, and `govna/canon-baseline.txt`, with a regenerated `internal/canon/testdata/render-golden.txt`, and with `Highest IE number used: 53` in `plan.md`.

## Status

`PENDING` — awaiting user authorization to begin implementation.
