# Restore Terraform Support

## Purpose And Authority

- Use this report when preparing an authorized change to restore Terraform as a selectable CODE stack.
- Follow `AGENTS.md` `### AC-First Workflow` and `### Four-Phase Workflow` for implementation authority.
- Follow `arch.md` `## Stack Retirement And Restoration` for the repository-only product process.
- Treat the source snapshot as evidence of historical behavior.
- Reconcile recovered code with current interfaces before enabling support.

Note: writing this report does not retire Terraform. Its source pin describes a supported historical implementation,
not the current checkout's support status. Retirement and restoration each require their own settled acceptance criteria.
This report is a recovery map, not an archive or an automatically executable migration.

## Historical Report Location

- Preserve this completed guide in a preparatory documentation commit before deleting its live copy.
- Find the guide commit, historical path, and expected blob in current `arch.md` after retirement.
- Verify the retrieved guide against that blob before using its source inventory.
- Keep the guide commit distinct from the older implementation source commit below.
- Retain both commits and their reachable objects.
- Leave existing historical commits unchanged.

The current tree keeps the reusable process and compact retrieval index after retirement.
This guide carries no self-referential commit pin; the index identifies its final committed content.

## Pinned Source

| Field | Value |
|---|---|
| Repository | `github.com/queone/govna` |
| Release | `v0.91.0` |
| Full commit | `d363088e75a195ca9e459997197134b0f627118e` |
| Git tree | `0f058567dfdfd3708a832898d12bee3265e6973a` |
| Embedded canon | `v0.128.0` |
| Inventory inspection | `2026-12-08` |

- Retain the commit and its reachable objects in repository history.
- Verify the commit and tree before extracting files.
- Stop when the pinned objects are unavailable.
- Recover the exact objects from a trusted copy before continuing.

```bash
source_commit=d363088e75a195ca9e459997197134b0f627118e
git cat-file -e "$source_commit^{commit}"
git rev-parse "$source_commit^{tree}"
```

Expected tree: `0f058567dfdfd3708a832898d12bee3265e6973a`.
A branch name, a mutable tag, or the latest checkout does not replace this identity.

## Stack-Owned Assets

| Path at the pinned commit | Git blob |
|---|---|
| `internal/canon/assets/overlays/code/stacks/terraform/build.sh.tmpl` | `916520bf1fab83c01e1e8331e4b1dd4a61d9a529` |
| `internal/canon/assets/stack-ignores/terraform.txt` | `f5ada0a85ba7c5981ada7d3eae7fe220bf10673a` |
| `internal/canon/assets/profile/children/pins/terraform.md` | `0d39b7dd0ce0ea2ae70cb59ef3e9eef8f26ece4a` |

- Extract stack-owned assets into an external comparison directory.
- Verify each extracted asset against its Git blob above.
- Copy an asset into the active checkout only within the restoration change's scope.

```bash
source_commit=d363088e75a195ca9e459997197134b0f627118e
recovery_root=$(mktemp -d -t govna-terraform.XXXXXXXXXX)
for path in \
  internal/canon/assets/overlays/code/stacks/terraform/build.sh.tmpl \
  internal/canon/assets/stack-ignores/terraform.txt \
  internal/canon/assets/profile/children/pins/terraform.md
do
  git cat-file -e "$source_commit:$path" || exit 1
  mkdir -p "$recovery_root/$(dirname "$path")" || exit 1
  git show "$source_commit:$path" > "$recovery_root/$path" || exit 1
  git hash-object "$recovery_root/$path" || exit 1
done
```

These commands create comparison copies, not a second source archive. The output hashes must match the table.
The historical template contains shared-block placeholders; it is not a runnable rendered `build.sh`.

## Integration Map

- Read each pinned integration before changing its current counterpart.
- Port only the Terraform behavior needed by the restoration criteria.
- Preserve unrelated changes in every shared file.

