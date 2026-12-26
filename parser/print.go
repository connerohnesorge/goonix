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

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Print formats an expression like nix-instantiate --parse (Nix Expr::show).
func Print(expr Expr) string {
	var b bytes.Buffer
	printExpr(&b, expr)
	return b.String()
}

func printExpr(b *bytes.Buffer, expr Expr) {
	switch e := expr.(type) {
	case *Integer:
		b.WriteString(strconv.FormatInt(e.Value, 10))
	case *Float:
		// Nix shows a float with C++ stream defaults: 6 significant digits,
		// so 1.0 is 1 and 3.141592654 is 3.14159.
		b.WriteString(strconv.FormatFloat(e.Value, 'g', 6, 64))
	case *Var:
		b.WriteString(e.Name)
	case *CurPos:
		b.WriteString("__curPos")
	case *String:
		printLiteralString(b, e.Text)
	case *Path:
		b.WriteString(e.Text)
	case *List:
		b.WriteString("[ ")
		for _, elem := range e.Elems {
			b.WriteString("(")
			printExpr(b, elem)
			b.WriteString(") ")
		}
		b.WriteString("]")
	case *AttrSet:
		if e.Recursive {
			b.WriteString("rec ")
		}
		b.WriteString("{ ")
		printBindings(b, e)
		b.WriteString("}")
	case *Call:
		b.WriteString("(")
		printExpr(b, e.Fun)
		for _, arg := range e.Args {
			b.WriteByte(' ')
			printExpr(b, arg)
		}
		b.WriteString(")")
	case *Select:
		b.WriteString("(")
		printExpr(b, e.Expr)
		b.WriteString(").")
		printAttrPath(b, e.Path)
	case *SelectOr:
		b.WriteString("(")
		printExpr(b, e.Expr)
		b.WriteString(").")
		printAttrPath(b, e.Path)
		b.WriteString(" or (")
		printExpr(b, e.Default)
		b.WriteString(")")
	case *HasAttr:
		b.WriteString("((")
		printExpr(b, e.Expr)
		b.WriteString(") ? ")
		printAttrPath(b, e.Path)
		b.WriteString(")")
	case *Not:
		b.WriteString("(! ")
		printExpr(b, e.Expr)
		b.WriteString(")")
	case *BinaryOp:
		fmt.Fprintf(b, "(")
		printExpr(b, e.Left)
		fmt.Fprintf(b, " %s ", e.Op)
		printExpr(b, e.Right)
		b.WriteString(")")
	case *ConcatStrings:
		b.WriteString("(")
		for i, part := range e.Parts {
			if i > 0 {
				b.WriteString(" + ")
			}
			printExpr(b, part)
		}
		b.WriteString(")")
	case *If:
		b.WriteString("(if ")
		printExpr(b, e.Cond)
		b.WriteString(" then ")
		printExpr(b, e.Then)
		b.WriteString(" else ")
		printExpr(b, e.Else)
		b.WriteString(")")
	case *Assert:
		b.WriteString("assert ")
		printExpr(b, e.Cond)
		b.WriteString("; ")
		printExpr(b, e.Body)
	case *With:
		b.WriteString("(with ")
		printExpr(b, e.Attrs)
		b.WriteString("; ")
		printExpr(b, e.Body)
		b.WriteString(")")
	case *Let:
		b.WriteString("(let ")
		printBindings(b, e.Attrs)
		b.WriteString("in ")
		printExpr(b, e.Body)
		b.WriteString(")")
	case *Lambda:
		b.WriteString("(")
		// Nix prints formals first and then "@ name", whichever order the
		// source used.
		if e.Formals != nil {
			printFormals(b, e.Formals)
			if e.Arg != "" {
				b.WriteString(" @ ")
			}
		}
		b.WriteString(e.Arg)
		b.WriteString(": ")
		printExpr(b, e.Body)
		b.WriteString(")")
	default:
		fmt.Fprintf(b, "<unknown %T>", expr)
	}
}

