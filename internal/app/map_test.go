package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leanbusqts/agent47/internal/cli"
	"github.com/leanbusqts/agent47/internal/runtime"
)

func TestRunMapCreatesKeepsUpdatesAndProtectsContext(t *testing.T) {
	workDir := t.TempDir()
	mustWriteInitAppFile(t, filepath.Join(workDir, "go.mod"), "module example.com/project\n")
	mustWriteInitAppFile(t, filepath.Join(workDir, "cmd", "tool", "main.go"), "package main\nfunc main() {}\n")

	status, stdout, stderr := runMapTest(t, workDir, runtime.Config{})
	if status != 0 || !strings.Contains(stdout, "Created .agent47/context.md") || stderr != "" {
		t.Fatalf("unexpected create result: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
	path := filepath.Join(workDir, ".agent47", "context.md")
	created, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	status, stdout, stderr = runMapTest(t, workDir, runtime.Config{})
	if status != 0 || !strings.Contains(stdout, "is current") || stderr != "" {
		t.Fatalf("unexpected current result: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}

	mustWriteInitAppFile(t, filepath.Join(workDir, "internal", "service.go"), "package service\n")
	status, stdout, stderr = runMapTest(t, workDir, runtime.Config{})
	if status != 0 || !strings.Contains(stdout, "Updated .agent47/context.md") || stderr != "" {
		t.Fatalf("unexpected update result: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
	updated, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(created, updated) {
		t.Fatal("expected structural change to update context")
	}

	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("manual\n"); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	status, _, stderr = runMapTest(t, workDir, runtime.Config{})
	if status != 1 || !strings.Contains(stderr, "rerun with --force") {
		t.Fatalf("expected manual edit failure, status=%d stderr=%q", status, stderr)
	}
	status, stdout, stderr = runMapTest(t, workDir, runtime.Config{}, "--force")
	if status != 0 || !strings.Contains(stdout, "Updated .agent47/context.md") || stderr != "" {
		t.Fatalf("unexpected forced update: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
}

func TestRunMapPreservesSelectedPolicyAcrossRefresh(t *testing.T) {
	const installedHeading = "## Installed Policy Without Inferred Applicability\n"
	cliSources := map[string]string{
		"go.mod":                "module example.com/tool\n",
		"cmd/tool/main.go":      "package main\nfunc main() {}\n",
		"cmd/tool/main_test.go": "package main\n",
		"scripts/build.sh":      "#!/bin/sh\n",
	}
	cases := map[string]struct {
		files      map[string]string
		args       []string
		applicable []string
		installed  []string
		absent     []string
	}{
		"explicit without signals": {
			args:       []string{"--bundle", "cli"},
			applicable: []string{"AGENTS.md", "rules/security-global.yaml"},
			installed:  []string{"rules/rules-cli.yaml", "rules/shared-cli-behavior.yaml", "rules/shared-testing.yaml"},
		},
		"automatic": {
			files:      cliSources,
			applicable: []string{"rules/rules-cli.yaml", "rules/rules-scripts.yaml", "rules/shared-testing.yaml"},
		},
		"explicit override": {
			files:      cliSources,
			args:       []string{"--bundle", "infra"},
			applicable: []string{"rules/rules-go.yaml"},
			installed:  []string{"rules/rules-infra.yaml"},
			absent:     []string{"rules/rules-cli.yaml"},
		},
		"exclusion": {
			files:      cliSources,
			args:       []string{"--exclude-bundle", "scripts"},
			applicable: []string{"rules/rules-cli.yaml"},
			absent:     []string{"rules/rules-scripts.yaml"},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			env := newInitTestEnv(t)
			for path, body := range tc.files {
				mustWriteInitAppFile(t, filepath.Join(env.workDir, filepath.FromSlash(path)), body)
			}
			if status, _, stderr := runInitTest(t, env, tc.args...); status != 0 {
				t.Fatalf("init failed with status %d: %s", status, stderr)
			}
			contextPath := filepath.Join(env.workDir, ".agent47", "context.md")
			policy := mapPolicySections(t, contextPath)
			// Init changes the repository itself, so only the second refresh sees
			// inputs identical to those of the previous map.
			for refresh := 1; refresh <= 2; refresh++ {
				status, stdout, stderr := runMapTest(t, env.workDir, env.cfg)
				if status != 0 || refresh == 2 && !strings.Contains(stdout, "is current") {
					t.Fatalf("refresh %d failed: status=%d stdout=%q stderr=%q", refresh, status, stdout, stderr)
				}
				if got := mapPolicySections(t, contextPath); got != policy {
					t.Fatalf("refresh %d changed the reported policy:\n%s\nwant:\n%s", refresh, got, policy)
				}
			}
			applicable, installed, split := strings.Cut(policy, installedHeading)
			if split != (len(tc.installed) > 0) {
				t.Fatalf("unexpected installed-policy section:\n%s", policy)
			}
			for _, path := range tc.applicable {
				if !strings.Contains(applicable, "`"+path+"`") {
					t.Errorf("expected applicable %s:\n%s", path, policy)
				}
			}
			for _, path := range tc.installed {
				if !strings.Contains(installed, "`"+path+"`") || strings.Contains(applicable, "`"+path+"`") {
					t.Errorf("expected %s only as installed:\n%s", path, policy)
				}
			}
			for _, path := range tc.absent {
				if strings.Contains(policy, "`"+path+"`") {
					t.Errorf("unexpected %s:\n%s", path, policy)
				}
			}
		})
	}
}

func TestRunMapRejectsUnsupportedOptions(t *testing.T) {
	status, stdout, stderr := runMapTest(t, t.TempDir(), runtime.Config{}, "--preview")
	if status != 2 || stdout != "" || !strings.Contains(stderr, mapUsage) {
		t.Fatalf("expected usage error, status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
}

func TestRunMapRejectsRuntimeHomeCollision(t *testing.T) {
	workDir := t.TempDir()
	cfg := runtime.Config{Agent47Home: filepath.Join(workDir, ".agent47")}
	status, _, stderr := runMapTest(t, workDir, cfg)
	if status != 1 || !strings.Contains(stderr, "conflicts with the Agent47 runtime home") {
		t.Fatalf("expected runtime collision, status=%d stderr=%q", status, stderr)
	}
	assertInitAppNotExists(t, filepath.Join(workDir, ".agent47"))
}

func mapPolicySections(t *testing.T, contextPath string) string {
	t.Helper()
	_, policy, found := strings.Cut(readInitAppFile(t, contextPath), "## Applicable Policy\n")
	if !found {
		t.Fatal("map lacks the applicable policy section")
	}
	policy, _, _ = strings.Cut(policy, "## Verification Commands\n")
	return policy
}

func runMapTest(t *testing.T, workDir string, cfg runtime.Config, args ...string) (int, string, string) {
	t.Helper()
	oldWorkDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(workDir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(oldWorkDir) }()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	root := NewRoot(cli.NewOutput(&stdout, &stderr))
	status := root.runMap(context.Background(), cfg, args)
	return status, stdout.String(), stderr.String()
}
