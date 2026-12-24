// Copyright 2026 Ehab Terra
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

package metadata

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"math"
	"slices"
)

// KnownInts is the set of integers an expression can hold where it is written,
// in source order. Never empty.
type KnownInts []int

// switchTagValues finds, for a file, the reads of a switch's tag inside its
// arms: under `case 429:` of `switch m.Status`, `m.Status` is 429 (issue #933).
// Keyed by the expression that reads it.
//
// Only what the switch itself proves is recorded. The tag is a local variable,
// a parameter, or a field reached from one through fields alone; every case of
// the arm is an integer constant; and nothing before the read may have changed
// the tag (see tagPath.changesIn). The `default` arm proves no value. An arm entered
// by `fallthrough` also holds the values of the arm above it.
func switchTagValues(file *ast.File, info *types.Info) map[ast.Expr]*KnownInts {
	if file == nil || info == nil {
		return nil
	}
	var values map[ast.Expr]*KnownInts
	ast.Inspect(file, func(n ast.Node) bool {
		stmt, ok := n.(*ast.SwitchStmt)
		if !ok || stmt.Tag == nil {
			return true
		}
		tag, ok := tagPathOf(stmt.Tag, info)
		if !ok {
			return true
		}
		if tag.writtenByLiteral(file, stmt, info) {
			return true
		}
		var above KnownInts // what a fallthrough carries into the next arm
		fell := false
		for _, clause := range stmt.Body.List {
			arm, ok := clause.(*ast.CaseClause)
			if !ok {
				continue
			}
			held := caseInts(arm.List, info)
			if fell {
				if held == nil || above == nil {
					held = nil
				} else {
					held = appendInts(slices.Clone(above), held)
				}
			}
			above, fell = held, fallsThrough(arm.Body)
			if held == nil {
				continue
			}
			changes := tag.changesIn(arm.Body, info)
			if len(changes) > 0 {
				// The next arm would inherit a value this one replaced.
				above = nil
			}
			for _, read := range tag.readsIn(arm.Body, info) {
				if changedBefore(changes, read.Pos()) {
					continue
				}
				if values == nil {
					values = map[ast.Expr]*KnownInts{}
				}
				// A switch nested in the arm is met later and says more.
				values[read] = &held
			}
		}
		return true
	})
	return values
}

// caseInts lists the integers of a case, nil when one of its expressions is
// not an integer constant and for `default`, which has none.
func caseInts(list []ast.Expr, info *types.Info) KnownInts {
	var ints KnownInts
	for _, expr := range list {
		value := info.Types[expr].Value
		if value == nil || value.Kind() != constant.Int {
			return nil
		}
		n, exact := constant.Int64Val(value)
		if !exact || int64(int(n)) != n {
			return nil
		}
		ints = appendInts(ints, KnownInts{int(n)})
	}
	return ints
}

func appendInts(have, add KnownInts) KnownInts {
	for _, n := range add {
		if !slices.Contains(have, n) {
			have = append(have, n)
		}
	}
	return have
}

// tagPath is a variable, and the fields selected from it: `m.Status` is m and
// Status.
type tagPath struct {
	root   *types.Var
	fields []types.Object
}

// tagPathOf reads an expression as a path from a variable declared inside a
// function. A package-level variable is left out: any call may write it.
func tagPathOf(expr ast.Expr, info *types.Info) (tagPath, bool) {
	switch e := unwrapConversions(expr, info).(type) {
	case *ast.Ident:
		root, ok := info.Uses[e].(*types.Var)
		if !ok || root.IsField() || root.Pkg() == nil || root.Parent() == root.Pkg().Scope() {
			return tagPath{}, false
		}
		return tagPath{root: root}, true
	case *ast.SelectorExpr:
		field, ok := info.Uses[e.Sel].(*types.Var)
		if !ok || !field.IsField() {
			return tagPath{}, false
		}
		path, ok := tagPathOf(e.X, info)
		if !ok {
			return tagPath{}, false
		}
		path.fields = append(path.fields, field)
		return path, true
	}
	return tagPath{}, false
}

func (p tagPath) equal(other tagPath) bool {
	return p.root == other.root && slices.Equal(p.fields, other.fields)
}

// readsIn lists the expressions of an arm that read the whole path. A function
// literal is skipped: it may run when the tag has changed.
func (p tagPath) readsIn(body []ast.Stmt, info *types.Info) []ast.Expr {
	var reads []ast.Expr
	for _, stmt := range body {
		ast.Inspect(stmt, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.CallExpr:
				// The argument as written is what a call edge records, so a
				// converted read (`int(code)`) is keyed there too.
				for _, arg := range n.Args {
					if path, ok := tagPathOf(arg, info); ok && path.equal(p) {
						reads = append(reads, arg)
					}
				}
			}
			return true
		})
	}
	return reads
}

