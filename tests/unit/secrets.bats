#!/usr/bin/env bats

setup() {
  scripts="$BATS_TEST_DIRNAME/../../scripts"
  cd "$BATS_TEST_TMPDIR" || return 1
  git init -q
  hooks="$PWD/.git/hooks"
}

@test "pre-commit scans the staged diff and propagates scanner failures" {
  cp "$scripts/pre-commit" "$hooks/pre-commit"
  cat > "$hooks/gitleaks" <<'STUB'
#!/bin/sh
printf '%s\n' "$@"
exit 17
STUB
  chmod +x "$hooks/gitleaks"
  run "$hooks/pre-commit"
  [ "$status" -eq 17 ]
  [[ "$output" == *"--staged"* && "$output" == *"--pre-commit"* && "$output" == *"--redact"* ]]
}

@test "pre-commit fails closed when the scanner is missing" {
  cp "$scripts/pre-commit" "$hooks/pre-commit"
  run "$hooks/pre-commit"
  [ "$status" -ne 0 ]
  [[ "$output" == *"install-secret-hook"* ]]
}

@test "hook setup refuses custom paths and existing pre-commit hooks" {
  printf 'existing\n' > "$hooks/pre-commit"
  run "$scripts/install-secret-hook" invalid.tar.gz
  [ "$status" -ne 0 ]
  [[ "$output" == *"existing"* ]]
  [ "$(cat "$hooks/pre-commit")" = existing ]
  git config --local core.hooksPath custom
  run "$scripts/install-secret-hook" invalid.tar.gz
  [ "$status" -ne 0 ]
  [[ "$output" == *"core.hooksPath"* ]]
}

@test "hook setup checks integrity before installing either file" {
  printf 'invalid archive\n' > invalid.tar.gz
  run "$scripts/install-secret-hook" invalid.tar.gz
  [ "$status" -ne 0 ]
  [[ "$output" == *"SHA-256"* ]]
  [ ! -e "$hooks/gitleaks" ]
  [ ! -e "$hooks/pre-commit" ]
}
