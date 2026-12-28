package analyze

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Confidence string

const (
	ConfidenceLow    Confidence = "low"
	ConfidenceMedium Confidence = "medium"
	ConfidenceHigh   Confidence = "high"
)

type DetectedProjectType struct {
	ID         string     `json:"id"`
	Confidence Confidence `json:"confidence"`
	Evidence   []string   `json:"evidence"`
}

type DetectedTechnology struct {
	ID         string     `json:"id"`
	Confidence Confidence `json:"confidence"`
	Evidence   []string   `json:"evidence"`
}

type EvidenceItem struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	Detail      string   `json:"detail"`
	SourcePaths []string `json:"source_paths"`
}

type ManagedState struct {
	LegacyScaffold bool     `json:"legacy_scaffold"`
	Notes          []string `json:"notes"`
}

type AnalysisResult struct {
	ProjectTypes         []DetectedProjectType `json:"project_types"`
	Technologies         []DetectedTechnology  `json:"technologies"`
	RepoShape            string                `json:"repo_shape"`
	Confidence           Confidence            `json:"confidence"`
	LowSignal            bool                  `json:"low_signal"`
	UnresolvedConflict   bool                  `json:"unresolved_conflict"`
	ConflictProjectTypes []string              `json:"conflict_project_types"`
	Evidence             []EvidenceItem        `json:"evidence"`
	ManagedState         ManagedState          `json:"managed_state"`
	Warnings             []string              `json:"warnings"`
	AgentPolicy          AgentPolicy           `json:"agent_policy"`
	AnalysisVersion      int                   `json:"analysis_version,omitempty"`
	AgentReadiness       *AgentReadiness       `json:"agent_readiness,omitempty"`
	DeepAudit            *DeepAudit            `json:"deep_audit,omitempty"`
}

type Service struct{}

func (Service) Analyze(root string) (AnalysisResult, error) {
	return (Service{}).AnalyzeContext(context.Background(), root, AnalyzeOptions{})
}

type AnalyzeOptions struct {
	Deep bool
}

func (Service) AnalyzeWithOptions(root string, opts AnalyzeOptions) (AnalysisResult, error) {
	return (Service{}).AnalyzeContext(context.Background(), root, opts)
}

func (Service) AnalyzeContext(ctx context.Context, root string, opts AnalyzeOptions) (AnalysisResult, error) {
	inventory, err := inspectRepository(ctx, root)
	if err != nil {
		return AnalysisResult{}, err
	}
	signals, err := scanInventory(ctx, inventory)
	if err != nil {
		return AnalysisResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return AnalysisResult{}, err
	}
	policy, err := detectAgentPolicyFromInventory(root, inventory)
	if err != nil {
		return AnalysisResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return AnalysisResult{}, err
	}

	result := AnalysisResult{
		RepoShape:    detectRepoShape(signals),
		ProjectTypes: detectProjectTypes(signals),
		Technologies: detectTechnologies(signals),
		ManagedState: detectManagedState(signals),
		AgentPolicy:  policy,
		Evidence:     []EvidenceItem{},
		Warnings:     []string{},
	}
	for _, note := range inventory.Truncations {
		result.Warnings = append(result.Warnings, formatAuditWarning(note))
	}
	result.Evidence = sortEvidence(append(append([]EvidenceItem{}, signals.evidence...), classificationEvidence(result.ProjectTypes, result.Technologies)...))

	result.Confidence = overallConfidence(result.ProjectTypes, result.Technologies, signals)
	result.LowSignal = len(result.ProjectTypes) == 0
	result.UnresolvedConflict, result.ConflictProjectTypes = detectUnresolvedConflict(result.ProjectTypes)
	ensureNonNilArrays(&result)
	if result.LowSignal {
		result.Warnings = append(result.Warnings, "No strong project signals found.")
	}
	if result.UnresolvedConflict {
		result.Warnings = append(result.Warnings, UnsupportedCompositionWarning)
	}
	if opts.Deep {
		readiness, audit, err := analyzeDeepWithInventory(ctx, root, result, inventory)
		if err != nil {
			return AnalysisResult{}, err
		}
		result.AnalysisVersion = 1
		result.AgentReadiness = &readiness
		result.DeepAudit = &audit
	}

	return result, nil
}

