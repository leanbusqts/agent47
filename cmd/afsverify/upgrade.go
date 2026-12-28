package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// verifyUpgradeWithoutForce checks that a runtime that differs from the source
// is kept whole until the user requests its replacement.
func verifyUpgradeWithoutForce(env *installedEnv) error {
	if err := verifyFreshInstall(env); err != nil {
		return err
	}
	build := exec.Command("go", "build", "-ldflags=-buildid=older-runtime", "-o", env.managedAfsPath(), "./cmd/afs")
	build.Env, build.Dir = env.baseEnv, env.repoRoot
	if _, _, err := runCombined(build); err != nil {
		return err
	}
	versionPath := filepath.Join(env.agentHome, "VERSION")
	policyPath := filepath.Join(env.agentHome, "templates", "base", "AGENTS.md")
	if err := os.WriteFile(versionPath, []byte("0.0.1\n"), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(policyPath, []byte("older policy\n"), 0o644); err != nil {
		return err
	}
	artifacts := []string{versionPath, policyPath, env.managedAfsPath()}
	before, err := readAll(artifacts)
	if err != nil {
		return err
	}

	for attempt := 1; attempt <= 2; attempt++ {
		stdout, stderr, err := env.runInstall("--non-interactive")
		if err != nil {
			return err
		}
		if output := stdout + stderr; !strings.Contains(output, "Upgrade skipped") || strings.Contains(output, "afs installed") {
			return fmt.Errorf("attempt %d did not report the skipped upgrade:\n%s", attempt, output)
		}
		after, err := readAll(artifacts)
		if err != nil {
			return err
		}
		for i := range artifacts {
			if !bytes.Equal(before[i], after[i]) {
				return fmt.Errorf("attempt %d changed %s without force", attempt, artifacts[i])
			}
		}
		if version, _, err := env.runPublishedAfs("", "version"); err != nil || !strings.Contains(version, "0.0.1") {
			return fmt.Errorf("attempt %d: version %q does not identify the kept runtime: %v", attempt, version, err)
		}
	}

	if _, _, err := env.runInstall("--force", "--non-interactive"); err != nil {
		return err
	}
	after, err := readAll(artifacts)
	if err != nil {
		return err
	}
	sources, err := readAll([]string{filepath.Join(env.repoRoot, "VERSION"), filepath.Join(env.repoRoot, "templates", "base", "AGENTS.md")})
	if err != nil {
		return err
	}
	if !bytes.Equal(bytes.TrimSpace(after[0]), bytes.TrimSpace(sources[0])) || !bytes.Equal(after[1], sources[1]) || bytes.Equal(after[2], before[2]) {
		return fmt.Errorf("forced upgrade did not replace every runtime artifact")
	}
	_, _, err = env.runPublishedAfs("", "doctor", "--fail-on-warn")
	return err
}

// verifyInstalledCompositions checks supported and unsupported explicit bundles.
func verifyInstalledCompositions(env *installedEnv) error {
	if err := verifyFreshInstall(env); err != nil {
		return err
	}
	project := filepath.Join(env.tempRoot, "composition")
	if err := os.MkdirAll(project, 0o755); err != nil {
		return err
	}
	var want string
	for _, pair := range [][2]string{{"cli", "monorepo-tooling"}, {"monorepo-tooling", "cli"}, {"cli", "monorepo"}, {"monorepo", "cli"}} {
		// Each process has its own map iteration seed.
		for i := 0; i < 5; i++ {
			plan, _, err := env.runPublishedAfs(project, "init", "--bundle", pair[0], "--bundle", pair[1], "--preview")
			if err != nil {
				return err
			}
			if want == "" {
				want = plan
			}
			if plan != want {
				return fmt.Errorf("plan for %v is not deterministic:\n%s\nwant:\n%s", pair, plan, want)
			}
		}
	}
	cmd := exec.Command(env.publishedAfsPath(), "init", "--bundle", "frontend", "--bundle", "monorepo", "--preview")
	cmd.Env, cmd.Dir = env.baseEnv, project
	if _, _, err := runCombined(cmd); err == nil || cmd.ProcessState.ExitCode() != 2 {
		return fmt.Errorf("expected exit 2 for an unsupported composition, got %v", err)
	}
	entries, err := os.ReadDir(project)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("preview wrote files to the project")
	}
	return verifyInstalledStacks(env)
}

// verifyInstalledStacks checks the project rules that init installs for common
// repositories, from detection to the files on disk.
func verifyInstalledStacks(env *installedEnv) error {
	projectRules := []string{"backend", "cli", "desktop", "frontend", "infra", "mobile", "monorepo-tooling", "plugin", "scripts"}
	for _, stack := range []struct {
		name  string
		files map[string]string
		args  []string
		rules string
	}{
		{name: "rust-library", files: map[string]string{"Cargo.toml": "[package]\n", "src/lib.rs": ""}},
		{name: "spring-comment", files: map[string]string{"build.gradle.kts": "plugins { id(\"org.springframework.boot\") } // removed com.android.application\n"}, rules: "backend"},
		{name: "native-react", files: map[string]string{"package.json": `{"dependencies":{"react":"18","react-native":"0.76"}}`, "src/App.tsx": "", "ios/Podfile": ""}, rules: "mobile"},
		{name: "invalid-bin", files: map[string]string{"package.json": `{"bin":false,"dependencies":{"react":"18","express":"4"}}`}, rules: "backend frontend"},
		{name: "spring", files: map[string]string{"build.gradle": "plugins { id 'org.springframework.boot' }\n", "src/main/java/App.java": ""}, rules: "backend"},
		{name: "react-express", files: map[string]string{"package.json": `{"dependencies":{"react":"18","express":"4"}}`, "src/App.tsx": ""}, rules: "backend frontend"},
		{name: "gin-command", files: map[string]string{"go.mod": "module x\n\nrequire github.com/gin-gonic/gin v1.10.0\n", "cmd/api/main.go": "package main\n"}, rules: "backend cli"},
		{name: "unsupported", files: map[string]string{"package.json": `{"dependencies":{"express":"4"}}`, "main.tf": ""}},
		{name: "settled-by-exclusion", files: map[string]string{"package.json": `{"dependencies":{"express":"4"}}`, "main.tf": ""}, args: []string{"--exclude-bundle", "infra"}, rules: "backend"},
	} {
		project := filepath.Join(env.tempRoot, "stack-"+stack.name)
		for path, body := range stack.files {
			target := filepath.Join(project, filepath.FromSlash(path))
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(target, []byte(body), 0o644); err != nil {
				return err
			}
		}
		if _, _, err := env.runPublishedAfs(project, append([]string{"init"}, stack.args...)...); err != nil {
			return err
		}
		var installed []string
		for _, rule := range projectRules {
			if pathExists(filepath.Join(project, "rules", "rules-"+rule+".yaml")) {
				installed = append(installed, rule)
			}
		}
		if got := strings.Join(installed, " "); got != stack.rules {
			return fmt.Errorf("stack %s installed project rules %q, want %q", stack.name, got, stack.rules)
		}
	}
	return nil
}

func readAll(paths []string) ([][]byte, error) {
	contents := make([][]byte, 0, len(paths))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		contents = append(contents, data)
	}
	return contents, nil
}
