// Copyright 2026 Soleex BV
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

package cryptography

import (
	"go/ast"
	"go/token"
	"strconv"
)

// This file reads the values a Go file shows without running it or checking
// its types: the expression a variable is declared with, an integer, the
// length of a byte slice.

// maxDepth bounds how far siteOf, matches, intValue and byteLen follow an
// expression through parentheses, operators and declarations. It also stops
// them on declarations that refer to each other (var a = b; var b = a),
// which parse but do not compile. Past the bound the value stays unknown; it
// is not an error.
const maxDepth = 6

// locals records what a file does with the variables and constants it
// declares. It needs the parser's object resolution (see ScanSource).
type locals struct {
	// changed holds the variables whose value can differ from the one in
	// their declaration: they are assigned again somewhere in the file, or
	// their address is taken.
	changed map[*ast.Object]bool
	// references counts the identifiers that refer to an object, not
	// counting the one that declares it.
	references map[*ast.Object]int
}

func newLocals(f *ast.File) *locals {
	l := &locals{changed: map[*ast.Object]bool{}, references: map[*ast.Object]int{}}
	change := func(e ast.Expr) {
		if id, ok := unparen(e).(*ast.Ident); ok && id.Obj != nil {
			l.changed[id.Obj] = true
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			if n.Obj != nil && n.Pos() != n.Obj.Pos() {
				l.references[n.Obj]++
			}
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				// In a := statement, a name that already exists in the
				// block is assigned, not declared: its object keeps the
				// earlier declaration.
				if id, ok := lhs.(*ast.Ident); ok && n.Tok == token.DEFINE && id.Obj != nil && id.Obj.Decl == n {
					continue
				}
				change(lhs)
			}
		case *ast.IncDecStmt:
			change(n.X)
		case *ast.RangeStmt:
			if n.Tok == token.ASSIGN {
				change(n.Key)
				change(n.Value)
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				change(n.X)
			}
		}
		return true
	})
	return l
}

// unparen removes the parentheses around an expression.
func unparen(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

// definition returns the expression in the declaration of a local variable
// or constant (x := e, var x = e, const x = e), or nil.
//
// Security-relevant: it returns nil for a variable that is assigned again
// anywhere in the file, or whose address is taken. The scanner cannot tell
// which value reaches a call, and reporting the first one could name a
// stronger key size or hash than the program uses. The parameter then stays
// general ("RSA", not "RSA-4096").
func (l *locals) definition(id *ast.Ident) ast.Expr {
	if id.Obj == nil || l.changed[id.Obj] {
		return nil
	}
	return declared(id)
}

// declared returns the expression an identifier is declared with, or nil. It
// does not look at later assignments: use definition for a value.
func declared(id *ast.Ident) ast.Expr {
	if id.Obj == nil {
		return nil
	}
	switch d := id.Obj.Decl.(type) {
	case *ast.AssignStmt:
		return pick(d.Lhs, d.Rhs, id)
	case *ast.ValueSpec:
		lhs := make([]ast.Expr, len(d.Names))
		for i, n := range d.Names {
			lhs[i] = n
		}
		return pick(lhs, d.Values, id)
	}
	return nil
}

// pick returns the expression on the right that belongs to id on the left.
// When one call gives every name its value (block, err := aes.NewCipher(key))
// it returns that call for each of them, err included: callers check what
// kind of value they get.
func pick(lhs, rhs []ast.Expr, id *ast.Ident) ast.Expr {
	for i, l := range lhs {
		if li, ok := l.(*ast.Ident); ok && li.Name == id.Name {
			switch {
			case len(rhs) == len(lhs):
				return rhs[i]
			case len(rhs) == 1:
				return rhs[0]
			}
		}
	}
	return nil
}

// intValue evaluates an integer expression written in the file: a literal,
// a constant or a variable that is not assigned again, a conversion such as
// int(2048), and the operators + - * / and <<.
func (l *locals) intValue(e ast.Expr, depth int) (int, bool) {
	if depth > maxDepth {
		return 0, false
	}
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind != token.INT {
			return 0, false
		}
		// Base 0 reads 0x, 0o and 0b prefixes and the underscores of Go
		// literals.
		n, err := strconv.ParseInt(x.Value, 0, 64)
		return int(n), err == nil
	case *ast.ParenExpr:
		return l.intValue(x.X, depth+1)
	case *ast.Ident:
		if d := l.definition(x); d != nil {
			return l.intValue(d, depth+1)
		}
	case *ast.BinaryExpr:
		a, ok1 := l.intValue(x.X, depth+1)
		b, ok2 := l.intValue(x.Y, depth+1)
		if !ok1 || !ok2 {
			return 0, false
		}
		switch x.Op {
		case token.ADD:
			return a + b, true
		case token.SUB:
			return a - b, true
		case token.MUL:
			return a * b, true
		case token.QUO:
			if b != 0 {
				return a / b, true
			}
		case token.SHL:
			if b >= 0 && b < 31 {
				return a << uint(b), true
			}
		}
	case *ast.CallExpr:
		// A conversion such as int(2048).
		if id, ok := x.Fun.(*ast.Ident); ok && id.Obj == nil && len(x.Args) == 1 {
			switch id.Name {
			case "int", "int32", "int64", "uint", "uint32", "uint64":
				return l.intValue(x.Args[0], depth+1)
			}
		}
	}
	return 0, false
}

// byteLen returns the length of a byte slice or array written in the file:
// make([]byte, 32), []byte("..."), [32]byte{}, var key [32]byte, key[:16].
func (l *locals) byteLen(e ast.Expr, depth int) (int, bool) {
	if depth > maxDepth {
		return 0, false
	}
	switch x := e.(type) {
	case *ast.ParenExpr:
		return l.byteLen(x.X, depth+1)
	case *ast.Ident:
		if x.Obj == nil {
			return 0, false
		}
		// The type of an array fixes its length, whatever is assigned to
		// it later.
		if vs, ok := x.Obj.Decl.(*ast.ValueSpec); ok && len(vs.Values) == 0 {
			if at, ok := vs.Type.(*ast.ArrayType); ok && at.Len != nil {
				return l.intValue(at.Len, depth+1)
			}
			return 0, false
		}
		if d := l.definition(x); d != nil {
			return l.byteLen(d, depth+1)
		}
	case *ast.CallExpr:
		// The second argument of make is the length, not the capacity.
		if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "make" && id.Obj == nil && len(x.Args) >= 2 {
			return l.intValue(x.Args[1], depth+1)
		}
		if _, ok := x.Fun.(*ast.ArrayType); ok && len(x.Args) == 1 {
			if lit, ok := x.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil {
					return len(s), true
				}
			}
		}
	case *ast.CompositeLit:
		if at, ok := x.Type.(*ast.ArrayType); ok {
			if at.Len != nil {
				if _, ellipsis := at.Len.(*ast.Ellipsis); !ellipsis {
					return l.intValue(at.Len, depth+1)
				}
			}
			for _, elt := range x.Elts {
				if _, ok := elt.(*ast.KeyValueExpr); ok {
					return 0, false
				}
			}
			return len(x.Elts), true
		}
	case *ast.SliceExpr:
		low := 0
		if x.Low != nil {
			n, ok := l.intValue(x.Low, depth+1)
			if !ok {
				return 0, false
			}
			low = n
		}
		if x.High != nil {
			high, ok := l.intValue(x.High, depth+1)
			if !ok {
				return 0, false
			}
			return high - low, true
		}
		n, ok := l.byteLen(x.X, depth+1)
		return n - low, ok
	}
	return 0, false
}
