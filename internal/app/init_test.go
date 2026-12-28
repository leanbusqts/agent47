package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/leanbusqts/agent47/internal/analyze"
	"github.com/leanbusqts/agent47/internal/cli"
	"github.com/leanbusqts/agent47/internal/resolve"
	"github.com/leanbusqts/agent47/internal/runtime"
)

func TestRunInitCreatesPolicyRulesAndGeneratedContext(t *testing.T) {
	env := newInitTestEnv(t)
	mustWriteInitAppFile(t, filepath.Join(env.workDir, "README.md"), "project readme\n")
	mustWriteInitAppFile(t, filepath.Join(env.workDir, "rules", "custom.yaml"), "custom\n")

	status, stdout, stderr := runInitTest(t, env, "--bundle", "cli", "--exclude-bundle", "scripts")
	if status != 0 {
		t.Fatalf("expected status 0, got %d: %s", status, stderr)
	}
	if !strings.HasPrefix(stdout, "[INFO] Analyzing repository...\nPlan\n") || !strings.Contains(stdout, "project-cli") {
		t.Fatalf("expected resolved apply plan, got %s", stdout)
	}
	assertInitAppFileExists(t, filepath.Join(env.workDir, "AGENTS.md"))
	assertInitAppFileExists(t, filepath.Join(env.workDir, "rules", "rules-cli.yaml"))
	assertInitAppFileExists(t, filepath.Join(env.workDir, "rules", "security-global.yaml"))
	assertInitAppFileContains(t, filepath.Join(env.workDir, ".agent47", "context.md"), "<!-- afs-context")
	assertInitAppFileContains(t, filepath.Join(env.workDir, ".agent47", "context.md"), "rules/rules-cli.yaml")
	assertInitAppFileContains(t, filepath.Join(env.workDir, "rules", "custom.yaml"), "custom")
	assertInitAppFileContains(t, filepath.Join(env.workDir, "README.md"), "project readme")
	assertInitAppNotExists(t, filepath.Join(env.workDir, ".agents"))
	assertInitAppNotExists(t, filepath.Join(env.workDir, "skills"))
	assertInitAppNotExists(t, filepath.Join(env.workDir, "prompts"))
}

func TestRunInitForceReplacesLegacyCLIContent(t *testing.T) {
	env := newInitTestEnv(t)
	mustWriteInitAppFile(t, filepath.Join(env.workDir, "AGENTS.md"), "old agents\n")
	mustWriteInitAppFile(t, filepath.Join(env.workDir, "rules", "security-global.yaml"), "old security\n")
	mustWriteInitAppFile(t, filepath.Join(env.workDir, "rules", "unknown.yaml"), "unknown\n")
	mustWriteInitAppFile(t, filepath.Join(env.workDir, "skills", "legacy", "SKILL.md"), "legacy skill\n")
	mustWriteInitAppFile(t, filepath.Join(env.workDir, "prompts", "agent-prompt.txt"), "legacy prompt\n")
	mustWriteInitAppFile(t, filepath.Join(env.workDir, ".agents", "specs", "spec.yml"), "legacy task\n")
	mustWriteInitAppFile(t, filepath.Join(env.workDir, ".agents", "keep.txt"), "keep\n")
	mustWriteInitAppFile(t, filepath.Join(env.workDir, ".agent47", "context.md"), "user context\n")
	mustWriteInitAppFile(t, filepath.Join(env.workDir, "README.md"), "readme\n")

	status, stdout, stderr := runInitTest(t, env, "--force", "--preview")
	if status != 0 {
		t.Fatalf("expected preview status 0, got %d: %s", status, stderr)
	}
	if !strings.HasPrefix(stdout, "[INFO] Analyzing repository...\nPreview\n") {
		t.Fatalf("expected preview heading, got %s", stdout)
	}
	assertInitAppFileContains(t, filepath.Join(env.workDir, "rules", "unknown.yaml"), "unknown")
	assertInitAppFileExists(t, filepath.Join(env.workDir, "skills", "legacy", "SKILL.md"))

	status, stdout, stderr = runInitTest(t, env, "--force")
	if status != 0 {
		t.Fatalf("expected status 0, got %d: %s", status, stderr)
	}
	if !strings.HasPrefix(stdout, "[INFO] Analyzing repository...\nPlan\n") {
		t.Fatalf("expected apply plan heading, got %s", stdout)
	}
	if !strings.Contains(stdout, "  update:\n    AGENTS.md") {
		t.Fatalf("expected update plan, got %s", stdout)
	}
	for _, removed := range []string{".agents/specs/spec.yml", "prompts/", "rules/unknown.yaml", "skills/"} {
		if !strings.Contains(stdout, removed) {
			t.Fatalf("expected removal %s in plan, got %s", removed, stdout)
		}
	}
	assertInitAppFilesEqual(t, filepath.Join(env.repoRoot, "templates", "base", "AGENTS.md"), filepath.Join(env.workDir, "AGENTS.md"))
	assertInitAppFileContains(t, filepath.Join(env.workDir, "rules", "security-global.yaml"), "SEC-global-001")
	assertInitAppNotExists(t, filepath.Join(env.workDir, "rules", "unknown.yaml"))
	assertInitAppNotExists(t, filepath.Join(env.workDir, "skills"))
	assertInitAppNotExists(t, filepath.Join(env.workDir, "prompts"))
	assertInitAppNotExists(t, filepath.Join(env.workDir, ".agents", "specs", "spec.yml"))
	assertInitAppFileContains(t, filepath.Join(env.workDir, ".agents", "keep.txt"), "keep")
	assertInitAppFileContains(t, filepath.Join(env.workDir, ".agent47", "context.md"), "user context")
	assertInitAppFileContains(t, filepath.Join(env.workDir, "README.md"), "readme")
}