func formatAuditWarning(note AuditNote) string {
	if note.Path == "" {
		return note.Reason
	}
	return note.Reason + ": " + note.Path
}

func ensureNonNilArrays(result *AnalysisResult) {
	if result.ProjectTypes == nil {
		result.ProjectTypes = []DetectedProjectType{}
	}
	if result.Technologies == nil {
		result.Technologies = []DetectedTechnology{}
	}
	if result.ConflictProjectTypes == nil {
		result.ConflictProjectTypes = []string{}
	}
	if result.Evidence == nil {
		result.Evidence = []EvidenceItem{}
	}
	if result.ManagedState.Notes == nil {
		result.ManagedState.Notes = []string{}
	}
	if result.Warnings == nil {
		result.Warnings = []string{}
	}
	for index := range result.ProjectTypes {
		if result.ProjectTypes[index].Evidence == nil {
			result.ProjectTypes[index].Evidence = []string{}
		}
	}
	for index := range result.Technologies {
		if result.Technologies[index].Evidence == nil {
			result.Technologies[index].Evidence = []string{}
		}
	}
	for index := range result.Evidence {
		if result.Evidence[index].SourcePaths == nil {
			result.Evidence[index].SourcePaths = []string{}
		}
	}
}

type repoSignals struct {
	entries         []string
	files           map[string]bool
	dirs            map[string]bool
	extCounts       map[string]int
	coreFiles       map[string]bool
	coreDirs        map[string]bool
	coreExtCounts   map[string]int
	packageJSON     string
	goRequires      map[string]bool
	swiftPackage    string
	evidence        []EvidenceItem
	hasSkills       bool
	hasPrompts      bool
	hasLegacySpec   bool
	hasPackageJSON  bool
	hasGoMod        bool
	hasGradle       bool
	hasSwiftPackage bool
	manifest        packageManifest
	// jvmBuildSources maps inspected Gradle and Maven files to their contents.
	jvmBuildSources map[string]string
}

func scan(root string) (repoSignals, error) {
	inventory, err := inspectRepository(context.Background(), root)
	if err != nil {
		return repoSignals{}, err
	}
	return scanInventory(context.Background(), inventory)
}

func scanInventory(ctx context.Context, inventory repositoryInventory) (repoSignals, error) {
	signals := repoSignals{
		files:           make(map[string]bool),
		dirs:            make(map[string]bool),
		extCounts:       make(map[string]int),
		coreFiles:       make(map[string]bool),
		coreDirs:        make(map[string]bool),
		coreExtCounts:   make(map[string]int),
		jvmBuildSources: make(map[string]string),
	}
	root := inventory.Root
	for _, entry := range inventory.Entries {
		if err := ctx.Err(); err != nil {
			return signals, err
		}
		rel := entry.Path
		top := strings.Split(rel, "/")[0]
		if strings.HasPrefix(top, ".") && top != ".github" && top != ".codex-plugin" {
			continue
		}
		if !strings.Contains(rel, "/") {
			signals.entries = append(signals.entries, rel)
		}
		if entry.IsDir {
			signals.dirs[rel] = true
			if isCorePath(rel) {
				signals.coreDirs[rel] = true
			}
			continue
		}

		signals.files[rel] = true
		ext := strings.ToLower(filepath.Ext(rel))
		if ext != "" {
			signals.extCounts[ext]++
			if isCorePath(rel) {
				signals.coreExtCounts[ext]++
			}
		}
		if isCorePath(rel) {
			signals.coreFiles[rel] = true
		}

		switch rel {
		case "package.json":
			signals.hasPackageJSON = true
			read, readErr := safeReadRepositoryFile(root, rel, maxInspectedFileBytes)
			if readErr == nil && !read.Truncated {
				signals.packageJSON = string(read.Body)
				signals.manifest = parsePackageManifest(signals.packageJSON)
			}
			signals.evidence = append(signals.evidence, evidence("technology", "package-json", "Detected package.json", rel))
		case "go.mod":
			signals.hasGoMod = true
			read, readErr := safeReadRepositoryFile(root, rel, maxInspectedFileBytes)
			if readErr == nil && !read.Truncated {
				signals.goRequires = make(map[string]bool)
				if !inspectGoModule(read.Body, signals.goRequires) {
					signals.goRequires = nil
				}
			}
			signals.evidence = append(signals.evidence, evidence("technology", "go-mod", "Detected go.mod", rel))
		case "Package.swift":
			signals.hasSwiftPackage = true
			read, readErr := safeReadRepositoryFile(root, rel, maxInspectedFileBytes)
			if readErr == nil && !read.Truncated {
				signals.swiftPackage = string(read.Body)
			}
			signals.evidence = append(signals.evidence, evidence("technology", "swift-package", "Detected Package.swift", rel))
		case "build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts":
			signals.hasGradle = true
			signals.evidence = append(signals.evidence, evidence("technology", "gradle", "Detected Gradle build file", rel))
		}
		switch rel {
		case "build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts", "app/build.gradle", "app/build.gradle.kts", "gradle/libs.versions.toml", "pom.xml":
			read, readErr := safeReadRepositoryFile(root, rel, maxInspectedFileBytes)
			if readErr == nil && !read.Truncated {
				signals.jvmBuildSources[rel] = activeBuildSource(string(read.Body))
			}
		}

	}
	sort.Strings(signals.entries)

	signals.hasSkills = signals.dirs["skills"]
	signals.hasPrompts = signals.dirs["prompts"]
	if info, statErr := os.Lstat(filepath.Join(root, ".agents", "specs", "spec.yml")); statErr == nil && info.Mode().IsRegular() {
		signals.hasLegacySpec = true
	}
	return signals, nil
}

