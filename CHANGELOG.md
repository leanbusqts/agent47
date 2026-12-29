# CHANGELOG
## [Unreleased]

## [2.2.0] - 2026-12-29

### Added
- `--help` and `-h` print the help and exit 0, alone or after any public command. The command does not run.

### Changed
- `afs help` explains what each command does and which ones write files, and gives the recommended order to set up a repository.

### Fixed
- The help and README now state that `afs init --force` also replaces `AGENTS.md`. The help also warns that it deletes custom files in the directories it replaces or removes.

## [2.1.1] - 2026-12-29

### Removed
- Removed the internal review notes in `agent-finding.md` and their link from the README. The CLI, policy, and rules are unchanged.

## [2.1.0] - 2026-12-28

### Added
- Added a repository-only Gitleaks pre-commit installer and a separate CI job for incoming commits and the checked-out tree. Neither changes projects initialized with `afs`.
- `afs map` now infers `go test ./...`, `cargo test`, `pytest`, and Gradle wrapper test commands from root manifests when no test target or script is declared. Each command shows its evidence and whether it is declared or inferred. `afs` still never runs them.
- `afs analyze --deep` recognizes documented `cargo test`, `pytest`, and Gradle wrapper test commands when the matching root files exist.
- `make rules-check` rejects rule references to missing `AGENTS.md` sections.

- Repositories that combine `backend` with `frontend`, or `backend` with `cli`, now receive the rules for both types. The same pairs work with `--bundle`.
- Gradle and Maven projects that use Spring are detected as `backend`.

### Changed
- Replaced the installed `AGENTS.md` with one generic, shorter policy. It keeps critical rules always visible, loads detailed rules on demand, works as a single agent unless the user asks for orchestration, uses test-driven development, and requires evidence before completion. Existing projects keep their current policy until they migrate explicitly.
- Retired the policy metadata header and every `[AG-NNN]` identifier. Use the section names instead: Permissions for approvals, dependencies, and Git; Load Context On Demand for rules and the map; Test-Driven Development for test order; and Verification for checks and rollback. Rule IDs in `rules/*.yaml` and diagnostic IDs are unchanged.
- `afs doctor` compares complete section headings and also warns about duplicate or unexpected ones.
- Shortened rationales and examples in the base rules. Bug fixes start with a regression test. The base policy is now limited to 40 KiB.
- Gave each fact in the project documentation a single owner.

### Fixed
- Aligned static Go and Gradle evidence in map and deep analysis. Cleanup targets no longer count as tests, and declared targets such as `go-test-unit` take precedence over inference.
- Corrected stack selection for React Native, invalid Node executable declarations, commented build configuration, and Android build-tool dependencies.
- Installing without `--force` no longer records a new version over an older runtime. When the installed launcher or templates differ from the source, the installer keeps the whole runtime, including `VERSION` and legacy helpers, and reports the skipped upgrade with the command to replace it. Update instructions now include `--force` or `-Force`. If you upgraded without `--force` before, run the installer again to check for older files.
- `afs init --bundle cli --bundle monorepo-tooling` no longer fails at random. Both monorepo aliases and either argument order produce the same plan.
- A generic `src/`, `app/`, or `pages/` directory no longer makes a repository `frontend`, and a Gradle build alone no longer makes it `mobile`. Detection now needs evidence such as a UI framework or an Android plugin.
- `afs analyze` lists only evidence that exists in the repository.
- `--exclude-bundle` is applied before the fallback to the base bundle, so it can settle a conflict between detected types. Init no longer warns about a base-only fallback when an explicit bundle or an exclusion settled it.
- The installed policy no longer contains a maintainer path, agent47-specific commands, or references that `afs analyze --deep` reports as stale in a new project.
- `afs map` keeps listing rules selected with `afs init --bundle` after a refresh, in a separate group when the repository shows no evidence that they apply.
- `afs map` and `afs analyze` no longer skip nested source directories named `templates`; only a root `templates/` payload is excluded.
- Makefile variables, `define` bodies, and package scripts without a string command are no longer reported as commands.

## [2.0.4] - 2026-10-01

### Changed
- Added proportional analysis, reversible-decision, and completion-boundary guardrails so agents stop exploring hypothetical alternatives once a compliant path is clear and do not expand completed tasks into unrelated work.

## [2.0.3] - 2026-10-01

### Changed
- Restored a compact, pragmatic engineering-principles contract to generated `AGENTS.md` policies, covering SOLID, DRY, KISS, YAGNI, composition over inheritance, least surprise, and evidence-based optimization.

