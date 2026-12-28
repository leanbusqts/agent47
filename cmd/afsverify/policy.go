package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
)

// maintainerFragments must never reach a project through the installed policy.
var maintainerFragments = []string{
	"SPEC.md", "SNAPSHOT.md", "/Users/", "/home/",
	"#approval-and-severity", "#dependency-policy", "Execution Model",
}

type deepFinding struct {
	RuleID   string `json:"rule_id"`
	Path     string `json:"path"`
	Evidence string `json:"evidence"`
}

type deepReport struct {
	Readiness *struct {
		Status     string `json:"status"`
		Dimensions struct {
			Safety string `json:"safety"`
		} `json:"dimensions"`
	} `json:"agent_readiness"`
	Audit *struct {
		DriftFindings  []deepFinding     `json:"drift_findings"`
		PromptFindings []deepFinding     `json:"prompt_findings"`
		Truncations    []json.RawMessage `json:"truncations"`
	} `json:"deep_audit"`
}

type policyFixture struct {
	name      string
	files     map[string]string
	initArgs  []string
	rules     []string
	wantReady bool
}

func policyFixtures() []policyFixture {
	base := []string{"rules-cross.yaml", "security-global.yaml", "security-shell.yaml"}
	withBase := func(extra ...string) []string {
		rules := append(append([]string(nil), base...), extra...)
		sort.Strings(rules)
		return rules
	}
	return []policyFixture{
		{name: "empty", rules: withBase()},
		{
			name:  "go-minimal",
			files: map[string]string{"go.mod": "module example.com/minimal\n"},
			rules: withBase("rules-go.yaml", "security-go.yaml"),
		},
		{
			name: "go-ready",
			files: map[string]string{
				"go.mod":          "module example.com/ready\n",
				"service_test.go": "package ready\n",
				"README.md":       "# Ready\n\nBuild with `make build` and verify with `make test`.\n",
				"Makefile":        "build:\n\tgo build ./...\n\ntest:\n\tgo test ./...\n",
			},
			rules:     withBase("rules-go.yaml", "security-go.yaml"),
			wantReady: true,
		},
		{
			name:     "cli",
			initArgs: []string{"--bundle", "cli"},
			rules:    withBase("rules-cli.yaml", "shared-cli-behavior.yaml", "shared-testing.yaml"),
		},
		{
			name:     "infra",
			initArgs: []string{"--bundle", "infra"},
			rules:    withBase("rules-infra.yaml"),
		},
	}
}

func verifyInstalledPolicy(env *installedEnv) error {
	if err := verifyFreshInstall(env); err != nil {
		return err
	}
	for _, fixture := range policyFixtures() {
		if err := verifyPolicyFixture(env, fixture); err != nil {
			return fmt.Errorf("policy fixture %s: %w", fixture.name, err)
		}
	}
	return nil
}

func verifyPolicyFixture(env *installedEnv, fixture policyFixture) error {
	project := filepath.Join(env.tempRoot, "policy-"+fixture.name)
	if err := os.MkdirAll(project, 0o755); err != nil {
		return err
	}
	if err := writeProjectFiles(project, fixture.files); err != nil {
		return err
	}
	if _, _, err := env.runPublishedAfs(project, append([]string{"init"}, fixture.initArgs...)...); err != nil {
		return err
	}
	if err := checkInstalledPolicy(env.repoRoot, project, fixture.rules); err != nil {
		return err
	}
	report, err := env.analyzeDeep(project)
	if err != nil {
		return err
	}
	if err := checkCleanReport(report, fixture.wantReady); err != nil {
		return err
	}

	// A live link to a missing file must still be reported; otherwise a filter
	// that hides every stale reference would satisfy the checks above.
	policyPath := filepath.Join(project, "AGENTS.md")
	original, err := os.ReadFile(policyPath)
	if err != nil {
		return err
	}
	broken := append(append([]byte(nil), original...), []byte("\nSee [the guide](docs/missing-guide.md).\n")...)
	if err := os.WriteFile(policyPath, broken, 0o644); err != nil {
		return err
	}
	report, err = env.analyzeDeep(project)
	if err != nil {
		return err
	}
	if !hasStaleReference(report, "docs/missing-guide.md") {
		return fmt.Errorf("a live link to a missing file was not reported as PA-008")
	}
	return os.WriteFile(policyPath, original, 0o644)
}

func (env *installedEnv) analyzeDeep(project string) (deepReport, error) {
	stdout, stderr, err := env.runPublishedAfs(project, "analyze", "--deep", "--json")
	if err != nil {
		return deepReport{}, err
	}
	if strings.TrimSpace(stderr) != "" {
		return deepReport{}, fmt.Errorf("deep analysis wrote diagnostics to stderr: %q", stderr)
	}
	return parseDeepReport([]byte(stdout))
}

func parseDeepReport(stdout []byte) (deepReport, error) {
	var report deepReport
	if err := json.Unmarshal(stdout, &report); err != nil {
		return deepReport{}, fmt.Errorf("deep analysis JSON is invalid: %w", err)
	}
	if report.Readiness == nil || report.Audit == nil {
		return deepReport{}, fmt.Errorf("deep analysis JSON lacks agent_readiness or deep_audit")
	}
	return report, nil
}

