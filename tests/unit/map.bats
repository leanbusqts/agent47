#!/usr/bin/env bats

load ../helpers/common

setup() {
  setup_workdir
  mkdir -p cmd/tool
  printf '%s\n' 'module example.com/project' > go.mod
  printf '%s\n' 'package main' 'func main() {}' > cmd/tool/main.go
  printf '%s\n' 'test:' ' go test ./...' > Makefile
}

teardown() {
  teardown_workdir
}

@test "cleanup targets do not hide inferred Go tests or certify a malformed module" {
  printf '%s\n' 'test-clean:' > Makefile
  run "$ROOT_DIR/bin/afs" map
  assert_success
  run grep -F 'go test ./...' .agent47/context.md
  assert_success
  run grep -F 'test-clean' .agent47/context.md
  [ "$status" -eq 1 ]

  printf '%s\n' 'module' > go.mod
  cat > README.md <<'DOC'
# Example
Run `go test ./...` and `go build ./...`.
DOC
  run "$ROOT_DIR/bin/afs" map
  assert_success
  run grep -F 'go test ./...' .agent47/context.md
  [ "$status" -eq 1 ]
  run "$ROOT_DIR/bin/afs" analyze --deep
  assert_success
  assert_contains "$output" 'operability: missing'
}

@test "afs map creates and keeps a bounded repository context" {
  run "$ROOT_DIR/bin/afs" map
  assert_success
  assert_contains "$output" "Created .agent47/context.md"
  assert_file_exists ".agent47/context.md"
  run grep -F '<!-- afs-context' .agent47/context.md
  assert_success
  run grep -F '## Components' .agent47/context.md
  assert_success

  run "$ROOT_DIR/bin/afs" map
  assert_success
  assert_contains "$output" ".agent47/context.md is current"
}

@test "afs map updates structural changes and protects manual edits" {
  run "$ROOT_DIR/bin/afs" map
  assert_success
  mkdir -p internal/service
  printf '%s\n' 'package service' > internal/service/service.go

  run "$ROOT_DIR/bin/afs" map
  assert_success
  assert_contains "$output" "Updated .agent47/context.md"

  printf '%s\n' 'manual edit' >> .agent47/context.md
  run "$ROOT_DIR/bin/afs" map
  [ "$status" -eq 1 ]
  assert_contains "$output" "rerun with --force"

  run "$ROOT_DIR/bin/afs" map --force
  assert_success
  assert_contains "$output" "Updated .agent47/context.md"
}

@test "afs map rejects preview and unknown flags" {
  run "$ROOT_DIR/bin/afs" map --preview
  [ "$status" -ne 0 ]
  assert_contains "$output" "Usage: afs map [--force]"

  run "$ROOT_DIR/bin/afs" map --unknown
  [ "$status" -ne 0 ]
  assert_contains "$output" "Usage: afs map [--force]"
}

@test "afs map keeps explicitly selected policy and stays current" {
  rm -rf cmd go.mod Makefile
  run "$ROOT_DIR/bin/afs" init --bundle cli
  assert_success

  for refresh in first second; do
    run "$ROOT_DIR/bin/afs" map
    assert_success
    if [ "$refresh" = second ]; then
      assert_contains "$output" "is current"
    fi
    for rule in rules-cli shared-cli-behavior shared-testing; do
      assert_file_exists "rules/$rule.yaml"
      run grep -F "rules/$rule.yaml" .agent47/context.md
      assert_success
    done
  done
}

@test "afs map labels declared and inferred verification commands" {
  run "$ROOT_DIR/bin/afs" map
  assert_success
  # shellcheck disable=SC2016 # Markdown code spans are literal text
  run grep -F '`make test` — evidence: `Makefile` (declared, not executed)' .agent47/context.md
  assert_success
  run grep -F 'go test ./...' .agent47/context.md
  [ "$status" -eq 1 ]

  rm Makefile
  run "$ROOT_DIR/bin/afs" map
  assert_success
  # shellcheck disable=SC2016 # Markdown code spans are literal text
  run grep -F '`go test ./...` — evidence: `go.mod` (inferred, not executed)' .agent47/context.md
  assert_success
}
