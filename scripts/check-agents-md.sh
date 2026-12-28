#!/usr/bin/env bash
# Validate AGENTS.md against the distributed agent policy contract.
set -Eeuo pipefail

cd "$(git rev-parse --show-toplevel 2>/dev/null || pwd)"

target_lines=150
max_lines=180
err=0

fail() {
  printf 'ERROR: %s\n' "$*" >&2
  err=1
}

warn() {
  printf 'WARN: %s\n' "$*" >&2
}

exists_ref() {
  local ref="$1"
  case "$ref" in
    *'*'* | *'<'*'>'*) return 0 ;;
  esac
  [ -e "$ref" ] || [ -e "rules/$ref" ]
}

if ! diff -q AGENTS.md templates/base/AGENTS.md >/dev/null 2>&1; then
  fail "AGENTS.md and templates/base/AGENTS.md differ."
fi

lines=$(wc -l < AGENTS.md | tr -d ' ')
if [ "$lines" -gt "$max_lines" ]; then
  fail "AGENTS.md is $lines lines, hard cap is $max_lines."
elif [ "$lines" -gt "$target_lines" ]; then
  warn "AGENTS.md is $lines lines, target is $target_lines."
fi

# Keep in sync with requiredSections in internal/doctor/service.go.
required_sections=(
  "Purpose"
  "Authority Order"
  "Critical Rules"
  "Definitions"
  "Load Context On Demand"
  "Workflow"
  "Engineering Principles"
  "Specs, Plans, and Handoff"
  "Test-Driven Development"
  "Verification"
  "Agents"
  "Permissions"
  "Report"
)

headings=$(grep -E '^## ' AGENTS.md || true)
expected_headings=$(printf '## %s\n' "${required_sections[@]}")

for section in "${required_sections[@]}"; do
  if ! grep -qxF "## ${section}" <<<"$headings"; then
    fail "required section '## ${section}' missing."
  fi
done

while IFS= read -r heading; do
  [ -n "$heading" ] || continue
  if ! grep -qxF "$heading" <<<"$expected_headings"; then
    fail "unexpected section '$heading'."
  fi
done < <(sort -u <<<"$headings")

while IFS= read -r heading; do
  [ -n "$heading" ] || continue
  fail "duplicate section '$heading'."
done < <(sort <<<"$headings" | uniq -d)

# The policy ships unchanged to every project, so it must not describe this
# repository. The generated context path is the only allowed product reference.
maintainer_pattern='/(Users|home)/[^/[:space:]]+|[A-Za-z]:\\Users\\|(SPEC|SNAPSHOT|RUNBOOK)\.md|templates/(base|bundles|manifest\.txt)|make (agents|rules|rules-drift)-check|agent47'
while IFS= read -r match; do
  [ -n "$match" ] || continue
  fail "maintainer-specific content in the distributed policy: $match"
done < <(sed 's#\.agent47/context\.md##g' AGENTS.md | grep -nE "$maintainer_pattern" || true)

# shellcheck disable=SC2016
while IFS= read -r raw; do
  ref=${raw#\`}
  ref=${ref%\`}
  if ! exists_ref "$ref"; then
    warn "referenced path '$ref' not found."
  fi
done < <(grep -oE '`[A-Za-z0-9_./<>*-]+\.(md|yaml|txt)`' AGENTS.md | sort -u || true)

if [ "$err" -eq 0 ]; then
  printf 'OK: AGENTS.md (%s lines) passes the contract.\n' "$lines"
fi
exit "$err"
