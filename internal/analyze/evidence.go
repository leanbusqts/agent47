package analyze

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

// signal pairs an evidence label with whether the repository contains it.
type signal struct {
	label   string
	present bool
}

// observed returns the labels of the signals found in the repository, so that
// evidence never names a file or directory that does not exist.
func observed(candidates ...signal) []string {
	labels := []string{}
	for _, candidate := range candidates {
		if candidate.present {
			labels = append(labels, candidate.label)
		}
	}
	return labels
}

func dirSignals(dirs map[string]bool, names ...string) []signal {
	signals := make([]signal, 0, len(names))
	for _, name := range names {
		signals = append(signals, signal{name + "/", dirs[name]})
	}
	return signals
}

func fileSignals(files map[string]bool, names ...string) []signal {
	signals := make([]signal, 0, len(names))
	for _, name := range names {
		signals = append(signals, signal{name, files[name]})
	}
	return signals
}

func patternSignals(files map[string]bool, prefixes ...string) []signal {
	signals := make([]signal, 0, len(prefixes))
	for _, prefix := range prefixes {
		signals = append(signals, signal{prefix + "*", hasPrefixFile(files, prefix)})
	}
	return signals
}

func joinSignals(groups ...[]signal) []signal {
	var joined []signal
	for _, group := range groups {
		joined = append(joined, group...)
	}
	return joined
}

// packageManifest holds the package.json fields used for classification.
type packageManifest struct {
	Name                 string                     `json:"name"`
	Bin                  json.RawMessage            `json:"bin"`
	Dependencies         map[string]json.RawMessage `json:"dependencies"`
	DevDependencies      map[string]json.RawMessage `json:"devDependencies"`
	PeerDependencies     map[string]json.RawMessage `json:"peerDependencies"`
	OptionalDependencies map[string]json.RawMessage `json:"optionalDependencies"`
}

func parsePackageManifest(body string) packageManifest {
	var manifest packageManifest
	if json.Unmarshal([]byte(body), &manifest) != nil {
		return packageManifest{}
	}
	return manifest
}

func (manifest packageManifest) binNames() []string {
	var single string
	if json.Unmarshal(manifest.Bin, &single) == nil && strings.TrimSpace(single) != "" {
		return []string{strings.TrimSpace(manifest.Name)}
	}
	var named map[string]string
	if json.Unmarshal(manifest.Bin, &named) != nil {
		return nil
	}
	var names []string
	for name, target := range named {
		if strings.TrimSpace(name) != "" && strings.TrimSpace(target) != "" {
			names = append(names, name)
		}
	}
	return names
}

func (manifest packageManifest) dependsOnAny(names ...string) bool {
	for _, name := range names {
		for _, group := range []map[string]json.RawMessage{manifest.Dependencies, manifest.DevDependencies, manifest.PeerDependencies, manifest.OptionalDependencies} {
			if _, ok := group[name]; ok {
				return true
			}
		}
	}
	return false
}

var (
	// Match quoted values first so URLs inside them do not start comments.
	buildTokens       = regexp.MustCompile(`"([^"\\\n]|\\.)*"|'([^'\\\n]|\\.)*'|//[^\n]*|#[^\n]*|(?s:/\*.*?\*/|<!--.*?-->)`)
	androidPlugin     = regexp.MustCompile(`\b(?:id\s*(?:\(|=)?|plugin\s*:)\s*["']com\.android\.(?:application|library|dynamic-feature|test|asset-pack)["']`)
	springDeclaration = regexp.MustCompile(`(?:<groupId>\s*|["'])org\.springframework(?:\.[a-zA-Z0-9_-]+)*(?:\s*</groupId>|[:'"])`)
)

func activeBuildSource(body string) string {
	return buildTokens.ReplaceAllStringFunc(body, func(token string) string {
		if token[0] == '"' || token[0] == '\'' {
			return token
		}
		return " "
	})
}

func buildSourcesMatching(signals repoSignals, declaration *regexp.Regexp) []signal {
	var matches []signal
	for path, body := range signals.jvmBuildSources {
		if declaration.MatchString(body) {
			matches = append(matches, signal{path, true})
		}
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i].label < matches[j].label })
	return matches
}

// frontendEvidence requires a UI framework, a web bundler configuration, or UI
// components in a source directory. Names such as src/ or app/ are not enough.
func frontendEvidence(signals repoSignals) []string {
	// React and JSX are also native UI signals. Look for separate web evidence.
	native := signals.manifest.dependsOnAny("react-native")
	web := signals.manifest.dependsOnAny("react-dom", "react-native-web", "next", "astro", "vue", "nuxt", "svelte", "@sveltejs/kit", "@angular/core", "solid-js", "preact")
	corroboration := observed(joinSignals(
		[]signal{{"package.json", web || (!native && signals.manifest.dependsOnAny("react"))}},
		rootPatternSignals(signals.coreFiles, "vite.config.", "next.config.", "nuxt.config.", "astro.config.", "svelte.config."),
		fileSignals(signals.coreFiles, "angular.json"),
		[]signal{{".tsx/.jsx/.vue/.svelte files", hasUIComponents(signals, native)}},
	)...)
	if len(corroboration) == 0 {
		return nil
	}
	return append(corroboration, observed(dirSignals(signals.coreDirs, "src", "app", "pages")...)...)
}