func detectRepoShape(signals repoSignals) string {
	switch {
	case len(signals.entries) == 0:
		return "empty"
	case signals.files["pnpm-workspace.yaml"] || signals.files["turbo.json"] || signals.dirs["apps"] || signals.dirs["packages"]:
		return "monorepo"
	case signals.files["templates/manifest.txt"] || signals.dirs["templates"]:
		return "template"
	case mostlyDocs(signals):
		return "docs-heavy"
	default:
		return "single-package"
	}
}

func mostlyDocs(signals repoSignals) bool {
	docCount := signals.coreExtCounts[".md"] + signals.coreExtCounts[".mdx"]
	codeCount := 0
	for ext, count := range signals.coreExtCounts {
		switch ext {
		case ".go", ".js", ".ts", ".tsx", ".jsx", ".py", ".sh", ".bash", ".zsh", ".swift", ".kt", ".java", ".cs":
			codeCount += count
		}
	}
	return docCount > 0 && codeCount == 0
}

func detectTechnologies(signals repoSignals) []DetectedTechnology {
	var detected []DetectedTechnology

	if signals.hasGoMod {
		detected = append(detected, DetectedTechnology{ID: "go", Confidence: ConfidenceHigh, Evidence: []string{"go.mod"}})
	}
	if signals.hasPackageJSON {
		detected = append(detected, DetectedTechnology{ID: "node", Confidence: ConfidenceHigh, Evidence: []string{"package.json"}})
	}
	if signals.manifest.dependsOnAny("typescript") || signals.coreExtCounts[".ts"] > 0 || signals.coreExtCounts[".tsx"] > 0 {
		detected = append(detected, DetectedTechnology{ID: "typescript", Confidence: confidenceFromCount(signals.coreExtCounts[".ts"]+signals.coreExtCounts[".tsx"], "package.json"), Evidence: observed(signal{"package.json", signals.manifest.dependsOnAny("typescript")}, signal{".ts/.tsx files", signals.coreExtCounts[".ts"]+signals.coreExtCounts[".tsx"] > 0})})
	}
	if signals.manifest.dependsOnAny("react") || signals.coreExtCounts[".tsx"] > 0 {
		detected = append(detected, DetectedTechnology{ID: "react", Confidence: confidenceFromCount(signals.coreExtCounts[".tsx"], "package.json"), Evidence: observed(signal{"package.json", signals.manifest.dependsOnAny("react")}, signal{".tsx files", signals.coreExtCounts[".tsx"] > 0})})
	}
	if signals.manifest.dependsOnAny("tailwindcss") || hasPrefixFile(signals.files, "tailwind.config.") {
		detected = append(detected, DetectedTechnology{ID: "tailwind", Confidence: ConfidenceMedium, Evidence: observed(append(patternSignals(signals.files, "tailwind.config."), signal{"package.json", signals.manifest.dependsOnAny("tailwindcss")})...)})
	}
	if signals.hasGradle || signals.coreExtCounts[".kt"] > 0 || signals.coreExtCounts[".java"] > 0 {
		detected = append(detected, DetectedTechnology{ID: "java-kotlin", Confidence: confidenceFromCount(signals.coreExtCounts[".kt"]+signals.coreExtCounts[".java"], "Gradle"), Evidence: observed(append(fileSignals(signals.files, "build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts"), signal{".kt/.java files", signals.coreExtCounts[".kt"]+signals.coreExtCounts[".java"] > 0})...)})
	}
	if signals.hasSwiftPackage || signals.coreExtCounts[".swift"] > 0 {
		detected = append(detected, DetectedTechnology{ID: "swift", Confidence: confidenceFromCount(signals.coreExtCounts[".swift"], "Package.swift"), Evidence: observed(signal{"Package.swift", signals.hasSwiftPackage}, signal{".swift files", signals.coreExtCounts[".swift"] > 0})})
	}
	if signals.coreExtCounts[".py"] > 0 || signals.files["pyproject.toml"] || signals.files["requirements.txt"] {
		detected = append(detected, DetectedTechnology{ID: "python", Confidence: confidenceFromCount(signals.coreExtCounts[".py"], "pyproject.toml"), Evidence: observed(append(fileSignals(signals.files, "pyproject.toml", "requirements.txt"), signal{".py files", signals.coreExtCounts[".py"] > 0})...)})
	}
	if signals.coreExtCounts[".cs"] > 0 || hasSuffixFile(signals.files, ".csproj") || hasSuffixFile(signals.files, ".sln") {
		detected = append(detected, DetectedTechnology{ID: "csharp", Confidence: confidenceFromCount(signals.coreExtCounts[".cs"], ".csproj"), Evidence: observed(signal{".csproj files", hasSuffixFile(signals.files, ".csproj")}, signal{".sln files", hasSuffixFile(signals.files, ".sln")}, signal{".cs files", signals.coreExtCounts[".cs"] > 0})})
	}
	if signals.coreExtCounts[".sh"] > 0 || signals.coreExtCounts[".bash"] > 0 || signals.coreExtCounts[".bats"] > 0 || signals.files["install.sh"] || signals.coreDirs["scripts"] {
		detected = append(detected, DetectedTechnology{ID: "shell", Confidence: confidenceFromCount(signals.coreExtCounts[".sh"]+signals.coreExtCounts[".bash"]+signals.coreExtCounts[".bats"], "scripts/"), Evidence: shellEvidence(signals)})
	}
	if countInfraSignals(signals) > 0 {
		detected = append(detected, DetectedTechnology{ID: "infra", Confidence: confidenceFromSignals(countInfraSignals(signals)), Evidence: infraEvidence(signals)})
	}
	if countMonorepoSignals(signals) > 0 {
		detected = append(detected, DetectedTechnology{ID: "workspace-tooling", Confidence: confidenceFromSignals(countMonorepoSignals(signals)), Evidence: monorepoEvidence(signals)})
	}
	if countDesktopSignals(signals) > 0 {
		detected = append(detected, DetectedTechnology{ID: "desktop-runtime", Confidence: confidenceFromSignals(countDesktopSignals(signals)), Evidence: desktopEvidence(signals)})
	}
	if countPluginSignals(signals) > 0 {
		detected = append(detected, DetectedTechnology{ID: "plugin-hosting", Confidence: confidenceFromSignals(countPluginSignals(signals)), Evidence: pluginEvidence(signals)})
	}
	detected = append(detected, detectTestingTechnologies(signals)...)

	sort.Slice(detected, func(i, j int) bool {
		return detected[i].ID < detected[j].ID
	})
	return detected
}