// tagChange is the stretch of code after which the tag may hold another value.
// from is where the stretch starts to count: a loop's own start for a change
// inside it, which reaches the reads above it on the next pass.
type tagChange struct{ from, end token.Pos }

func changedBefore(changes []tagChange, read token.Pos) bool {
	for _, change := range changes {
		if change.end <= read || change.from <= read && read < change.end {
			return true
		}
	}
	return false
}

// changesIn lists where an arm may change the tag. Writing the variable or one
// of its fields does, and so does letting something else write it: taking its
// address, or, for a tag behind fields, handing the variable on whole or
// calling a method that has a pointer to it.
//
// A call that is handed the variable counts from its end: in
// `c.JSON(e.Code, e)` the code has been read by the time JSON runs.
func (p tagPath) changesIn(body []ast.Stmt, info *types.Info) []tagChange {
	var changes []tagChange
	for _, stmt := range body {
		var stack []ast.Node
		ast.Inspect(stmt, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			stack = append(stack, n)
			ident, ok := n.(*ast.Ident)
			if !ok || info.Uses[ident] != types.Object(p.root) || !p.changedAt(stack, info) {
				return true
			}
			change := tagChange{from: token.Pos(math.MaxInt), end: ident.End()}
			for _, around := range stack {
				switch around := around.(type) {
				case *ast.ForStmt, *ast.RangeStmt:
					change = tagChange{from: around.Pos(), end: around.End()}
				case *ast.CallExpr, *ast.AssignStmt, *ast.IncDecStmt:
					if change.from == token.Pos(math.MaxInt) {
						change.end = max(change.end, around.End())
					}
				}
				if change.from != token.Pos(math.MaxInt) {
					break
				}
			}
			changes = append(changes, change)
			return true
		})
	}
	return changes
}

// writtenByLiteral reports whether a function literal outside the switch
// changes the tag: it can run between the switch and the read.
func (p tagPath) writtenByLiteral(file *ast.File, stmt *ast.SwitchStmt, info *types.Info) bool {
	written := false
	ast.Inspect(file, func(n ast.Node) bool {
		lit, ok := n.(*ast.FuncLit)
		if !ok || written {
			return !written
		}
		if lit.Pos() <= stmt.Pos() && stmt.End() <= lit.End() {
			return true // the switch's own function, or one around it
		}
		written = len(p.changesIn(lit.Body.List, info)) > 0
		return !written
	})
	return written
}

// changedAt judges one mention of the variable, the last node of stack.
func (p tagPath) changedAt(stack []ast.Node, info *types.Info) bool {
	expr := stack[len(stack)-1].(ast.Expr)
	i := len(stack) - 2
	// Climb the fields read from it, `m` to `m.Status`.
	for ; i >= 0; i-- {
		if paren, ok := stack[i].(*ast.ParenExpr); ok {
			expr = paren
			continue
		}
		selector, ok := stack[i].(*ast.SelectorExpr)
		if !ok || selector.X != expr {
			break
		}
		if method, ok := info.Uses[selector.Sel].(*types.Func); ok {
			return hasPointerReceiver(method)
		}
		expr = selector
	}
	if i < 0 {
		return false
	}
	switch parent := stack[i].(type) {
	case *ast.AssignStmt:
		return slices.Contains(parent.Lhs, expr) || p.shares(expr, info)
	case *ast.IncDecStmt:
		return true
	case *ast.RangeStmt:
		return parent.Key == expr || parent.Value == expr
	case *ast.UnaryExpr:
		return parent.Op == token.AND
	case *ast.BinaryExpr, *ast.IndexExpr, *ast.SwitchStmt:
		return false
	}
	return p.shares(expr, info)
}

// shares reports whether handing an expression on lets the receiver write the
// tag: it is a pointer (or an interface, map or slice) the tag is read through.
// A copied value changes nothing here.
func (p tagPath) shares(expr ast.Expr, info *types.Info) bool {
	path, ok := tagPathOf(expr, info)
	if !ok || len(path.fields) >= len(p.fields) || !slices.Equal(path.fields, p.fields[:len(path.fields)]) {
		return false
	}
	typ := info.TypeOf(expr)
	if typ == nil {
		return true
	}
	if _, isStruct := typ.Underlying().(*types.Struct); !isStruct {
		return true
	}
	// A struct copied whole still shares what it points at on the way to the tag.
	for _, field := range p.fields[len(path.fields) : len(p.fields)-1] {
		if _, isPointer := field.Type().Underlying().(*types.Pointer); isPointer {
			return true
		}
	}
	return false
}

func hasPointerReceiver(method *types.Func) bool {
	recv := method.Signature().Recv()
	if recv == nil {
		return false
	}
	switch recv.Type().Underlying().(type) {
	case *types.Pointer, *types.Interface:
		return true
	}
	return false
}
