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
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/connerohnesorge/goonix/data"
	"github.com/connerohnesorge/goonix/parser"
	"github.com/connerohnesorge/goonix/store"
	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"
)

// EvalError reports evaluation failures with source context.
type EvalError struct {
	Pos parser.Pos
	Msg string
	// Thrown marks what builtins.throw and assert raise. builtins.tryEval
	// catches nothing else.
	Thrown bool
	// Context says what was being evaluated, the outermost first. It comes
	// from builtins.addErrorContext.
	Context []string

	cause error
}

func (e *EvalError) Unwrap() error { return e.cause }

func (e *EvalError) Error() string {
	text := e.Msg
	if e.Pos.File != "" {
		text = fmt.Sprintf("%s: %s", e.Pos, text)
	}
	for _, c := range e.Context {
		text += "\n… " + c
	}
	return text
}

func evalErr(pos parser.Pos, msg string, args ...any) error {
	e := &EvalError{Pos: pos, Msg: fmt.Sprintf(msg, args...)}
	for _, a := range args {
		if cause, ok := a.(error); ok {
			e.cause = cause
			e.Thrown = e.Thrown || isThrown(cause)
		}
	}
	return e
}

// atPos gives an error that has no position yet the position pos.
func atPos(err error, pos parser.Pos) error {
	var e *EvalError
	var parse *parser.Error
	if err == nil || errors.As(err, &e) || errors.As(err, &parse) {
		return err
	}
	return evalErr(pos, "%v", err)
}

func thrownErr(pos parser.Pos, msg string, args ...any) error {
	return &EvalError{Pos: pos, Msg: fmt.Sprintf(msg, args...), Thrown: true}
}

func isThrown(err error) bool {
	var e *EvalError
	return errors.As(err, &e) && e.Thrown
}

// Evaluator walks the parser AST with lazy semantics.
type Evaluator struct {
	Intern   *data.Interner
	Effects  Effects
	Builtins map[string]*Builtin
	NixPath  *NixPath

	// MaxCallDepth is how deep calls nest before it is an error, as Nix's
	// max-call-depth setting.
	MaxCallDepth int
	callDepth    int
	nesting      int // see nest
	stackCheck   int // the nesting at which to look at the stack again

	curFile     string
	importCache map[string]*Value

	// textRefs holds the references of files written by builtins.toFile.
	textRefs map[string][]string
	// foreignRefs holds the references of paths that were in the store before.
	foreignRefs map[string][]string

	copyPathTrace []CopyPathTraceEvent
	copiedPaths   map[string]string      // copyPathToStore's results by source path
	dirInfo       map[string]fs.FileInfo // the directories that lstat has seen
	regexes       map[string]*regex

	forceTrace  bool
	forceFrames []string

	drvStrictByPath map[string]*DerivationValue
	added           map[string]bool                 // the store paths that this evaluation has added
	foreign         map[string]bool                 // those that an expression names, see references
	strictDrvs      map[string]*gonixdrv.Derivation // every derivationStrict result, keyed by drvPath
	moduloCache     *store.ModuloCache

	builtinsSet *Value // cached BuiltinAttrSet

	// xp holds enabled experimental features (Nix --extra-experimental-features).
	// flakes also enables fetch-tree, matching Nix 2.24.9.
	xp map[string]bool
}

// CopyPathTraceEvent records a store copy during evaluation (testing/diagnostics).
type CopyPathTraceEvent struct {
	SourcePath string
	Pos        parser.Pos
}

// NewEvaluator constructs an evaluator with default builtins and pure effects.
func NewEvaluator() *Evaluator {
	intern := data.NewInterner()
	e := &Evaluator{
		Intern:       intern,
		MaxCallDepth: 10000,
		Effects:      defaultEffects(),
		NixPath:      NewNixPathFromEnv(),
		importCache:  make(map[string]*Value),
		dirInfo:      make(map[string]fs.FileInfo),
		regexes:      make(map[string]*regex),
	}
	e.registerBuiltins()
	e.internNixSymbols()
	if os.Getenv("GOONIX_TRACE_FORCE") != "" {
		e.forceTrace = true
	}
	return e
}

// WithEffects returns a copy using the given effects implementation.
func (ev *Evaluator) WithEffects(eff Effects) *Evaluator {
	c := *ev
	c.builtinsSet = nil // it depends on the settings
	c.copiedPaths = nil // these effects may not have written them
	c.Effects = coalesceEffects(eff)
	c.importCache = make(map[string]*Value)
	c.dirInfo = make(map[string]fs.FileInfo)
	c.regexes = make(map[string]*regex)
	return &c
}

