# agent47

`agent47` is a lightweight, vendor-neutral harness for preparing repositories to work well with coding agents. It installs one CLI, `afs`, and keeps the repository contract deliberately small: `AGENTS.md`, applicable `rules/*.yaml`, and a generated `.agent47/context.md` CodeGraph Lite.

It does not install skills, prompts, task-spec templates, memory services, orchestration platforms, or vendor-specific agent configuration. See the [non-goals](SPEC.md#7-explicit-non-goals).

## Install

```bash
./install.sh
```

On Windows:

```powershell
.\install.ps1
```

Installing from a source checkout requires Go 1.26 or newer unless `AGENT47_GO_CLI` or `AGENT47_REPO_CLI` points to an explicit precompiled launcher. [Installation and maintenance](SPEC.md#6-installation-and-maintenance) describes the installed files and their ownership.

To upgrade an existing installation, add `--force` (`-Force` on Windows). Without it, the installer keeps a runtime that differs from the source and tells you that it skipped the upgrade.

Verify the installation with:

```bash
afs version
afs doctor
```

## Quickstart

```bash
cd /path/to/project
afs analyze --deep
afs init --preview
afs init
afs map
```

`afs init` keeps existing policy and project files. The [public CLI](SPEC.md#3-public-cli) lists every command, flag, and exit code.

## Analyze

`afs analyze` detects project types and technologies and reports the rules that apply. `--deep` also audits how ready the repository is for agent-assisted work. Both are read-only.

```bash
afs analyze --evidence
afs analyze --deep --verbose
afs analyze --deep --json
```

## Map and Harness Lite

`afs map` creates or refreshes `.agent47/context.md`, a bounded summary of the repository's components, relationships, tests, policy, and candidate verification commands. It never executes repository code, and it refuses to replace a map that was edited by hand.

The installed `AGENTS.md` tells agents to refresh the map from the repository root before non-trivial code changes, and to skip it for trivial or read-only work. Agents run the project's checks and report the results; `afs` neither runs checks nor orchestrates agents. See [Map](SPEC.md#51-map) for the full behavior.

## Init

Review the plan, then apply it:

```bash
afs init --preview
afs init --bundle cli --bundle scripts --preview
afs init --exclude-bundle scripts
```

If a repository mixes types that [cannot be combined](SPEC.md#52-init), init installs only the base rules and warns you. Use `--exclude-bundle` or a single `--bundle` to choose what applies.

> [!WARNING]
> `afs init --force` is destructive. It replaces the whole `rules/` directory, removes `skills/` and `prompts/`, and deletes `specs/spec.yml` and `.agents/specs/spec.yml`, including any custom files in those directories. Run the preview first and review the `remove` list.

```bash
afs init --force --preview
afs init --force
```

Repository documentation and unrelated paths are preserved. See [Init](SPEC.md#52-init) for the ownership and rollback rules.

## Development

[RUNBOOK.md](RUNBOOK.md) covers maintainer checks, [local secret scanning](RUNBOOK.md#secret-scanning), the policy mirror, releases, and diagnosis. [SPEC.md](SPEC.md) is the product contract, and [CHANGELOG.md](CHANGELOG.md) records what changed in each version. [Agent findings](agent-finding.md) tracks the original review and its follow-up.
