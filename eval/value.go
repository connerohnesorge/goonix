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
	"cmp"
	"fmt"
	"math"
	"path"
	"strconv"
	"unsafe"

	"github.com/connerohnesorge/goonix/data"
	"github.com/connerohnesorge/goonix/parser"
	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"
)

// ValueKind classifies runtime values during evaluation.
type ValueKind uint8

const (
	VKNull ValueKind = iota + 1
	VKBool
	VKInt
	VKFloat
	VKString
	VKPath
	VKList
	VKAttrs
	VKLambda
	VKBuiltin
	VKPartialBuiltin
	VKDeferred // unevaluated let binding / lazy reference
)

// StringContextElem is one entry in a Nix string context (see getContext / appendContext).
type StringContextElem struct {
	DrvPath    string // non-empty → derivation reference
	Output     string // built output name; empty with AllOutputs is every output
	AllOutputs bool   // DrvDeep: "=basename.drv", getContext allOutputs=true
	StorePath  string // non-empty and DrvPath empty → opaque store path reference
}

// Value is a runtime Nix value. It is three words, as in Nix, because an
// evaluation of a system makes tens of millions of them. What num and ptr hold
// depends on Kind; the methods below read them.
//
// A value that is not evaluated yet has the kind VKDeferred. Evaluating it
// overwrites it with the result, so everything that refers to it sees that.
// Other values never change.
type Value struct {
	Kind       ValueKind
	hasContext bool           // ptr is a *contextString
	num        uint64         // a Boolean, integer or float, or the length of a string or list
	ptr        unsafe.Pointer // the bytes, elements or object
}

// contextString is a string that refers to store paths.
type contextString struct {
	text string
	ctx  []StringContextElem
}

// Bool is the value of a Boolean, and false for other kinds.
func (v *Value) Bool() bool { return v.Kind == VKBool && v.num != 0 }

// Int is the value of an integer, and 0 for other kinds.
func (v *Value) Int() int64 {
	if v.Kind != VKInt {
		return 0
	}
	return int64(v.num)
}

// Float is the value of a float, and 0 for other kinds.
func (v *Value) Float() float64 {
	if v.Kind != VKFloat {
		return 0
	}
	return math.Float64frombits(v.num)
}

// Text is the text of a string, and empty for other kinds.
func (v *Value) Text() string {
	switch {
	case v.Kind != VKString:
		return ""
	case v.hasContext:
		return (*contextString)(v.ptr).text
	}
	return unsafe.String((*byte)(v.ptr), int(v.num))
}

// Ctx is the context of a string: derivation outputs and store paths.
func (v *Value) Ctx() []StringContextElem {
	if !v.hasContext {
		return nil
	}
	return (*contextString)(v.ptr).ctx
}

// Path is the text of a path, and empty for other kinds.
func (v *Value) Path() string {
	if v.Kind != VKPath {
		return ""
	}
	return unsafe.String((*byte)(v.ptr), int(v.num))
}

// List is the elements of a list, and nil for other kinds.
func (v *Value) List() []*Value {
	if v.Kind != VKList {
		return nil
	}
	return unsafe.Slice((**Value)(v.ptr), int(v.num))
}

// Attrs is the attributes of a set, and nil for other kinds.
func (v *Value) Attrs() *AttrSet {
	if v.Kind != VKAttrs {
		return nil
	}
	return (*AttrSet)(v.ptr)
}

// Lambda is a function that is written in Nix, and nil for other kinds.
func (v *Value) Lambda() *LambdaValue {
	if v.Kind != VKLambda {
		return nil
	}
	return (*LambdaValue)(v.ptr)
}

// Builtin is a builtin without arguments, and nil for other kinds.
func (v *Value) Builtin() *Builtin {
	if v.Kind != VKBuiltin {
		return nil
	}
	return (*Builtin)(v.ptr)
}

// Partial is a builtin with some of its arguments, and nil for other kinds.
func (v *Value) Partial() *PartialBuiltin {
	if v.Kind != VKPartialBuiltin {
		return nil
	}
	return (*PartialBuiltin)(v.ptr)
}

// thunk is how to evaluate a value that is not evaluated yet, and nil if it is.
func (v *Value) thunk() *Thunk {
	if v.Kind != VKDeferred {
		return nil
	}
	return (*Thunk)(v.ptr)
}

// output is the name of the output that a reference to a derivation names.
func (e StringContextElem) output() string { return cmp.Or(e.Output, "out") }

// String is how Nix writes the element inside a string.
func (e StringContextElem) String() string {
	switch {
	case e.AllOutputs:
		return "=" + path.Base(e.DrvPath)
	case e.DrvPath != "":
		return "!" + e.output() + "!" + path.Base(e.DrvPath)
	default:
		return path.Base(e.StorePath)
	}
}

func contextOf(v *Value) []StringContextElem {
	if v == nil {
		return nil
	}
	return v.Ctx()
}

// LambdaValue is a user-defined function closure.
type LambdaValue struct {
	Expr *parser.Lambda
	Env  *Env
}

