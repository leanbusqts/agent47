#!/usr/bin/env bats

load ../helpers/common

setup() { setup_workdir; }
teardown() { teardown_workdir; }

# Declared independently from the checker and from doctor on purpose.
POLICY_HEADINGS=(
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

mirror_policy() {
  cp "$1/AGENTS.md" "$1/templates/base/AGENTS.md"
}

check_policy() {
  (cd "$1" && bash scripts/check-agents-md.sh 2>&1)
}

make_policy_fixture() {
  local fixture="$TEST_WORKDIR/policy-fixture"
  mkdir -p "$fixture/scripts" "$fixture/templates/base"
  cp "$ROOT_DIR/AGENTS.md" "$fixture/AGENTS.md"
  cp "$ROOT_DIR/templates/base/AGENTS.md" "$fixture/templates/base/AGENTS.md"
  cp "$ROOT_DIR/scripts/check-agents-md.sh" "$fixture/scripts/check-agents-md.sh"
  printf '%s\n' "$fixture"
}

@test "root and base AGENTS policies stay identical" {
  run diff -q "$ROOT_DIR/AGENTS.md" "$ROOT_DIR/templates/base/AGENTS.md"
  assert_success
}

@test "root and base global security rules stay identical" {
  run diff -q "$ROOT_DIR/rules/security-global.yaml" "$ROOT_DIR/templates/base/rules/security-global.yaml"
  assert_success
}

@test "policy declares the operating rules agents rely on" {
  for rule in \
    "Work alone by default, regardless of task size." \
    "Orchestrate only at the user's explicit request" \
    "Mark a step complete only after all required checks ran and passed." \
    "Never report an unperformed check as passed" \
    "For a bug, reproduce it first." \
    "Inspect unfamiliar scripts, wrappers, and indirect steps." \
    "Do not create a spec, task, progress, or plan file unless requested." \
    "**Zero overkill**" \
    "**KISS**" \
    "**YAGNI**" \
    "**DRY**" \
    "**SOLID**"; do
    run grep -F -- "$rule" "$ROOT_DIR/AGENTS.md"
    assert_success
  done
}

@test "policy drops retired rules and identifiers" {
  for retired in "JEDUF" "strongest internal reasoning language" "[AG-" "agents-md:"; do
    run grep -F -- "$retired" "$ROOT_DIR/AGENTS.md"
    [ "$status" -eq 1 ]
  done
}

@test "removed skills prompts and task-spec templates are absent" {
  [ ! -d "$ROOT_DIR/skills" ]
  [ ! -d "$ROOT_DIR/templates/base/skills" ]
  [ ! -d "$ROOT_DIR/templates/base/prompts" ]
  [ ! -e "$ROOT_DIR/templates/base/.agents/specs/spec.yml" ]
  [ ! -d "$ROOT_DIR/templates/bundles/project-cli/skills" ]
}

@test "manifest manages only exact AGENTS and base rule paths" {
  manifest="$ROOT_DIR/templates/manifest.txt"
  run grep -A5 '^\[managed_targets\]' "$manifest"
  assert_success
  assert_contains "$output" "AGENTS.md"
  assert_contains "$output" "rules/security-global.yaml"
  assert_contains "$output" "rules/security-shell.yaml"
  assert_contains "$output" "rules/rules-cross.yaml"
  assert_not_contains "$output" "rules/*.yaml"
  assert_not_contains "$output" "skills"

  run grep -A2 '^\[generated_targets\]' "$manifest"
  assert_success
  assert_contains "$output" ".agent47/context.md"

  run grep -A8 '^\[preserved_targets\]' "$manifest"
  assert_success
  assert_contains "$output" ".agents/"
  assert_contains "$output" "skills/"
  assert_contains "$output" "prompts/"
  assert_contains "$output" "README.md"
  assert_contains "$output" "SNAPSHOT.md"
  assert_contains "$output" "SPEC.md"

  run grep -A6 '^\[force_cleanup_targets\]' "$manifest"
  assert_success
  assert_contains "$output" "rules/"
  assert_contains "$output" "skills/"
  assert_contains "$output" "prompts/"
  assert_contains "$output" "specs/spec.yml"
  assert_contains "$output" ".agents/specs/spec.yml"
}

@test "both manifests preserve project-owned documents" {
  for manifest in templates/manifest.txt templates/base/manifest.txt; do
    preserved="$(awk '/^\[/ { on = ($0 == "[preserved_targets]"); next } on' "$ROOT_DIR/$manifest")"
    for document in README.md SNAPSHOT.md SPEC.md; do
      run grep -Fx "$document" <<<"$preserved"
      assert_success
    done
  done
}

@test "public docs expose the Lite command surface" {
  for file in README.md RUNBOOK.md SPEC.md; do
    run grep -F "afs init" "$ROOT_DIR/$file"
    assert_success
    run grep -F "afs map" "$ROOT_DIR/$file"
    assert_success
  done

  run grep -F "afs add-agent                 bootstrap" "$ROOT_DIR/README.md"
  [ "$status" -ne 0 ]
}

@test "policy checker passes" {
  run bash -c 'cd "$1" && bash scripts/check-agents-md.sh' _ "$ROOT_DIR"
  assert_success
}

@test "policy declares exactly the approved level-two headings" {
  expected="$(printf '## %s\n' "${POLICY_HEADINGS[@]}")"
  run grep -E '^## ' "$ROOT_DIR/AGENTS.md"
  assert_success
  [ "$output" = "$expected" ]
}

@test "policy checker rejects a missing engineering principles section" {
  fixture="$(make_policy_fixture)"
  awk '
    /^## Engineering Principles$/ { skip = 1 }
    /^## Specs, Plans, and Handoff$/ { skip = 0 }
    !skip { print }
  ' "$ROOT_DIR/AGENTS.md" > "$fixture/AGENTS.md"
  mirror_policy "$fixture"
  for heading in "Specs, Plans, and Handoff" "Report"; do
    run grep -Fx "## $heading" "$fixture/AGENTS.md"
    assert_success
  done

  run check_policy "$fixture"
  [ "$status" -ne 0 ]
  assert_contains "$output" "required section '## Engineering Principles' missing"
  assert_not_contains "$output" "required section '## Specs"
}

@test "policy checker rejects a renamed section heading" {
  fixture="$(make_policy_fixture)"
  sed 's/^## Permissions$/## Permissions Policy/' "$ROOT_DIR/AGENTS.md" > "$fixture/AGENTS.md"
  mirror_policy "$fixture"

  run check_policy "$fixture"
  [ "$status" -ne 0 ]
  assert_contains "$output" "required section '## Permissions' missing"
  assert_contains "$output" "unexpected section '## Permissions Policy'"
}

@test "policy checker rejects a duplicated section heading" {
  fixture="$(make_policy_fixture)"
  printf '\n## Report\n' >> "$fixture/AGENTS.md"
  mirror_policy "$fixture"

  run check_policy "$fixture"
  [ "$status" -ne 0 ]
  assert_contains "$output" "duplicate section '## Report'"
}

@test "policy checker rejects an unexpected section heading" {
  fixture="$(make_policy_fixture)"
  printf '\n## Unexpected Section\n' >> "$fixture/AGENTS.md"
  mirror_policy "$fixture"

  run check_policy "$fixture"
  [ "$status" -ne 0 ]
  assert_contains "$output" "unexpected section '## Unexpected Section'"
}

@test "policy checker enforces the line budget" {
  fixture="$(make_policy_fixture)"
  for budget in 150 151 180 181; do
    cp "$ROOT_DIR/AGENTS.md" "$fixture/AGENTS.md"
    while [ "$(wc -l < "$fixture/AGENTS.md")" -lt "$budget" ]; do
      printf '\n' >> "$fixture/AGENTS.md"
    done
    mirror_policy "$fixture"

    run check_policy "$fixture"
    case "$budget" in
      150)
        assert_success
        assert_not_contains "$output" "target is 150"
        ;;
      151 | 180)
        assert_success
        assert_contains "$output" "WARN: AGENTS.md is $budget lines, target is 150"
        ;;
      181)
        [ "$status" -ne 0 ]
        assert_contains "$output" "ERROR: AGENTS.md is 181 lines, hard cap is 180"
        ;;
      *)
        return 1
        ;;
    esac
  done
}