func detectTestingTechnologies(signals repoSignals) []DetectedTechnology {
	var detected []DetectedTechnology

	if containsAny(signals.packageJSON, `"vitest"`, `"@vitest/ui"`) || hasPrefixFile(signals.files, "vitest.config.") || hasPrefixFile(signals.files, "vitest.workspace.") {
		signalsCount := 0
		if containsAny(signals.packageJSON, `"vitest"`, `"@vitest/ui"`) {
			signalsCount++
		}
		if hasPrefixFile(signals.files, "vitest.config.") || hasPrefixFile(signals.files, "vitest.workspace.") {
			signalsCount++
		}
		detected = append(detected, DetectedTechnology{ID: "vitest", Confidence: confidenceFromSignals(signalsCount), Evidence: observed(append(patternSignals(signals.files, "vitest.config.", "vitest.workspace."), signal{"package.json", containsAny(signals.packageJSON, `"vitest"`, `"@vitest/ui"`)})...)})
	}
	if containsAny(signals.packageJSON, `"jest"`, `"@jest/"`) || hasPrefixFile(signals.files, "jest.config.") || hasPrefixFile(signals.files, "jest.setup.") {
		signalsCount := 0
		if containsAny(signals.packageJSON, `"jest"`, `"@jest/"`) {
			signalsCount++
		}
		if hasPrefixFile(signals.files, "jest.config.") || hasPrefixFile(signals.files, "jest.setup.") {
			signalsCount++
		}
		detected = append(detected, DetectedTechnology{ID: "jest", Confidence: confidenceFromSignals(signalsCount), Evidence: observed(append(patternSignals(signals.files, "jest.config.", "jest.setup."), signal{"package.json", containsAny(signals.packageJSON, `"jest"`, `"@jest/"`)})...)})
	}
	if containsAny(signals.packageJSON, `"playwright"`, `"@playwright/test"`) || hasPrefixFile(signals.files, "playwright.config.") || signals.dirs["playwright"] {
		signalsCount := 0
		if containsAny(signals.packageJSON, `"playwright"`, `"@playwright/test"`) {
			signalsCount++
		}
		if hasPrefixFile(signals.files, "playwright.config.") || signals.dirs["playwright"] {
			signalsCount++
		}
		detected = append(detected, DetectedTechnology{ID: "playwright", Confidence: confidenceFromSignals(signalsCount), Evidence: observed(append(patternSignals(signals.files, "playwright.config."), signal{"package.json", containsAny(signals.packageJSON, `"playwright"`, `"@playwright/test"`)}, signal{"playwright/", signals.dirs["playwright"]})...)})
	}
	if containsAny(signals.packageJSON, `"cypress"`) || hasPrefixFile(signals.files, "cypress.config.") || signals.dirs["cypress"] {
		signalsCount := 0
		if containsAny(signals.packageJSON, `"cypress"`) {
			signalsCount++
		}
		if hasPrefixFile(signals.files, "cypress.config.") || signals.dirs["cypress"] {
			signalsCount++
		}
		detected = append(detected, DetectedTechnology{ID: "cypress", Confidence: confidenceFromSignals(signalsCount), Evidence: observed(append(patternSignals(signals.files, "cypress.config."), signal{"package.json", containsAny(signals.packageJSON, `"cypress"`)}, signal{"cypress/", signals.dirs["cypress"]})...)})
	}
	if signals.hasGoMod && countFilesWithSuffix(signals.files, "_test.go") > 0 {
		signalsCount := 1
		if countFilesWithSuffix(signals.files, "_test.go") > 0 {
			signalsCount++
		}
		detected = append(detected, DetectedTechnology{ID: "go-test", Confidence: confidenceFromSignals(signalsCount), Evidence: []string{"go.mod", "_test.go files"}})
	}
	if countFilesWithSuffix(signals.files, ".bats") > 0 || (signals.dirs["tests"] && countFilesWithSuffix(signals.files, ".bats") > 0) {
		signalsCount := 0
		if countFilesWithSuffix(signals.files, ".bats") > 0 {
			signalsCount++
		}
		if signals.dirs["tests"] {
			signalsCount++
		}
		detected = append(detected, DetectedTechnology{ID: "bats", Confidence: confidenceFromSignals(signalsCount), Evidence: observed(signal{"tests/", signals.dirs["tests"]}, signal{".bats files", true})})
	}

	return detected
}