// DerivationValue holds evaluated derivation fields.
type DerivationValue struct {
	// fixed has the hash of a fixed-output derivation, or is nil.
	fixed *gonixdrv.Output

	Name             string
	System           string
	Builder          string
	Args             []string
	Env              map[string]string
	Outputs          map[string]struct{}
	InputDerivations map[string][]string
	InputSources     []string
	DrvPath          string
	OutPaths         map[string]string
}

// Thunk is how to evaluate a value: an expression in a scope, or Go code.
type Thunk struct {
	code code
	env  *Env // of an expression
}

// code is a parser.Expr, a *lazyCode or a *callCode.
type code interface{ Pos() parser.Pos }

// lazyCode is a value that Go code computes, for builtins such as mapAttrs.
type lazyCode struct {
	pos parser.Pos
	fn  func(*Evaluator) (*Value, error)
}

func (c *lazyCode) Pos() parser.Pos { return c.pos }

// lazy is a value that fn computes when it is needed.
func lazy(pos parser.Pos, fn func(*Evaluator) (*Value, error)) *Value {
	return deferred(&Thunk{code: &lazyCode{pos, fn}})
}

// callCode is a call that Go code makes. It is smaller than a lazyCode.
type callCode struct {
	f    *Value
	args []*Value
	pos  parser.Pos
}

func (c *callCode) Pos() parser.Pos { return c.pos }

// deferred is a value that is not evaluated yet.
func deferred(t *Thunk) *Value { return &Value{Kind: VKDeferred, ptr: unsafe.Pointer(t)} }

// A value that is being evaluated has blackhole as its num: needing it then is
// an infinite recursion.
const blackhole = 1

func (v *Value) DisplayString(e *Evaluator, intern *data.Interner) string {
	switch v.Kind {
	case VKNull:
		return "null"
	case VKBool:
		if v.Bool() {
			return "true"
		}
		return "false"
	case VKInt:
		return strconv.FormatInt(v.Int(), 10)
	case VKFloat:
		return strconv.FormatFloat(v.Float(), 'g', -1, 64)
	case VKString:
		return v.Text()
	case VKPath:
		return showPath(v.Path())
	case VKList:
		var parts []string
		for _, el := range v.List() {
			f, err := e.forceValue(el)
			if err != nil {
				return "<list>"
			}
			parts = append(parts, f.DisplayString(e, intern))
		}
		return "[ " + joinStrings(parts, " ") + " ]"
	case VKAttrs:
		return "{ ... }"
	case VKLambda:
		return "<lambda>"
	case VKBuiltin:
		return "<builtin>"
	case VKDeferred:
		return "<deferred>"
	default:
		return fmt.Sprintf("<%d>", v.Kind)
	}
}

func joinStrings(ss []string, sep string) string {
	if len(ss) == 0 {
		return ""
	}
	out := ss[0]
	for _, s := range ss[1:] {
		out += sep + s
	}
	return out
}

// null, true and false are shared.
var (
	nullValue  = &Value{Kind: VKNull}
	trueValue  = &Value{Kind: VKBool, num: 1}
	falseValue = &Value{Kind: VKBool}
)

func Null() *Value { return nullValue }

func Bool(b bool) *Value {
	if b {
		return trueValue
	}
	return falseValue
}

func Int(i int64) *Value { return &Value{Kind: VKInt, num: uint64(i)} }

func Float(f float64) *Value { return &Value{Kind: VKFloat, num: math.Float64bits(f)} }

func Str(s string, pos parser.Pos) *Value {
	return &Value{Kind: VKString, num: uint64(len(s)), ptr: unsafe.Pointer(unsafe.StringData(s))}
}

func StrWithContext(s string, ctx []StringContextElem, pos parser.Pos) *Value {
	if len(ctx) == 0 {
		return Str(s, pos)
	}
	return &Value{Kind: VKString, hasContext: true, ptr: unsafe.Pointer(&contextString{s, ctx})}
}

func Path(p string) *Value {
	return &Value{Kind: VKPath, num: uint64(len(p)), ptr: unsafe.Pointer(unsafe.StringData(p))}
}

func List(elems ...*Value) *Value {
	return &Value{Kind: VKList, num: uint64(len(elems)), ptr: unsafe.Pointer(unsafe.SliceData(elems))}
}

// Attrs is the value of a set. The set may still be filled afterwards.
func Attrs(set *AttrSet) *Value { return &Value{Kind: VKAttrs, ptr: unsafe.Pointer(set)} }

func lambdaValue(l *LambdaValue) *Value { return &Value{Kind: VKLambda, ptr: unsafe.Pointer(l)} }

func builtinValue(b *Builtin) *Value { return &Value{Kind: VKBuiltin, ptr: unsafe.Pointer(b)} }

func partialValue(p *PartialBuiltin) *Value {
	return &Value{Kind: VKPartialBuiltin, ptr: unsafe.Pointer(p)}
}