@test "policy checker rejects a mismatched mirror" {
  fixture="$(make_policy_fixture)"
  printf 'drift\n' >> "$fixture/templates/base/AGENTS.md"

  run check_policy "$fixture"
  [ "$status" -ne 0 ]
  assert_contains "$output" "AGENTS.md and templates/base/AGENTS.md differ"
}

@test "policy checker rejects maintainer-specific content" {
  fixture="$(make_policy_fixture)"
  # shellcheck disable=SC2016 # Markdown code spans are literal fixture text
  for leak in \
    'See /Users/someone/project/notes.' \
    'See /home/someone/project/notes.' \
    'See C:\Users\someone\project.' \
    'Run `make agents-check` first.' \
    'Edit `templates/base/AGENTS.md`.' \
    'Follow `SPEC.md` for agent47.' \
    'Update `SNAPSHOT.md`.' \
    'This is the agent47 repository.'; do
    { cat "$ROOT_DIR/AGENTS.md"; printf '%s\n' "$leak"; } > "$fixture/AGENTS.md"
    mirror_policy "$fixture"
    run check_policy "$fixture"
    [ "$status" -ne 0 ]
    assert_contains "$output" "maintainer-specific content"
  done
}

@test "policy checker accepts generic project references" {
  fixture="$(make_policy_fixture)"
  # shellcheck disable=SC2016 # Markdown code spans are literal fixture text
  printf '%s\n' 'Read `.agent47/context.md`, the README, and maintained project documentation.' >> "$fixture/AGENTS.md"
  mirror_policy "$fixture"

  run check_policy "$fixture"
  assert_success
}