// WithExperimental enables Nix experimental features. "flakes" also enables "fetch-tree".
func (ev *Evaluator) WithExperimental(features ...string) *Evaluator {
	c := *ev
	c.builtinsSet = nil // it depends on the settings
	c.xp = make(map[string]bool, len(ev.xp)+len(features))
	for k, v := range ev.xp {
		c.xp[k] = v
	}
	for _, f := range features {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		c.xp[f] = true
		if f == "flakes" {
			c.xp["fetch-tree"] = true
		}
	}
	c.registerBuiltins()
	return &c
}

func (ev *Evaluator) requireExperimental(pos parser.Pos, feature string) error {
	if ev.xp != nil && ev.xp[feature] {
		return nil
	}
	return evalErr(pos, "experimental Nix feature '%s' is disabled; add '--extra-experimental-features %s' to enable it", feature, feature)
}

// Eval evaluates expr in a fresh environment and forces the result.
func (ev *Evaluator) Eval(expr parser.Expr) (*Value, error) {
	if err := ev.CheckVars(expr); err != nil {
		return nil, err
	}
	v, err := ev.evalExpr(expr, NewEnv())
	if err != nil {
		return nil, err
	}
	if v, err = ev.forceValue(v); err != nil {
		return nil, err
	}
	return ownCell(v), nil
}

// SetCurFile sets the path of the expression being evaluated (for relative imports).
func (ev *Evaluator) SetCurFile(path string) {
	ev.curFile = path
}

// EvalWithBuiltins is Eval.
func (ev *Evaluator) EvalWithBuiltins(expr parser.Expr) (*Value, error) { return ev.Eval(expr) }

// ForceValue evaluates v if that has not been done yet.
func (ev *Evaluator) ForceValue(v *Value) (*Value, error) {
	return ev.forceValue(v)
}

// ParseString parses source text with the syntax that the enabled experimental
// features allow.
func (ev *Evaluator) ParseString(src string) (parser.Expr, error) {
	return parser.ParseString(src, ev.syntax()...)
}

func (ev *Evaluator) syntax() []parser.Feature {
	if ev.xp[string(parser.PipeOperators)] {
		return []parser.Feature{parser.PipeOperators}
	}
	return nil
}

// EvalString parses and evaluates source text.
func (ev *Evaluator) EvalString(src string) (*Value, error) {
	expr, err := ev.ParseString(src)
	if err != nil {
		return nil, err
	}
	return ev.Eval(expr)
}

func (ev *Evaluator) evalExpr(expr parser.Expr, env *Env) (*Value, error) {
	if expr == nil {
		return Null(), nil
	}
	if p := expr.Pos(); p.InFile() {
		ev.curFile = p.File
	}
	switch expr.(type) {
	case *parser.Integer, *parser.Float, *parser.String, *parser.Path, *parser.Var, *parser.List, *parser.Lambda:
		return ev.evalInner(expr, env) // which evaluates no expression inside
	}
	if err := ev.nest(); err != nil {
		return nil, err
	}
	v, err := ev.evalInner(expr, env)
	ev.unnest()
	return v, err
}

