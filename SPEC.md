# SPEC — agent47 Lite

## 1. Product direction

`agent47` is a lightweight, vendor-neutral repository harness for coding agents. Its job is to make repository instructions and structural context discoverable, bounded, and verifiable without becoming an orchestration framework or a large prompt distribution system.

The product optimizes for:

1. the smallest practical public command surface;
2. explicit repository policy;
3. safe and deterministic inspection;
4. conservative, reversible initialization;
5. minimal context added to an agent session.

## 2. Repository contract

The generated contract contains:

- root `AGENTS.md`;
- applicable known `rules/*.yaml` templates;
- generated `.agent47/context.md`, a bounded CodeGraph Lite artifact derived from repository evidence.

`AGENTS.md` and rules are stable policy. `.agent47/context.md` is repository-specific evidence, is safe to version, and is never authoritative over source or policy. It is generated rather than copied from a template.

The generated policy's canonical cross-stack design and decision-discipline guidance lives in [`AGENTS.md` Engineering Principles](AGENTS.md#engineering-principles).

The following are outside the generated contract:

- `README.md`, `SNAPSHOT.md`, and root `SPEC.md`;
- `.agents/`, except the legacy `.agents/specs/spec.yml` migration target;
- `specs/`, except the legacy `specs/spec.yml` migration target;
- any path unrelated to the legacy `rules/`, `skills/`, and `prompts/` namespaces.

Normal initialization preserves all existing out-of-contract content. The explicit `--force` migration removes the legacy Agent47 namespaces and exact task files listed above before installing the current minimal contract.

`AGENTS.md` is generic: every project receives the same bytes, without references to this repository's documents, commands, or paths. It keeps a small set of critical rules always visible and tells agents which `rules/*.yaml` to load for each kind of work. It sets a single-agent default, test-driven development for behavior changes, and evidence before any claim of completion.

The base policy, which is `AGENTS.md` plus the three base rule files, must not exceed 40 KiB. [Git attributes](.gitattributes) keep policy files and their mirrors on LF line endings even when a checkout uses `core.autocrlf=true`.

Installed rules may cite the ID of a rule from a stack that is not installed. That citation is a catalog cross-reference, not a dependency. References to `AGENTS.md` sections always resolve in the installed policy.

## 3. Public CLI

The complete public surface is:

```text
afs help
afs version
afs analyze [--json] [--verbose] [--evidence] [--deep]
afs map [--force]
afs init [--bundle NAME ...] [--exclude-bundle NAME ...] [--force] [--preview]
afs doctor [--json] [--check-update|--check-update-force|--fail-on-warn]
afs uninstall
```

`afs init --dry-run` is a hidden alias for `--preview`. The former commands `add-agent`, `add-agent-prompt`, and `add-ss-prompt` were removed in 2.0.

Public exit codes:

- `0`: successful execution, including analysis that reports findings;
- `1`: operational failure;
- `2`: invalid usage or unknown command.

Primary results use stdout; diagnostics use stderr.

`afs --help`, `afs -h`, and either flag after any public command print the same text as `afs help` and exit 0 without running the command. The help states the setup order, which commands write files, and what `--force` replaces and deletes.

## 4. Analyze

`afs analyze` is read-only and deterministic. It detects repository types and technologies, resolves bundles and rule templates, and may emit raw or classification evidence.

`--deep` adds an agent-readiness audit. It recognizes project-local, scoped policy for common agent ecosystems while remaining vendor-neutral. Detection of a vendor file is evidence, not permission to create or modify vendor configuration.

Deep analysis evaluates at least:

- instruction discoverability and nested scope;
- verification commands and test/build documentation;
- contradictions, duplication, and oversized policy;
- repository documentation and structure relevant to autonomous work;
- common noise sources and unsafe guidance.

Every finding has a stable rule ID, severity, title, evidence, explanation, and recommendation. The audit obeys explicit bounds for traversal depth, files, bytes, and findings, reports truncation, ignores common generated/vendor directories, never executes repository code, and never prints secret values.

The `operability.test_command` claim requires a documented command with matching repository evidence: an existing Make target, a nonblank package script, a Task or Just target, or `go test`, `cargo test`, `pytest`, or a Gradle wrapper test backed by the corresponding root files. A command that is only inferred by `afs map` never satisfies the claim.

JSON output is additive within its declared schema version. Incompatible deep-analysis schema changes increment `analysis_version`.

Historical migration/rejection material is not a live contract, and glob or placeholder paths are not interpreted as exact stale references. Any applied inspection truncation prevents the overall result from being `ready`; only prompt-surface uncertainty affects the `policy.consistency` claim.

The deterministic V1 audit rules are:

