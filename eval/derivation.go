// Copyright 2026 The goonix authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package eval

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/connerohnesorge/goonix/parser"
	"github.com/connerohnesorge/goonix/store"
	"github.com/connerohnesorge/goonix/store/local"
	"github.com/connerohnesorge/goonix/store/place"
	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"
)

func computeDerivationPaths(ev *Evaluator, cfg store.Config, drv *DerivationValue) (drvPath string, outPaths map[string]string, err error) {
	d, err := derivationValueToGoNix(drv)
	if err != nil {
		return "", nil, err
	}
	cache := ev.modulo()
	if isFixedOutputDerivation(d) {
		outPaths, err = store.FixedOutputPaths(cfg, drv.Name, d)
	} else {
		outPaths, err = store.OutputPathsModulo(cfg, drv.Name, d, cache)
	}
	if err != nil {
		return "", nil, err
	}
	for k, v := range outPaths {
		outPaths[k] = cfg.RewriteDefaultStoreDir(v)
	}
	for name, path := range outPaths {
		if o, ok := d.Outputs[name]; ok {
			o.Path = path
		}
		d.Env[name] = path
		drv.Env[name] = path
	}
	drvPath, err = store.DrvPathFromDerivation(cfg, drv.Name, d)
	if err != nil {
		return "", nil, err
	}
	drvPath = cfg.RewriteDefaultStoreDir(drvPath)
	cache.Register(drvPath, d)
	return drvPath, outPaths, nil
}

func (ev *Evaluator) rememberStrictDerivation(drv *DerivationValue) {
	if ev == nil || drv == nil || drv.DrvPath == "" {
		return
	}
	if ev.drvStrictByPath == nil {
		ev.drvStrictByPath = make(map[string]*DerivationValue)
	}
	ev.drvStrictByPath[drv.DrvPath] = drv
	gd, err := derivationValueToGoNix(drv)
	if err != nil {
		return
	}
	if drv.OutPaths != nil {
		for name, path := range drv.OutPaths {
			if o, ok := gd.Outputs[name]; ok {
				o.Path = path
			}
			gd.Env[name] = path
		}
	}
	if ev.strictDrvs == nil {
		ev.strictDrvs = make(map[string]*gonixdrv.Derivation)
	}
	ev.strictDrvs[drv.DrvPath] = gd
	ev.modulo().Register(drv.DrvPath, gd)
	ev.persistStrictDrvToChroot(drv.DrvPath, gd)
}

func (ev *Evaluator) persistStrictDrvToChroot(drvPath string, gd *gonixdrv.Derivation) {
	root := chrootPhysRootFromEnv()
	if root == "" || gd == nil {
		return
	}
	phys := local.PhysicalPath(root, drvPath)
	var buf bytes.Buffer
	if err := store.WriteDerivation(&buf, gd); err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(phys), 0o755)
	_ = os.WriteFile(phys, buf.Bytes(), 0o444)
}

func derivationValueToGoNix(drv *DerivationValue) (*gonixdrv.Derivation, error) {
	d := &gonixdrv.Derivation{
		Outputs:          map[string]*gonixdrv.Output{},
		InputSources:     append([]string{}, drv.InputSources...),
		InputDerivations: map[string][]string{},
		Platform:         drv.System,
		Builder:          drv.Builder,
		Arguments:        append([]string{}, drv.Args...),
		Env:              map[string]string{},
	}
	for path, outs := range drv.InputDerivations {
		d.InputDerivations[path] = append([]string(nil), outs...)
	}
	for k, v := range drv.Env {
		d.Env[k] = v
	}

	outputs := drv.Outputs
	if len(outputs) == 0 {
		outputs = map[string]struct{}{"out": {}}
	}
	for out := range outputs {
		d.Outputs[out] = &gonixdrv.Output{}
	}
	if drv.fixed != nil {
		d.Outputs["out"] = &gonixdrv.Output{Hash: drv.fixed.Hash, HashAlgorithm: drv.fixed.HashAlgorithm}
	}
	for out := range outputs {
		if _, ok := d.Env[out]; !ok {
			d.Env[out] = ""
		}
	}
	return d, nil
}

