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

package parser

import "slices"

// Expr is the root interface for Nix expression AST nodes.
type Expr interface {
	exprNode()
	Pos() Pos
}

// Integer literal.
type Integer struct {
	P     Pos
	Value int64
}

func (*Integer) exprNode()  {}
func (e *Integer) Pos() Pos { return e.P }

// Float literal.
type Float struct {
	P     Pos
	Value float64
}

func (*Float) exprNode()  {}
func (e *Float) Pos() Pos { return e.P }

// Var is a variable reference.
type Var struct {
	P    Pos
	Name string
	Sym  uint32 // see Names
	// Where the value is, see Resolve: Level scopes further out, in that slot.
	Level uint32
	Slot  int32
}

func (*Var) exprNode()  {}
func (e *Var) Pos() Pos { return e.P }

// String is a string without interpolations: quoted, indented or a URL. One
// with interpolations is a ConcatStrings.
type String struct {
	P    Pos
	Text string
}

func (*String) exprNode()  {}
func (e *String) Pos() Pos { return e.P }

// Path is a path literal, made absolute. In ./a/${b} it is the first part of a
// ConcatStrings and ends with a slash.
type Path struct {
	P    Pos
	Text string
}

func (*Path) exprNode()  {}
func (e *Path) Pos() Pos { return e.P }

// List of expressions.
type List struct {
	P     Pos
	Elems []Expr
}

func (*List) exprNode()  {}
func (e *List) Pos() Pos { return e.P }

// AttrName is one segment of an attribute path.
type AttrName struct {
	Pos  Pos    // source position of this path segment
	Name string // set when Expr is nil
	Sym  uint32 // of Name, see Names
	Expr Expr   // dynamic segment ${...}
}

// Binding is a single attribute binding.
type Binding struct {
	Pos   Pos
	Path  []AttrName
	Value Expr
}

// AttrSet is { ... } or rec { ... }.
type AttrSet struct {
	P         Pos
	Recursive bool
	Binds     []Binding
	Inherit   []Inherit
	// Members preserves source order of inherit and bind entries.
	Members []AttrSetMember
	// static indexes static names while parsing a large set, so building
	// one with n attributes is not O(n^2). See findStatic.
	static    map[string]staticRef
	inherited int // how many names Inherit has
	// Static has the attributes whose names are known, in the order of their
	// symbols, see Resolve. Their places are their slots in the scope of a rec or
	// a let.
	Static []Static
}

// Static is an attribute whose name is known.
type Static struct {
	Sym   uint32
	Pos   Pos
	From  int32 // an index into Inherit, or one of the constants below
	Value Expr  // nil if From is an index
}

const (
	FromHere    = -1 // name = value
	FromOutside = -2 // inherit name
)

type staticRef struct {
	bind int // index into Binds, or -1 for an inherited name
	pos  Pos // the inherit's position when bind is -1
}

// AttrSetMember is one inherit or bind in an attribute set, in source order.
type AttrSetMember struct {
	Inherit *Inherit
	Binding *Binding
}

type Inherit struct {
	Pos   Pos
	From  Expr // nil for plain inherit
	Names []AttrName
}

func (*AttrSet) exprNode()  {}
func (e *AttrSet) Pos() Pos { return e.P }

// Call is function application.
type Call struct {
	P    Pos
	Fun  Expr
	Args []Expr
}

func (*Call) exprNode()  {}
func (e *Call) Pos() Pos { return e.P }

// Select is e.attr or e.a.b.
type Select struct {
	P    Pos
	Expr Expr
	Path []AttrName
}

func (*Select) exprNode()  {}
func (e *Select) Pos() Pos { return e.P }

// SelectOr is e.attr or default.
type SelectOr struct {
	P       Pos
	Expr    Expr
	Path    []AttrName
	Default Expr
}

func (*SelectOr) exprNode()  {}
func (e *SelectOr) Pos() Pos { return e.P }

// HasAttr is e ? attrpath.
type HasAttr struct {
	P    Pos
	Expr Expr
	Path []AttrName
}

func (*HasAttr) exprNode()  {}
func (e *HasAttr) Pos() Pos { return e.P }

// Not is !e.
type Not struct {
	P    Pos
	Expr Expr
}

func (*Not) exprNode()  {}
func (e *Not) Pos() Pos { return e.P }

// BinaryOp is a binary operator expression.
type BinaryOp struct {
	P     Pos
	Op    string
	Left  Expr
	Right Expr
}

func (*BinaryOp) exprNode()  {}
func (e *BinaryOp) Pos() Pos { return e.P }

// ConcatStrings is a + b, or a string or path with ${...} in it.
type ConcatStrings struct {
	P     Pos
	Parts []Expr
	At    []Pos // where each part starts, which for ${...} is at the $
	// ForceString is set for string interpolation and indented strings,
	// which always produce a string. a + b leaves it unset, and the first
	// operand's type then decides between addition and concatenation.
	ForceString bool
}

func (e *ConcatStrings) add(at Pos, part Expr) {
	e.Parts = append(e.Parts, part)
	e.At = append(e.At, at)
}

func (*ConcatStrings) exprNode()  {}
func (e *ConcatStrings) Pos() Pos { return e.P }

// If expression.
type If struct {
	P    Pos
	Cond Expr
	Then Expr
	Else Expr
}

func (*If) exprNode()  {}
func (e *If) Pos() Pos { return e.P }

// Assert expression.
type Assert struct {
	P    Pos
	Cond Expr
	Body Expr
}

func (*Assert) exprNode()  {}
func (e *Assert) Pos() Pos { return e.P }

// With expression.
type With struct {
	P     Pos
	Attrs Expr
	Body  Expr
	// Outer leads to the scope of the with around this one: it is that many
	// scopes further out, less one. It is 0 if there is none.
	Outer uint32
}

func (*With) exprNode()  {}
func (e *With) Pos() Pos { return e.P }

// Let expression.
type Let struct {
	P     Pos
	Attrs *AttrSet
	Body  Expr
}

func (*Let) exprNode()  {}
func (e *Let) Pos() Pos { return e.P }

// Formal is one formal parameter.
type Formal struct {
	P       Pos
	Name    string
	Sym     uint32 // see Names
	Default Expr
}

// Formals is the parameter set of a lambda.
type Formals struct {
	P        Pos
	Params   []Formal
	Ellipsis bool
}

// Has tells if there is a formal argument with that name.
func (f *Formals) Has(name string) bool {
	return slices.ContainsFunc(f.Params, func(p Formal) bool { return p.Name == name })
}

// Lambda is a function.
type Lambda struct {
	P        Pos
	Name     string // of the attribute or variable it is bound to, or empty
	Arg      string // simple arg name, or empty if only formals
	ArgSym   uint32 // see Names
	Formals  *Formals
	Body     Expr
	ArgFirst bool // true when written arg @ formals :
}

// NameLambda names the function e, and the functions it returns, after what it
// is bound to.
func NameLambda(e Expr, name string) {
	for {
		fn, ok := e.(*Lambda)
		if !ok {
			return
		}
		fn.Name = name
		e = fn.Body
	}
}

func (*Lambda) exprNode()  {}
func (e *Lambda) Pos() Pos { return e.P }

// CurPos is the __curPos pseudo-variable.
type CurPos struct {
	P Pos
}

func (*CurPos) exprNode()  {}
func (e *CurPos) Pos() Pos { return e.P }