- `PA-001`: exact or safely normalized duplicate instructions;
- `PA-002`: same-authority structured conflicts;
- `PA-007`: explicit vendor/model coupling inside a vendor-neutral contract;
- `PA-008`: deterministically stale paths, commands, or managed references.

## 5. Repository map and initialization

### 5.1 Map

`afs map` scans the current repository without executing its code and synchronizes `.agent47/context.md`. The map is intentionally bounded: it summarizes components, package/workspace roots, entrypoints, direct local relationships with confidence and evidence, tests, manifests/configuration, policy, and allow-listed verification commands. It excludes complete symbol/call graphs, external dependencies, embeddings, databases, daemons, watchers, LSP/MCP services, and repository-code execution.

The first line contains machine-readable `afs-context` metadata with `schema_version`, `source_fingerprint`, and `body_sha256`. The source fingerprint covers normalized structural observations and a renderer version; the body hash detects manual edits. `.agent47/`, common generated/vendor directories, and a root `templates/` payload are excluded from the scan. Nested source directories named `templates` are included.

Verification commands come from static evidence at the project root. A declared command names an existing target or script. An inferred command is a convention suggested by a manifest, and it appears only when the root declares no test target or script. Uncertain evidence produces no command.

| Evidence | Command | Basis |
|---|---|---|
| Explicit `Makefile` target | `make <target>` | declared |
| Nonblank `package.json` script | `<manager> run <script>` | declared |
| `go.mod` with a module declaration | `go test ./...` | inferred |
| `Cargo.toml` with a package or workspace | `cargo test` | inferred |
| `pytest.ini` with `[pytest]`, or `pyproject.toml` with `[tool.pytest.ini_options]` | `pytest` | inferred |
| Gradle wrapper and a root Gradle build file | the wrapper's `test` task, labeled by platform | inferred |

Both map and deep analysis require regular root files for Gradle and use the same static checks for a Go module declaration, version and dependency directives. These checks cannot establish that a toolchain will accept every manifest. A target with a cleanup segment such as `test-clean` or `test:remove:all` does not qualify as verification. A test segment in the middle of a name such as `go-test-unit` counts as a declared test.

The map lists policy in two groups. `Applicable Policy` is supported by repository evidence. `Installed Policy Without Inferred Applicability` lists known rules that are present without such evidence, for example after an explicit bundle selection. The map does not claim why those rules are present.

Rules:

1. A missing context is created.
2. A recognized, unchanged context is left untouched when the candidate is identical.
3. Structural or renderer changes regenerate an unmodified context.
4. A manually modified or unrecognized context is rejected unless `--force` is supplied.
5. `--force` replaces only `.agent47/context.md`; it does not broaden repository ownership.
6. Output is deterministic, size-bounded, secret-safe, and treats discovered paths and commands as evidence rather than instructions.
7. Paths and command names are allow-listed before rendering to prevent generated Markdown from carrying repository-controlled instructions.
8. There is no `--preview`, separate freshness command, background watcher, daemon, or Git hook. Idempotence, hashes, and the narrow single-file target provide the safety boundary.
9. A symlinked `.agent47` or `context.md`, a collision with the runtime home, or a concurrent modification is rejected.

The generated `AGENTS.md` makes synchronization automatic from the user's perspective: for non-trivial code changes an agent runs `afs map` from the repository root before broad exploration, then reads `.agent47/context.md`; after structural changes it runs `afs map` again. Trivial and read-only tasks skip it. If the refresh is unavailable, the agent treats an existing map as potentially stale and confirms facts in source. If the refresh fails or the map is modified or unrecognized, the agent ignores the map, reports why, and inspects source. It never uses `--force` without explicit approval for that file.

Together, `AGENTS.md`, applicable `rules/*.yaml`, and `.agent47/context.md` form the declarative Harness Lite: stable operating policy, stack constraints, and fresh repository evidence. `afs` does not execute agents or verification commands. The policy asks the agent to confirm each candidate command, run it, and report its result. Orchestrating several agents is a choice that the user makes in their own tool, not an `afs` feature.

### 5.2 Init

`afs init` analyzes the current directory, resolves the selected bundles, prints a deterministic plan, and optionally applies it. Read-only runs label the output `Preview`; applying runs label it `Plan`.

Plan groups are `create`, `update`, `keep`, and `remove`. The removal group is empty unless `--force` is supplied and legacy Agent47 content is present.

Rules:

