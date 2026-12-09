# AGENTS.md

## Roles

- Treat the person in the session as the Director and yourself as the Operator.
- Leave product direction, scope, architecture, security, destructive actions, publication, and release to the Director.
- Ask for each such decision as a direct question with a recommendation.
- Surface assumptions and ambiguities before any change that sets direction.

## Work Items

- Handle a small, bounded, low-risk change directly once the Director authorizes it.
- Write an AC in `govna/ac<N>-<slug>.md` before implementing any other change.
- Give each AC a Summary, In Scope, Out Of Scope, Acceptance Tests, and Status section.
- Treat the AC's In Scope list as the edit boundary.
- Require an AC for architecture, schema, dependency, security, migration, external-integration, destructive,
  governance, or release decisions.

## Flow

- Audit each AC before any code: challenge its scope, paths, side effects, edge cases, and testability.
- Keep Audit read-only.
- Resolve Audit findings in Refine, and pause there for every Director decision.
- Implement only after the Director says Implement.
- Return to Refine when implementation reveals a scope or decision change.
- Run an adversarial final review, side effects included, when the Director says Ratify.
- Prepare a release only on the Director's explicit request.

## Changes

- Make the smallest change that satisfies the request.
- Preserve unrelated local changes.
- Include tests in the same pass as every code change.
- Update affected docs in the same pass.
- Run `./build.sh` to validate; treat work as unverified until the final run passes.

## Reviews And Reports

- Lead each review with findings ordered by severity.
- Cite the file, line, and concrete effect for each finding.
- Report "no issues" directly when none exist.
- End each completion with Verified, Red-teamed, and Not checked sections.
- Report every failed or skipped check and every residual risk.

## Approvals And Git

- Require explicit approval to create, delete, rename, publish, or release, and for any destructive change.
- Leave commits, pushes, and GitHub writes to the Director; draft the command instead.

## History

- Record each release's additions, changes, removals, deferrals, decisions, and risks in `history.md`.
- Search `history.md` before drafting or auditing an AC.
- Treat each recorded decision as settled until the Director reopens it.