// Installed rules may cite catalog IDs from stacks that are not installed, but
// every AGENTS.md anchor must resolve in the policy delivered next to them.
func TestRunInitInstallsResolvableRuleReferences(t *testing.T) {
	refPattern := regexp.MustCompile(`"([A-Za-z]+(?:-[a-z-]+)?-[0-9]{3}|AGENTS\.md#[^"]*)"`)
	catalog := map[string]bool{}
	catalogFiles, err := filepath.Glob(filepath.Join(initAppRepoRoot(t), "rules", "*.yaml"))
	if err != nil || len(catalogFiles) == 0 {
		t.Fatalf("read rule catalog: files=%d err=%v", len(catalogFiles), err)
	}
	for _, path := range catalogFiles {
		for _, line := range strings.Split(readInitAppFile(t, path), "\n") {
			if id, ok := strings.CutPrefix(line, `  - id: "`); ok {
				catalog[strings.SplitN(id, `"`, 2)[0]] = true
			}
		}
	}

	cases := map[string]struct {
		args     []string
		external string
	}{
		"base":     {external: "BE-001"},
		"cli":      {args: []string{"--bundle", "cli"}},
		"infra":    {args: []string{"--bundle", "infra"}},
		"frontend": {args: []string{"--bundle", "frontend"}, external: "CLI-001"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			env := newInitTestEnv(t)
			if status, _, stderr := runInitTest(t, env, tc.args...); status != 0 {
				t.Fatalf("init failed with status %d: %s", status, stderr)
			}
			anchors := map[string]bool{}
			for _, line := range strings.Split(readInitAppFile(t, filepath.Join(env.workDir, "AGENTS.md")), "\n") {
				if heading, ok := strings.CutPrefix(line, "## "); ok {
					heading = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(heading)), ",", "")
					anchors[strings.ReplaceAll(heading, " ", "-")] = true
				}
			}
			installed, err := filepath.Glob(filepath.Join(env.workDir, "rules", "*.yaml"))
			if err != nil || len(installed) == 0 {
				t.Fatalf("read installed rules: files=%d err=%v", len(installed), err)
			}
			external := map[string]bool{}
			for _, path := range installed {
				body := readInitAppFile(t, path)
				for _, line := range strings.Split(body, "\n") {
					if !strings.HasPrefix(line, "    refs:") {
						continue
					}
					for _, match := range refPattern.FindAllStringSubmatch(line, -1) {
						ref := match[1]
						if anchor, ok := strings.CutPrefix(ref, "AGENTS.md#"); ok {
							if !anchors[anchor] {
								t.Errorf("%s cites missing policy section %s", filepath.Base(path), ref)
							}
							continue
						}
						if !catalog[ref] {
							t.Errorf("%s cites unknown catalog rule %s", filepath.Base(path), ref)
						}
						external[ref] = true
					}
				}
			}
			if tc.external != "" && !external[tc.external] {
				t.Errorf("expected a catalog cross-reference to %s", tc.external)
			}
		})
	}
}

