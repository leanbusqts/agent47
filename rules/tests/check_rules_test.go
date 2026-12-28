package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReferenceErrors(t *testing.T) {
	root := t.TempDir()
	policy := "# AGENTS.md\n\n## Permissions\n\n```md\n## Fenced Example\n```\n\n## Specs, Plans, and Handoff\n\n## Test-Driven Development\n"
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte(policy), 0o644); err != nil {
		t.Fatal(err)
	}
	catalog := map[string]Rule{"BE-001": {ID: "BE-001"}}

	cases := []struct {
		name, ref, want string
	}{
		{"catalog ID", "BE-001", ""},
		{"document", "AGENTS.md", ""},
		{"valid anchor", "AGENTS.md#permissions", ""},
		{"anchor with punctuation", "AGENTS.md#specs-plans-and-handoff", ""},
		{"anchor with hyphen", "AGENTS.md#test-driven-development", ""},
		{"absent anchor", "AGENTS.md#approval-and-severity", "X-a-001: refs missing anchor AGENTS.md#approval-and-severity"},
		{"empty anchor", "AGENTS.md#", "X-a-001: refs missing anchor AGENTS.md#"},
		{"fenced heading", "AGENTS.md#fenced-example", "X-a-001: refs missing anchor AGENTS.md#fenced-example"},
		{"missing target", "MISSING.md#permissions", "X-a-001: refs missing file MISSING.md"},
		{"path outside the repository", "../AGENTS.md#permissions", "X-a-001: refs missing file ../AGENTS.md"},
		{"absent ID", "BE-999", "X-a-001: refs missing ID BE-999"},
		{"bare anchor", "#permissions", "X-a-001: refs missing ID #permissions"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(referenceErrors(root, Rule{ID: "X-a-001", Refs: []string{tc.ref}}, catalog), "\n")
			if got != tc.want {
				t.Fatalf("referenceErrors(%q) = %q, want %q", tc.ref, got, tc.want)
			}
		})
	}
}
