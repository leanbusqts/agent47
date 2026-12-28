# RUNBOOK

Maintainer guide for `agent47`: checks, the policy mirror, releases, and diagnosis. [SPEC.md](SPEC.md) defines the behavior of every command, and [README.md](README.md) covers installation and basic use.

## Source layout

- `cmd/afs` — native CLI entrypoint
- `cmd/afstest`, `cmd/afsverify`, `cmd/afssmoke` — checkout, installed-artifact, and smoke verification
- `internal/analyze` — repository detection, static command evidence, and readiness analysis
- `internal/contextmap` — CodeGraph Lite generation, metadata, and freshness decisions
- `internal/initrepo` — safe repository initialization
- `internal/install`, `internal/doctor`, `internal/update` — lifecycle support
- `internal/templates` — embedded and filesystem template loaders
- `rules` — canonical rule catalog
- `templates/base` and `templates/bundles` — installed policy and rule payload

## Maintainer verification

After a fresh Git clone, initialize the pinned Bats dependency:

```bash
git submodule update --init --recursive
```

| Command | Checks |
|---|---|
| `make agents-check` | Policy headings, size budget, mirror, and maintainer-specific content |
| `make rules-check` | Rule schema, IDs, cross-references, and `AGENTS.md` anchors |
| `make rules-drift-check` | Canonical rules match their template copies |
| `make go-test` | All Go packages |
| `make go-build` | The `afs` binary; remove the resulting `afs` file afterwards |
| `make coverage` | 80% global and 65% per-package floors, the same as CI |
| `make lint-shell` | `shellcheck` over scripts and Bats tests |
| `make smoke-install` | A fresh isolated installation |
| `make test` | Policy and rule checks, checkout Bats tests, and installed-artifact scenarios |

`make test` does not include `make go-test`. Run a focused part of either suite with:

```bash
go run ./cmd/afstest tests/unit/map.bats
go run ./cmd/afsverify policy map-policy
```

Use temporary projects and the isolated verifier homes to test `afs init` and `afs map`. A globally installed `afs` may contain an older embedded payload, so build the candidate from the checkout.

## Secret scanning

SEC-global-025 applies to this repository. Maintainers install the hook separately in each clone. Neither the agent47 installer nor `afs init` modifies a target project's Git hooks.

