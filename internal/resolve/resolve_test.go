package resolve

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/leanbusqts/agent47/internal/analyze"
	"github.com/leanbusqts/agent47/internal/manifest"
)

func TestResolveLowSignalFallsBackToBasePolicy(t *testing.T) {
	set, err := Resolve(analyze.AnalysisResult{LowSignal: true}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !equalStrings(set.Bundles, []string{"base"}) {
		t.Fatalf("expected base bundle only, got %v", set.Bundles)
	}
	if !containsString(set.Rules, "rules-cross.yaml") {
		t.Fatalf("expected base rules, got %v", set.Rules)
	}
	if !equalStrings(set.CreateFiles, []string{"AGENTS.md"}) {
		t.Fatalf("expected AGENTS.md as the only non-rule target, got %v", set.CreateFiles)
	}
}

func TestResolveAddsGoRulesForCLI(t *testing.T) {
	set, err := Resolve(analyze.AnalysisResult{
		ProjectTypes: []analyze.DetectedProjectType{{ID: "cli", Confidence: analyze.ConfidenceHigh}},
		Technologies: []analyze.DetectedTechnology{{ID: "go", Confidence: analyze.ConfidenceHigh}},
	}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"rules-cli.yaml", "rules-go.yaml", "security-go.yaml", "shared-cli-behavior.yaml", "shared-testing.yaml"} {
		if !containsString(set.Rules, want) {
			t.Fatalf("expected %s, got %v", want, set.Rules)
		}
	}
}

func TestResolveSupportsKnownComposition(t *testing.T) {
	set, err := Resolve(analyze.AnalysisResult{
		ProjectTypes: []analyze.DetectedProjectType{
			{ID: "cli", Confidence: analyze.ConfidenceHigh},
			{ID: "scripts", Confidence: analyze.ConfidenceHigh},
		},
	}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"base", "project-cli", "project-scripts", "shared-cli-behavior", "shared-testing"} {
		if !containsString(set.Bundles, want) {
			t.Fatalf("expected %s, got %v", want, set.Bundles)
		}
	}
}

func TestResolveConflictFallsBackToBase(t *testing.T) {
	set, err := Resolve(analyze.AnalysisResult{
		ProjectTypes: []analyze.DetectedProjectType{
			{ID: "backend", Confidence: analyze.ConfidenceHigh},
			{ID: "infra", Confidence: analyze.ConfidenceHigh},
		},
		UnresolvedConflict:   true,
		ConflictProjectTypes: []string{"backend", "infra"},
	}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !equalStrings(set.Bundles, []string{"base"}) || !set.UnresolvedConflict {
		t.Fatalf("expected conflict-safe base fallback, got %+v", set)
	}
}

func TestResolveAutomaticBundlesAndExclusions(t *testing.T) {
	set, err := Resolve(analyze.AnalysisResult{
		ProjectTypes: []analyze.DetectedProjectType{
			{ID: "cli", Confidence: analyze.ConfidenceHigh},
			{ID: "scripts", Confidence: analyze.ConfidenceHigh},
		},
	}, Options{
		ExcludeBundles: []string{"cli"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if containsString(set.Bundles, "project-cli") || containsString(set.Bundles, "shared-cli-behavior") {
		t.Fatalf("excluded CLI bundle leaked into result: %v", set.Bundles)
	}
	if !containsString(set.Bundles, "project-scripts") {
		t.Fatalf("expected scripts bundle, got %v", set.Bundles)
	}
}

func TestResolveAppliesExclusionsBeforeFallback(t *testing.T) {
	detected := func(ids ...string) analyze.AnalysisResult {
		result := analyze.AnalysisResult{UnresolvedConflict: !analyze.SupportedComposition(ids), ConflictProjectTypes: ids}
		for _, id := range ids {
			result.ProjectTypes = append(result.ProjectTypes, analyze.DetectedProjectType{ID: id, Confidence: analyze.ConfidenceHigh})
		}
		return result
	}
	for _, tt := range []struct {
		name     string
		detected []string
		opts     Options
		want     []string
		conflict []string
	}{
		{name: "exclusion settles a pair", detected: []string{"backend", "infra"}, opts: Options{ExcludeBundles: []string{"infra"}}, want: []string{"base", "project-backend", "shared-testing"}},
		{name: "exclusion settles a triple", detected: []string{"backend", "cli", "frontend"}, opts: Options{ExcludeBundles: []string{"cli"}}, want: []string{"base", "project-backend", "project-frontend", "shared-testing"}},
		{name: "alias exclusion", detected: []string{"backend", "monorepo-tooling"}, opts: Options{ExcludeBundles: []string{"monorepo"}}, want: []string{"base", "project-backend", "shared-testing"}},
		{name: "conflict remains", detected: []string{"backend", "cli", "infra"}, opts: Options{ExcludeBundles: []string{"cli"}}, want: []string{"base"}, conflict: []string{"backend", "infra"}},
		{name: "unrelated exclusion", detected: []string{"backend", "infra"}, opts: Options{ExcludeBundles: []string{"mobile"}}, want: []string{"base"}, conflict: []string{"backend", "infra"}},
		{name: "everything excluded", detected: []string{"backend", "infra"}, opts: Options{ExcludeBundles: []string{"backend", "infra"}}, want: []string{"base"}},
		{name: "explicit selection", detected: []string{"backend", "infra"}, opts: Options{ExplicitBundles: []string{"backend"}}, want: []string{"base", "project-backend", "shared-testing"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			set, err := Resolve(detected(tt.detected...), tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			if !equalStrings(set.Bundles, tt.want) {
				t.Errorf("bundles = %v, want %v", set.Bundles, tt.want)
			}
			if set.UnresolvedConflict != (len(tt.conflict) > 0) || !equalStrings(set.ConflictProjectTypes, tt.conflict) {
				t.Errorf("conflict = %v %v, want %v", set.UnresolvedConflict, set.ConflictProjectTypes, tt.conflict)
			}
		})
	}
}

// Detection and explicit selection must accept the same pairs.
func TestExplicitSelectionMatchesDetectedCompositions(t *testing.T) {
	ids := []string{"backend", "cli", "desktop", "frontend", "infra", "mobile", "monorepo-tooling", "plugin", "scripts"}
	for i, left := range ids {
		for _, right := range ids[i+1:] {
			_, err := Resolve(analyze.AnalysisResult{}, Options{ExplicitBundles: []string{left, right}})
			if supported := analyze.SupportedComposition([]string{left, right}); supported != (err == nil) {
				t.Errorf("%s + %s: supported by detection = %v, explicit error = %v", left, right, supported, err)
			}
		}
	}
}

func TestResolveRejectsInvalidExplicitSelection(t *testing.T) {
	if _, err := Resolve(analyze.AnalysisResult{}, Options{ExplicitBundles: []string{"infra", "backend"}}); err == nil {
		t.Fatal("expected incompatible explicit bundle error")
	}
	if _, err := Resolve(analyze.AnalysisResult{}, Options{ExcludeBundles: []string{"base"}}); err == nil {
		t.Fatal("expected base exclusion error")
	}
	if _, err := Resolve(analyze.AnalysisResult{}, Options{ExplicitBundles: []string{"unknown"}}); err == nil {
		t.Fatal("expected unknown bundle error")
	}
	if _, err := Resolve(analyze.AnalysisResult{}, Options{ExplicitBundles: []string{"monorepo"}, ExcludeBundles: []string{"monorepo-tooling"}}); err == nil {
		t.Fatal("expected included/excluded alias conflict")
	}
}

func TestProjectBundleIDIsCanonicalForEveryAlias(t *testing.T) {
	for alias, bundleID := range bundleAliases {
		want := alias
		if alias == "monorepo" {
			want = "monorepo-tooling"
		}
		// Repeat because the regression depended on random map iteration order.
		for i := 0; i < 50; i++ {
			if got := projectBundleID(bundleID); got != want {
				t.Fatalf("projectBundleID(%q) = %q, want %q", bundleID, got, want)
			}
		}
	}
}

func TestResolveExplicitCompositionsAreDeterministic(t *testing.T) {
	tests := []struct {
		name     string
		explicit []string
		exclude  []string
		want     []string
		wantErr  string
	}{
		{name: "canonical", explicit: []string{"cli", "monorepo-tooling"}, want: []string{"project-cli", "project-monorepo-tooling"}},
		{name: "canonical reversed", explicit: []string{"monorepo-tooling", "cli"}, want: []string{"project-cli", "project-monorepo-tooling"}},
		{name: "alias", explicit: []string{"cli", "monorepo"}, want: []string{"project-cli", "project-monorepo-tooling"}},
		{name: "alias reversed", explicit: []string{"monorepo", "cli"}, want: []string{"project-cli", "project-monorepo-tooling"}},
		{name: "repeated and mixed aliases", explicit: []string{"cli", "monorepo", "cli", "monorepo-tooling"}, want: []string{"project-cli", "project-monorepo-tooling"}},
		{name: "both aliases alone", explicit: []string{"monorepo", "monorepo-tooling"}, want: []string{"project-monorepo-tooling"}},
		{name: "cli and scripts", explicit: []string{"scripts", "cli"}, want: []string{"project-cli", "project-scripts"}},
		{name: "desktop and scripts", explicit: []string{"scripts", "desktop"}, want: []string{"project-desktop", "project-scripts"}},
		{name: "desktop and plugin", explicit: []string{"plugin", "desktop"}, want: []string{"project-desktop", "project-plugin"}},
		{name: "frontend and backend", explicit: []string{"frontend", "backend"}, want: []string{"project-backend", "project-frontend"}},
		{name: "cli and backend", explicit: []string{"cli", "backend"}, want: []string{"project-backend", "project-cli"}},
		{name: "unsupported pair", explicit: []string{"monorepo", "frontend"}, wantErr: "explicit bundle selection is incompatible: [frontend monorepo-tooling]"},
		{name: "included and excluded", explicit: []string{"cli", "monorepo"}, exclude: []string{"monorepo-tooling"}, wantErr: "bundle cannot be both included and excluded: monorepo-tooling"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var first InstallSet
			for i := 0; i < 50; i++ {
				set, err := Resolve(analyze.AnalysisResult{}, Options{ExplicitBundles: tt.explicit, ExcludeBundles: tt.exclude})
				if tt.wantErr != "" {
					if err == nil || err.Error() != tt.wantErr {
						t.Fatalf("run %d: error = %v, want %q", i, err, tt.wantErr)
					}
					continue
				}
				if err != nil {
					t.Fatalf("run %d: %v", i, err)
				}
				var projects []string
				for _, id := range set.Bundles {
					if strings.HasPrefix(id, "project-") {
						projects = append(projects, id)
					}
				}
				if !equalStrings(projects, tt.want) {
					t.Fatalf("project bundles = %v, want %v", projects, tt.want)
				}
				if i == 0 {
					first = set
				} else if !reflect.DeepEqual(first, set) {
					t.Fatalf("run %d differs: %+v vs %+v", i, first, set)
				}
			}
		})
	}
}

func TestBundleRulesMatchTemplateManifests(t *testing.T) {
	repoRoot := filepath.Join("..", "..")
	for id, bundle := range bundles {
		t.Run(id, func(t *testing.T) {
			manifestPath := filepath.Join(repoRoot, "templates", "bundles", id, "manifest.txt")
			parse := manifest.ParsePartial
			if id == "base" {
				manifestPath = filepath.Join(repoRoot, "templates", "base", "manifest.txt")
				parse = manifest.Parse
			}
			data, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			got, err := parse(data)
			if err != nil {
				t.Fatal(err)
			}
			want := append([]string{}, bundle.IncludesRules...)
			sort.Strings(want)
			sort.Strings(got.RuleTemplates)
			if !equalStrings(got.RuleTemplates, want) {
				t.Fatalf("resolver rules drift from %s: got %v want %v", manifestPath, want, got.RuleTemplates)
			}
		})
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func equalStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