| Surface | Pinned paths and entry points | Restoration obligation |
|---|---|---|
| Registration | `internal/canon/canon.go`: `SupportedStackChoices`, `Stacks`, `CanonicalStack` | Restore selection and aliases consistently. |
| Embedding and ignores | `internal/canon/canon.go`: `Render`, `RenderChild`, `sectionFor` | Restore the overlay, ignore section, and child render. |
| Utility profile | `internal/canon/canon.go`: `CanHaveUtilities`, `profileValues` | Keep Terraform without installable-utility rules. |
| Consumer identity | `internal/repository/repository.go`: `Flavor`, `Stack`, `HasUtility` | Recognize regular Terraform evidence without converting unrelated repositories. |
| Render inference | `internal/render/render.go`: `resolveFlavor`, `inferStack`, `runChildFiles` | Cover inferred, explicit, metadata-selected, and child requests. |
| Adoption | `internal/apply/apply.go`: `Run`, `runChild` | Cover new adoption, reapplication, and parent/child registration. |
| Audit | `internal/audit/audit.go`: `inspect`, `stackManifestReachable` | Restore stack selection and repository-check inference. |
| Removal | `internal/remove/remove.go`: `Run`, child routes | Preserve guarded removal and repository-owned content. |
| Profile updates | `internal/emission/profile.go` | Review parent-profile rendering and emitted instructions. |
| CLI documentation | `cmd/govna/main.go`, `README.md` | Restore selectable-stack claims only when behavior exists. |
| Specification | `govna/canon-spec.md`: stack selection, Release Command, Terraform, What prep does | Restore exact governing claims and their behavioral tests. |
| Architecture | `arch.md`: detection, validation inference, profile boundaries | Describe the restored behavior and consumer transition. |
| Generated evidence | `internal/canon/testdata/render-golden.txt`, `govna/canon-baseline.txt`, `govna/metadata.txt` | Regenerate through current canon rendering. |

`internal/render` has its own inference helpers in this snapshot. Updating only `internal/repository` leaves a gap.
The historical detector checks `go.mod`, `.terraform.lock.hcl`, `Cargo.toml`, and `Package.swift` in that order,
then regular root `*.tf` files. The restoration change must settle any current mixed-manifest policy explicitly.

## Shared Dependencies

- Reuse the current shared Bash fragments when restoring the adapter.
- Compare historical placeholder and hook interfaces before porting the template.
- Preserve shared behavior for Go, Rust, Swift, and DOC.
- Keep repository-only restoration instructions out of rendered consumer files.

| Placeholder | Historical shared asset |
|---|---|
| `{{BARE_ID_SCAN}}` | `internal/canon/assets/build-scan/bare-id-scan.sh` |
| `{{PLAN_CHECK}}` | `internal/canon/assets/build-scan/plan-check.sh` |
| `{{CHANGELOG_CHECKS}}` | `internal/canon/assets/build-scan/changelog.sh` |
| `{{AC_CLEANUP}}` | `internal/canon/assets/build-scan/ac-cleanup.sh` |
| `{{RELEASE_CORE}}` | `internal/canon/assets/build-scan/release-core.sh` |

The template also contains child-registry handling, local-module override detection, presentation helpers,
and Markdown-only validation. It defines `_release_stack_validate`, `_release_stack_sequence`,
`_release_stack_after_commit`, `_release_stack_tag`, `_release_validate_prepared`, `_rel_choose_branch_push`,
`_prep_apply_version_bump`, and `_failure` for the shared release core.

## Historical Behavior To Recover

- Require Bash 5.0 or later before running the adapter.
- Infer Terraform from regular `.terraform.lock.hcl` or root `.tf` files.
- Keep metadata-selected and explicit stack selection consistent with inference.
- Run declared children before a full parent build.
- Require child build tooling to match its parent's copy.
- Run `terraform fmt -check -recursive` before module validation.
- Discover module directories from `.tf` files outside `.terraform/` and `node_modules/`.
- Run `terraform init -backend=false -input=false` in each module directory.
- Run `terraform validate` after initialization.
- Run `tflint --recursive` when `tflint` is available.
- Reject scoped target builds.
- Keep Markdown-only builds independent of the Terraform toolchain.
- Keep `.terraform/`, state files, state backups, and `.tfvars` files ignored.
- Preserve `.terraform.lock.hcl` as trackable content.
- Derive ordinary Terraform release versions from Git tags.
- Preserve the adapter's optional Go `programVersion` and `TemplateVersion` compatibility targets.
- Validate planned release metadata before prep's first build or write.
- Capture prep before its pre-check build and after its post-check build.
- Permit root and nested `.terraform.lock.hcl` changes without requiring them.
- Verify every other changed path against the planned transformations.
- Keep dry runs free of Git objects.
- Keep temporary state outside the resolved worktree.
- Refuse prep and release when a local module source resolves to a declared child.
- Preserve exact candidate, staged-tree, commit-message, clean-tree, retry, and tag-target verification.
- Keep CODE release tags lightweight.
- Set the branch upstream on its first push.

Note: `terraform fmt -check` is read-only. `terraform init` can change lockfiles and working data.
The optional Go version targets are implemented compatibility behavior, not a requirement to add Go code to a consumer.
The snapshot contains no Terraform utility-install step or Rust validation-token protocol.

## Behavioral Proof Map

- Recover Terraform cases from shared tests before removing their historical profile entries.
- Restore regression cases alongside each governing claim.
- Require a failing result when a tested safety guard is removed.
- Run the current canonical `./build.sh` after authorized implementation changes.
- Use `govna/canon-maintenance.md` `## Candidate-canon review` for the required consumer-equivalent verification.

