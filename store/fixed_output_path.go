// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"
	"github.com/nix-community/go-nix/pkg/nixhash"
	"github.com/nix-community/go-nix/pkg/storepath"
)

// FixedOutputPaths computes store paths for fixed-output derivations (Nix 2.24.9 makeFixedOutputPath).
func FixedOutputPaths(cfg Config, name string, d *gonixdrv.Derivation) (map[string]string, error) {
	if d == nil {
		return nil, fmt.Errorf("nil derivation")
	}
	out := make(map[string]string, len(d.Outputs))
	for outName, o := range d.Outputs {
		if o == nil || o.Hash == "" {
			return nil, fmt.Errorf("output %q is not fixed", outName)
		}
		p, err := MakeFixedOutputPath(cfg, name, d, outName, o)
		if err != nil {
			return nil, err
		}
		out[outName] = p
	}
	return out, nil
}

// FixedOutputPath is the store path of what a hash is known of: of a file, or,
// if algo starts with r:, of its NAR.
func FixedOutputPath(cfg Config, name, algo, base16 string) (string, error) {
	return MakeFixedOutputPath(cfg, name, &gonixdrv.Derivation{}, "out", &gonixdrv.Output{Hash: base16, HashAlgorithm: algo})
}

// MakeFixedOutputPath implements Nix 2.24.9 store-api makeFixedOutputPath.
func MakeFixedOutputPath(cfg Config, name string, d *gonixdrv.Derivation, outName string, o *gonixdrv.Output) (string, error) {
	pathName := name
	if outName != "out" {
		pathName = name + "-" + outName
	}
	algo := fixedMethodAlgo(d, o)
	base16Hash := o.Hash

	// Text is makeStorePath("text", sha256:hash), not the fixed:out digest.
	if strings.HasPrefix(algo, "text:") {
		if algo != "text:sha256" {
			return "", fmt.Errorf("text output hash must be sha256")
		}
		storeHash := hashStringsModulo("text", "sha256", base16Hash, cfg.storeDir(), pathName)
		return makeStorePathFromHash(cfg, pathName, storeHash)
	}
	if strings.HasPrefix(algo, "git:") && algo != "git:sha1" {
		return "", fmt.Errorf("Git file ingestion must use SHA-1 hash")
	}

	if o.HashAlgorithm == "r:sha256" || algo == "r:sha256" {
		storeHash := hashStringsModulo("source", "sha256", base16Hash, cfg.storeDir(), pathName)
		return makeStorePathFromHash(cfg, pathName, storeHash)
	}

	methodAlgo := algo
	innerPayload := "fixed:out:" + methodAlgo + ":" + base16Hash + ":"
	sum := sha256.Sum256([]byte(innerPayload))
	storeHash := hashStringsModulo("output", "out", "sha256", hex.EncodeToString(sum[:]), cfg.storeDir(), pathName)
	return makeStorePathFromHash(cfg, pathName, storeHash)
}

func makeStorePathFromHash(cfg Config, pathName string, storeHash []byte) (string, error) {
	return cfg.MakeAbsolute(pathName, nixhash.CompressHash(storeHash, storepath.PathHashSize))
}

// fixedOutputPrintAlgo is ContentAddress::printMethodAlgo for the fixed-output inner hash.
func fixedMethodAlgo(d *gonixdrv.Derivation, o *gonixdrv.Output) string {
	algo := o.HashAlgorithm
	if algo == "" {
		algo = "sha256"
	}
	if strings.HasPrefix(algo, "r:") || strings.HasPrefix(algo, "git:") || strings.HasPrefix(algo, "text:") {
		return algo
	}
	mode := d.Env["outputHashMode"]
	switch mode {
	case "nar", "recursive":
		return "r:" + strings.TrimPrefix(algo, "r:")
	case "git":
		return "git:" + strings.TrimPrefix(algo, "git:")
	case "text":
		return "text:" + strings.TrimPrefix(algo, "text:")
	default:
		return strings.TrimPrefix(algo, "r:")
	}
}