func (ev *Evaluator) evalInner(expr parser.Expr, env *Env) (*Value, error) {
	switch e := expr.(type) {
	case *parser.Integer:
		return Int(e.Value), nil
	case *parser.Float:
		return Float(e.Value), nil
	case *parser.Var:
		return ev.evalVar(e, env)
	case *parser.String:
		return Str(e.Text, e.P), nil
	case *parser.Path:
		return Path(e.Text), nil
	case *parser.List:
		out := make([]*Value, len(e.Elems))
		for i, el := range e.Elems {
			out[i] = ev.maybeThunk(el, env)
		}
		return List(out...), nil
	case *parser.AttrSet:
		return ev.evalAttrSet(e, env)
	case *parser.Call:
		return ev.evalCall(e, env)
	case *parser.Select:
		return ev.evalSelect(e.P, e.Expr, e.Path, nil, env)
	case *parser.SelectOr:
		return ev.evalSelect(e.P, e.Expr, e.Path, e.Default, env)
	case *parser.HasAttr:
		return ev.evalHasAttr(e, env)
	case *parser.Not:
		b, err := ev.evalBool(e.Expr, env, e.P)
		if err != nil {
			return nil, err
		}
		return Bool(!b), nil
	case *parser.BinaryOp:
		return ev.evalBinary(e, env)
	case *parser.If:
		b, err := ev.evalBool(e.Cond, env, e.P)
		if err != nil {
			return nil, err
		}
		if b {
			return ev.evalExpr(e.Then, env)
		}
		return ev.evalExpr(e.Else, env)
	case *parser.Assert:
		b, err := ev.evalBool(e.Cond, env, e.P)
		if err != nil {
			return nil, err
		}
		if !b {
			return nil, ev.assertionError(e, env)
		}
		return ev.evalExpr(e.Body, env)
	case *parser.With:
		child := env.extend()
		child.With = ev.maybeThunk(e.Attrs, env)
		return ev.evalExpr(e.Body, child)
	case *parser.Let:
		return ev.evalLet(e, env)
	case *parser.Lambda:
		return &Value{Kind: VKLambda, Lambda: &LambdaValue{Expr: e, Env: env}}, nil
	case *parser.ConcatStrings:
		return ev.evalConcatStrings(e, env)
	case *parser.CurPos:
		return ev.position(&e.P), nil
	default:
		// stub-scan: exempt — parser types are exhaustive; this line is the honest fallthrough if a new type appears.
		return nil, evalErr(expr.Pos(), "unsupported expression %T", expr) // stub-scan: exempt
	}
}

func (ev *Evaluator) evalVar(v *parser.Var, env *Env) (*Value, error) {
	b, err := ev.lookupEnv(env, ev.Intern.Intern(v.Name))
	if err != nil {
		return nil, err
	}
	if b == nil {
		return nil, evalErr(v.P, "undefined variable '%s'", v.Name)
	}
	return b.unforced(), nil
}

// evalOperand evaluates e for an operator or another part of an expression that
// needs its value now. Nix has that value in a variable of its own there, so a
// list is not the same as the one that its elements may refer to. Only an error
// message tells: with d = [ d ], that of d + 1 has [ [ «repeated» ] ].
func (ev *Evaluator) evalOperand(e parser.Expr, env *Env) (*Value, error) {
	v, err := ev.evalExpr(e, env)
	if err != nil {
		return nil, err
	}
	if v, err = ev.forceValue(v); err != nil {
		return nil, err
	}
	return ownList(v), nil
}

// ownList returns a copy of a list, and any other value itself. Unlike
// ownCell it is cheap enough for every operand and every result of a call.
func ownList(v *Value) *Value {
	if v.Kind != VKList {
		return v
	}
	own := *v
	return &own
}

func (ev *Evaluator) evalBool(e parser.Expr, env *Env, pos parser.Pos) (bool, error) {
	v, err := ev.evalOperand(e, env)
	if err != nil {
		return false, err
	}
	return ev.forceBool(v, pos)
}

func (ev *Evaluator) evalBinary(b *parser.BinaryOp, env *Env) (*Value, error) {
	switch b.Op {
	case "||", "&&", "->":
		left, err := ev.evalBool(b.Left, env, b.P)
		if err != nil {
			return nil, err
		}
		switch {
		case b.Op == "||" && left, b.Op == "->" && !left:
			return Bool(true), nil
		case b.Op == "&&" && !left:
			return Bool(false), nil
		}
		right, err := ev.evalBool(b.Right, env, b.P)
		if err != nil {
			return nil, err
		}
		return Bool(right), nil
	case "//":
		return ev.evalOpUpdate(b, env)
	}
	l, r, err := ev.evalOperands(b, env)
	if err != nil {
		return nil, err
	}
	switch b.Op {
	case "++":
		return ev.concatLists([]*Value{l, r}, b.P)
	case "==", "!=":
		eq, err := ev.equalValues(l, r)
		if err != nil {
			return nil, err
		}
		return Bool(eq == (b.Op == "==")), nil
	}
	return nil, evalErr(b.P, "unknown operator %q", b.Op)
}

func (ev *Evaluator) evalOperands(b *parser.BinaryOp, env *Env) (l, r *Value, err error) {
	if l, err = ev.evalExpr(b.Left, env); err != nil {
		return nil, nil, err
	}
	if l, err = ev.forceValue(l); err != nil {
		return nil, nil, err
	}
	if r, err = ev.evalExpr(b.Right, env); err != nil {
		return nil, nil, err
	}
	r, err = ev.forceValue(r)
	return l, r, err
}

