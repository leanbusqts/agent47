package install

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/leanbusqts/agent47/internal/runtime"
	"github.com/leanbusqts/agent47/internal/templates"
)

// existingRuntime describes the managed artifacts found before an install.
type existingRuntime struct {
	version      string
	hasBinary    bool
	hasTemplates bool
	// matches is true when every artifact present equals the install source.
	// VERSION is not trusted for this: releases up to 2.0.4 rewrote it while
	// keeping older files.
	matches bool
}

func (e existingRuntime) complete() bool {
	return e.version != "" && e.hasBinary && e.hasTemplates
}

func (s *Service) inspectExistingRuntime(cfg runtime.Config) (existingRuntime, error) {
	existing := existingRuntime{matches: true}

	data, err := os.ReadFile(filepath.Join(cfg.Agent47Home, "VERSION"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return existingRuntime{}, err
	}
	existing.version = strings.TrimSpace(string(data))

	info, err := os.Lstat(managedBinaryPath(cfg))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return existingRuntime{}, err
	}
	if err == nil {
		existing.hasBinary = true
		same := false
		if info.Mode().IsRegular() {
			if same, err = sameFileContent(cfg.ExecutablePath, managedBinaryPath(cfg)); err != nil {
				return existingRuntime{}, err
			}
		}
		existing.matches = same
	}

	target := filepath.Join(cfg.Agent47Home, "templates")
	if s.FS.IsDir(target) {
		existing.hasTemplates = true
		same, err := s.templatesMatchSource(target)
		if err != nil {
			return existingRuntime{}, err
		}
		existing.matches = existing.matches && same
	}
	return existing, nil
}

// templatesMatchSource compares paths and contents, not file modes. Extra
// files count as a difference because they can be local customizations.
func (s *Service) templatesMatchSource(target string) (bool, error) {
	want := map[string][]byte{}
	if err := readTemplateFiles(s.Loader.RawSource, ".", want); err != nil {
		return false, err
	}
	same := true
	err := filepath.WalkDir(target, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(target, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		expected, ok := want[rel]
		if !ok || !entry.Type().IsRegular() {
			same = false
			return filepath.SkipAll
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Equal(data, expected) {
			same = false
			return filepath.SkipAll
		}
		delete(want, rel)
		return nil
	})
	return same && len(want) == 0, err
}

func readTemplateFiles(src templates.Source, dir string, files map[string][]byte) error {
	entries, err := src.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		path := filepath.ToSlash(filepath.Join(dir, entry.Name()))
		if entry.IsDir() {
			if err := readTemplateFiles(src, path, files); err != nil {
				return err
			}
			continue
		}
		if files[path], err = src.ReadFile(path); err != nil {
			return err
		}
	}
	return nil
}

func sameFileContent(left, right string) (bool, error) {
	leftData, err := os.ReadFile(left)
	if err != nil {
		return false, err
	}
	rightData, err := os.ReadFile(right)
	if err != nil {
		return false, err
	}
	return bytes.Equal(leftData, rightData), nil
}

// keepExistingRuntime reports the skipped upgrade. It only publishes a missing
// user entry and leaves every runtime artifact, VERSION, and helper unchanged.
func (s *Service) keepExistingRuntime(cfg runtime.Config, existing existingRuntime, opts InstallOptions) error {
	if existing.hasTemplates {
		s.Out.Warn("Templates already exist at %s", filepath.Join(cfg.Agent47Home, "templates"))
	}
	if existing.hasBinary {
		s.Out.Warn("afs launcher already exists in %s", filepath.Join(cfg.Agent47Home, "bin"))
		if err := s.FS.MkdirAll(cfg.UserBinDir); err != nil {
			return err
		}
		if err := s.publishUserEntry(cfg, opts); err != nil {
			return err
		}
	}

	version := existing.version
	if version == "" {
		version = "unknown"
	}
	reason := fmt.Sprintf("installed version %s was kept; this source is %s", version, cfg.Version)
	if version == cfg.Version {
		reason = fmt.Sprintf("the installed files do not match this source, although both report version %s; they were kept", version)
	}
	s.Out.Warn("Upgrade skipped: %s", reason)
	if !existing.complete() {
		s.Out.Warn("The existing runtime is incomplete; it was not completed with files from another version")
	}
	s.Out.Info("To replace the runtime, run: %s", forceInstallCommand(cfg))
	return nil
}