func detectProjectTypes(signals repoSignals) []DetectedProjectType {
	var detected []DetectedProjectType
	// A type is reported only when the repository contains evidence for it.
	add := func(id string, confidence Confidence, evidence []string) {
		if len(evidence) > 0 {
			detected = append(detected, DetectedProjectType{ID: id, Confidence: confidence, Evidence: evidence})
		}
	}

	add("cli", ConfidenceHigh, cliEvidence(signals))
	add("monorepo-tooling", confidenceFromSignals(countMonorepoSignals(signals)), monorepoEvidence(signals))
	add("mobile", ConfidenceHigh, mobileEvidence(signals))
	add("frontend", confidenceFromCount(signals.coreExtCounts[".tsx"]+signals.coreExtCounts[".jsx"], "package.json"), frontendEvidence(signals))
	add("backend", ConfidenceHigh, backendEvidence(signals))
	if signals.coreDirs["scripts"] || signals.files["install.sh"] || shellFileCount(signals) >= 2 {
		add("scripts", confidenceFromCount(shellFileCount(signals), "scripts/"), shellEvidence(signals))
	}
	add("infra", confidenceFromSignals(countInfraSignals(signals)), infraEvidence(signals))
	add("desktop", confidenceFromSignals(countDesktopSignals(signals)), desktopEvidence(signals))
	add("plugin", confidenceFromSignals(countPluginSignals(signals)), pluginEvidence(signals))

	sort.Slice(detected, func(i, j int) bool {
		return detected[i].ID < detected[j].ID
	})
	return detected
}

