package install

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leanbusqts/agent47/internal/cli"
	"github.com/leanbusqts/agent47/internal/runtime"
)

// upgradeSource returns a config whose binary and VERSION identify one release.
func upgradeSource(t *testing.T, cfg runtime.Config, version string) runtime.Config {
	t.Helper()
	cfg.Version = version
	cfg.ExecutablePath = filepath.Join(t.TempDir(), "afs-"+version)
	mustWriteFile(t, cfg.ExecutablePath, "binary "+version+"\n")
	return cfg
}

func runUpgradeInstall(t *testing.T, cfg runtime.Config, opts InstallOptions) (*Service, string, error) {
	t.Helper()
	var output bytes.Buffer
	service, err := New(cfg, cli.NewOutput(&output, &output))
	if err != nil {
		t.Fatal(err)
	}
	err = service.Install(context.Background(), cfg, opts)
	return service, output.String(), err
}

func installOldRuntime(t *testing.T, cfg runtime.Config) {
	t.Helper()
	if _, output, err := runUpgradeInstall(t, upgradeSource(t, cfg, "1.0.0"), InstallOptions{}); err != nil {
		t.Fatalf("old install failed: %v\n%s", err, output)
	}
	mustWriteFile(t, filepath.Join(cfg.Agent47Home, "templates", "base", "AGENTS.md"), "old policy\n")
}

func homeDigest(t *testing.T, cfg runtime.Config) string {
	t.Helper()
	digest, err := directoryDigest(cfg.Agent47Home)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

func TestInstallWithoutForceKeepsOlderRuntimeAndReportsSkippedUpgrade(t *testing.T) {
	for _, tt := range []struct {
		name    string
		cfg     func(*testing.T) runtime.Config
		command string
	}{
		{name: "unix", cfg: testConfig, command: "./install.sh --force"},
		{name: "windows", cfg: testWindowsConfig, command: `.\install.ps1 -Force`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := tt.cfg(t)
			installOldRuntime(t, cfg)
			before := homeDigest(t, cfg)
			next := upgradeSource(t, cfg, "2.0.0")

			for run := 1; run <= 2; run++ {
				service, output, err := runUpgradeInstall(t, next, InstallOptions{})
				if err != nil {
					t.Fatal(err)
				}
				if !service.RuntimeKept() {
					t.Fatal("expected the existing runtime to be reported as kept")
				}
				if got := homeDigest(t, cfg); got != before {
					t.Fatalf("run %d changed the preserved runtime", run)
				}
				for _, want := range []string{"Upgrade skipped", "1.0.0", "2.0.0", tt.command} {
					if !strings.Contains(output, want) {
						t.Fatalf("run %d: missing %q in output:\n%s", run, want, output)
					}
				}
				for _, reject := range []string{"VERSION installed", "installation complete"} {
					if strings.Contains(output, reject) {
						t.Fatalf("run %d: output claims an upgrade with %q:\n%s", run, reject, output)
					}
				}
			}

			service, output, err := runUpgradeInstall(t, next, InstallOptions{Force: true})
			if err != nil {
				t.Fatal(err)
			}
			if service.RuntimeKept() || !strings.Contains(output, "installation complete") {
				t.Fatalf("expected a completed upgrade:\n%s", output)
			}
			assertFileContent(t, filepath.Join(cfg.Agent47Home, "VERSION"), "2.0.0\n")
			assertFileContent(t, managedBinaryPath(cfg), "binary 2.0.0\n")
			want, err := os.ReadFile(filepath.Join(cfg.RepoRoot, "templates", "base", "AGENTS.md"))
			if err != nil {
				t.Fatal(err)
			}
			assertFileContent(t, filepath.Join(cfg.Agent47Home, "templates", "base", "AGENTS.md"), string(want))
		})
	}
}