| Requirement | Pinned verification sources |
|---|---|
| Selection and unsupported-stack boundaries | `internal/repository/repository_test.go`, `internal/render/render_test.go`, `internal/canon/canon_test.go` |
| Adoption and guarded removal | `internal/apply/apply_test.go`, `internal/remove/remove_test.go` |
| Audit, parents, and adoption instructions | `internal/audit/audit_test.go`, `internal/audit/references_test.go` |
| Command/spec parity | `internal/buildtest/build_test.go`: `TestSupportedProfileCommandParity` |
| Terraform fixtures | `internal/buildtest/build_test.go`: `markdownModeProfiles`, `fakeTerraformPath`, `nonGoReleaseProfiles` |
| Children and overrides | `internal/buildtest/build_test.go`: `TestChildOverrideChecksNameTheChild`, `TestChildOverrideChecksGuardOnlyPrepAndRelease` |
| Shared CHANGELOG and cleanup | `internal/buildtest/changelog_test.go`, `internal/buildtest/ac_cleanup_test.go` |
| Markdown and plan checks | `internal/buildtest/build_test.go`, `internal/buildtest/plan_check_test.go` |
| Candidate and commit guards | `internal/buildtest/release_core_test.go`: `TestReleaseCoreRejectsCorruptedResults`, `TestReleaseCoreCandidateAndRetry` |
| Prep transformations and optional locks | `internal/buildtest/release_core_test.go`: `TestPrepCoreRejectsUnplannedChanges`, `TestPrepOptionalLockfiles` |
| Temporary roots and refusal cleanup | `internal/buildtest/release_core_test.go`: `TestPrepAndReleaseKeepTemporaryStateOutsideWorktree`, `TestPrepRefusalCleansTemporaryState` |
| Dry-run Git integrity | `internal/buildtest/release_core_test.go`: `TestPrepDryRunWritesNoGitObjectsPerStack` |
| Deterministic rendering | `internal/render/render_test.go`: `TestRenderGoldenManifest` |

Registered-stack loops can silently stop exercising Terraform when the registry entry disappears.
This map preserves the specific fixture and behavior sources an agent must recover.
Fixture toolchains and local Git remotes prove command routing and safety behavior; they do not replace an explicitly
scoped real-toolchain acceptance test when the restoration change requires one.

## Existing Consumers And Adoption

- Identify an adopted consumer through `govna/metadata.txt` before considering manifest inference.
- Inventory parent and child profiles separately.
- Record each known consumer's canon version, local modifications, preserve registry, and repository check.
- Record unavailable consumers as unknown.
- Preserve installed consumer files during source-only retirement.
- Specify every retired-stack command outcome in the retirement change.
- Specify how an existing consumer resumes updates in the restoration change.
- Test command refusals before any consumer write.
- Test modified, preserved, linked, and malformed consumer states.
- Require separate authorization for changes inside an actual consumer repository.

No Terraform consumer metadata was found in the available local code checkouts on `2026-12-08`.
This is a bounded local inventory, not evidence that no external or unavailable consumer exists.
The snapshot's `govna rm` renders the selected live canon before classifying files.
The settled retirement policy refuses Terraform `apply`, `audit`, `render`, and `rm`, including applicable child
variants, before writes. No removal-only renderer remains in the current executable.
Installed consumer files and self-contained build tooling remain unchanged.
The current executable must never silently relabel a Terraform consumer as Go or DOC.

For guarded removal, build a separate executable from the pinned supporting commit without replacing the current
executable. With Go 1.27.2 or a compatible newer toolchain, `go install` can retrieve the pinned module and place the older binary outside the
usual executable directory:

```bash
recovery_bin=$(mktemp -d -t govna-terraform-bin.XXXXXXXXXX)
GOBIN="$recovery_bin" go install github.com/queone/govna/cmd/govna@d363088e75a195ca9e459997197134b0f627118e
"$recovery_bin/govna" version
```

Verify executable `v0.91.0` and canon `v0.128.0` before use.
Run the separate executable's `rm` command only within an authorized consumer-removal workflow.
It prepares guarded removal instructions; it does not authorize or perform consumer deletion.
A source checkout at the same full commit also permits compilation to a separate output path.

## Restoration Completion

- Resolve the retirement-era compatibility policy against the current product contract.
- Restore selection, rendering, adoption, audit, removal, and child behavior together.
- Regenerate baselines and profile manifests using the restored current renderer.
- Advance the embedded canon version for the restored file set.
- Verify remaining supported stacks and DOC retain their behavior.
- Record verification gaps without treating unrun live-tool checks as passing.
- Retain this source pin when recording any later retirement snapshot.

The repeatable product process is documented in `arch.md` `## Stack Retirement And Restoration`.