## [2.0.2] - 2026-09-29

### Fixed
- Distinguished read-only init output (`Preview`) from an applying init plan (`Plan`) so normal and forced initialization no longer appear to be dry runs.

## [2.0.1] - 2026-09-29

### Fixed
- Restored the pinned Bats submodule contract so clean checkouts can run the shell test suite.
- Made Git update fixtures independent of the host's default branch and made file URLs, path comparisons, golden output, permissions, and temporary working-directory tests portable on Windows.
- Stopped Windows smoke and installed-artifact fixtures from pre-creating an unowned runtime home, preserving the installer's ownership boundary while allowing clean installs.
- Rejected atomic file replacement when the destination is a directory on every platform.
- Raised the source-build baseline to Go 1.26 so binaries run on current macOS ARM64 runners without the obsolete-linker `LC_UUID` failure.
- Made `afs uninstall` complete safely on Windows by deferring final removal of the running managed executable until the parent process exits.

### Changed
- Added a reproducible `make coverage` gate, expanded CodeGraph Lite helper coverage, and kept the 80% global and 65% per-package floors.
- Limited full CI to `main`, pull requests targeting `main`, and manual runs; release tags now receive a focused tag/version/changelog consistency check instead of duplicating the full matrix.
- Kept Bats checkout tests on Unix runners while retaining Go and installed-lifecycle coverage on Windows.

## [2.0.0] - 2026-09-28

### Added
- Added `afs init` with deterministic previews, explicit bundle selection, non-interactive application, symlink checks, staged writes, and rollback.
- Added bounded `afs analyze --deep` agent-readiness auditing with project-local policy discovery and stable findings.
- Added `afs map [--force]` and generated `.agent47/context.md` as a bounded CodeGraph Lite with deterministic structural freshness, body-integrity protection, and safe single-file replacement.
- Added declarative Harness Lite guidance so agents refresh and load repository context automatically for non-trivial code tasks while preserving source and policy authority.

### Fixed
- Scoped the root binary ignore rule to `/afs` so the native `cmd/afs` entrypoint is versioned instead of being silently ignored.
- Added signal-aware cancellation and transactional rollback, shared one bounded repository inventory across analysis phases, and surfaced traversal/policy warnings consistently.
- Hardened runtime ownership, install, rollback, and uninstall so unsafe or symlinked homes are rejected, user-owned entries and modified backups are preserved, and lifecycle errors are no longer hidden.
- Hardened `afs init` against symlink swaps and concurrent modification while preserving exact pre-run content during safe rollback.
- Bounded repository traversal, manifest reads, and deep-audit output; strengthened secret redaction and config parsing; removed directory, code-syntax, historical, and placeholder false positives; and made readiness claims and structured conflicts affect the reported state.
- Routed usage diagnostics and warnings to stderr, rejected extra arguments for argumentless commands, made update warnings honor `doctor --fail-on-warn`, surfaced policy conflicts in init previews, and added manifest/rule-drift enforcement to tests and CI.

### Changed
- Reduced the public CLI to `help`, `version`, `analyze`, `map`, `init`, `doctor`, and `uninstall`.
- Reduced the generated repository contract to `AGENTS.md`, applicable known `rules/*.yaml`, and generated `.agent47/context.md`.
- Simplified `afs init` by removing interactive confirmation and `--yes`; `--preview` is now the single inspection boundary before applying a plan.
- Added versioned `afs doctor --json` output and clarified source-install prerequisites and JSON compatibility guarantees.
- Made `afs init --force` the single legacy migration path: it transactionally replaces `rules/`, removes `skills/` and `prompts/`, and deletes the known legacy task-spec files while preserving unrelated project content.
- Extended init's transaction to create missing `.agent47/context.md`; normal and forced init preserve any existing context, while `afs map --force` remains the only replacement path.
- Updated the base agent policy to use native conversational planning, prefer the strongest internal reasoning language available, and preserve the requested output language.

### Removed
- Removed the completed `agent47-lite-spec-plan.md`; `SPEC.md`, `RUNBOOK.md`, `SNAPSHOT.md`, and `README.md` now carry the active product and operational contract without a duplicate implementation plan.
- Removed `add-agent`, prompt helpers, helper executables, bundled skills, skill indexes, prompt templates, and task-spec scaffolding.

## [1.3.4] - 2026-06-02
### Fixed
- Fixed `afs version` and `afs doctor` so installed runtimes no longer read a `VERSION` file from the current working directory when no checkout repo root applies.
- Fixed checkout-driven installs so `./install.sh` publishes the current repo `VERSION` when the repo launcher executes `go run` from a temporary binary outside the checkout.