func isFixedOutputDerivation(d *gonixdrv.Derivation) bool {
	if len(d.Outputs) == 0 {
		return false
	}
	for _, o := range d.Outputs {
		if o.HashAlgorithm == "" || o.Hash == "" {
			return false
		}
	}
	return true
}

func derivationFileBody(drv *DerivationValue) (string, error) {
	d, err := derivationValueToGoNix(drv)
	if err != nil {
		return "", err
	}
	if drv.OutPaths != nil {
		for name, path := range drv.OutPaths {
			if o, ok := d.Outputs[name]; ok {
				o.Path = path
			}
			d.Env[name] = path
		}
	}
	content := &stringsBuilder{}
	if err := store.WriteDerivationForHash(content, d, false, nil); err != nil {
		return "", err
	}
	return content.String(), nil
}

// SerializeDerivation returns the ATerm bytes for d (same as a .drv file body).
func SerializeDerivation(cfg store.Config, drv *DerivationValue) ([]byte, error) {
	if drv.DrvPath == "" {
		var err error
		drv.DrvPath, drv.OutPaths, err = computeDerivationPaths(nil, cfg, drv)
		if err != nil {
			return nil, err
		}
	}
	d, err := derivationValueToGoNix(drv)
	if err != nil {
		return nil, err
	}
	if drv.OutPaths != nil {
		for name, path := range drv.OutPaths {
			if o, ok := d.Outputs[name]; ok {
				o.Path = path
			}
			d.Env[name] = path
		}
	}
	content := &stringsBuilder{}
	if err := store.WriteDerivationForHash(content, d, false, nil); err != nil {
		return nil, err
	}
	return []byte(content.String()), nil
}

type stringsBuilder struct {
	b []byte
}

func (s *stringsBuilder) Write(p []byte) (int, error) {
	s.b = append(s.b, p...)
	return len(p), nil
}

// SerializeGoNixDerivation returns ATerm bytes for a registered go-nix derivation.
func SerializeGoNixDerivation(d *gonixdrv.Derivation) ([]byte, error) {
	if d == nil {
		return nil, fmt.Errorf("nil derivation")
	}
	content := &stringsBuilder{}
	if err := store.WriteDerivationForHash(content, d, false, nil); err != nil {
		return nil, err
	}
	return content.Bytes(), nil
}

func (s *stringsBuilder) String() string {
	return string(s.b)
}

func (s *stringsBuilder) Bytes() []byte { return s.b }

// AttrsToDerivation makes the derivation that attrs describes, as
// derivationStrict does.
func (ev *Evaluator) AttrsToDerivation(attrs *Value) (*DerivationValue, error) {
	attrs, err := ev.forceAttrs(attrs, parser.Pos{})
	if err != nil {
		return nil, err
	}
	return ev.strictDerivation(attrs, parser.Pos{})
}

// InstantiateDerivation evaluates attrs and writes the resulting .drv and every
// dependency .drv to the store.
func (ev *Evaluator) InstantiateDerivation(attrs *Value) (string, error) {
	drv, err := ev.AttrsToDerivation(attrs)
	if err != nil {
		return "", err
	}
	cfg := store.Config{StoreDir: ev.Effects.StoreDir()}
	if err := ev.WriteDerivationClosure(cfg, drv); err != nil {
		return "", err
	}
	return drv.DrvPath, nil
}

// LookupStrictDerivation returns the derivation value registered for drvPath.
func (ev *Evaluator) LookupStrictDerivation(drvPath string) (*DerivationValue, bool) {
	if ev == nil || ev.drvStrictByPath == nil {
		return nil, false
	}
	drv, ok := ev.drvStrictByPath[drvPath]
	return drv, ok && drv != nil
}