1. Missing managed targets and `.agent47/context.md` are created in one rollback-capable operation.
2. Existing managed targets are kept by default. Existing `.agent47/context.md` is always preserved by init, including `init --force`.
3. `--force` replaces `rules/` with exactly the resolved current rule set and removes the complete legacy `skills/` and `prompts/` namespaces.
4. `--force` also removes the known legacy task files `specs/spec.yml` and `.agents/specs/spec.yml`, pruning their parent directories only when empty.
5. Repository documentation, other `.agents/` and `specs/` content, vendor configuration, source, and all unrelated paths are preserved.
6. `--preview` and `--dry-run` never write.
7. Initialization is non-interactive; absence of `--preview` is the explicit request to apply the displayed plan.
8. Unsafe roots, symlinked cleanup parents, and path-escape conditions are rejected.
9. Writes and legacy removals are staged; a partial operation is rolled back on failure or cancellation. When a concurrent edit makes restoration unsafe, the recovery path is retained and reported.
10. Preview reports relevant nested-policy, vendor-policy, traversal, and bundle-conflict warnings.
11. Commit, cleanup, and rollback revalidate path identity and content so concurrent user edits are never silently overwritten.

Supported project bundles are `frontend`, `backend`, `mobile`, `cli`, `scripts`, `infra`, `monorepo-tooling`, `desktop`, and `plugin`, plus shared dependencies and the base bundle.
Two project bundles can be combined only in these pairs, which apply to both automatic detection and `--bundle`: `backend` + `cli`, `backend` + `frontend`, `cli` + `monorepo-tooling`, `cli` + `scripts`, `desktop` + `plugin`, and `desktop` + `scripts`.

- `--exclude-bundle` removes detected types before the composition is checked, so an exclusion can settle a conflict.
- If the remaining detected types cannot be combined, init uses the base bundle and warns about the conflict. Rules for detected languages can still be added. An explicit selection or an exclusion that settles the conflict removes the warning.
- An incompatible explicit composition, or a bundle that is both included and excluded, is a usage error.

Detection reports a type or technology only with evidence found in the repository, and lists only that evidence. A generic `src/`, `app/`, or `pages/` directory does not indicate `frontend`, and a Gradle build alone does not indicate `mobile`.

React Native counts as mobile. React and JSX alone in that project do not imply a separate web frontend. Independent web evidence such as Next.js or React DOM can still indicate both types. A Node CLI requires a nonblank `bin` path or a named executable mapping. JVM detection ignores commented declarations and distinguishes Android plugin IDs from dependencies on build tooling. Go framework evidence comes from module requirements.

## 6. Installation and maintenance

`install.sh` and `install.ps1` are the public installation entrypoints. Source installation requires Go 1.26 or newer unless an explicit precompiled launcher is supplied. The installed payload includes one `afs` executable and the policy/rule templates. It does not publish helper commands.

The runtime lives in `~/.agent47` on Unix-like systems, which publish only `~/bin/afs`, and in `%LOCALAPPDATA%\agent47` on Windows, which uses the managed `bin` directory.

Installation rules:

1. Without `--force`, the installer compares the installed launcher and templates with the source. `VERSION` alone does not prove a match, because releases up to 2.0.4 could rewrite it while keeping older files.
2. If every artifact present matches the source, the installer adds missing artifacts and records the source version.
3. If any artifact differs, the installer keeps the launcher, templates, `VERSION`, and published helpers unchanged. It may publish a missing `afs` entry for the kept launcher. It reports the skipped upgrade and the platform command to replace the runtime, and exits 0. An incomplete runtime is handled the same way, with an additional warning, so files from two versions are never mixed.
4. `--force` replaces the launcher, templates, `VERSION`, and published entry in one operation that is rolled back on failure. It keeps the previous templates as a backup.
5. Replacing the runtime never changes an initialized project. Project files change only through `afs init` or `afs map`.

`afs doctor` validates the executable, installed template manifest, required files/directories, rule/security templates, policy sections, PATH integration, and optional update state. `--json` emits a versioned machine-readable health report.

The runtime home is a dedicated non-symlinked directory with an explicit ownership marker. `afs uninstall` removes only managed runtime artifacts. On Windows, final removal of the running managed executable is delegated to a temporary owned helper that waits for the parent process to exit; this does not add a public command. Legacy helper names may be cleaned up only when ownership can be proven; unmanaged entries are preserved. Template backups are removed only while both their ownership marker and recorded digest remain valid; modified or unverified backups are preserved.

## 7. Explicit non-goals

The Lite core does not provide:

- skills or skill indexes;
- task-spec scaffolding;
- prompt or clipboard helpers;
- vendor-specific config generation;
- subagent orchestration, memory, queues, daemons, or a dashboard;
- speculative “spec grill” workflows;
- repository-code execution during analysis;
- dependency installation in a target repository.

Deep analysis is diagnostics, not a second framework. Future extensions must justify their command, dependency, context, and maintenance cost.

## 8. Verification contract

`AGENTS.md` and `templates/base/AGENTS.md` must remain byte-identical, and so must every canonical rule and its template copy. Public behavior must be covered at unit, checkout, and installed-artifact levels. [RUNBOOK.md](RUNBOOK.md#maintainer-verification) lists the maintainer checks.
