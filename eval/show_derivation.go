// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"

	"github.com/connerohnesorge/goonix/store/drvshow"
)

// shownDrv is a derivation as `nix derivation show` prints it. The fields are
// in the order of their names, as everywhere in Nix's JSON.
type shownDrv struct {
	Args      []string               `json:"args"`
	Builder   string                 `json:"builder"`
	Env       map[string]string      `json:"env"`
	InputDrvs map[string]shownInput  `json:"inputDrvs"`
	InputSrcs []string               `json:"inputSrcs"`
	Name      string                 `json:"name"`
	Outputs   map[string]shownOutput `json:"outputs"`
	System    string                 `json:"system"`
}

type shownInput struct {
	DynamicOutputs struct{} `json:"dynamicOutputs"`
	Outputs        []string `json:"outputs"`
}

type shownOutput struct {
	Hash     string `json:"hash,omitempty"`
	HashAlgo string `json:"hashAlgo,omitempty"`
	Method   string `json:"method,omitempty"`
	Path     string `json:"path,omitempty"`
}

// ShowDerivations is what `nix derivation show --recursive` prints for the
// derivation at drvPath. load finds a derivation by its path.
func ShowDerivations(drvPath string, load drvshow.Loader) (string, error) {
	all := map[string]shownDrv{}
	for todo := []string{drvPath}; len(todo) > 0; {
		p := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if _, ok := all[p]; ok {
			continue
		}
		d, err := load(p)
		if err != nil {
			return "", err
		}
		if all[p], err = showDerivation(p, d); err != nil {
			return "", err
		}
		for input := range d.InputDerivations {
			todo = append(todo, input)
		}
	}
	compact, err := marshalNixJSON(all)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, compact, "", "  "); err != nil {
		return "", err
	}
	return out.String(), nil
}

func showDerivation(drvPath string, d *gonixdrv.Derivation) (shownDrv, error) {
	_, name, _ := strings.Cut(strings.TrimSuffix(path.Base(drvPath), ".drv"), "-")
	s := shownDrv{
		Args:      append([]string{}, d.Arguments...),
		Builder:   d.Builder,
		Env:       d.Env,
		InputDrvs: map[string]shownInput{},
		InputSrcs: append([]string{}, d.InputSources...),
		Name:      name,
		Outputs:   map[string]shownOutput{},
		System:    d.Platform,
	}
	for p, outputs := range d.InputDerivations {
		s.InputDrvs[p] = shownInput{Outputs: outputs}
	}
	for name, o := range d.Outputs {
		shown := shownOutput{Hash: o.Hash, Path: o.Path}
		if o.HashAlgorithm != "" {
			shown.Method, shown.HashAlgo = "flat", o.HashAlgorithm
			if method, algo, ok := strings.Cut(o.HashAlgorithm, ":"); ok {
				shown.Method, shown.HashAlgo = method, algo
				if method == "r" {
					shown.Method = "nar"
				}
			}
		}
		s.Outputs[name] = shown
	}
	texts := append([]string{s.Builder, s.System}, s.Args...)
	for k, v := range s.Env {
		texts = append(texts, k, v)
	}
	for _, text := range texts {
		if i := invalidUTF8(text); i >= 0 {
			return s, fmt.Errorf("derivation '%s' has an invalid UTF-8 byte: 0x%02X", drvPath, text[i])
		}
	}
	return s, nil
}
