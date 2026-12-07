# CODE Overlay

This overlay owns code-repo artifacts and rules only. Not rendered to consumers itself — maintainer-facing documentation of the template source.

Current concrete templates live under `files/`, stack-specific build tooling under `stacks/<name>/`.

Profile text lives under `../../profile/`: the child-repository rules render only for a parent that declares a child, and the validation-token rules only for Rust. Text that only maintains the canon belongs in no asset.

Current contents (`files/`):

- `.gitignore`
- `arch.md`
- `CHANGELOG.md`
- `govna/ac-template.md`
- `govna/build-release.md`
- `govna/development-cycle.md`
- `govna/development-guidelines.md`
- `govna/audit.md`
- `govna/metadata.txt`
- `govna/README.md`
- `govna/roles.md`
- `plan.md`
- `README.md`

Stack overlays (`stacks/<name>/build.sh.tmpl`, first-class: Go, Rust, Swift, Terraform) carry the rest of the pipeline inline and require no external govna tools. Go CODE builds validate every utility's help output against the canon CLI help standard. Rust CODE builds validate independent utility declarations and compiled `--version` output. Swift CODE builds require Swift 6 and a root `Package.swift`. A Go repository with no `.go` file that Git lists, with or without `go.mod`, and a Rust or Swift repository with no root manifest (`Cargo.toml` or `Package.swift`) and no `.rs` or `.swift` file that Git lists, has no package yet: build, prep, and release skip the stack steps and the toolchain check, print one notice, and run every other check. Stack source files without the manifest still fail the build. All require Bash 5.0 or later and stop an older Bash, such as the macOS system Bash, with an install hint.

See `plan.md` for future overlay improvements.