## [1.3.3] - 2026-06-02
### Fixed
- Fixed the `afs` entrypoint to derive runtime config from `os.Executable()` instead of `os.Args[0]`, so installed CLIs no longer couple version reporting to the current working directory when the shell invokes `afs` by name.

## [1.3.2] - 2026-06-01
### Changed
- Improved repository analysis so SwiftPM macOS apps resolve as `desktop` when `Package.swift` declares `.macOS(...)`, instead of being treated as `mobile` from the Swift package signal alone.
- Added `desktop` + `scripts` to the supported automatic bundle compositions so macOS desktop repos with shell tooling no longer fall back to the base bundle by default.
- Updated `README.md`, `RUNBOOK.md`, and `SPEC.md` to document the new automatic `desktop` + `scripts` composition and the expected bootstrap flow for macOS desktop apps with scripts.

### Fixed
- Fixed `afs version` so installed runtimes report the installed `agent47` version from `~/.agent47/VERSION` instead of being overridden by an unrelated `VERSION` file in the target repository.

## [1.3.1] - 2026-04-30
### Changed
- Stopped installing `prompts/agent-prompt.txt` and `prompts/ss-prompt.txt` by default in `afs add-agent`; both flows remain available as opt-in helper commands and are no longer part of the required scaffold contract.

## [1.3.0] - 2026-04-30
### Added
- Documented `afs version` consistently across the public command surface and operational docs.

### Changed
- Improved `afs analyze --evidence` so it reports the evidence attached to resolved project-type and technology classifications, not only raw scan hits.
- Aligned `afs add-agent` confirmation behavior so interactive confirmation applies consistently to skills-only mode as well as the full scaffold flow.
- Made `afs add-agent --only-skills --force --preview` reflect the real managed `skills/` replacement and pending removals under `skills/`.
- Updated checkout-based execution and maintainer commands to use repo-safe `GOMODCACHE` defaults alongside `GOCACHE`.
- Updated `README.md`, `RUNBOOK.md`, `SPEC.md`, and `SNAPSHOT.md` to reflect the current CLI behavior and release contract.

### Fixed
- Stopped repository analysis from treating auxiliary directories such as `templates/`, `vendor/`, and `tests/` as primary stack signals while still preserving dedicated testing-stack detection where intended.
- Fixed explicit bundle exclusion handling so exclusions apply consistently during explicit bundle selection and preview flows.

## [1.2.0] - 2026-04-29
### Added
- Added `afs analyze` with concise, verbose, evidence, and JSON output backed by the new repository analysis and install-resolution services.
- Added bundle-native template assembly under `templates/base/` and `templates/bundles/`, including project bundles for frontend, backend, mobile, cli, scripts, infra, monorepo-tooling, desktop, and plugin, plus shared bundles for CLI behavior and testing.
- Added generated skills indexes at `skills/AVAILABLE_SKILLS.json` and `skills/SUMMARY.md` alongside the existing XML catalog.

### Changed
- Made `afs add-agent` analysis-driven, with preview/dry-run flows, `--yes`, explicit bundle selection, adaptive bundle resolution, and assembled-contract bootstrap behavior.
- Migrated the scaffold payload from the legacy flat `templates/` tree to the bundle-native layout while preserving the manifest-driven ownership contract.
- Expanded `afs doctor` and install verification to validate bundle assembly, assembled template payload, and the newer managed skills indexes.
- Updated `README.md`, `RUNBOOK.md`, `SNAPSHOT.md`, and `SPEC.md` to describe the bundle-native runtime and current command surface.

### Fixed
- Hardened `--force` migration semantics so stale managed rules and skills are removed according to the resolved assembled contract while preserved project files remain untouched.
- Improved bootstrap and prompt error handling with clearer typed template and bundle-manifest failures.
- Tightened policy and installed-artifact verification so docs, manifests, skills indexes, and bundle-owned templates stay aligned with runtime behavior.

### Removed
- Removed the legacy flat template payload files in favor of `templates/base/` plus `templates/bundles/`.
- Removed deprecated historical planning files `PLAN.md` and `SPEC_IMPROVEMENTS.md` from the active repository surface.

