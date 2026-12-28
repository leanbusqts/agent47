package analyze

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestAnalyzeClassifiesCommonStacks(t *testing.T) {
	const manifest = `<manifest xmlns:android="http://schemas.android.com/apk/res/android"/>`
	tests := []struct {
		name     string
		files    map[string]string
		types    []string
		conflict bool
	}{
		{name: "rust library", files: map[string]string{"Cargo.toml": "[package]\nname = \"x\"\n", "src/lib.rs": ""}},
		{name: "python library", files: map[string]string{"pyproject.toml": "[project]\nname = \"x\"\n", "src/x/__init__.py": ""}},
		{name: "python application directory", files: map[string]string{"requirements.txt": "fastapi\n", "app/main.py": ""}},
		{name: "typescript library", files: map[string]string{"package.json": `{"keywords":["react"],"devDependencies":{"typescript":"5"}}`, "src/index.ts": ""}},
		{name: "plain gradle library", files: map[string]string{"build.gradle.kts": `plugins { id("java-library") }`, "src/main/java/A.java": ""}},
		{name: "spring gradle", files: map[string]string{"build.gradle": "plugins { id 'org.springframework.boot' version '3.3.0' }", "settings.gradle": "", "src/main/java/A.java": ""}, types: []string{"backend"}},
		{name: "spring maven", files: map[string]string{"pom.xml": "<project><parent><groupId>org.springframework.boot</groupId></parent></project>", "src/main/java/A.java": ""}, types: []string{"backend"}},
		{name: "plain maven library", files: map[string]string{"pom.xml": "<project><groupId>example</groupId></project>", "src/main/java/A.java": ""}},
		{name: "android manifest", files: map[string]string{"build.gradle.kts": "", "settings.gradle.kts": `include(":app")`, "app/build.gradle.kts": "", "app/src/main/AndroidManifest.xml": manifest, "app/src/main/java/A.kt": ""}, types: []string{"mobile"}},
		{name: "android plugin", files: map[string]string{"build.gradle.kts": `plugins { id("com.android.library") }`, "src/main/java/A.kt": ""}, types: []string{"mobile"}},
		{name: "android version catalog", files: map[string]string{"settings.gradle.kts": "", "gradle/libs.versions.toml": `agp = { id = "com.android.application" }`, "app/src/main/java/A.kt": ""}, types: []string{"mobile"}},
		{name: "native mobile directories", files: map[string]string{"pubspec.yaml": "name: x\n", "android/build.gradle": "", "ios/Podfile": ""}, types: []string{"mobile"}},
		{name: "react", files: map[string]string{"package.json": `{"dependencies":{"react":"18"}}`, "src/App.tsx": ""}, types: []string{"frontend"}},
		{name: "vue", files: map[string]string{"package.json": `{"dependencies":{"vue":"3"}}`, "src/App.vue": ""}, types: []string{"frontend"}},
		{name: "svelte", files: map[string]string{"package.json": `{"devDependencies":{"svelte":"5"}}`, "src/App.svelte": ""}, types: []string{"frontend"}},
		{name: "angular", files: map[string]string{"package.json": `{"dependencies":{"@angular/core":"18"}}`, "src/main.ts": ""}, types: []string{"frontend"}},
		{name: "ui components without a known framework", files: map[string]string{"package.json": `{"dependencies":{"preact":"10"}}`, "src/app.jsx": ""}, types: []string{"frontend"}},
		{name: "vite application", files: map[string]string{"package.json": `{"devDependencies":{"vite":"5"}}`, "vite.config.ts": "", "src/main.ts": ""}, types: []string{"frontend"}},
		{name: "express", files: map[string]string{"package.json": `{"dependencies":{"express":"4"}}`, "src/index.js": ""}, types: []string{"backend"}},
		{name: "react and express", files: map[string]string{"package.json": `{"dependencies":{"react":"18","express":"4"}}`, "src/App.tsx": "", "api/index.js": ""}, types: []string{"backend", "frontend"}},
		{name: "go gin service", files: map[string]string{"go.mod": "module x\n\nrequire github.com/gin-gonic/gin v1.10.0\n", "main.go": ""}, types: []string{"backend"}},
		{name: "go gin with commands", files: map[string]string{"go.mod": "module x\n\nrequire github.com/gin-gonic/gin v1.10.0\n", "cmd/api/main.go": ""}, types: []string{"backend", "cli"}},
		{name: "go cli", files: map[string]string{"go.mod": "module x\n\nrequire github.com/spf13/cobra v1.8.0\n", "main.go": ""}, types: []string{"cli"}},
		{name: "node cli", files: map[string]string{"package.json": `{"bin":{"x":"x.js"}}`, "x.js": ""}, types: []string{"cli"}},
		{name: "monorepo with nested ui", files: map[string]string{"package.json": `{"devDependencies":{"turbo":"2"}}`, "turbo.json": "{}", "apps/web/src/App.tsx": ""}, types: []string{"monorepo-tooling"}},
		{name: "tauri", files: map[string]string{"package.json": `{"devDependencies":{"typescript":"5"}}`, "src-tauri/tauri.conf.json": "{}", "src/main.ts": ""}, types: []string{"desktop"}},
		{name: "unsupported pair", files: map[string]string{"package.json": `{"dependencies":{"express":"4"}}`, "main.tf": ""}, types: []string{"backend", "infra"}, conflict: true},
		{name: "unsupported triple", files: map[string]string{"package.json": `{"bin":"x.js","dependencies":{"react":"18","express":"4"}}`}, types: []string{"backend", "cli", "frontend"}, conflict: true},
		{name: "spring with removed Android plugin", files: map[string]string{"build.gradle.kts": "plugins { id(\"org.springframework.boot\") } // com.android.application\n/* id(\"com.android.library\") */"}, types: []string{"backend"}},
		{name: "plugin dependency only", files: map[string]string{"build.gradle.kts": `dependencies { implementation("com.android.tools.build:gradle:8.0") }`}},
		{name: "commented versions", files: map[string]string{"gradle/libs.versions.toml": "# app = { id = 'com.android.application' }"}},
		{name: "commented Maven dependency", files: map[string]string{"pom.xml": "<project><!-- <groupId>org.springframework</groupId> --></project>"}},
		{name: "spring implementation", files: map[string]string{"build.gradle": `dependencies { implementation 'org.springframework:spring-web:6.0' }`}, types: []string{"backend"}},
		{name: "native React", files: map[string]string{"package.json": `{"dependencies":{"react":"18","react-native":"0.76"}}`, "src/App.tsx": "", "ios/Podfile": "", "android/build.gradle": ""}, types: []string{"mobile"}},
		{name: "native React without platform dirs", files: map[string]string{"package.json": `{"dependencies":{"react-native":"0.76"}}`}, types: []string{"mobile"}},
		{name: "native React with explicit web app", files: map[string]string{"package.json": `{"dependencies":{"react-native":"0.76","next":"15"}}`}, types: []string{"frontend", "mobile"}, conflict: true},
		{name: "false bin", files: map[string]string{"package.json": `{"bin":false,"dependencies":{"react":"18","express":"4"}}`}, types: []string{"backend", "frontend"}},
		{name: "blank bin", files: map[string]string{"package.json": `{"bin":" "}`}},
		{name: "bad bin object", files: map[string]string{"package.json": `{"bin":{"tool":false}}`}},
		{name: "empty bin object", files: map[string]string{"package.json": `{"bin":{}}`}},
		{name: "commented go dependencies", files: map[string]string{"go.mod": "module example.org/demo\n// require github.com/gin-gonic/gin v1.1.0\n// github.com/spf13/cobra\n"}},
		{name: "go block", files: map[string]string{"go.mod": "module example.org/demo\nrequire (\n github.com/labstack/echo/v4 v4.1.0\n github.com/spf13/cobra v1.8.0\n)\n"}, types: []string{"backend", "cli"}},
		{name: "android groovy plugin", files: map[string]string{"app/build.gradle": "apply plugin: 'com.android.application'"}, types: []string{"mobile"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for path, body := range tt.files {
				mustWriteAnalyzeFile(t, filepath.Join(root, path), body)
			}
			result, err := (Service{}).Analyze(root)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, projectType := range result.ProjectTypes {
				got = append(got, projectType.ID)
			}
			if !reflect.DeepEqual(got, tt.types) {
				t.Errorf("project types = %v, want %v", got, tt.types)
			}
			if result.UnresolvedConflict != tt.conflict {
				t.Errorf("unresolved conflict = %v, want %v", result.UnresolvedConflict, tt.conflict)
			}
			for _, projectType := range result.ProjectTypes {
				assertObservedEvidence(t, root, projectType.ID, projectType.Evidence)
			}
			for _, technology := range result.Technologies {
				assertObservedEvidence(t, root, technology.ID, technology.Evidence)
			}
		})
	}
}

