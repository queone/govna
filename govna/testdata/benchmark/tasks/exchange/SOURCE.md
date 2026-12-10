# Source of the exchange task

`starter/` is `parle` at commit `8151a30` (v0.4.1), the parent of commit `fc5d890`, which shipped the change this
task rebuilds as v0.5.0. Commit `7fe6201` (v0.5.1) fixed the defect the hidden check looks for.

The starter differs from `git archive 8151a30` only in these ways:

- These governance-only files are removed: `AGENTS.md`, `govna/README.md`, `govna/ac-template.md`,
  `govna/audit.md`, `govna/build-release.md`, `govna/development-cycle.md`, `govna/development-guidelines.md`, and
  `govna/roles.md`.
- `build.sh` is the one from `parle` commit `b237828` (canon v0.132.0), so every condition shares it.
- `plan.md` follows that `build.sh`'s layout: lines wrapped at 120 characters, with `### Deferred` and `### Open`
  added. Its `## Product Direction` section moved, unchanged, into `arch.md` right before `## Conventions`.
  No words changed.

`conditions/full/` holds `AGENTS.md` and the `govna/` governance docs from `parle` commit `b237828`: canon v0.132.0
with `parle`'s own `## Project Rules`.
