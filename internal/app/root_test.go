package app

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/leanbusqts/agent47/internal/cli"
	"github.com/leanbusqts/agent47/internal/runtime"
)

func TestRunPrintsHelp(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	root := NewRoot(cli.NewOutput(&stdout, &stderr))

	status := root.Run(context.Background(), runtime.Config{Version: "vtest"}, nil)
	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
	if !bytes.Contains(stdout.Bytes(), []byte("afs help")) {
		t.Fatalf("expected help output, got %s", stdout.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("afs map [--force]")) {
		t.Fatalf("expected map command in help, got %s", stdout.String())
	}
}

func TestRunHelpExplainsWorkflowAndForce(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	root := NewRoot(cli.NewOutput(&stdout, &stderr))
	if status := root.Run(context.Background(), runtime.Config{Version: "vtest"}, []string{"help"}); status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}

	help := strings.Join(strings.Fields(stdout.String()), " ")
	position := 0
	for _, step := range []string{"1. afs analyze --deep --verbose", "2. afs init --preview", "3. afs init "} {
		index := strings.Index(help[position:], step)
		if index < 0 {
			t.Fatalf("expected workflow step %q in order, got %s", step, stdout.String())
		}
		position += index + len(step)
	}
	for _, want := range []string{
		"Applies without asking unless --preview.",
		"It replaces AGENTS.md and all of rules/, and deletes skills/, prompts/, and legacy task specs, including custom files.",
		"Run afs init --force --preview first.",
		"--force discards manual edits to that file.",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("expected %q in help, got %s", want, stdout.String())
		}
	}
}

func TestRunHelpFlagsPrintHelpWithoutRunningCommand(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		{"--help"}, {"-h"},
		{"help", "--help"}, {"version", "--help"},
		{"analyze", "--help"}, {"map", "-h"}, {"map", "--force", "--help"},
		{"init", "--help"}, {"init", "--force", "-h"}, {"init", "--bundle", "--help"},
		{"doctor", "--help"}, {"uninstall", "--help"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			root := NewRoot(cli.NewOutput(&stdout, &stderr))
			status := root.Run(context.Background(), runtime.Config{Version: "vtest"}, args)
			if status != 0 || stderr.Len() != 0 || !strings.HasPrefix(stdout.String(), "agent47 Agent CLI") {
				t.Fatalf("expected help on stdout with status 0, got status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
			}
		})
	}
}

func TestRunHelpFlagDoesNotHideUnknownCommand(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	root := NewRoot(cli.NewOutput(&stdout, &stderr))
	status := root.Run(context.Background(), runtime.Config{Version: "vtest"}, []string{"does-not-exist", "--help"})
	if status != 2 || stdout.Len() != 0 {
		t.Fatalf("expected usage status 2, got status=%d stdout=%q", status, stdout.String())
	}
}

func TestRunPrintsVersion(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	root := NewRoot(cli.NewOutput(&stdout, &stderr))

	status := root.Run(context.Background(), runtime.Config{Version: "vtest"}, []string{"version"})
	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
	if stdout.String() != "vtest\n" {
		t.Fatalf("expected version output, got %q", stdout.String())
	}
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	root := NewRoot(cli.NewOutput(&stdout, &stderr))

	status := root.Run(context.Background(), runtime.Config{Version: "vtest"}, []string{"does-not-exist"})
	if status != 2 {
		t.Fatalf("expected usage status 2, got %d", status)
	}
	if stdout.Len() != 0 || !bytes.Contains(stderr.Bytes(), []byte("Unknown command: does-not-exist")) {
		t.Fatalf("expected diagnostic-only unknown command output, stdout=%s stderr=%s", stdout.String(), stderr.String())
	}
}

func TestRunRejectsArgumentsForArgumentlessCommands(t *testing.T) {
	t.Parallel()

	for _, command := range []string{"help", "version"} {
		command := command
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			var stdout bytes.Buffer
			var stderr bytes.Buffer
			root := NewRoot(cli.NewOutput(&stdout, &stderr))

			status := root.Run(context.Background(), runtime.Config{Version: "vtest"}, []string{command, "extra"})
			if status != 2 {
				t.Fatalf("expected usage status 2, got %d", status)
			}
			if stdout.Len() != 0 || !bytes.Contains(stderr.Bytes(), []byte("Usage: afs "+command)) {
				t.Fatalf("expected diagnostic usage, stdout=%q stderr=%q", stdout.String(), stderr.String())
			}
		})
	}
}
