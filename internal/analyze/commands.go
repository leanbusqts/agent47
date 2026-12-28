package analyze

import (
	"encoding/json"
	"go/version"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// The functions in this file read static evidence for project commands. They
// never execute anything, and they report no evidence when a file is ambiguous
// or malformed.

var (
	makeRulePattern = regexp.MustCompile(`^([A-Za-z0-9_.-]+)[ \t]*::?(.*)$`)
	// Matches what follows "target:" in a target-specific variable.
	makeVariablePattern = regexp.MustCompile(`^[ \t]*(?:(?:export|override|private|unexport)[ \t]+)*[A-Za-z0-9_.-]+[ \t]*(?::{0,3}|\+|\?|!)=`)
	goModulePattern     = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+$`)
	tableHeaderPattern  = regexp.MustCompile(`^\[([^\[\]]+)\]$`)
	cleanupPattern      = regexp.MustCompile(`(?i)(^|[-_.:])(clean|cleanup|remove|delete|purge|teardown)([-_.:]|$)`)
)

// MakeTargets returns the explicit targets of a Makefile. It ignores recipe
// bodies, comments, variables, and multi-line values.
func MakeTargets(body []byte) []string {
	targets := map[string]bool{}
	continued, defining := false, false
	for _, raw := range strings.Split(string(body), "\n") {
		line := strings.TrimSuffix(raw, "\r")
		wasContinued := continued
		continued = strings.HasSuffix(line, `\`)
		if wasContinued {
			continue
		}
		fields := strings.Fields(line)
		if defining {
			defining = len(fields) == 0 || fields[0] != "endef"
			continue
		}
		if len(fields) > 0 && (fields[0] == "define" || len(fields) > 1 && (fields[0] == "export" || fields[0] == "override") && fields[1] == "define") {
			defining = true
			continue
		}
		match := makeRulePattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		rest := match[2]
		if strings.HasPrefix(strings.TrimLeft(rest, ":"), "=") || makeVariablePattern.MatchString(rest) {
			continue
		}
		targets[match[1]] = true
	}
	return sortedNames(targets)
}

// PackageScripts returns the package.json scripts declared as nonblank strings.
func PackageScripts(body []byte) []string {
	var manifest struct {
		Scripts map[string]json.RawMessage `json:"scripts"`
	}
	if json.Unmarshal(body, &manifest) != nil {
		return nil
	}
	names := map[string]bool{}
	for name, raw := range manifest.Scripts {
		var command string
		if json.Unmarshal(raw, &command) == nil && strings.TrimSpace(command) != "" {
			names[name] = true
		}
	}
	return sortedNames(names)
}

// IsCleanupCommand excludes maintenance targets even when another segment
// of the name looks like a test or verification command.
func IsCleanupCommand(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasPrefix(lower, "clean") || strings.HasPrefix(lower, "remove") || cleanupPattern.MatchString(name)
}

// HasGoModule checks static evidence without invoking the Go toolchain.
func HasGoModule(body []byte) bool {
	return inspectGoModule(body, nil)
}

func inspectGoModule(body []byte, requires map[string]bool) bool {
	module, goVersion := false, false
	block := ""
	for _, raw := range strings.Split(string(body), "\n") {
		line, _, _ := strings.Cut(raw, "//")
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if block != "" {
			if fields[0] == ")" && len(fields) == 1 {
				block = ""
			} else if !validModuleDirective(block, fields, requires) {
				return false
			}
			continue
		}
		switch fields[0] {
		case "module":
			if module || len(fields) != 2 || !validModulePath(fields[1]) {
				return false
			}
			module = true
		case "go":
			if goVersion || len(fields) != 2 || !strings.Contains(fields[1], ".") || !version.IsValid("go"+fields[1]) {
				return false
			}
			goVersion = true
		case "toolchain", "godebug", "require", "exclude", "replace", "retract", "tool", "ignore":
			if len(fields) == 2 && fields[1] == "(" && fields[0] != "toolchain" {
				block = fields[0]
			} else if !validModuleDirective(fields[0], fields[1:], requires) {
				return false
			}
		default:
			return false
		}
	}
	return module && block == ""
}

func validModulePath(value string) bool {
	if strings.HasPrefix(value, "\"") || strings.HasPrefix(value, "`") {
		unquoted, err := strconv.Unquote(value)
		if err != nil {
			return false
		}
		value = unquoted
	}
	return goModulePattern.MatchString(value) && !strings.HasPrefix(value, "/") && !strings.HasSuffix(value, "/") && !strings.Contains(value, "//")
}

