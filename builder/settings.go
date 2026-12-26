// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// nixSettings reads the settings that Nix would use: nix.conf, then the user's
// configuration files, then NIX_CONFIG. Later ones win. What "extra-NAME" adds
// to NAME is under "extra-NAME".
type nixSettings map[string]string

func loadNixSettings() (nixSettings, error) {
	s := nixSettings{}
	confDir := os.Getenv("NIX_CONF_DIR")
	if confDir == "" {
		confDir = "/etc/nix"
	}
	files := append(userConfFiles(), filepath.Join(confDir, "nix.conf"))
	for _, f := range slices.Backward(files) {
		if err := s.applyFile(f, false); err != nil {
			return nil, err
		}
	}
	return s, s.apply(os.Getenv("NIX_CONFIG"), "NIX_CONFIG")
}

// userConfFiles is most important first.
func userConfFiles() []string {
	if v, ok := os.LookupEnv("NIX_USER_CONF_FILES"); ok {
		return strings.FieldsFunc(v, func(r rune) bool { return r == ':' })
	}
	home := os.Getenv("XDG_CONFIG_HOME")
	if home == "" {
		home = filepath.Join(os.Getenv("HOME"), ".config")
	}
	system := os.Getenv("XDG_CONFIG_DIRS")
	if system == "" {
		system = "/etc/xdg"
	}
	var files []string
	for _, dir := range append([]string{home}, strings.Split(system, ":")...) {
		files = append(files, filepath.Join(dir, "nix", "nix.conf"))
	}
	return files
}

// settingAliases are the old names of the settings that goonix reads.
var settingAliases = map[string]string{
	"build-chroot-dirs":   "sandbox-paths",
	"build-cores":         "cores",
	"build-max-jobs":      "max-jobs",
	"build-sandbox-paths": "sandbox-paths",
	"build-use-chroot":    "sandbox",
	"build-use-sandbox":   "sandbox",
}

// applyFile applies a configuration file. As in Nix, one that cannot be read is
// no error, unless it must exist and does not.
func (s nixSettings) applyFile(path string, mustExist bool) error {
	body, err := os.ReadFile(path)
	if err != nil {
		if mustExist && errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return s.apply(string(body), path)
}

func (s nixSettings) apply(text, path string) error {
	for _, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, "#")
		words := strings.Fields(line)
		if len(words) == 0 {
			continue
		}
		if words[0] == "include" || words[0] == "!include" {
			if len(words) != 2 {
				return fmt.Errorf("syntax error in configuration line '%s' in '%s'", line, path)
			}
			file := words[1]
			if !filepath.IsAbs(file) {
				file = filepath.Join(filepath.Dir(path), file)
			}
			if err := s.applyFile(file, words[0] == "include"); err != nil {
				return fmt.Errorf("file '%s' included from '%s': %w", file, path, err)
			}
			continue
		}
		if len(words) < 2 || words[1] != "=" {
			return fmt.Errorf("syntax error in configuration line '%s' in '%s'", line, path)
		}
		name, extra := strings.CutPrefix(words[0], "extra-")
		if current, ok := settingAliases[name]; ok {
			name = current
		}
		value := strings.Join(words[2:], " ")
		if extra {
			s["extra-"+name] = strings.TrimSpace(s["extra-"+name] + " " + value)
			continue
		}
		s[name] = value
		delete(s, "extra-"+name)
	}
	return nil
}