// Releases up to 2.0.4 rewrote VERSION while keeping older files, so an equal
// version alone must not be treated as proof that the runtime is current.
func TestInstallWithoutForceDetectsMislabeledRuntime(t *testing.T) {
	cfg := testConfig(t)
	installOldRuntime(t, cfg)
	mustWriteFile(t, filepath.Join(cfg.Agent47Home, "VERSION"), "2.0.0\n")
	before := homeDigest(t, cfg)

	service, output, err := runUpgradeInstall(t, upgradeSource(t, cfg, "2.0.0"), InstallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !service.RuntimeKept() || homeDigest(t, cfg) != before {
		t.Fatal("expected the mislabeled runtime to be kept untouched")
	}
	if !strings.Contains(output, "do not match") || !strings.Contains(output, "./install.sh --force") {
		t.Fatalf("expected a mismatch warning:\n%s", output)
	}
}

func TestInstallWithoutForceIsIdempotentForCurrentRuntime(t *testing.T) {
	cfg := upgradeSource(t, testConfig(t), "2.0.0")
	if _, _, err := runUpgradeInstall(t, cfg, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	before := homeDigest(t, cfg)

	service, output, err := runUpgradeInstall(t, cfg, InstallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if service.RuntimeKept() || homeDigest(t, cfg) != before {
		t.Fatal("expected a current runtime to stay installed and unchanged")
	}
	if strings.Contains(output, "[WARN]") && strings.Contains(output, "Upgrade skipped") {
		t.Fatalf("unexpected skipped upgrade:\n%s", output)
	}
}

func TestInstallWithoutForceHandlesPartialRuntime(t *testing.T) {
	t.Run("matching pieces are completed", func(t *testing.T) {
		cfg := upgradeSource(t, testConfig(t), "2.0.0")
		if _, _, err := runUpgradeInstall(t, cfg, InstallOptions{}); err != nil {
			t.Fatal(err)
		}
		before := homeDigest(t, cfg)
		if err := os.Remove(managedBinaryPath(cfg)); err != nil {
			t.Fatal(err)
		}
		service, output, err := runUpgradeInstall(t, cfg, InstallOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if service.RuntimeKept() || homeDigest(t, cfg) != before {
			t.Fatalf("expected the missing binary to be restored:\n%s", output)
		}
	})

	for _, missing := range []string{"bin", "templates", "VERSION"} {
		t.Run("older runtime without "+missing+" is not mixed", func(t *testing.T) {
			cfg := testConfig(t)
			installOldRuntime(t, cfg)
			if err := os.RemoveAll(filepath.Join(cfg.Agent47Home, missing)); err != nil {
				t.Fatal(err)
			}
			before := homeDigest(t, cfg)
			service, output, err := runUpgradeInstall(t, upgradeSource(t, cfg, "2.0.0"), InstallOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if !service.RuntimeKept() || homeDigest(t, cfg) != before {
				t.Fatalf("expected the partial runtime to be kept untouched:\n%s", output)
			}
			if !strings.Contains(output, "incomplete") || !strings.Contains(output, "./install.sh --force") {
				t.Fatalf("expected an incomplete-runtime warning:\n%s", output)
			}
		})
	}
}

func TestInstallWithoutForceKeepsLegacyHelpersOfKeptRuntime(t *testing.T) {
	cfg := testConfig(t)
	installOldRuntime(t, cfg)
	helper := filepath.Join(cfg.UserBinDir, "add-agent")
	if err := os.Symlink(managedBinaryPath(cfg), helper); err != nil {
		t.Fatal(err)
	}
	next := upgradeSource(t, cfg, "2.0.0")
	if _, _, err := runUpgradeInstall(t, next, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	assertSymlinkTarget(t, helper, managedBinaryPath(cfg))
	if _, _, err := runUpgradeInstall(t, next, InstallOptions{Force: true}); err != nil {
		t.Fatal(err)
	}
	assertNotExists(t, helper)
}

func TestFailedForcedUpgradeRestoresOlderRuntime(t *testing.T) {
	cfg := testConfig(t)
	installOldRuntime(t, cfg)
	before := homeDigest(t, cfg)
	t.Setenv("AGENT47_ENABLE_TEST_HOOKS", "true")
	t.Setenv("AGENT47_FAIL_SYMLINK_TARGET", publishedAfsPath(cfg))

	if _, _, err := runUpgradeInstall(t, upgradeSource(t, cfg, "2.0.0"), InstallOptions{Force: true}); err == nil {
		t.Fatal("expected publication failure")
	}
	if homeDigest(t, cfg) != before {
		t.Fatal("expected the older runtime to be restored")
	}
}

func TestCanceledUpgradeWithoutForceChangesNothing(t *testing.T) {
	cfg := testConfig(t)
	installOldRuntime(t, cfg)
	before := homeDigest(t, cfg)
	next := upgradeSource(t, cfg, "2.0.0")
	service, err := New(next, cli.NewOutput(ioDiscard{}, ioDiscard{}))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := service.Install(ctx, next, InstallOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if homeDigest(t, cfg) != before {
		t.Fatal("canceled install changed the runtime")
	}
}

func TestRunPostInstallDoesNotClaimInstallationForKeptRuntime(t *testing.T) {
	cfg := testConfig(t)
	for _, inPath := range []bool{true, false} {
		if inPath {
			t.Setenv("PATH", cfg.UserBinDir)
		} else {
			t.Setenv("PATH", "")
		}
		var output bytes.Buffer
		if err := RunPostInstall(context.Background(), cfg, cli.NewOutput(&output, &output), PostInstallOptions{NonInteractive: true, RuntimeKept: true}); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(output.String(), "afs installed") || !strings.Contains(output.String(), "Run: afs doctor") {
			t.Fatalf("unexpected post-install output:\n%s", output.String())
		}
	}
}

func TestUpdateGuidanceUsesForce(t *testing.T) {
	for _, repo := range []string{"", "/tmp/agent47"} {
		for osName, want := range map[string]string{"linux": "install.sh --force", "windows": "install.ps1 -Force"} {
			cfg := runtime.Config{OS: osName, RepoRoot: repo}
			if got := UpdateInstructions(cfg); !strings.Contains(got, want) {
				t.Fatalf("UpdateInstructions(%+v) = %q, want %q", cfg, got, want)
			}
		}
	}
}