// concatLists joins lists. If only one of them has elements, the result is
// that list itself, as in Nix.
func (ev *Evaluator) concatLists(lists []*Value, pos parser.Pos) (*Value, error) {
	var out []*Value
	for _, l := range lists {
		elems, err := ev.forceList(l, pos)
		if err != nil {
			return nil, err
		}
		switch {
		case len(elems) == 0:
		case out == nil:
			out = slices.Clip(elems) // so that appending copies it
		default:
			out = append(out, elems...)
		}
	}
	return List(out...), nil
}

// evalConcatStrings is Nix's ExprConcatStrings::eval, for a + b and for
// strings and paths with interpolations. Unless ForceString is set, the first
// part's type decides: an integer or a float starts a sum, a path gives a
// path, and anything else gives a string.
func (ev *Evaluator) evalConcatStrings(c *parser.ConcatStrings, env *Env) (*Value, error) {
	kind := VKString
	var n int64
	var f float64
	var text strings.Builder
	var ctx contextUnion
	for i, part := range c.Parts {
		v, err := ev.evalOperand(part, env)
		if err != nil {
			return nil, err
		}
		if i == 0 && !c.ForceString {
			kind = v.Kind
		}
		switch {
		case kind == VKInt && v.Kind == VKInt:
			n += v.Int
		case kind == VKInt && v.Kind == VKFloat:
			kind, f = VKFloat, float64(n)+v.Float
		case kind == VKInt:
			return nil, evalErr(c.At[i], "cannot add %s to an integer", nixShowType(v))
		case kind == VKFloat && v.Kind == VKInt:
			f += float64(v.Int)
		case kind == VKFloat && v.Kind == VKFloat:
			f += v.Float
		case kind == VKFloat:
			return nil, evalErr(c.At[i], "cannot add %s to a float", nixShowType(v))
		default:
			sv, err := ev.coerceToString(v, CoerceContext{Mode: CoerceStrict, Pos: c.At[i], CopyPaths: kind == VKString})
			if err != nil {
				return nil, err
			}
			text.WriteString(sv.String)
			ctx.add(sv.Ctx)
		}
	}
	switch kind {
	case VKInt:
		return Int(n), nil
	case VKFloat:
		return Float(f), nil
	case VKPath:
		if hasNixStringContext(ctx.elems) {
			return nil, evalErr(c.P, "a string that refers to a store path cannot be appended to a path")
		}
		return Path(filepath.Clean(text.String())), nil
	}
	return StrWithContext(text.String(), ctx.elems, c.P), nil
}

func (ev *Evaluator) evalOpUpdate(b *parser.BinaryOp, env *Env) (*Value, error) {
	l, err := ev.evalOperand(b.Left, env)
	if err != nil {
		return nil, err
	}
	if l, err = ev.forceAttrs(l, b.P); err != nil {
		return nil, err
	}
	r, err := ev.evalOperand(b.Right, env)
	if err != nil {
		return nil, err
	}
	if r, err = ev.forceAttrs(r, b.P); err != nil {
		return nil, err
	}
	return mergeAttrBindMaps(l, r), nil
}

// maybeThunk is Nix's Expr::maybeThunk, used for function arguments and
// list elements, where env is complete: a variable bound in a lexical scope
// is passed as its existing value or thunk, and a literal as its value,
// instead of allocating a new thunk around it.
func (ev *Evaluator) maybeThunk(e parser.Expr, env *Env) *Value {
	switch x := e.(type) {
	case *parser.Var:
		if b, ok := env.lookup(ev.Intern.Intern(x.Name)); ok {
			return b.unforced()
		}
		if b := ev.global(x.Name); b != nil {
			return b.unforced()
		}
	case *parser.Integer:
		return Int(x.Value)
	case *parser.Float:
		return Float(x.Value)
	case *parser.String:
		return Str(x.Text, x.P)
	case *parser.Path:
		return Path(x.Text)
	case *parser.List:
		if len(x.Elems) == 0 {
			return List()
		}
	}
	return thunkOf(e, env)
}

func thunkOf(e parser.Expr, env *Env) *Value {
	return Deferred(&Thunk{expr: e, env: env, pos: e.Pos()})
}

