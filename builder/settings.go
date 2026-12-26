// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// nixSettings reads the settings that Nix would use: nix.conf, then the user's
// configuration files, then NIX_CONFIG. Later ones win. What "extra-NAME" adds
// to NAME is under "extra-NAME".
type nixSettings map[string]string

func loadNixSettings() nixSettings {
	s := nixSettings{}
	confDir := os.Getenv("NIX_CONF_DIR")
	if confDir == "" {
		confDir = "/etc/nix"
	}
	files := append(userConfFiles(), filepath.Join(confDir, "nix.conf"))
	for _, f := range slices.Backward(files) {
		s.applyFile(f)
	}
	s.apply(os.Getenv("NIX_CONFIG"), "")
	return s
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
	"build-sandbox-paths": "sandbox-paths",
}

// applyFile applies a configuration file. One that cannot be read is no error.
func (s nixSettings) applyFile(path string) {
	if body, err := os.ReadFile(path); err == nil {
		s.apply(string(body), path)
	}
}

func (s nixSettings) apply(text, path string) {
	for _, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, "#")
		words := strings.Fields(line)
		if len(words) == 2 && (words[0] == "include" || words[0] == "!include") {
			file := words[1]
			if !filepath.IsAbs(file) {
				file = filepath.Join(filepath.Dir(path), file)
			}
			s.applyFile(file)
			continue
		}
		if len(words) < 2 || words[1] != "=" {
			continue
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
}