// assertObservedEvidence checks each entry against the repository on disk. An
// entry is a path, a "dir/", a "name.*" pattern, or a "<kind> files" group.
func assertObservedEvidence(t *testing.T, root, id string, entries []string) {
	t.Helper()
	if len(entries) == 0 {
		t.Errorf("%s has no evidence", id)
	}
	for _, entry := range entries {
		found := false
		switch {
		case strings.HasSuffix(entry, " files"):
			suffixes := strings.Split(strings.TrimSuffix(entry, " files"), "/")
			if entry == "shell files" {
				suffixes = []string{".sh", ".bash", ".bats"}
			}
			err := filepath.WalkDir(root, func(path string, _ os.DirEntry, err error) error {
				for _, suffix := range suffixes {
					found = found || strings.HasSuffix(path, suffix)
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		case strings.HasSuffix(entry, "*"):
			// Patterns match file names at any depth.
			err := filepath.WalkDir(root, func(path string, _ os.DirEntry, err error) error {
				found = found || strings.HasPrefix(filepath.Base(path), strings.TrimSuffix(entry, "*"))
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		default:
			info, err := os.Stat(filepath.Join(root, entry))
			found = err == nil && info.IsDir() == strings.HasSuffix(entry, "/")
		}
		if !found {
			t.Errorf("%s reports evidence that does not exist: %q", id, entry)
		}
	}
}

func TestSupportedCompositions(t *testing.T) {
	for _, tt := range []struct {
		ids  []string
		want bool
	}{
		{nil, true},
		{[]string{"infra"}, true},
		{[]string{"backend", "cli"}, true},
		{[]string{"backend", "frontend"}, true},
		{[]string{"cli", "monorepo-tooling"}, true},
		{[]string{"cli", "scripts"}, true},
		{[]string{"desktop", "plugin"}, true},
		{[]string{"desktop", "scripts"}, true},
		{[]string{"scripts", "cli"}, true},
		{[]string{"cli", "frontend"}, false},
		{[]string{"backend", "infra"}, false},
		{[]string{"backend", "cli", "frontend"}, false},
	} {
		if got := SupportedComposition(tt.ids); got != tt.want {
			t.Errorf("SupportedComposition(%v) = %v, want %v", tt.ids, got, tt.want)
		}
	}
}
