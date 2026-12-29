package app

import (
	"context"
	"slices"

	"github.com/leanbusqts/agent47/internal/cli"
	"github.com/leanbusqts/agent47/internal/runtime"
)

type Root struct {
	out cli.Output
}

func NewRoot(out cli.Output) *Root {
	return &Root{out: out}
}

func (r *Root) Run(ctx context.Context, cfg runtime.Config, args []string) int {
	if len(args) == 0 || helpRequested(args) {
		r.printHelp(cfg.Version)
		return 0
	}
	switch args[0] {
	case internalInstallCommand:
		return r.runInstallInternal(ctx, cfg, args[1:])
	case "help":
		if len(args) != 1 {
			r.out.Diagnosticf("Usage: afs help\n")
			return 2
		}
		r.printHelp(cfg.Version)
		return 0
	case "version":
		if len(args) != 1 {
			r.out.Diagnosticf("Usage: afs version\n")
			return 2
		}
		r.out.Printf("%s\n", cfg.Version)
		return 0
	case "analyze":
		return r.runAnalyze(ctx, cfg, args[1:])
	case "map":
		return r.runMap(ctx, cfg, args[1:])
	case "init":
		return r.runInit(ctx, cfg, args[1:])
	case "doctor":
		return r.runDoctor(ctx, cfg, args[1:])
	case "uninstall":
		return r.runUninstall(ctx, cfg, args[1:])
	default:
		r.out.Diagnosticf("Unknown command: %s\n", args[0])
		r.printHelpWith(r.out.Diagnosticf, cfg.Version)
		return 2
	}
}

// helpRequested reports whether a public command line asks for help. Unknown
// and internal commands keep their own diagnostics.
func helpRequested(args []string) bool {
	switch args[0] {
	case "--help", "-h":
		return true
	case "help", "version", "analyze", "map", "init", "doctor", "uninstall":
		return slices.Contains(args[1:], "--help") || slices.Contains(args[1:], "-h")
	default:
		return false
	}
}

const helpText = `agent47 Agent CLI (command: afs, Agent Forty-Seven)
Version: %s

Prepares a repository for coding agents by installing AGENTS.md, rules/,
and .agent47/context.md. Run project commands from the repository root.

Set up a repository:
  1. afs analyze --deep --verbose   Check the detected type and readiness gaps
  2. afs init --preview             Review the plan; nothing is written
  3. afs init                       Apply it; existing files are kept

Project commands:
  afs analyze [--json] [--verbose] [--evidence] [--deep]
      Report project types, applicable rules, and readiness. Read-only.
  afs init [--bundle <name> ...] [--exclude-bundle <name> ...]
           [--force] [--preview]
      Install the policy and rules. Applies without asking unless --preview.
      --bundle, --exclude-bundle correct a wrong or conflicting detection.
      --force updates a repository that already has a policy. It replaces
      AGENTS.md and all of rules/, and deletes skills/, prompts/, and legacy
      task specs, including custom files. Run afs init --force --preview first.
  afs map [--force]
      Create or refresh .agent47/context.md.
      --force discards manual edits to that file.

Core commands:
  afs help
  afs version
  afs doctor [--json] [--check-update|--check-update-force|--fail-on-warn]
      Check the installed runtime. Only the update checks may use the network.
  afs uninstall
      Remove the installed runtime. Initialized repositories are not changed.
`

func (r *Root) printHelp(version string) {
	r.printHelpWith(r.out.Printf, version)
}

func (r *Root) printHelpWith(write func(string, ...any), version string) {
	write(helpText, version)
}