func detectManagedState(signals repoSignals) ManagedState {
	state := ManagedState{
		LegacyScaffold: signals.hasSkills || signals.hasLegacySpec,
	}
	if state.LegacyScaffold {
		state.Notes = append(state.Notes, "Legacy scaffold payloads detected.")
	}
	if signals.hasPrompts {
		state.Notes = append(state.Notes, "Prompts directory already exists.")
	}
	return state
}

func detectUnresolvedConflict(projectTypes []DetectedProjectType) (bool, []string) {
	ids := make([]string, 0, len(projectTypes))
	for _, projectType := range projectTypes {
		ids = append(ids, projectType.ID)
	}
	sort.Strings(ids)
	if SupportedComposition(ids) {
		return false, nil
	}
	return true, ids
}

func countInfraSignals(signals repoSignals) int {
	count := 0
	if countFilesWithSuffix(signals.coreFiles, ".tf") > 0 {
		count++
	}
	if signals.coreFiles["helmfile.yaml"] || signals.coreFiles["helmfile.yml"] {
		count++
	}
	if signals.coreDirs["terraform"] || signals.coreDirs["infra"] || signals.coreDirs["charts"] || signals.coreDirs["helm"] || signals.coreDirs["k8s"] || signals.coreDirs["kubernetes"] {
		count++
	}
	return count
}

func countMonorepoSignals(signals repoSignals) int {
	count := 0
	if signals.coreFiles["pnpm-workspace.yaml"] || signals.coreFiles["turbo.json"] || signals.coreFiles["nx.json"] || signals.coreFiles["lerna.json"] || signals.coreFiles["lage.config.js"] || signals.coreFiles["lage.config.ts"] {
		count++
	}
	if signals.coreDirs["apps"] || signals.coreDirs["packages"] {
		count++
	}
	return count
}

func countDesktopSignals(signals repoSignals) int {
	count := 0
	if containsAny(signals.packageJSON, `"electron"`, `"tauri"`, `"wails"`) {
		count++
	}
	if signals.coreDirs["src-tauri"] || signals.coreFiles["wails.json"] {
		count++
	}
	if hasPrefixFile(signals.coreFiles, "electron-builder.") || hasPrefixFile(signals.coreFiles, "tauri.conf.") {
		count++
	}
	if hasSwiftDesktopSignals(signals) {
		count++
	}
	return count
}