// WriteDerivationClosure writes drv and every derivation registered while it
// was evaluated, including dependencies that are not the top-level value.
func (ev *Evaluator) WriteDerivationClosure(cfg store.Config, drv *DerivationValue) error {
	seen := map[string]bool{}
	if drv != nil {
		if err := ev.writeDrvClosure(cfg, drv, seen); err != nil {
			return err
		}
	}
	if ev == nil {
		return nil
	}
	for _, dep := range ev.drvStrictByPath {
		if err := ev.writeDrvClosure(cfg, dep, seen); err != nil {
			return err
		}
	}
	return nil
}

func (ev *Evaluator) writeDrvClosure(cfg store.Config, drv *DerivationValue, seen map[string]bool) error {
	if drv == nil {
		return fmt.Errorf("nil derivation")
	}
	if drv.DrvPath == "" {
		p, outs, err := computeDerivationPaths(ev, cfg, drv)
		if err != nil {
			return err
		}
		drv.DrvPath = p
		drv.OutPaths = outs
	}
	if seen[drv.DrvPath] {
		return nil
	}
	seen[drv.DrvPath] = true
	for inp := range drv.InputDerivations {
		dep, ok := ev.drvStrictByPath[inp]
		if !ok {
			if err := ev.copyStoredDerivation(inp, seen); err != nil {
				return err
			}
			continue
		}
		if err := ev.writeDrvClosure(cfg, dep, seen); err != nil {
			return err
		}
	}
	return ev.writeDerivationFile(cfg, drv)
}

// copyStoredDerivation writes a derivation that is not from this evaluation, and
// those it depends on, to the store unless they are there. It may have been read
// from the store of this machine.
func (ev *Evaluator) copyStoredDerivation(drvPath string, seen map[string]bool) error {
	if seen[drvPath] {
		return nil
	}
	seen[drvPath] = true
	drv, err := ev.Derivation(drvPath)
	if err != nil {
		return err
	}
	phys := ev.physicalStorePath(drvPath)
	if _, err := os.Lstat(phys); err == nil {
		return nil
	}
	for input := range drv.InputDerivations {
		if err := ev.copyStoredDerivation(input, seen); err != nil {
			return err
		}
	}
	body, err := SerializeGoNixDerivation(drv)
	if err != nil {
		return err
	}
	return place.Text(phys, string(body))
}

func (ev *Evaluator) writeDerivationFile(cfg store.Config, drv *DerivationValue) error {
	if drv.DrvPath == "" {
		var err error
		drv.DrvPath, drv.OutPaths, err = computeDerivationPaths(ev, cfg, drv)
		if err != nil {
			return err
		}
	}
	body, err := derivationFileBody(drv)
	if err != nil {
		return err
	}
	dest := drv.DrvPath
	if ev != nil {
		dest = ev.physicalStorePath(drv.DrvPath)
	}
	_ = os.Remove(dest)
	return place.Text(dest, body)
}

// PrepareDerivationPaths fills drvPath and output paths on drv the same way as derivationStrict.
func PrepareDerivationPaths(ev *Evaluator, cfg store.Config, drv *DerivationValue) error {
	drv.DrvPath = ""
	p, outs, err := computeDerivationPaths(ev, cfg, drv)
	if err != nil {
		return err
	}
	drv.DrvPath = p
	drv.OutPaths = outs
	return nil
}

// ForceStrictDrvPath returns the drvPath of the derivation v.
func ForceStrictDrvPath(ev *Evaluator, v *Value) (string, error) {
	set, err := ev.forceAttrs(v, parser.Pos{})
	if err != nil {
		return "", err
	}
	return getAttrString(ev, set, "drvPath")
}

// AttrString returns the string attribute name of the attribute set v, or
// ok=false when v is not a set or has no such attribute.
func (ev *Evaluator) AttrString(v *Value, name string) (s string, ok bool, err error) {
	if v == nil || v.Kind != VKAttrs {
		return "", false, nil
	}
	if _, has := v.Attrs.Binds[ev.Intern.Intern(name)]; !has {
		return "", false, nil
	}
	s, err = getAttrString(ev, v, name)
	return s, err == nil, err
}