## [1.1.1] - 2026-03-27
### Fixed
- Hardened `afs add-agent` so it no longer risks deleting a preexisting non-directory `skills` path on bootstrap failure, and added regression coverage for that collision case.
- Aligned bootstrap behavior with the product contract by creating `specs/spec.yml` when missing and preserving it across refreshes.
- Strengthened `afs doctor` so it validates the full installed template payload contract, including stack rule templates, `prompts/ss-prompt.txt`, `templates/specs/spec.yml`, and exact manifest sections for required files and directories.

### Changed
- Updated README, SPEC, usage docs, and doctor/bootstrap test fixtures to reflect the current scaffold contract and stricter doctor output.

## [1.1.0] - 2026-03-26
### Changed
- Migrated the public product runtime fully to the Go CLI under `cmd/afs` and `internal/*`, with `install.sh` and `install.ps1` acting as thin wrappers around the native install service.
- Reworked the repo-local launcher so `bin/afs` now prefers explicit compiled CLI overrides, resolves symlinks safely, and rejects invalid explicit launcher paths instead of falling back silently.
- Expanded installed-artifact verification to cover `doctor --check-update`, `add-agent --force`, and `add-agent --only-skills --force`, and tightened verification isolation so it depends less on host PATH state.
- Strengthened cross-platform runtime behavior for path matching, Windows file replacement rollback, context-aware install/bootstrap cancellation, and stricter PowerShell launcher override handling.
- Updated `README.md`, `SNAPSHOT.md`, `SPEC.md`, `docs/`, and `PLAN.md` to reflect the completed Bash-to-Go migration and current public command surface.
- Promoted root `SPEC.md` to a preserved project document during `afs add-agent --force`, aligning the manifest, tests, and documentation with the product contract.
- Renamed the non-interactive install flag from `--no-prompt` to `--non-interactive` across runtime, tests, smoke install, and documentation.
- Added a compact document-role taxonomy across docs to distinguish `SNAPSHOT.md`, root `SPEC.md`, and `specs/spec.yml`.

### Removed
- Removed the legacy `init-agent` compatibility path from `bin/afs` and its dedicated test coverage.

## [1.0.22] - 2026-03-20
### Changed
- Renamed the snapshot helper flow to `afs add-ss-prompt`, renamed the installed prompt template to `templates/prompts/ss-prompt.txt`, and updated docs/tests/runtime references accordingly.
- Expanded the `add-ss-prompt` template so it guides agents to generate or update both `SNAPSHOT.md` and `SPEC.md` instead of only snapshot-style documentation.
- Clarified across `README.md`, `SPEC.md`, `SNAPSHOT.md`, `docs/`, and `AGENTS.md` that root `SPEC.md` is the current-state product spec for `agent47` itself, while task-specific planning work should live in `specs/spec.yml`.
- Added guidance in root and template `AGENTS.md` suggesting that existing `SNAPSHOT.md` and `SPEC.md` files be updated before commit when scoped work materially changes them.

## [1.0.21] - 2026-03-15
### Changed
- Clarified the managed-ownership model across `README.md`, `SNAPSHOT.md`, and docs so `afs add-agent --force` is explicit about `rules/` and `skills/` being fully managed refresh targets rather than mixed-ownership directories.

## [1.0.20] - 2026-03-14
### Fixed
- Hardened installation so it now fails fast on permission errors and on missing core install assets from the source checkout instead of reporting a false success.
- Made `add-agent` abort before writing any project files when required skills helper dependencies are missing, preventing partial bootstrap state.
- Rejected unexpected arguments across scaffolding scripts such as `add-agent`, `add-agent-prompt`, and the snapshot/spec prompt helper flow.
- Ensured unknown `afs` commands return a non-zero exit code.
- Fixed template restore behavior under strict shell mode so `templates --restore-latest` now reports missing backups correctly and restore tests are isolated.
- Made skill installation derive from the actual template tree instead of a hardcoded list, so new curated skills are picked up automatically.
- Prevented `add-agent-prompt` from creating `prompts/` when the source template is missing.
- Hardened update-cache decoding so corrupted cache entries now fall back cleanly instead of poisoning later checks.