func countSwiftMobileSignals(signals repoSignals) int {
	count := 0
	if strings.Contains(signals.swiftPackage, ".iOS(") {
		count++
	}
	if strings.Contains(signals.swiftPackage, ".watchOS(") || strings.Contains(signals.swiftPackage, ".tvOS(") {
		count++
	}
	return count
}

func hasSwiftDesktopSignals(signals repoSignals) bool {
	if strings.Contains(signals.swiftPackage, ".macOS(") {
		return true
	}
	return false
}

func countPluginSignals(signals repoSignals) int {
	count := 0
	if signals.coreFiles["plugin.json"] || signals.files[".codex-plugin/plugin.json"] {
		count++
	}
	if signals.coreDirs["plugins"] || signals.coreDirs["plugin"] {
		count++
	}
	return count
}

func isCorePath(rel string) bool {
	return !hasAuxiliarySegment(rel)
}

func hasAuxiliarySegment(rel string) bool {
	for _, segment := range strings.Split(rel, "/") {
		switch segment {
		case "templates", "vendor", "node_modules", "test", "tests", "__tests__", "testdata", "fixtures":
			return true
		}
	}
	return false
}

func overallConfidence(projectTypes []DetectedProjectType, technologies []DetectedTechnology, signals repoSignals) Confidence {
	if len(projectTypes) == 0 && len(technologies) == 0 {
		if len(signals.entries) == 0 {
			return ConfidenceLow
		}
		return ConfidenceMedium
	}
	for _, projectType := range projectTypes {
		if projectType.Confidence == ConfidenceHigh {
			return ConfidenceHigh
		}
	}
	return ConfidenceMedium
}

func confidenceFromCount(count int, extraEvidence string) Confidence {
	switch {
	case count >= 3:
		return ConfidenceHigh
	case count >= 1 || extraEvidence != "":
		return ConfidenceMedium
	default:
		return ConfidenceLow
	}
}

func confidenceFromSignals(count int) Confidence {
	switch {
	case count >= 2:
		return ConfidenceHigh
	case count == 1:
		return ConfidenceMedium
	default:
		return ConfidenceLow
	}
}

func evidence(kind string, id string, detail string, paths ...string) EvidenceItem {
	return EvidenceItem{ID: id, Kind: kind, Detail: detail, SourcePaths: paths}
}

func classificationEvidence(projectTypes []DetectedProjectType, technologies []DetectedTechnology) []EvidenceItem {
	items := make([]EvidenceItem, 0, len(projectTypes)+len(technologies))

	for _, projectType := range projectTypes {
		items = append(items, EvidenceItem{
			ID:          "project-type-" + projectType.ID,
			Kind:        "project-type",
			Detail:      fmt.Sprintf("Resolved project type %s (%s)", projectType.ID, projectType.Confidence),
			SourcePaths: append([]string{}, projectType.Evidence...),
		})
	}
	for _, technology := range technologies {
		items = append(items, EvidenceItem{
			ID:          "technology-" + technology.ID,
			Kind:        "technology",
			Detail:      fmt.Sprintf("Resolved technology %s (%s)", technology.ID, technology.Confidence),
			SourcePaths: append([]string{}, technology.Evidence...),
		})
	}

	return items
}

func sortEvidence(items []EvidenceItem) []EvidenceItem {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Kind == items[j].Kind {
			return items[i].ID < items[j].ID
		}
		return items[i].Kind < items[j].Kind
	})
	return items
}

func hasPrefixFile(files map[string]bool, prefix string) bool {
	for file := range files {
		if strings.HasPrefix(filepath.Base(file), prefix) {
			return true
		}
	}
	return false
}

func countFilesWithSuffix(files map[string]bool, suffix string) int {
	count := 0
	for file := range files {
		if strings.HasSuffix(file, suffix) {
			count++
		}
	}
	return count
}

func containsAny(body string, needles ...string) bool {
	for _, needle := range needles {
		if needle != "" && strings.Contains(body, needle) {
			return true
		}
	}
	return false
}

func hasSuffixFile(files map[string]bool, suffix string) bool {
	for file := range files {
		if strings.HasSuffix(file, suffix) {
			return true
		}
	}
	return false
}