// Every project receives the base policy, so its size is part of the Lite
// contract in SPEC.md. Trim explanations before raising this limit.
func TestRunInitBasePolicyStaysWithinBudget(t *testing.T) {
	const maxBasePolicyBytes = 40 * 1024
	env := newInitTestEnv(t)
	if status, _, stderr := runInitTest(t, env); status != 0 {
		t.Fatalf("init failed: %s", stderr)
	}
	files, err := filepath.Glob(filepath.Join(env.workDir, "rules", "*.yaml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("expected installed rules: %v %v", files, err)
	}
	var total int64
	for _, file := range append(files, filepath.Join(env.workDir, "AGENTS.md")) {
		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		total += info.Size()
	}
	if total > maxBasePolicyBytes {
		t.Fatalf("base policy is %d bytes, over the %d-byte budget", total, maxBasePolicyBytes)
	}
}

func TestRunInitForceCreatesContextFromPostMigrationState(t *testing.T) {
	env := newInitTestEnv(t)
	mustWriteInitAppFile(t, filepath.Join(env.workDir, "rules", "custom.yaml"), "custom\n")
	mustWriteInitAppFile(t, filepath.Join(env.workDir, "skills", "legacy", "tool.go"), "package legacy\n")

	status, _, stderr := runInitTest(t, env, "--bundle", "cli", "--force")
	if status != 0 {
		t.Fatalf("expected status 0, got %d: %s", status, stderr)
	}
	contextPath := filepath.Join(env.workDir, ".agent47", "context.md")
	assertInitAppFileContains(t, contextPath, "rules/rules-cli.yaml")
	data, err := os.ReadFile(contextPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "rules/custom.yaml") || strings.Contains(string(data), "skills/legacy") {
		t.Fatalf("force-generated context included removed legacy paths:\n%s", data)
	}
}

func TestRunInitAppliesWithoutConfirmationInCI(t *testing.T) {
	env := newInitTestEnv(t)
	t.Setenv("CI", "true")
	status, _, stderr := runInitTest(t, env)
	if status != 0 {
		t.Fatalf("expected init to apply without confirmation, status=%d stderr=%s", status, stderr)
	}
	assertInitAppFileExists(t, filepath.Join(env.workDir, "AGENTS.md"))
}

func TestRunInitReturnsUsageAndOperationalExitCodes(t *testing.T) {
	env := newInitTestEnv(t)
	status, stdout, stderr := runInitTest(t, env, "--bundle")
	if status != 2 || stdout != "" || !strings.Contains(stderr, initUsage) {
		t.Fatalf("expected usage status 2, got status=%d stdout=%s stderr=%s", status, stdout, stderr)
	}

	status, _, stderr = runInitTest(t, env, "--bundle", "missing")
	if status != 2 || !strings.Contains(stderr, "unknown bundle") {
		t.Fatalf("expected usage status 2, got status=%d stderr=%s", status, stderr)
	}
}

func TestRunInitRejectsRemovedYesFlag(t *testing.T) {
	env := newInitTestEnv(t)
	status, stdout, stderr := runInitTest(t, env, "--yes")
	if status != 2 || stdout != "" || !strings.Contains(stderr, initUsage) {
		t.Fatalf("expected removed flag to be a usage error, status=%d stdout=%s stderr=%s", status, stdout, stderr)
	}
}

func TestRunInitRejectsIncludedAndExcludedBundle(t *testing.T) {
	env := newInitTestEnv(t)
	status, stdout, stderr := runInitTest(t, env, "--bundle", "cli", "--exclude-bundle", "cli")
	if status != 2 || stdout != "" || !strings.Contains(stderr, initUsage) {
		t.Fatalf("expected usage status 2, got status=%d stdout=%s stderr=%s", status, stdout, stderr)
	}
}

func TestRunInitPreviewIsDeterministicAndNeverWrites(t *testing.T) {
	env := newInitTestEnv(t)

	status, first, stderr := runInitTest(t, env, "--bundle", "cli", "--preview")
	if status != 0 {
		t.Fatalf("expected status 0, got %d: %s", status, stderr)
	}
	status, second, stderr := runInitTest(t, env, "--bundle", "cli", "--dry-run")
	if status != 0 {
		t.Fatalf("expected status 0, got %d: %s", status, stderr)
	}
	if first != second {
		t.Fatalf("preview and dry-run differ:\npreview:\n%s\ndry-run:\n%s", first, second)
	}
	if !strings.HasPrefix(first, "[INFO] Analyzing repository...\nPreview\n") {
		t.Fatalf("expected preview heading, got %s", first)
	}
	if !strings.Contains(first, "  remove:\n    (none)") {
		t.Fatalf("preview must include an empty removal group: %s", first)
	}
	if !strings.Contains(first, ".agent47/context.md") {
		t.Fatalf("preview must include generated context: %s", first)
	}
	if strings.Index(first, "AGENTS.md") > strings.Index(first, "rules/rules-cli.yaml") {
		t.Fatalf("expected sorted deterministic paths, got %s", first)
	}
	assertInitAppNotExists(t, filepath.Join(env.workDir, "AGENTS.md"))
	assertInitAppNotExists(t, filepath.Join(env.workDir, "rules"))
	assertInitAppNotExists(t, filepath.Join(env.workDir, ".agent47"))
}

func TestRunInitExplicitCompositionPreviewIsDeterministic(t *testing.T) {
	env := newInitTestEnv(t)
	var want string
	for _, bundles := range [][2]string{{"cli", "monorepo-tooling"}, {"monorepo-tooling", "cli"}, {"cli", "monorepo"}, {"monorepo", "cli"}} {
		for i := 0; i < 10; i++ {
			status, stdout, stderr := runInitTest(t, env, "--bundle", bundles[0], "--bundle", bundles[1], "--preview")
			if status != 0 {
				t.Fatalf("%v run %d: status %d, stderr=%s", bundles, i, status, stderr)
			}
			if want == "" {
				want = stdout
			}
			if stdout != want {
				t.Fatalf("%v run %d: plan differs\nwant:\n%s\ngot:\n%s", bundles, i, want, stdout)
			}
		}
	}
	if !strings.Contains(want, "rules-monorepo-tooling.yaml") || !strings.Contains(want, "rules-cli.yaml") {
		t.Fatalf("expected both project rules in the plan: %s", want)
	}
	if status, _, _ := runInitTest(t, env, "--bundle", "frontend", "--bundle", "monorepo", "--preview"); status != 2 {
		t.Fatalf("expected usage error for an unsupported pair, got %d", status)
	}
	assertInitAppNotExists(t, filepath.Join(env.workDir, "AGENTS.md"))
	assertInitAppNotExists(t, filepath.Join(env.workDir, "rules"))
	assertInitAppNotExists(t, filepath.Join(env.workDir, ".agent47"))
}

func TestRunInitConflictWarningReflectsFinalSelection(t *testing.T) {
	env := newInitTestEnv(t)
	mustWriteInitAppFile(t, filepath.Join(env.workDir, "package.json"), `{"dependencies":{"express":"4"}}`)
	mustWriteInitAppFile(t, filepath.Join(env.workDir, "main.tf"), "terraform {}\n")
	for _, tt := range []struct {
		name     string
		args     []string
		conflict bool
	}{
		{name: "automatic", conflict: true},
		{name: "explicit", args: []string{"--bundle", "backend"}},
		{name: "excluded", args: []string{"--exclude-bundle", "infra"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			status, stdout, stderr := runInitTest(t, env, append([]string{"--preview"}, tt.args...)...)
			if status != 0 {
				t.Fatalf("status %d: %s", status, stderr)
			}
			if !strings.Contains(stdout, "types: backend, infra") {
				t.Fatalf("expected the detected types in the plan: %s", stdout)
			}
			for _, warning := range []string{"unresolved project-type conflict", "no supported automatic composition"} {
				if strings.Contains(stdout, warning) != tt.conflict {
					t.Fatalf("warning %q present = %v, want %v:\n%s", warning, !tt.conflict, tt.conflict, stdout)
				}
			}
			if strings.Contains(stdout, "rules-backend.yaml") == tt.conflict {
				t.Fatalf("plan does not match the final selection:\n%s", stdout)
			}
		})
	}
}

func TestCollectInitWarningsSurfacesPolicyAndConflictRisks(t *testing.T) {
	result := analyze.AnalysisResult{
		Warnings: []string{"analysis warning"},
		AgentPolicy: analyze.AgentPolicy{
			Warnings:    []string{"repository entry limit reached"},
			AgentsFiles: []analyze.AgentPolicyFile{{Path: "packages/api/AGENTS.md", Scope: "packages/api"}},
			Tools: analyze.AgentPolicyTools{
				Codex: analyze.ToolPolicy{
					State:    analyze.PolicyInvalid,
					Evidence: []string{".codex/config.toml"},
					Warnings: []string{"invalid TOML"},
				},
			},
		},
	}
	warnings := collectInitWarnings(result, resolve.InstallSet{
		UnresolvedConflict:   true,
		ConflictProjectTypes: []string{"backend", "infra"},
	})

	for _, want := range []string{
		"analysis warning",
		"agent policy warning: repository entry limit reached",
		"nested policy detected: packages/api/AGENTS.md",
		"vendor policy detected: codex (invalid): .codex/config.toml",
		"codex policy warning: invalid TOML",
		"unresolved project-type conflict; using the base bundle: backend, infra",
	} {
		if !containsStringValue(warnings, want) {
			t.Fatalf("expected warning %q, got %v", want, warnings)
		}
	}
}

type initTestEnv struct {
	repoRoot string
	workDir  string
	cfg      runtime.Config
}

func newInitTestEnv(t *testing.T) initTestEnv {
	t.Helper()
	baseDir := t.TempDir()
	repoRoot := filepath.Join(baseDir, "repo")
	workDir := filepath.Join(baseDir, "work")
	if err := copyInitAppDir(filepath.Join(initAppRepoRoot(t), "templates"), filepath.Join(repoRoot, "templates")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return initTestEnv{
		repoRoot: repoRoot,
		workDir:  workDir,
		cfg: runtime.Config{
			Version:      "vtest",
			TemplateMode: runtime.TemplateModeFilesystem,
			RepoRoot:     repoRoot,
		},
	}
}

func runInitTest(t *testing.T, env initTestEnv, args ...string) (int, string, string) {
	t.Helper()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	root := NewRoot(cli.NewOutput(&stdout, &stderr))

	oldWorkDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(env.workDir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(oldWorkDir) }()

	status := root.runInit(context.Background(), env.cfg, args)
	return status, stdout.String(), stderr.String()
}

func initAppRepoRoot(t *testing.T) string {
	t.Helper()
	workDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(workDir, "..", ".."))
}

func copyInitAppDir(source, destination string) error {
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(destination, 0o755); err != nil {
		return err
	}
	for _, entry := range entries {
		sourcePath := filepath.Join(source, entry.Name())
		destinationPath := filepath.Join(destination, entry.Name())
		if entry.IsDir() {
			if err := copyInitAppDir(sourcePath, destinationPath); err != nil {
				return err
			}
			continue
		}
		data, err := os.ReadFile(sourcePath)
		if err != nil {
			return err
		}
		if err := os.WriteFile(destinationPath, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func mustWriteInitAppFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertInitAppFileExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected file to exist: %s", path)
	}
}

func assertInitAppNotExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected path not to exist: %s", path)
	}
}

func assertInitAppFileContains(t *testing.T, path, fragment string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), fragment) {
		t.Fatalf("expected %s to contain %q, got %s", path, fragment, data)
	}
}

func readInitAppFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func assertInitAppFilesEqual(t *testing.T, wantPath, gotPath string) {
	t.Helper()
	if readInitAppFile(t, gotPath) != readInitAppFile(t, wantPath) {
		t.Fatalf("expected %s to match %s byte for byte", gotPath, wantPath)
	}
}

func containsStringValue(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