### Changed
- Simplified the public install surface so `./install.sh` is now the only supported installation entrypoint; `afs install` and `afs upgrade` are no longer exposed.
- Removed `afs add-spec` from the public CLI; spec creation is now an agent-driven workflow around `specs/spec.yml`, with an explicit user review step and optional multi-agent review when supported.
- Removed `afs add-cli-prompt`; the minimal bootstrap text for CLIs and IDEs now lives in documentation instead of the public CLI.
- Removed `afs templates` from the public CLI; template backups remain automatic and recovery is now documented as a manual maintenance step.
- Removed `afs check-update` from the public CLI; update checks now live only under `afs doctor --check-update`.
- Folded `add-default-skills` into `afs add-agent --only-skills [--force]` and updated help text to explain each `add-agent` variant inline.
- Updated `doctor` usage to make update checks opt-in via `--check-update` and `--check-update-force`.
- Switched the update cache filename from `update.json` to `update.cache` to reflect the on-disk format.
- Improved the test runner to install a temporary `bats` copy automatically when needed.
- Expanded unit coverage for CLI error handling, install preflight, argument parsing, dynamic skill discovery, update cache round-tripping, and restore flows.
- Clarified the root and template `AGENTS.md` policy for template-source repositories so `agent47` can point to `templates/rules/` without contradicting its own contract.

## [1.0.18] - 2026-03-13
### Changed
- Added `Execution Strategy` guidance to the root and template `AGENTS.md` files to encourage multi-agent or sub-agent workflows for non-trivial work, including an implement-then-review default for higher-risk changes.
- Expanded the escalation guidance to explicitly call out multi-domain tasks across backend, frontend, security, documentation, tests, Android, and iOS.

## [1.0.17] - 2026-03-13
### Changed
- Updated the root and template `AGENTS.md` policy so vendor-specific agent config files such as `claude.md`, `.cursorrules`, `/.codex/config.toml`, and similar files for tools like Codex, Claude Code, Cursor, or Windsurf require explicit prior user authorization instead of being categorically forbidden.

## [1.0.16] - 2026-03-13
### Fixed
- Replaced absolute local filesystem links in `README.md` documentation with repository-relative links so they work outside the original author machine.
- Changed `./install.sh` to link `~/bin/afs` to an installed launcher in `~/.agent47/bin/afs` instead of symlinking directly into the git checkout.
- Cleared macOS quarantine attributes from installed launchers and helper scripts when possible to reduce `Operation not permitted` failures after downloading the repo on another Mac.

### Changed
- Updated install/doctor test coverage to validate the installed launcher layout and `~/bin/afs` symlink behavior.

## [1.0.15] - 2026-03-11
### Changed
- Renamed `add-prompt` to `add-agent-prompt` to keep prompt-related commands under a consistent `add-*-prompt` naming scheme.
- Stopped `afs add-agent` from copying the general agent prompt by default; prompt files are now opt-in helpers.
- Removed `SNAPSHOT.md` references from the public agent contract and default prompt flow.

### Removed
- The ambiguous `add-prompt` command name.

## [1.0.14] - 2026-03-11
### Added
- Project bootstrap around `AGENTS.md`, layered `rules/*.yaml`, curated skills, `skills/AVAILABLE_SKILLS.xml`, `specs/spec.yml`, and a single general `agent-prompt.txt`.
- CLI maintenance flows for install, upgrade, uninstall, doctor checks, template backups, update checks, and focused project commands such as `add-spec`, `add-agent-prompt`, and the snapshot/spec prompt helper flow.
- Security rule coverage split by global, JavaScript/TypeScript, Python, Java/Kotlin, Swift, and C# concerns, with mobile applicability for Android and MAUI/Xamarin-oriented stacks.
- Shared CLI internals under `scripts/lib/` and Bats-based unit coverage for bootstrap, refresh, prompts, templates, policy validation, and snapshot/spec helper behavior.
- Dedicated documentation pages in `docs/usage.md` and `docs/architecture.md`, including an ASCII diagram of the repository structure and execution flow.

### Changed
- Simplified project bootstrap so `afs add-agent` now installs the full managed scaffolding by default instead of requiring `--with-skills` and `--prompt`.
- Added `afs add-agent --force` as the refresh path for older projects while preserving `README.md`, `specs/spec.yml`, and `SNAPSHOT.md`.
- Reduced policy duplication by consolidating prompt usage around one general prompt and keeping `AGENTS.md` as the authoritative contract.
- Refactored `bin/afs` into a thinner router backed by shared modules and hardened bootstrap scripts with strict shell mode to fail fast on copy/update errors.
- Shortened `README.md` into an entry document and moved detailed operational and structural guidance into `docs/` at that time.

### Removed
- Legacy prompt variants and the old `add-agent --with-skills --prompt` bootstrap flow.
- Redundant documentation sprawl from the main `README.md` in favor of focused docs pages.
- Stopped installing `prompts/agent-prompt.txt` and `prompts/ss-prompt.txt` by default in `afs add-agent`; both flows remain available as opt-in helper commands and are no longer part of the required scaffold contract.