func rootPatternSignals(files map[string]bool, prefixes ...string) []signal {
	rootFiles := map[string]bool{}
	for file := range files {
		if !strings.Contains(file, "/") {
			rootFiles[file] = true
		}
	}
	return patternSignals(rootFiles, prefixes...)
}

func hasUIComponents(signals repoSignals, native bool) bool {
	for file := range signals.coreFiles {
		switch strings.SplitN(file, "/", 2)[0] {
		case "src", "app", "pages":
			for _, suffix := range []string{".tsx", ".jsx", ".vue", ".svelte"} {
				if native && (suffix == ".tsx" || suffix == ".jsx") {
					continue
				}
				if strings.HasSuffix(file, suffix) {
					return true
				}
			}
		}
	}
	return false
}

// mobileEvidence requires platform evidence. A Gradle build alone also
// describes ordinary JVM projects.
func mobileEvidence(signals repoSignals) []string {
	manifests := []signal{}
	for file := range signals.coreFiles {
		if file == "AndroidManifest.xml" || strings.HasSuffix(file, "/AndroidManifest.xml") {
			manifests = append(manifests, signal{file, true})
		}
	}
	sort.Slice(manifests, func(i, j int) bool { return manifests[i].label < manifests[j].label })
	if len(manifests) > maxManifestEvidence {
		manifests = manifests[:maxManifestEvidence]
	}
	return observed(joinSignals(
		dirSignals(signals.dirs, "android", "ios"),
		manifests,
		buildSourcesMatching(signals, androidPlugin),
		[]signal{{"package.json", signals.manifest.dependsOnAny("react-native")}},
		[]signal{{"Package.swift", countSwiftMobileSignals(signals) > 0}},
	)...)
}

const maxManifestEvidence = 3

func backendEvidence(signals repoSignals) []string {
	return observed(joinSignals(
		dirSignals(signals.coreDirs, "api", "server", "handlers"),
		[]signal{
			{"go.mod", signals.goRequires["github.com/gin-gonic/gin"] || signals.goRequires["github.com/labstack/echo"] || signals.goRequires["github.com/labstack/echo/v4"] || signals.goRequires["github.com/labstack/echo/v5"]},
			{"package.json", signals.manifest.dependsOnAny("express", "fastify")},
		},
		buildSourcesMatching(signals, springDeclaration),
	)...)
}

func cliEvidence(signals repoSignals) []string {
	return observed(joinSignals(
		dirSignals(signals.coreDirs, "cmd"),
		fileSignals(signals.files, "install.sh", "install.ps1"),
		[]signal{
			{"go.mod", signals.goRequires["github.com/spf13/cobra"]},
			{"package.json", len(signals.manifest.binNames()) > 0},
		},
	)...)
}

func shellFileCount(signals repoSignals) int {
	return signals.coreExtCounts[".sh"] + signals.coreExtCounts[".bash"] + signals.coreExtCounts[".bats"]
}

func shellEvidence(signals repoSignals) []string {
	return observed(joinSignals(
		dirSignals(signals.coreDirs, "scripts"),
		fileSignals(signals.files, "install.sh"),
		[]signal{{"shell files", shellFileCount(signals) > 0}},
	)...)
}

func infraEvidence(signals repoSignals) []string {
	return observed(joinSignals(
		[]signal{{".tf files", countFilesWithSuffix(signals.coreFiles, ".tf") > 0}},
		fileSignals(signals.coreFiles, "helmfile.yaml", "helmfile.yml"),
		dirSignals(signals.coreDirs, "charts", "terraform", "infra", "helm", "k8s", "kubernetes"),
	)...)
}

func monorepoEvidence(signals repoSignals) []string {
	return observed(joinSignals(
		fileSignals(signals.coreFiles, "pnpm-workspace.yaml", "turbo.json", "nx.json", "lerna.json", "lage.config.js", "lage.config.ts"),
		dirSignals(signals.coreDirs, "apps", "packages"),
	)...)
}

func desktopEvidence(signals repoSignals) []string {
	return observed(joinSignals(
		[]signal{{"package.json", containsAny(signals.packageJSON, `"electron"`, `"tauri"`, `"wails"`)}},
		dirSignals(signals.coreDirs, "src-tauri"),
		fileSignals(signals.coreFiles, "wails.json"),
		patternSignals(signals.coreFiles, "electron-builder.", "tauri.conf."),
		[]signal{{"Package.swift", hasSwiftDesktopSignals(signals)}},
	)...)
}

func pluginEvidence(signals repoSignals) []string {
	return observed(joinSignals(
		fileSignals(signals.coreFiles, "plugin.json"),
		fileSignals(signals.files, ".codex-plugin/plugin.json"),
		dirSignals(signals.coreDirs, "plugins", "plugin"),
	)...)
}
