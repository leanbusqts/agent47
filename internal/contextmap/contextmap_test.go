package contextmap

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/leanbusqts/agent47/internal/analyze"
)

func TestBuildProducesDeterministicBoundedGraph(t *testing.T) {
	root := t.TempDir()
	mustWriteContextFile(t, root, "go.mod", "module example.com/project\n\ngo 1.22\n")
	mustWriteContextFile(t, root, "Makefile", "test:\n\t@echo recipe-body-sentinel\n\nrelease:\n\techo release\n")
	mustWriteContextFile(t, root, "cmd/tool/main.go", "package main\n\nimport \"example.com/project/internal/service\"\n\nfunc main() {}\n")
	mustWriteContextFile(t, root, "internal/service/service.go", "package service\n\nimport \"fmt\"\n")
	mustWriteContextFile(t, root, "internal/service/service_test.go", "package service\n")
	mustWriteContextFile(t, root, "AGENTS.md", "policy body is not copied\n")

	analysis := analyze.AnalysisResult{
		RepoShape:    "single-project",
		ProjectTypes: []analyze.DetectedProjectType{{ID: "cli"}},
		Technologies: []analyze.DetectedTechnology{{ID: "go"}},
	}
	first, err := Build(context.Background(), root, analysis, BuildOptions{PlannedPolicies: []string{"rules/rules-cli.yaml"}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := Build(context.Background(), root, analysis, BuildOptions{PlannedPolicies: []string{"rules/rules-cli.yaml"}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Content, second.Content) {
		t.Fatal("expected deterministic context output")
	}
	if len(first.Content) > MaxDocumentBytes {
		t.Fatalf("context exceeds bound: %d", len(first.Content))
	}
	for _, fragment := range []string{
		"# Repository Context",
		"`.` — Go module; evidence: `go.mod`",
		"`cmd/tool` -> `internal/service`",
		"`cmd/tool/main.go` — executable; confidence: high",
		"`internal/service` — 1 test files",
		"`make test` — evidence: `Makefile` (declared, not executed)",
		"`rules/rules-cli.yaml`",
	} {
		if !bytes.Contains(first.Content, []byte(fragment)) {
			t.Fatalf("expected %q in context:\n%s", fragment, first.Content)
		}
	}
	if bytes.Contains(first.Content, []byte("policy body is not copied")) || bytes.Contains(first.Content, []byte("recipe-body-sentinel")) {
		t.Fatal("context copied repository-controlled bodies")
	}
	if bytes.Contains(first.Content, []byte("go test ./...")) {
		t.Fatal("a declared test target must take precedence over the inferred Go command")
	}
	metadata, body, err := Parse(first.Content)
	if err != nil {
		t.Fatal(err)
	}
	if metadata.SchemaVersion != SchemaVersion || len(body) == 0 {
		t.Fatalf("unexpected metadata/body: %#v %q", metadata, body)
	}
	action, err := Decide(first.Content, second, false)
	if err != nil || action != ActionCurrent {
		t.Fatalf("expected current decision, action=%q err=%v", action, err)
	}
}

func TestBuildExcludesGeneratedContextAndHostilePaths(t *testing.T) {
	root := t.TempDir()
	mustWriteContextFile(t, root, "go.mod", "module example.com/project\n")
	mustWriteContextFile(t, root, "main.go", "package main\nfunc main() {}\n")
	mustWriteContextFile(t, root, ".agent47/context.md", "self-referential marker\n")
	mustWriteContextFile(t, root, "bad`INJECT.md", "# injected\n")

	document, err := Build(context.Background(), root, analyze.AnalysisResult{RepoShape: "single-project"}, BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(document.Content, []byte("self-referential marker")) || bytes.Contains(document.Content, []byte("bad`INJECT")) {
		t.Fatalf("unsafe or generated content leaked into map:\n%s", document.Content)
	}
	if !bytes.Contains(document.Content, []byte("unsafe or Markdown-active paths omitted")) {
		t.Fatalf("expected bounded omission note:\n%s", document.Content)
	}
}

func TestBuildModelsPostCleanupPolicyState(t *testing.T) {
	root := t.TempDir()
	mustWriteContextFile(t, root, "rules/custom.yaml", "rules: []\n")
	mustWriteContextFile(t, root, "skills/legacy/tool.go", "package legacy\n")
	document, err := Build(context.Background(), root, analyze.AnalysisResult{
		RepoShape:    "single-project",
		Technologies: []analyze.DetectedTechnology{{ID: "go", Confidence: analyze.ConfidenceHigh, Evidence: []string{".go files"}}},
	}, BuildOptions{
		PlannedPolicies: []string{"AGENTS.md", "rules/security-global.yaml"},
		ExcludedPaths:   []string{"rules", "skills"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(document.Content, []byte("rules/custom.yaml")) || bytes.Contains(document.Content, []byte("skills/legacy")) {
		t.Fatalf("cleanup targets leaked into post-init map:\n%s", document.Content)
	}
	if !bytes.Contains(document.Content, []byte("rules/security-global.yaml")) {
		t.Fatalf("planned policy missing from map:\n%s", document.Content)
	}
	if !bytes.Contains(document.Content, []byte("- Technologies: none detected")) {
		t.Fatalf("technology from removed legacy content leaked into map:\n%s", document.Content)
	}
}

func TestDecideProtectsManualAndUnknownContent(t *testing.T) {
	root := t.TempDir()
	mustWriteContextFile(t, root, "go.mod", "module example.com/project\n")
	document, err := Build(context.Background(), root, analyze.AnalysisResult{RepoShape: "single-project"}, BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}

	if action, err := Decide(nil, document, false); err != nil || action != ActionCreate {
		t.Fatalf("expected create, action=%q err=%v", action, err)
	}
	if _, err := Decide([]byte("user file\n"), document, false); !errors.Is(err, ErrUnknownContext) {
		t.Fatalf("expected unknown context error, got %v", err)
	}
	if action, err := Decide([]byte("user file\n"), document, true); err != nil || action != ActionUpdate {
		t.Fatalf("expected forced update, action=%q err=%v", action, err)
	}
	future := bytes.Replace(document.Content, []byte(`"schema_version":1`), []byte(`"schema_version":2`), 1)
	if _, err := Decide(future, document, false); !errors.Is(err, ErrUnknownContext) {
		t.Fatalf("expected future schema protection, got %v", err)
	}

	modified := append([]byte(nil), document.Content...)
	modified = append(modified, []byte("manual edit\n")...)
	if _, err := Decide(modified, document, false); !errors.Is(err, ErrModifiedContext) {
		t.Fatalf("expected modified context error, got %v", err)
	}
	if action, err := Decide(modified, document, true); err != nil || action != ActionUpdate {
		t.Fatalf("expected forced update, action=%q err=%v", action, err)
	}
}

func TestBuildHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Build(ctx, t.TempDir(), analyze.AnalysisResult{}, BuildOptions{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestSourceLanguagesAndManifestKinds(t *testing.T) {
	languages := map[string]string{
		"main.go": "go", "app.tsx": "javascript/typescript", "tool.py": "python",
		"lib.rs": "rust", "App.swift": "swift", "Main.kt": "java/kotlin",
		"Program.cs": "csharp", "native.cpp": "c/cpp", "task.rb": "ruby",
		"index.php": "php", "worker.exs": "elixir", "main.dart": "dart",
		"install.sh": "shell", "README.md": "",
	}
	for path, want := range languages {
		if got := sourceLanguage(path); got != want {
			t.Errorf("sourceLanguage(%q)=%q, want %q", path, got, want)
		}
	}

	manifests := map[string]string{
		"go.mod": "Go module", "go.work": "Go workspace", "package.json": "Node package/workspace",
		"pnpm-workspace.yaml": "pnpm workspace", "pyproject.toml": "Python project",
		"Cargo.toml": "Rust package/workspace", "Package.swift": "Swift package",
		"pom.xml": "Maven project", "build.gradle.kts": "Gradle project",
		"composer.json": "PHP package", "Gemfile": "Ruby project", "mix.exs": "Elixir project",
		"pubspec.yaml": "Dart package", "tool.csproj": "C# project", "tool.sln": "C# solution",
		"README.md": "",
	}
	for path, want := range manifests {
		if got := packageManifestKind(path); got != want {
			t.Errorf("packageManifestKind(%q)=%q, want %q", path, got, want)
		}
	}
}

func TestTechnologyInventoryEvidence(t *testing.T) {
	cases := map[string]string{
		"go": "cmd/main.go", "node": "package.json", "typescript": "src/app.ts",
		"react": "src/app.tsx", "tailwind": "tailwind.config.js", "java-kotlin": "build.gradle.kts",
		"swift": "Package.swift", "python": "pyproject.toml", "csharp": "src/App.csproj",
		"shell": "install.sh", "infra": "terraform/main.tf", "workspace-tooling": "apps/web/package.json",
		"desktop-runtime": "src-tauri/tauri.conf.json", "plugin-hosting": ".codex-plugin/plugin.json",
		"vitest": "vitest.config.ts", "jest": "jest.config.js", "playwright": "playwright.config.ts",
		"cypress": "cypress.config.ts", "go-test": "service_test.go", "bats": "tests/unit/cli.bats",
	}
	for technology, path := range cases {
		if !technologyHasInventoryEvidence(technology, map[string]bool{path: true}) {
			t.Errorf("expected inventory evidence for %s from %s", technology, path)
		}
	}
	if technologyHasInventoryEvidence("go", map[string]bool{"README.md": true}) {
		t.Fatal("unexpected Go evidence from README")
	}
	if !technologyHasInventoryEvidence("future-tool", nil) {
		t.Fatal("unknown technologies should remain visible")
	}
}

func TestRelationshipAndPackageParsingHelpers(t *testing.T) {
	pattern := regexp.MustCompile(`(?:from|import)\s+["']([^"']+)["']`)
	got := regexpMatches(pattern, []byte(`import "./local"; import "../bad"; import "./local"`))
	if !reflect.DeepEqual(got, []string{"../bad", "./local"}) {
		t.Fatalf("unexpected imports: %v", got)
	}
	for value, want := range map[string]bool{"./local": true, "pkg/name": true, "../bad": true, "": false, ".": false, "a//b": false} {
		if got := safeImportSpec(value); got != want {
			t.Errorf("safeImportSpec(%q)=%v, want %v", value, got, want)
		}
	}

	states := map[string]*componentState{".": {}, "src": {}, "src/lib": {}, "pkg": {}}
	if got := resolveRelativeComponent(sourceFile{Dir: "src", Language: "javascript/typescript"}, "./lib/tool.ts", states); got != "src/lib" {
		t.Fatalf("unexpected JS relationship: %q", got)
	}
	if got := resolveRelativeComponent(sourceFile{Dir: "pkg/api", Language: "python"}, "..models", states); got != "pkg" {
		t.Fatalf("unexpected Python relationship: %q", got)
	}

	commands := packageCommands([]byte(`{"packageManager":"pnpm@10","scripts":{"test":"vitest","build":"tsc","clean":"rm -rf dist","bad/name":"x"}}`))
	if len(commands) != 2 {
		t.Fatalf("unexpected package commands: %+v", commands)
	}
	if got := packageCommands([]byte(`not-json`)); got != nil {
		t.Fatalf("expected invalid JSON to be ignored, got %+v", got)
	}
}

func TestVerificationCommandEvidence(t *testing.T) {
	const goMod = "module example.com/project\n\ngo 1.22\n"
	goTest := "`go test ./...` — evidence: `go.mod` (inferred, not executed)"
	cargoTest := "`cargo test` — evidence: `Cargo.toml` (inferred, not executed)"
	makeTest := "`make test` — evidence: `Makefile` (declared, not executed)"
	cases := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"make explicit target", map[string]string{"Makefile": "test: deps\n\ttrue\nlint:\n\ttrue\n"}, []string{makeTest, "`make lint` — evidence: `Makefile` (declared, not executed)"}},
		{"make double colon target", map[string]string{"Makefile": "test::\n\ttrue\n"}, []string{makeTest}},
		{"make recipe body", map[string]string{"Makefile": "all:\n\ttest: nope\n"}, nil},
		{"make comment", map[string]string{"Makefile": "# test: run everything\n"}, nil},
		{"make variables", map[string]string{"Makefile": "test := 1\ncheck:=1\nlint::=1\nverify:::=1\nbuild: FLAGS = -g\nsmoke: export MODE := fast\n"}, nil},
		{"make continued value", map[string]string{"Makefile": "HELP = usage \\\ntest: run everything\n"}, nil},
		{"make define body", map[string]string{"Makefile": "define HELP\ntest: run everything\nendef\n"}, nil},
		{"make cleanup target", map[string]string{"Makefile": "clean-test:\n\ttrue\n"}, nil},
		{"cleanup leaves fallback", map[string]string{"go.mod": goMod, "Makefile": "test-clean:\n\ttrue\ncheck-cleanup:\n\ttrue\n", "package.json": `{"scripts":{"test:remove:all":"true","test:Clean":"true"}}`}, []string{goTest}},
		{"middle test wins", map[string]string{"go.mod": goMod, "Makefile": "go-test-unit:\n\ttrue\n"}, []string{"`make go-test-unit` — evidence: `Makefile` (declared, not executed)"}},

		{"package script", map[string]string{"package.json": `{"packageManager":"pnpm@10","scripts":{"test":"vitest"}}`}, []string{"`pnpm run test` — evidence: `package.json` (declared, not executed)"}},
		{"package invalid values", map[string]string{"package.json": `{"scripts":{"test":"","lint":" ","check":null,"build":true,"verify":{"a":"b"}}}`}, nil},
		{"package invalid name", map[string]string{"package.json": "{\"scripts\":{\"test `x`\":\"true\",\"a/test\":\"true\"}}"}, nil},
		{"package missing scripts", map[string]string{"package.json": `{"name":"x"}`}, nil},
		{"package invalid JSON", map[string]string{"package.json": `{"scripts":{"test":"x"}`}, nil},

		{"go module", map[string]string{"go.mod": goMod}, []string{goTest}},
		{"go module with comments and blocks", map[string]string{"go.mod": "// Deprecated: old\nmodule \"example.com/p\" // note\n\nrequire (\n\texample.com/a v1.0.0\n)\n"}, []string{goTest}},
		{"go nested module", map[string]string{"svc/go.mod": goMod}, nil},
		{"go workspace only", map[string]string{"go.work": "go 1.22\n"}, nil},
		{"go malformed", map[string]string{"go.mod": "module\n"}, nil},
		{"go bad version", map[string]string{"go.mod": goMod + "go nonsense\n"}, nil},
		{"go incomplete require", map[string]string{"go.mod": goMod + "require\n"}, nil},
		{"go bad requirement block", map[string]string{"go.mod": goMod + "require (\n example.org/x\n)\n"}, nil},
		{"go unbalanced quote", map[string]string{"go.mod": "module \"example.org/x\n"}, nil},
		{"go unknown directive", map[string]string{"go.mod": "module example.com/p\nnot a go.mod\n"}, nil},
		{"go unterminated block", map[string]string{"go.mod": "module example.com/p\nrequire (\n"}, nil},

		{"cargo package", map[string]string{"Cargo.toml": "[package]\nname = \"x\"\n"}, []string{cargoTest}},
		{"cargo workspace", map[string]string{"Cargo.toml": "[ workspace ] # root\nmembers = [\"a\"]\n"}, []string{cargoTest}},
		{"cargo empty", map[string]string{"Cargo.toml": ""}, nil},
		{"cargo unrelated", map[string]string{"Cargo.toml": "[profile.release]\nlto = true\n# [package]\n"}, nil},
		{"cargo header in string", map[string]string{"Cargo.toml": "[profile.dev]\nx = \"\"\"\n[package]\n\"\"\"\n"}, nil},
		{"cargo nested", map[string]string{"crates/a/Cargo.toml": "[package]\n"}, nil},

		{"pytest in pyproject", map[string]string{"pyproject.toml": "[tool.pytest.ini_options]\naddopts = \"-q\"\n"}, []string{"`pytest` — evidence: `pyproject.toml` (inferred, not executed)"}},
		{"pytest ini", map[string]string{"pytest.ini": "[pytest]\n"}, []string{"`pytest` — evidence: `pytest.ini` (inferred, not executed)"}},
		{"pytest both", map[string]string{"pytest.ini": "[pytest]\n", "pyproject.toml": "[tool.pytest.ini_options]\n"}, []string{"`pytest` — evidence: `pytest.ini` (inferred, not executed)"}},
		{"python dependency only", map[string]string{"pyproject.toml": "[project]\ndependencies = [\"pytest\"]\n[tool.black]\n", "test_app.py": "import pytest\n"}, nil},
		{"pytest ini unrelated", map[string]string{"pytest.ini": "[flake8]\n"}, nil},
		{"pytest nested", map[string]string{"svc/pytest.ini": "[pytest]\n"}, nil},

		{"gradle unix", map[string]string{"gradlew": "#!/bin/sh\n", "build.gradle": ""}, []string{"`./gradlew test` — evidence: `gradlew`, `build.gradle` (inferred for Unix-like systems, not executed)"}},
		{"gradle both", map[string]string{"gradlew": "#!/bin/sh\n", "gradlew.bat": "@echo off\n", "settings.gradle.kts": ""}, []string{
			"`./gradlew test` — evidence: `gradlew`, `settings.gradle.kts` (inferred for Unix-like systems, not executed)",
			"`.\\gradlew.bat test` — evidence: `gradlew.bat`, `settings.gradle.kts` (inferred for Windows, not executed)",
		}},
		{"gradle windows only", map[string]string{"gradlew.bat": "@echo off\n", "build.gradle.kts": ""}, []string{"`.\\gradlew.bat test` — evidence: `gradlew.bat`, `build.gradle.kts` (inferred for Windows, not executed)"}},
		{"gradle without wrapper", map[string]string{"build.gradle": ""}, nil},
		{"gradle wrapper alone", map[string]string{"gradlew": "#!/bin/sh\n"}, nil},
		{"gradle nested build", map[string]string{"gradlew": "#!/bin/sh\n", "app/build.gradle": ""}, nil},

		{"declared test wins", map[string]string{"go.mod": goMod, "Makefile": "unit-test:\n\ttrue\n"}, []string{"`make unit-test` — evidence: `Makefile` (declared, not executed)"}},
		{"build target keeps fallback", map[string]string{"go.mod": goMod, "Makefile": "build:\n\ttrue\n"}, []string{goTest, "`make build` — evidence: `Makefile` (declared, not executed)"}},
		{"invalid script keeps fallback", map[string]string{"go.mod": goMod, "package.json": `{"scripts":{"test":null}}`}, []string{goTest}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for path, body := range tc.files {
				mustWriteContextFile(t, root, path, body)
			}
			got := commandLines(t, buildContext(t, root))
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("commands:\n got %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestVerificationCommandsFollowEvidenceChanges(t *testing.T) {
	root := t.TempDir()
	mustWriteContextFile(t, root, "go.mod", "module example.com/project\n")
	inferred := buildContext(t, root)

	mustWriteContextFile(t, root, "Makefile", "test:\n\ttrue\n")
	declared := buildContext(t, root)
	if action, err := Decide(inferred.Content, declared, false); err != nil || action != ActionUpdate {
		t.Fatalf("expected declared evidence to refresh the map, action=%q err=%v", action, err)
	}
	if inferred.Metadata.SourceFingerprint == declared.Metadata.SourceFingerprint {
		t.Fatal("command evidence must change the source fingerprint")
	}

	if err := os.Remove(filepath.Join(root, "Makefile")); err != nil {
		t.Fatal(err)
	}
	if restored := buildContext(t, root); !bytes.Equal(restored.Content, inferred.Content) {
		t.Fatal("removing declared evidence must restore the inferred map")
	}
	if err := os.Remove(filepath.Join(root, "go.mod")); err != nil {
		t.Fatal(err)
	}
	if got := commandLines(t, buildContext(t, root)); got != nil {
		t.Fatalf("commands without evidence: %q", got)
	}
}

func TestVerificationCommandsIgnoreOversizedAndLinkedEvidence(t *testing.T) {
	root := t.TempDir()
	mustWriteContextFile(t, root, "go.mod", "module example.com/project\n"+strings.Repeat("// padding\n", maxFileBytes/10))
	mustWriteContextFile(t, root, "build.gradle", "")
	outside := filepath.Join(t.TempDir(), "gradlew")
	if err := os.WriteFile(outside, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "gradlew")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	document := buildContext(t, root)
	if got := commandLines(t, document); got != nil {
		t.Fatalf("unsafe evidence produced commands: %q", got)
	}
	if !bytes.Contains(document.Content, []byte("oversized files omitted")) {
		t.Fatalf("expected an oversized-file notice:\n%s", document.Content)
	}
}

func TestBuildNeverExecutesRepositoryCommands(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(t.TempDir(), "executed")
	mustWriteContextFile(t, root, "Makefile", "MARK := $(shell touch "+marker+")\ntest:\n\ttouch "+marker+"\n")
	mustWriteContextFile(t, root, "package.json", `{"scripts":{"test":"touch `+filepath.ToSlash(marker)+`"}}`)
	mustWriteContextFile(t, root, "build.gradle", "")
	wrapper := filepath.Join(root, "gradlew")
	if err := os.WriteFile(wrapper, []byte("#!/bin/sh\ntouch "+marker+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	document := buildContext(t, root)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("a repository command ran while mapping: %v", err)
	}
	if bytes.Contains(document.Content, []byte("touch")) {
		t.Fatalf("command bodies leaked into the map:\n%s", document.Content)
	}
}

func TestInspectSeparatesFullCatalogFromApplicablePolicy(t *testing.T) {
	root := t.TempDir()
	catalog, err := filepath.Glob(filepath.Join("..", "..", "rules", "*.yaml"))
	if err != nil || len(catalog) == 0 {
		t.Fatalf("read rule catalog: files=%d err=%v", len(catalog), err)
	}
	for _, path := range catalog {
		mustWriteContextFile(t, root, "rules/"+filepath.Base(path), "rules: []\n")
	}
	model, err := inspect(context.Background(), root, analyze.AnalysisResult{
		ProjectTypes: []analyze.DetectedProjectType{{ID: "cli"}},
	}, BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"rules/rules-cli.yaml", "rules/rules-cross.yaml", "rules/security-global.yaml", "rules/security-shell.yaml", "rules/shared-cli-behavior.yaml"}
	if !reflect.DeepEqual(model.Policies, want) {
		t.Fatalf("applicable policies = %v, want %v", model.Policies, want)
	}
	if len(model.InstalledPolicies) != len(catalog)-len(want) {
		t.Fatalf("installed policies = %v, want the other %d files", model.InstalledPolicies, len(catalog)-len(want))
	}
}

func TestInspectKeepsNestedTemplateSource(t *testing.T) {
	root := t.TempDir()
	for path, body := range map[string]string{
		"templates/base/payload.go":      "package payload\n",
		"internal/templates/loader.go":   "package templates\n",
		"internal/vendor/dependency.go":  "package dependency\n",
		"internal/generated/bindings.go": "package generated\n",
	} {
		mustWriteContextFile(t, root, path, body)
	}
	model, err := inspect(context.Background(), root, analyze.AnalysisResult{}, BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(model.Components) != 1 || model.Components[0].Path != "internal/templates" {
		t.Fatalf("unexpected components: %+v", model.Components)
	}
}

func buildContext(t *testing.T, root string) Document {
	t.Helper()
	document, err := Build(context.Background(), root, analyze.AnalysisResult{RepoShape: "single-project"}, BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return document
}

func commandLines(t *testing.T, document Document) []string {
	t.Helper()
	_, section, found := strings.Cut(string(document.Body), "## Verification Commands\n\n")
	if !found {
		t.Fatalf("missing verification section:\n%s", document.Body)
	}
	section, _, _ = strings.Cut(section, "\n\n")
	var result []string
	for _, line := range strings.Split(strings.TrimSpace(section), "\n") {
		if strings.HasPrefix(line, "- `") {
			result = append(result, strings.TrimPrefix(line, "- "))
		}
	}
	return result
}

func mustWriteContextFile(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