func (ev *Evaluator) forceThunk(t *Thunk) (*Value, error) {
	if t.memo != nil {
		return t.memo, nil
	}
	if ev.forceTrace {
		ev.forceFrames = append(ev.forceFrames, ev.describeThunk(t))
		defer func() { ev.forceFrames = ev.forceFrames[:len(ev.forceFrames)-1] }()
	}
	if t.locked {
		msg := "infinite recursion encountered"
		if ev.forceTrace {
			msg += "\nforce stack (innermost last):\n  " + strings.Join(ev.forceFrames, "\n  ")
		}
		return nil, evalErr(t.pos, "%s", msg)
	}
	if statsOn {
		countThunk(t.pos)
	}
	err := ev.nest()
	if err != nil {
		return nil, err
	}
	t.locked = true
	defer func() { t.locked = false; ev.unnest() }()
	var v *Value
	if t.lazy != nil {
		v, err = t.lazy(ev)
	} else {
		v, err = ev.evalExpr(t.expr, t.env)
	}
	if err == nil {
		v, err = ev.forceValue(v)
	}
	if err != nil {
		// GOONIX_TRACE_FORCE: attach the force stack once, at the innermost
		// thunk that failed, so the error shows what demanded the value.
		if ee, ok := err.(*EvalError); ok && ev.forceTrace && !strings.Contains(ee.Msg, "\nforce stack") {
			ee.Msg += "\nforce stack (innermost last):\n  " + strings.Join(ev.forceFrames, "\n  ")
		}
		return nil, err
	}
	t.memo = ownCell(v)
	v = t.memo
	t.expr, t.env, t.lazy = nil, nil, nil // not needed again
	return v, nil
}

// ownCell gives a value that a new variable has. In Nix each variable has its
// own copy of a value. That shows because == takes a value to be equal to
// itself, even one that is not equal to its copy, as a function or NaN, or that
// fails when looked into, as a set or a list may.
func ownCell(v *Value) *Value {
	switch v.Kind {
	case VKLambda, VKBuiltin, VKPartialBuiltin, VKAttrs, VKList, VKFloat:
		c := *v
		return &c
	default:
		return v
	}
}

// forceValue evaluates v if that has not been done yet.
func (ev *Evaluator) forceValue(v *Value) (*Value, error) {
	if v.Kind != VKDeferred {
		return v, nil
	}
	return ev.forceThunk(v.Deferred)
}

// mergeAttrBindMaps returns lhs // rhs attribute bindings without forcing values.
func mergeAttrBindMaps(lhs, rhs *Value) *Value {
	left := lhs
	if left == nil || left.Kind != VKAttrs {
		left = Attrs(false)
	}
	right := rhs
	if right == nil || right.Kind != VKAttrs {
		return left
	}
	// As in Nix, a // with an empty side returns the other side itself.
	if len(right.Attrs.Binds) == 0 {
		return left
	}
	if len(left.Attrs.Binds) == 0 {
		return right
	}
	binds := make(map[data.Symbol]*AttrBinding, len(left.Attrs.Binds)+len(right.Attrs.Binds))
	for sym, bind := range left.Attrs.Binds {
		binds[sym] = bind
	}
	for sym, bind := range right.Attrs.Binds {
		binds[sym] = bind
	}
	return &Value{Kind: VKAttrs, Attrs: &AttrSet{Binds: binds}}
}

func (ev *Evaluator) describeThunk(t *Thunk) string {
	if t == nil {
		return "<nil>"
	}
	if t.lazy != nil {
		return fmt.Sprintf("lazy@%s:%d", t.pos.File, t.pos.Line)
	}
	if t.expr != nil {
		switch e := t.expr.(type) {
		case *parser.Var:
			return fmt.Sprintf("var %q@%s:%d", e.Name, e.P.File, e.P.Line)
		case *parser.Select:
			return fmt.Sprintf("select@%s:%d", e.P.File, e.P.Line)
		case *parser.SelectOr:
			return fmt.Sprintf("selectOr@%s:%d", e.P.File, e.P.Line)
		case *parser.Call:
			return fmt.Sprintf("call@%s:%d", e.P.File, e.P.Line)
		default:
			return fmt.Sprintf("%T@%s:%d", e, t.pos.File, t.pos.Line)
		}
	}
	return fmt.Sprintf("thunk@%s:%d:%d", t.pos.File, t.pos.Line, t.pos.Col)
}
