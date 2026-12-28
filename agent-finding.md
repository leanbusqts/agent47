# Agent findings

The original review examined agent47 **2.0.4** (commit `5e3a3b5`) on 2026-12-27. The table and follow-up describe [PR #1](https://github.com/leanbusqts/agent47/pull/1). The reproductions, line numbers, and original suggested fixes below describe that earlier commit. See [SPEC.md](SPEC.md) for current behavior.

| ID | Priority | Finding | Status |
|---|---|---|---|
| [F-01](#f-01) | High | Upgrading without `--force` does not upgrade, but reports the new version | Resolved |
| [F-02](#f-02) | High | Selecting `cli` + `monorepo-tooling` fails at random | Resolved |
| [F-03](#f-03) | High | The installed `AGENTS.md` describes this repository, not the target | Resolved |
| [F-04](#f-04) | Medium | Common stacks are misclassified or fall back to the base bundle | Reported cases fixed, heuristic limits remain |
| [F-05](#f-05) | Low | The generated policy is large for a "Lite" product | Resolved |
| [F-06](#f-06) | Low | Duplicate composition definitions and rule copies | Resolved |
| [F-07](#f-07) | High | Invalid manifest or wrapper evidence can produce a false ready result | Reported cases fixed |
| [F-08](#f-08) | Medium | Cleanup commands can displace real tests | Resolved |
| [F-09](#f-09) | Critical | SEC-global-025 needs local and enforced remote checks | Required check active on main |

## Follow-up

- F-01 and F-02 now preserve the previous runtime when an upgrade is skipped and use canonical bundle IDs. The macOS upgrade check used the real v2.0.1 tag. The [native Windows installation checks](https://github.com/leanbusqts/agent47/actions/runs/52319291947/job/161809581439) passed, including the skipped upgrade and composition scenarios.
- F-03 keeps the generic policy and its mirror identical. F-05 measures 40,740 bytes for base and 48,730 for minimal Go. F-06 uses one composition table and checks rule mirrors for drift.
- F-04 now distinguishes React Native from web-only React, validates Node bin mappings, checks declared Go requirements, and ignores commented JVM declarations and build-tool-only Android dependencies. See [stack regressions](internal/analyze/stacks_test.go). Only the six documented pairs compose automatically. Three detected types still use the documented fallback unless an exclusion settles the conflict.

### F-07

Deep analysis accepted a `go.mod` containing only `module`, and a directory named `gradlew` could confirm the wrapper command. Both paths now require matching static evidence. See [readiness tests](internal/analyze/analyze_test.go). This is a bounded inspection, and a project still needs to run its tests.

### F-08

Cleanup segments in Make targets and package scripts are excluded. The name `go-test-unit` now suppresses inferred test suggestions. See [map regressions](internal/contextmap/contextmap_test.go).

### F-09

GitHub Secret Scanning and Push Protection were enabled when checked. After [the first successful scan](https://github.com/leanbusqts/agent47/actions/runs/52319291947/job/161809581402), [the main branch ruleset](https://github.com/leanbusqts/agent47/rules/30712247) began requiring `secret-scan` from GitHub Actions. GitHub reported it as a passing required check on PR #1.

The local pre-commit hook blocked a staged synthetic credential and redacted the value in an isolated test. Each clone needs [local setup](RUNBOOK.md#secret-scanning). The historical scan flagged two mirrored copies of the same old policy example. Neither copy remains in the current files.

## Original review

### F-01

**Upgrading without `--force` does not upgrade, but reports the new version.**

- **Reproduction:** in an isolated home, run `./install.sh --non-interactive` from `v2.0.1`, then again from 2.0.4.
- **Observed:** the binary and `templates/base/AGENTS.md` keep their 2.0.1 checksums. The installer exits 0, `afs version` prints `2.0.4`, and `afs doctor` does not report the mismatch.
- **Cause:** existing [templates](internal/install/service.go#L352) and the existing [launcher](internal/install/service.go#L411) are kept without `--force`, while [`VERSION`](internal/install/service.go#L140) is always rewritten.
- **Aggravating factor:** the [update instructions](internal/install/contracts.go#L18) omit `--force`, so following them leaves the old version in place.
- **Suggested fix:** replace owned artifacts when the version changes, or leave `VERSION` untouched when they are kept. Correct the instructions and add an upgrade regression test.

### F-02

**Selecting `cli` + `monorepo-tooling` fails at random.**

- **Reproduction:** run `afs init --bundle cli --bundle monorepo-tooling --preview` repeatedly.
- **Observed:** 28 of 40 runs exited 2 with `explicit bundle selection is incompatible: [cli monorepo]`; the other 12 succeeded.
- **Cause:** [`projectBundleID`](internal/resolve/resolve.go#L320) searches the alias map in Go's random iteration order. Both `monorepo` and `monorepo-tooling` map to the same bundle, but only the latter matches a supported composition.
- **Impact:** a supported composition is unreliable, contrary to the deterministic planning promised in `SPEC.md`.
- **Suggested fix:** derive the canonical ID without iterating over aliases, and add a test that repeats the resolution.

### F-03

**The installed `AGENTS.md` describes this repository, not the target.**

- **Observed:** the template refers to `make agents-check`, `templates/base/`, and `SPEC.md` sections that target repositories do not have. Its line 4 metadata also ships the maintainer's absolute local path.
- **Evidence:** in a minimal Go repository, `afs init` followed by `afs analyze --deep` reported three stale references (`PA-008`) caused by the generated policy. The result was `not_ready`, partly because that repository had no tests or documentation.
- **Cause:** `AGENTS.md` and `templates/base/AGENTS.md` must be byte-identical, as enforced by [`check-agents-md.sh`](scripts/check-agents-md.sh).
- **Suggested fix:** separate the distributable policy from this repository's maintainer policy, remove the local path, and test that a fresh `init` produces no `PA-008` findings. This changes the mirror contract in `SPEC.md` §8 and AG-193.

### F-04

**Common stacks are misclassified or fall back to the base bundle.**

| Sample repository | Detected | Result |
|---|---|---|
| Rust or Python library with `src/` | `frontend` | Frontend rules installed |
| Spring with Gradle | `frontend`, `mobile` | Base bundle only |
| React + Express | `backend`, `frontend` | Base bundle only |
| Go + Gin with `cmd/` | `backend`, `cli` | Base bundle only |

- **Cause:** a [`src/`, `app/`, or `pages/` directory](internal/analyze/analyze.go#L440) is enough to report `frontend`, and [any root Gradle file](internal/analyze/analyze.go#L437) is enough to report `mobile`. Only [four two-type compositions](internal/resolve/resolve.go#L117) are supported.
- **No workaround for combined stacks:** selecting `frontend` and `backend` explicitly is an error. `--exclude-bundle` does not settle a conflict because the [base fallback](internal/resolve/resolve.go#L217) runs before exclusions are applied.
- **Suggested fix:** require corroborating evidence for `frontend` and `mobile`, support common compositions such as `backend` + `frontend`, and apply exclusions before the fallback.

### F-05

**The generated policy is large for a "Lite" product.**

- **Observed:** the minimal Go repository received 59,703 bytes of policy even with the base bundle only. `security-global.yaml` accounts for 20,428 bytes and `AGENTS.md` for 15,991.
- **Impact:** this works against the "minimal context added to an agent session" goal in `SPEC.md` §1.
- **Suggested fix:** set a size budget and trim the largest files first.

### F-06

**Supported compositions are defined twice; rules have up to three copies.**

- **Observed:** the same four compositions exist in [`analyze.go`](internal/analyze/analyze.go#L495) and [`resolve.go`](internal/resolve/resolve.go#L117). Rule files are repeated across `rules/`, `templates/base/rules/`, and `templates/bundles/`.
- **Impact:** [`check-rules-drift.sh`](scripts/check-rules-drift.sh) protects the rule copies, but no equivalent drift script covers the compositions.
- **Suggested fix:** keep a single composition table and reuse it in both packages.

### Baseline verification scope

- **Passed on macOS (arm64):** build, `go vet`, policy and rule checks, shell lint, Go tests, 61/61 Bats tests, 8/8 installed-artifact scenarios, and the smoke install.
- **Coverage:** 80.6% overall, just above the 80% floor.
- **Not covered:** Linux, Windows, and a full security audit.