func validModuleDirective(name string, args []string, requires map[string]bool) bool {
	switch name {
	case "require", "exclude":
		if len(args) != 2 || !validModulePath(args[0]) || !strings.HasPrefix(args[1], "v") {
			return false
		}
		if name == "require" && requires != nil {
			requires[strings.Trim(args[0], "\"`")] = true
		}
		return true
	case "replace":
		return len(args) >= 3 && (args[1] == "=>" || len(args) >= 4 && args[2] == "=>")
	case "retract":
		return len(args) > 0
	default:
		return len(args) == 1
	}
}

// HasCargoManifest reports whether a Cargo.toml declares a package or workspace.
func HasCargoManifest(body []byte) bool {
	tables := tableHeaders(body)
	return tables["package"] || tables["workspace"]
}

// HasPytestProjectConfig reports whether a pyproject.toml configures pytest.
func HasPytestProjectConfig(body []byte) bool {
	return tableHeaders(body)["tool.pytest.ini_options"]
}

// HasPytestINI reports whether a pytest.ini has its required section.
func HasPytestINI(body []byte) bool {
	for _, line := range strings.Split(string(body), "\n") {
		if strings.TrimRight(line, " \t\r") == "[pytest]" {
			return true
		}
	}
	return false
}

// tableHeaders returns the TOML table names outside multi-line strings.
func tableHeaders(body []byte) map[string]bool {
	headers := map[string]bool{}
	delimiter := ""
	for _, raw := range strings.Split(string(body), "\n") {
		if delimiter != "" {
			if strings.Contains(raw, delimiter) {
				delimiter = ""
			}
			continue
		}
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "[") {
			header, _, _ := strings.Cut(line, "#")
			if match := tableHeaderPattern.FindStringSubmatch(strings.TrimSpace(header)); match != nil {
				parts := strings.Split(match[1], ".")
				for index := range parts {
					parts[index] = strings.TrimSpace(parts[index])
				}
				headers[strings.Join(parts, ".")] = true
			}
			continue
		}
		for _, candidate := range []string{`"""`, `'''`} {
			if !strings.HasPrefix(line, "#") && strings.Count(line, candidate)%2 == 1 {
				delimiter = candidate
				break
			}
		}
	}
	return headers
}

// GradleBuildFiles lists the root files that identify a Gradle build, in the
// order in which they are preferred as evidence.
func GradleBuildFiles() []string {
	return []string{"build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts"}
}

func sortedNames(values map[string]bool) []string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

type documentedCommand struct {
	pattern   *regexp.Regexp
	supported bool
}

// ecosystemTestCommands returns the conventional test commands whose evidence
// exists at the repository root. Patterns match a lowercased command.
func ecosystemTestCommands(root string, pathSet map[string]bool) ([]documentedCommand, bool) {
	regular := func(path string) bool {
		if !pathSet[path] {
			return false
		}
		info, err := os.Lstat(filepath.Join(root, path))
		return err == nil && info.Mode().IsRegular()
	}
	evidence := func(path string, check func([]byte) bool) bool {
		if !regular(path) {
			return false
		}
		read, err := safeReadRepositoryFile(root, path, maxInspectedFileBytes)
		return err == nil && !read.Truncated && check(read.Body)
	}
	gradleBuild := false
	for _, path := range GradleBuildFiles() {
		gradleBuild = gradleBuild || regular(path)
	}
	return []documentedCommand{
		{regexp.MustCompile(`^cargo[ \t]+test(?:[ \t]|$)`), evidence("Cargo.toml", HasCargoManifest)},
		{regexp.MustCompile(`^(?:python3?[ \t]+-m[ \t]+)?pytest(?:[ \t]|$)`), evidence("pytest.ini", HasPytestINI) || evidence("pyproject.toml", HasPytestProjectConfig)},
		{regexp.MustCompile(`^\./gradlew[ \t]+test(?:[ \t]|$)`), gradleBuild && regular("gradlew")},
		{regexp.MustCompile(`^(?:\.\\)?gradlew\.bat[ \t]+test(?:[ \t]|$)`), gradleBuild && regular("gradlew.bat")},
	}, evidence("go.mod", HasGoModule)
}

var inlineCodePattern = regexp.MustCompile("`([^`]+)`")

// commandCandidates returns the text of a Markdown line that is written as a
// command: a line inside a code fence, or inline code spans outside one.
func commandCandidates(line string, fenced bool) []string {
	if fenced {
		return []string{strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "$ "))}
	}
	var candidates []string
	for _, match := range inlineCodePattern.FindAllStringSubmatch(line, -1) {
		candidates = append(candidates, strings.TrimSpace(match[1]))
	}
	return candidates
}