Use the [Gitleaks 8.30.1 release](https://github.com/gitleaks/gitleaks/releases/tag/v8.30.1) for macOS or Linux on arm64 or x64. Download the corresponding tar.gz archive. For example, on Apple Silicon run the following from the repository root.

```bash
scripts/install-secret-hook "$HOME/Downloads/gitleaks_8.30.1_darwin_arm64.tar.gz"
.git/hooks/pre-commit
```

The installer verifies the pinned SHA-256 before extraction, then installs the scanner and hook under the default Git hooks directory. It refuses an existing hook, existing scanner or configured `core.hooksPath`. With custom hooks, have the hook owner integrate the staged scan in [scripts/pre-commit](scripts/pre-commit) and preserve the existing checks. On Windows use the same version of the official native executable with Git Bash and adapt the executable path. The automatic setup script supports macOS and Linux only.

The hook scans only staged changes, redacts values and fails if the scanner is missing. A failure requires removing sensitive content from the index and rotating exposed credentials. Never paste raw findings into logs or issues. To roll back a local installation, verify the hook against the tracked copy and the scanner against the verified archive, then move only those two files aside and restore the previous approved control.

The `secret-scan` CI job uses a pinned Linux x64 archive and read-only checkout. It scans incoming commits on pull requests and pushes, including merge differences, then scans the current tree. Manual runs and first pushes without a base scan the tree. This covers newly introduced secrets, including ones removed later in a pull request. Existing history requires a separate audit. The job runs the scanner locally on the runner with redaction and the built-in rules. It uploads no scan report.

After publishing CI and observing a successful run, the repository administrator must require `secret-scan` for `main` in branch protection or a ruleset. Verify GitHub Secret Scanning and Push Protection remain enabled. A failing workflow alone does not prevent a merge on an unprotected branch.

Gitleaks is an MIT-licensed maintainer tool. The official release binary avoids adding a Go runtime dependency or running a separate verification service. TruffleHog was the alternative considered. Review upstream maintenance and release checksums before changing the version. Update the pinned platform digests in the installer and CI together and test clean, staged, and rejected changes in a disposable repository.

## Policy and rule mirrors

`AGENTS.md` is one generic policy, identical for every project. This repository uses the same file that it distributes, so the policy must not mention this repository's documents, commands, or paths. Repository facts belong in `.agent47/context.md`, and maintainer instructions belong here.

- Edit `AGENTS.md` and `templates/base/AGENTS.md` in the same change. They must stay byte-identical.
- Edit a rule in `rules/` and copy it to its mirror under `templates/base/rules/` or `templates/bundles/<bundle>/rules/`. Bump `version` and `last_updated` in its metadata, and keep rule IDs stable.
- Keep the policy near 150 lines. The checker warns above 150 and fails above 180.
- `make go-test` fails if the base policy exceeds 40 KiB. Shorten rationales and examples first. Do not weaken a rule to save space.
- When a level-two heading changes, update `scripts/check-agents-md.sh`, `requiredSections` in `internal/doctor/service.go`, both independent heading lists in the tests, and every rule that cites the anchor.
- Policy changes go through a pull request with one platform-security and one platform-tooling reviewer.
- Review the policy when a bundle, a public command, a rule name, or template ownership changes.

Never run `afs init --force` in this checkout to refresh the mirrors. It would delete maintainer files under `rules/`, such as `rules/schema.json` and `rules/tests/`.

A rule's `refs` can hold two kinds of reference:

- `AGENTS.md#anchor` is always installed next to the rule and must match a real heading.
- A rule ID is a catalog cross-reference. It must exist in `rules/`, but it does not install the stack that it belongs to. For example, a base rule can cite `BE-001` in a project without the backend bundle.

## Refresh this repository's map

After structural changes, build the candidate and refresh the tracked map with it:

```bash
go build -o "${TMPDIR:-/tmp}/afs-candidate" ./cmd/afs
"${TMPDIR:-/tmp}/afs-candidate" map
```

Review the diff, including any truncation notice. If the command rejects the map as modified or unrecognized, find out why before considering `afs map --force`.

## Release

1. Move the Unreleased entries in [CHANGELOG.md](CHANGELOG.md) to the new version, and update `VERSION`.
2. Run every check in [Maintainer verification](#maintainer-verification).
3. Confirm the CI results for Linux, macOS, and Windows. Bats runs only on Unix.
4. Tag the release after CI passes on `main` for that commit. The release workflow requires that run and checks that the tag, `VERSION`, and changelog agree.

## Diagnosis

```bash
afs doctor
afs doctor --json
afs doctor --fail-on-warn
afs doctor --check-update
afs doctor --check-update-force
```

- Normal `doctor` runs do not access the network. `--check-update` opts into update resolution, and `--check-update-force` may fetch the tracked Git remote.
- With an update check, `--fail-on-warn` also fails for an unavailable or diverged update source.
- An `AGENTS missing section`, `unexpected section`, or `duplicate section` warning means that the installed template does not match the binary. Reinstall both with the platform installer: `./install.sh --force`, or `.\install.ps1 -Force` on Windows. This replaces the runtime templates, not the policy of any project.
- When `afs map` rejects a context, compare the file with Git history. `afs map --force` replaces only that file and discards manual edits.
- When `afs init` reports a recovery path, a concurrent edit prevented a safe rollback. Compare the retained backup with the current file before deleting either one.
- `Upgrade skipped` from the installer means that the installed launcher or templates differ from the source, even if both report the same version. Copy any local template changes, then replace the runtime with `./install.sh --force`, or `.\install.ps1 -Force` on Windows. The previous templates remain in a `templates.bak.*` directory in the runtime home.
- Upgrading the runtime does not migrate projects. To adopt the current policy in a project, run `afs init --force --preview`, review local changes and the `remove` list, and then decide whether to apply it.
- For non-interactive installation, use `./install.sh --non-interactive` or `.\install.ps1 -NonInteractive`.