// printBindings is Nix's ExprAttrs::showBindings: all plain inherits as one
// sorted inherit, then each inherit (e) with its names sorted (skipped when
// it has none), then plain attributes sorted by name, then dynamic ones in
// source order.
func printBindings(b *bytes.Buffer, set *AttrSet) {
	if set == nil {
		return
	}
	var plainInherit []string
	for _, inh := range set.Inherit {
		if inh.From != nil {
			continue
		}
		for _, n := range inh.Names {
			plainInherit = append(plainInherit, n.Name)
		}
	}
	sort.Strings(plainInherit)
	if len(plainInherit) > 0 {
		b.WriteString("inherit")
		for _, n := range plainInherit {
			b.WriteByte(' ')
			printAttrName(b, AttrName{Name: n})
		}
		b.WriteString("; ")
	}
	for _, inh := range set.Inherit {
		if inh.From == nil || len(inh.Names) == 0 {
			continue
		}
		names := make([]string, 0, len(inh.Names))
		for _, n := range inh.Names {
			names = append(names, n.Name)
		}
		sort.Strings(names)
		b.WriteString("inherit (")
		printExpr(b, inh.From)
		b.WriteString(")")
		for _, n := range names {
			b.WriteByte(' ')
			printAttrName(b, AttrName{Name: n})
		}
		b.WriteString("; ")
	}
	static := make([]Binding, 0, len(set.Binds))
	var dynamic []Binding
	for _, bind := range set.Binds {
		if bind.Path[0].Expr != nil {
			dynamic = append(dynamic, bind)
		} else {
			static = append(static, bind)
		}
	}
	sort.Slice(static, func(i, j int) bool { return static[i].Path[0].Name < static[j].Path[0].Name })
	for _, bind := range append(static, dynamic...) {
		printAttrPath(b, bind.Path)
		b.WriteString(" = ")
		printExpr(b, bind.Value)
		b.WriteString("; ")
	}
}

func printFormals(b *bytes.Buffer, f *Formals) {
	names := make([]string, len(f.Params))
	for i, p := range f.Params {
		names[i] = p.Name
	}
	sort.Strings(names)
	b.WriteString("{ ")
	first := true
	for _, name := range names {
		for _, p := range f.Params {
			if p.Name != name {
				continue
			}
			if !first {
				b.WriteString(", ")
			}
			first = false
			b.WriteString(p.Name)
			if p.Default != nil {
				b.WriteString(" ? ")
				printExpr(b, p.Default)
			}
		}
	}
	if f.Ellipsis {
		if !first {
			b.WriteString(", ")
		}
		b.WriteString("...")
	}
	b.WriteString(" }")
}

func printAttrPath(b *bytes.Buffer, path []AttrName) {
	for i, seg := range path {
		if i > 0 {
			b.WriteByte('.')
		}
		printAttrName(b, seg)
	}
}

func printAttrName(b *bytes.Buffer, seg AttrName) {
	if seg.Expr != nil {
		b.WriteString("\"${")
		printExpr(b, seg.Expr)
		b.WriteString("}\"")
	} else if IsPlainIdent(seg.Name) {
		b.WriteString(seg.Name)
	} else {
		printLiteralString(b, seg.Name)
	}
}

// IsPlainIdent reports whether Nix prints the attribute name without quotes:
// an identifier that is not a reserved keyword.
func IsPlainIdent(name string) bool {
	switch name {
	case "":
		return false
	case "or":
		return true
	case "if", "then", "else", "assert", "with", "let", "in", "rec", "inherit":
		return false
	}
	for i, c := range name {
		ok := c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			i > 0 && (c >= '0' && c <= '9' || c == '\'' || c == '-')
		if !ok {
			return false
		}
	}
	return true
}

// escapeString escapes s the way Nix's printString does.
var stringEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`, "${", `\${`)

func escapeString(s string) string {
	return stringEscaper.Replace(s)
}

// QuoteString prints s as a Nix string literal.
func QuoteString(s string) string { return `"` + escapeString(s) + `"` }

// QuoteAttrName prints an attribute name, in quotes if it needs them.
func QuoteAttrName(name string) string {
	if IsPlainIdent(name) {
		return name
	}
	return QuoteString(name)
}

func printLiteralString(b *bytes.Buffer, s string) {
	b.WriteByte('"')
	b.WriteString(escapeString(s))
	b.WriteByte('"')
}