func checkCleanReport(report deepReport, wantReady bool) error {
	if report.Readiness.Dimensions.Safety != "ready" {
		return fmt.Errorf("safety is %q, want ready", report.Readiness.Dimensions.Safety)
	}
	if len(report.Audit.Truncations) != 0 {
		return fmt.Errorf("unexpected truncations: %s", report.Audit.Truncations)
	}
	for _, finding := range report.Audit.DriftFindings {
		if finding.RuleID == "PA-008" {
			return fmt.Errorf("unexpected stale reference: %+v", finding)
		}
	}
	if !wantReady {
		return nil
	}
	if report.Readiness.Status != "ready" {
		return fmt.Errorf("readiness is %q, want ready", report.Readiness.Status)
	}
	if len(report.Audit.DriftFindings) != 0 || len(report.Audit.PromptFindings) != 0 {
		return fmt.Errorf("unexpected findings: drift=%+v prompt=%+v", report.Audit.DriftFindings, report.Audit.PromptFindings)
	}
	return nil
}

func hasStaleReference(report deepReport, path string) bool {
	for _, finding := range report.Audit.DriftFindings {
		if finding.RuleID == "PA-008" && finding.Path == "AGENTS.md" && strings.Contains(finding.Evidence, path) {
			return true
		}
	}
	return false
}

func checkInstalledPolicy(repoRoot, project string, wantRules []string) error {
	want, err := os.ReadFile(filepath.Join(repoRoot, "templates", "base", "AGENTS.md"))
	if err != nil {
		return err
	}
	got, err := os.ReadFile(filepath.Join(project, "AGENTS.md"))
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return fmt.Errorf("installed AGENTS.md differs from the candidate template")
	}
	entries, err := os.ReadDir(filepath.Join(project, "rules"))
	if err != nil {
		return err
	}
	paths := []string{"AGENTS.md"}
	var rules []string
	for _, entry := range entries {
		rules = append(rules, entry.Name())
		paths = append(paths, filepath.Join("rules", entry.Name()))
	}
	if !reflect.DeepEqual(rules, wantRules) {
		return fmt.Errorf("installed rules are %v, want %v", rules, wantRules)
	}
	for _, path := range paths {
		body, err := os.ReadFile(filepath.Join(project, path))
		if err != nil {
			return err
		}
		for _, fragment := range maintainerFragments {
			if bytes.Contains(body, []byte(fragment)) {
				return fmt.Errorf("%s contains maintainer-specific content %q", path, fragment)
			}
		}
	}
	return nil
}

func verifyInstalledMapPolicy(env *installedEnv) error {
	if err := verifyFreshInstall(env); err != nil {
		return err
	}
	project := filepath.Join(env.tempRoot, "map-policy")
	if err := os.MkdirAll(project, 0o755); err != nil {
		return err
	}
	if _, _, err := env.runPublishedAfs(project, "init", "--bundle", "cli"); err != nil {
		return err
	}
	stdout := ""
	for refresh := 1; refresh <= 2; refresh++ {
		var err error
		if stdout, _, err = env.runPublishedAfs(project, "map"); err != nil {
			return err
		}
		content, err := os.ReadFile(filepath.Join(project, ".agent47", "context.md"))
		if err != nil {
			return err
		}
		for _, rule := range []string{"rules-cli.yaml", "shared-cli-behavior.yaml", "shared-testing.yaml"} {
			if !bytes.Contains(content, []byte("`rules/"+rule+"`")) {
				return fmt.Errorf("refresh %d dropped installed rule %s", refresh, rule)
			}
		}
	}
	if !strings.Contains(stdout, "is current") {
		return fmt.Errorf("second identical map was not current: %q", stdout)
	}
	return nil
}

func verifyInstalledInitPreservesDocuments(env *installedEnv) error {
	if err := verifyFreshInstall(env); err != nil {
		return err
	}
	project := filepath.Join(env.tempRoot, "documents")
	documents := map[string]string{
		"README.md":      "# Readme\r\nno final newline",
		"SNAPSHOT.md":    "project snapshot\n",
		"SPEC.md":        "project spec\n\n",
		"docs/notes.md":  "notes\n",
		"src/custom.txt": "source\n",
	}
	if err := writeProjectFiles(project, documents); err != nil {
		return err
	}
	for _, args := range [][]string{{"init"}, {"init"}, {"init", "--force", "--preview"}, {"init", "--force"}} {
		if _, _, err := env.runPublishedAfs(project, args...); err != nil {
			return err
		}
		for path, want := range documents {
			got, err := os.ReadFile(filepath.Join(project, filepath.FromSlash(path)))
			if err != nil || string(got) != want {
				return fmt.Errorf("afs %s changed %s", strings.Join(args, " "), path)
			}
		}
	}
	return nil
}

func writeProjectFiles(project string, files map[string]string) error {
	for rel, body := range files {
		path := filepath.Join(project, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			return err
		}
	}
	return nil
}
