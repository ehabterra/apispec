// Copyright 2025 Ehab Terra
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
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
)

const (
	valueFuncLit = "func()"

	defaultSep = "."
)

// ExprToCallArgument returns a structured CallArgument for an expression.
func ExprToCallArgument(expr ast.Expr, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	arg := exprToCallArgument(expr, info, pkgName, fset, meta)
	if meta != nil {
		meta.noteReceiverTemplate(arg, expr, info)
	}
	return arg
}

func exprToCallArgument(expr ast.Expr, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	if expr == nil {
		arg := NewCallArgument(meta)
		arg.SetKind(KindRaw)
		arg.SetRaw("")
		return arg
	}

	switch e := expr.(type) {
	case *ast.Ident:
		arg := handleIdent(e, info, pkgName, fset, meta)
		arg.Var = packageVarOf(e, info, meta)
		return arg
	case *ast.BasicLit:
		arg := NewCallArgument(meta)
		arg.SetKind(KindLiteral)
		arg.SetValue(e.Value)
		return arg
	case *ast.SelectorExpr:
		arg := handleSelector(e, info, pkgName, fset, meta)
		arg.Var = packageVarOf(e, info, meta)
		return arg
	case *ast.CallExpr:
		return handleCallExpr(e, info, pkgName, fset, meta)
	case *ast.UnaryExpr:
		return handleUnaryExpr(e, info, pkgName, fset, meta)
	case *ast.BinaryExpr:
		return handleBinaryExpr(e, info, pkgName, fset, meta)
	case *ast.IndexExpr:
		return handleIndexExpr(e, info, pkgName, fset, meta)
	case *ast.IndexListExpr:
		return handleIndexListExpr(e, info, pkgName, fset, meta)
	case *ast.ParenExpr:
		// Parentheses change nothing about the value, so record the value
		// inside them directly (issue #884).
		return ExprToCallArgument(e.X, info, pkgName, fset, meta)
	case *ast.StarExpr:
		return handleStarExpr(e, info, pkgName, fset, meta)
	case *ast.ArrayType:
		return handleArrayType(e, info, pkgName, fset, meta)
	case *ast.SliceExpr:
		return handleSliceExpr(e, info, pkgName, fset, meta)
	case *ast.CompositeLit:
		return handleCompositeLit(e, info, pkgName, fset, meta)
	case *ast.KeyValueExpr:
		return handleKeyValueExpr(e, info, pkgName, fset, meta)
	case *ast.TypeAssertExpr:
		return handleTypeAssertExpr(e, info, pkgName, fset, meta)
	case *ast.FuncLit:
		// Two renderings of one location, deliberately: the closure's IDENTITY is
		// module-relative so the generated spec is the same in every checkout
		// (issue #216), while the position recorded on the node stays absolute
		// because that is what opens the file.
		arg := NewCallArgument(meta)
		arg.SetKind(KindFuncLit)
		arg.SetName(funcLitName(meta.stablePosition(e.Pos(), fset)))
		arg.SetPkg(pkgName)
		typ := ExprToCallArgument(e.Type, info, pkgName, fset, meta)
		typeStr := callArgToString(typ, nil)
		arg.SetType(typeStr)
		arg.SetValue(valueFuncLit)
		arg.SetPosition(meta.positionString(e.Pos(), fset))
		return arg
	case *ast.ChanType:
		return handleChanType(e, info, pkgName, fset, meta)
	case *ast.MapType:
		return handleMapType(e, info, pkgName, fset, meta)
	case *ast.StructType:
		return handleStructType(e, info, pkgName, fset, meta)
	case *ast.InterfaceType:
		return handleInterfaceType(e, meta)
	case *ast.Ellipsis:
		return handleEllipsis(e, info, pkgName, fset, meta)
	case *ast.FuncType:
		return handleFuncType(e, info, pkgName, fset, meta)
	}

	// Fallback for other complex expressions
	arg := NewCallArgument(meta)
	arg.SetKind(KindRaw)
	arg.SetRaw(ExprToString(expr))
	return arg
}

// handleIdent processes identifier expressions with StringPool integration
func handleIdent(e *ast.Ident, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	name := e.Name
	pkg := pkgName
	typeStr := ""
	local, param := false, false

	if info != nil {
		if obj := info.ObjectOf(e); obj != nil {
			local, param = isLocalVar(obj), isParamVar(obj)
			if typePkgName, ok := obj.(*types.PkgName); ok {
				// This is an imported package identifier
				// Use the real import path and the real package name
				pkg = typePkgName.Imported().Path()  // The real import path
				name = typePkgName.Imported().Name() // The real package name
				// Do NOT trim the package name from the import path
			} else {
				if obj.Pkg() != nil {
					pkg = obj.Pkg().Path()
				} else {
					// Universe scope: builtin functions (len, append, make,
					// new, cap, copy, delete, close, panic, recover, …),
					// builtin types (int, string, error, …) and predeclared
					// identifiers (nil, true, false, iota). These belong to
					// no package, so they must not inherit the current
					// file's package name.
					pkg = ""
				}
				// When the variable's type is an inline anonymous struct
				// (*types.Struct as opposed to a *types.Named), reuse the
				// synthetic key registered for it by
				// processLocalAnonymousStructs. Without this, the type
				// would render as its full "struct{...}" Go-syntax string
				// downstream — un-resolvable through normal name lookup
				// and not always reparseable (module names with dashes).
				if obj.Type() != nil {
					if _, isStruct := obj.Type().(*types.Struct); isStruct {
						typeStr = AnonStructKey(obj.Pos(), fset, pkg)
					}
				}
				// Rendered once for both uses below: this is the hot identifier
				// path, and even a cache hit costs an RLock plus a map lookup.
				rendered := typeStringOf(meta, obj.Type())
				if typeStr == "" {
					typeStr = strings.TrimPrefix(rendered, pkg+defaultSep)
				}

				if rendered == "untyped nil" {
					typeStr = "nil"
					pkg = ""
				}
			}
		}
	}

	arg := NewCallArgument(meta)
	arg.SetKind(KindIdent)
	arg.SetName(name)
	arg.SetPkg(pkg)
	arg.SetType(typeStr)
	arg.SetPosition(meta.positionString(e.Pos(), fset))
	setConstStringValue(arg, e, info, meta)
	arg.Local, arg.Param = local, param
	return arg
}

// isLocalVar reports whether obj is a variable a function body or a named
// result declares (CallArgument.Local). A parameter, a receiver, a package
// variable and anything that is not a variable answer false.
func isLocalVar(obj types.Object) bool {
	v, ok := obj.(*types.Var)
	return ok && (v.Kind() == types.LocalVar || v.Kind() == types.ResultVar)
}

// isParamVar reports whether obj is a parameter or a receiver, of a declared
// function or of a literal (CallArgument.Param).
func isParamVar(obj types.Object) bool {
	v, ok := obj.(*types.Var)
	return ok && (v.Kind() == types.ParamVar || v.Kind() == types.RecvVar)
}

// setConstStringValue records a constant expression's evaluated value — a
// fact go/types already proved — so consumers see the same value a string
// literal would carry (e.g. verb-from-argument route patterns reading
// http.MethodGet, or const path strings). Besides strings, only ASCII byte
// constants are recorded, spelled as a byte literal (`'\n'`), so that
// `append(b, newline)` reads like the literal; other numeric idents
// (http.StatusOK everywhere) keep their existing shape. A variable has no
// constant value, so it is never recorded.
func setConstStringValue(arg *CallArgument, e ast.Expr, info *types.Info, meta *Metadata) {
	if info == nil {
		return
	}
	tv, ok := info.Types[e]
	if !ok || tv.Value == nil {
		return
	}
	if tv.Value.Kind() == constant.String {
		arg.SetValue(tv.Value.ExactString())
		return
	}
	if tv.Value.Kind() == constant.Int {
		if n, exact := constant.Int64Val(tv.Value); exact && n >= 100 && n <= 599 && meta != nil {
			if meta.constStatuses == nil {
				meta.constStatuses = make(map[int]constStatus)
			}
			meta.constStatuses[arg.Position] = constStatus{value: uint16(n), kind: arg.GetKind()}
		}
	}
	if basic, ok := types.Unalias(tv.Type).(*types.Basic); ok && basic.Kind() == types.Uint8 {
		if n, exact := constant.Int64Val(constant.ToInt(tv.Value)); exact && n >= 0 && n < utf8.RuneSelf {
			arg.SetValue(strconv.QuoteRune(rune(n)))
		}
	}
}

// handleSelector processes selector expressions with StringPool integration
func handleSelector(e *ast.SelectorExpr, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	var receiverArg *CallArgument

	x := ExprToCallArgument(e.X, info, pkgName, fset, meta)
	sel := ExprToCallArgument(e.Sel, info, pkgName, fset, meta)
	pkg := pkgName
	typeStr := ""

	if info != nil {
		if obj := info.ObjectOf(e.Sel); obj != nil {
			if typePkgName, ok := obj.(*types.PkgName); ok {
				// This is an imported package identifier
				// Use the real import path and the real package name
				pkg = typePkgName.Imported().Path() // The real import path
				// Do NOT trim the package name from the import path
			} else {
				if obj.Pkg() != nil {
					pkg = obj.Pkg().Path()

					// For method calls, get the receiver type from the method signature
					if method, ok := obj.(*types.Func); ok && method.Type() != nil {
						if sig, ok := method.Type().(*types.Signature); ok && sig.Recv() != nil {
							recv := sig.Recv()
							receiverType := typeStringOf(meta, recv.Type())
							// Remove pointer prefix if present
							receiverType = strings.TrimPrefix(receiverType, "*")
							// Remove package prefix to get just the type name
							receiverType = strings.TrimPrefix(receiverType, obj.Pkg().Path()+".")

							// Create a CallArgument for the receiver type
							receiverArg = NewCallArgument(meta)
							receiverArg.SetKind(KindIdent)
							receiverArg.SetName(receiverType)
							receiverArg.SetPkg(obj.Pkg().Path())
							receiverArg.SetType(receiverType)
						}
					}

				}
				typeStr = selectorTypeString(e, obj, info, pkg, meta)
			}
		}
	}

	arg := NewCallArgument(meta)
	arg.SetKind(KindSelector)
	arg.X = x
	arg.Sel = sel
	arg.SetPkg(pkg)
	arg.SetType(typeStr)
	arg.SetPosition(meta.positionString(e.Pos(), fset))
	arg.ReceiverType = receiverArg
	if typeArgs := methodValueTypeArgs(e, info); typeArgs != nil {
		arg.ReceiverGeneric = &ReceiverGeneric{TypeArgs: typeArgs}
	}
	setConstStringValue(arg, e, info, meta)

	return arg
}

// selectorTypeString is the type recorded for a selector expression.
//
// A struct field or a package-level variable takes go/types' type of the
// whole selector expression: it is package-qualified and, on an instantiated
// generic, carries the type argument rather than the parameter. The object
// type with its own package trimmed named `res.Body` bare `Article` while a
// composite literal of the same type is `pkg.Article`, so the mapper keyed a
// second component on the bare name — and another package's `Article` read
// through its own struct landed on that same bare key (issue #906). A body
// read through a package-level variable had the same defect (issue #935).
// Other selectors (methods and constants) keep the trimmed object type: for a
// method the trim is a no-op, and a constant resolves by its value.
func selectorTypeString(e *ast.SelectorExpr, obj types.Object, info *types.Info, pkg string, meta *Metadata) string {
	if _, ok := obj.(*types.Var); ok {
		if tv, ok := info.Types[e]; ok && tv.Type != nil {
			return typeStringOf(meta, tv.Type)
		}
		return typeStringOf(meta, obj.Type())
	}
	return strings.TrimPrefix(typeStringOf(meta, obj.Type()), pkg+defaultSep)
}

// handleCallExpr processes function call expressions with StringPool integration
func handleCallExpr(e *ast.CallExpr, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	args := make([]*CallArgument, len(e.Args))
	for i, a := range e.Args {
		arg := ExprToCallArgument(a, info, pkgName, fset, meta)
		args[i] = arg
	}
	fun := ExprToCallArgument(calledFuncExpr(e.Fun, info), info, pkgName, fset, meta)

	arg := NewCallArgument(meta)
	arg.Fun = fun
	arg.Args = args
	arg.SetPosition(meta.positionString(e.Pos(), fset))
	// factory()(7): the outer invocation is keyed by its Lparen (callPosition).
	if _, ok := ast.Unparen(e.Fun).(*ast.CallExpr); ok && meta != nil {
		if meta.directInvocPos == nil {
			meta.directInvocPos = map[*CallArgument]string{}
		}
		meta.directInvocPos[fun] = meta.positionString(e.Lparen, fset)
	}

	// Check if this is a type conversion rather than a function call
	if isTypeConversion(e, info) {
		arg.SetKind(KindTypeConversion)
		arg.CodePoint = isCodePointConversion(e, info)
		// For type conversions, we don't need parameter mapping
		return arg
	}

	// Build parameter-to-argument mapping for actual function calls
	paramArgMap := make(map[string]CallArgument)
	typeParamMap := make(map[string]string)

	// Get the *types.Object for the function being called
	// This is crucial for getting the *declared* generic type parameters
	extractParamsAndTypeParams(e, info, args, paramArgMap, typeParamMap)

	arg.SetKind(KindCall)
	arg.Spread = e.Ellipsis.IsValid()
	arg.HandlerParam = handlerParamOf(e, info)
	arg.ParamArgMap = paramArgMap
	arg.TypeParamMap = typeParamMap

	// Capture the call's *return* type so body-type derivation can use
	// the actual returned type (e.g. err.Error() -> string) instead of
	// stringifying the call (which produces things like "error.Error").
	// Tuple returns are intentionally skipped — body args are
	// single-valued in practice, and using just the first element of a
	// tuple would silently drop information.
	if info != nil {
		if rt := info.TypeOf(e); rt != nil {
			if _, isTuple := rt.(*types.Tuple); !isTuple {
				arg.SetType(typeStringOf(meta, rt))
			}
		}
	}
	return arg
}

// calledFuncExpr drops the written type arguments of a generic function call, so
// `handle[Item](fn)` records the same callee as `handle(fn)`. The type arguments
// are kept in the call's TypeParamMap. An index that is not an instantiation,
// such as `handlers[i](fn)`, is returned as it is.
func calledFuncExpr(fun ast.Expr, info *types.Info) ast.Expr {
	var x ast.Expr
	switch e := fun.(type) {
	case *ast.IndexExpr:
		x = e.X
	case *ast.IndexListExpr:
		x = e.X
	default:
		return fun
	}
	if ident := calleeIdent(x); ident != nil && info != nil {
		if _, isFunc := info.Uses[ident].(*types.Func); isFunc {
			return x
		}
	}
	return fun
}

// calleeIdent returns the identifier that names a called function, with or
// without a package qualifier, or nil when the expression is neither.
func calleeIdent(expr ast.Expr) *ast.Ident {
	switch e := expr.(type) {
	case *ast.Ident:
		return e
	case *ast.SelectorExpr:
		return e.Sel
	}
	return nil
}

// handlerParamOf reads, from the type checker, whether the function a call
// invokes has a handler parameter. It is a fact about the signature, so a
// variable holding the function reads the same as the function itself.
func handlerParamOf(call *ast.CallExpr, info *types.Info) HandlerParamKind {
	if info == nil {
		return HandlerParamUnknown
	}
	t := info.TypeOf(call.Fun)
	if t == nil {
		return HandlerParamUnknown
	}
	sig, ok := t.Underlying().(*types.Signature)
	if !ok {
		return HandlerParamUnknown
	}
	params := sig.Params()
	for i := range params.Len() {
		if isHandlerType(params.At(i).Type()) {
			return HandlerParamTaken
		}
	}
	return HandlerParamNone
}

// isHandlerType reports whether t is a handler, or a list of them
// (`...http.Handler`, `[]http.Handler`): net/http's HandlerFunc, a function
// taking (http.ResponseWriter, *http.Request, ...) first, or an interface that
// asks for ServeHTTP alone, which http.Handler is and a project's own
// `type H http.Handler` too. An interface that asks for more (a router) is not
// taken for one: a function that is handed a router builds from it.
func isHandlerType(t types.Type) bool {
	if list, ok := t.Underlying().(*types.Slice); ok {
		t = list.Elem()
	}
	switch u := t.Underlying().(type) {
	case *types.Signature:
		return takesRequest(u)
	case *types.Interface:
		if u.NumMethods() != 1 || u.Method(0).Name() != "ServeHTTP" {
			return false
		}
		sig, ok := u.Method(0).Type().(*types.Signature)
		return ok && takesRequest(sig)
	}
	return false
}

// takesRequest reports whether a function's first parameters are net/http's
// ResponseWriter and Request.
func takesRequest(sig *types.Signature) bool {
	return sig.Params().Len() >= 2 && isNetHTTPNamed(sig.Params().At(0).Type(), "ResponseWriter") && isNetHTTPNamed(sig.Params().At(1).Type(), "Request")
}

// isNetHTTPNamed reports whether t is net/http's type of that name, or a
// pointer to it.
func isNetHTTPNamed(t types.Type, name string) bool {
	if ptr, ok := types.Unalias(t).(*types.Pointer); ok {
		t = ptr.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Pkg() != nil && obj.Pkg().Path() == "net/http" && obj.Name() == name
}

// handleUnaryExprWithMetadata processes unary expressions with StringPool integration
func handleUnaryExpr(e *ast.UnaryExpr, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	x := ExprToCallArgument(e.X, info, pkgName, fset, meta)
	op := e.Op.String()

	arg := NewCallArgument(meta)
	arg.SetKind(KindUnary)
	arg.X = x
	arg.SetValue(op)
	arg.SetPosition(meta.positionString(e.Pos(), fset))
	return arg
}

// handleBinaryExpr processes binary expressions with StringPool integration
func handleBinaryExpr(e *ast.BinaryExpr, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	x := ExprToCallArgument(e.X, info, pkgName, fset, meta)
	y := ExprToCallArgument(e.Y, info, pkgName, fset, meta)
	op := e.Op.String()

	arg := NewCallArgument(meta)
	arg.SetKind(KindBinary)
	arg.X = x
	arg.Fun = y
	arg.SetValue(op)
	arg.SetPosition(meta.positionString(e.Pos(), fset))

	// The result's type is a go/types fact like a call's return type, and body
	// derivation needs it the same way: `"bad path "+r.URL.Path` is a string,
	// `a == b` a bool, `n*2` an int (issue #661). A constant operand converted
	// by its use carries the converted type; one left untyped renders as
	// "untyped string" etc., which the spec layer already defaults.
	if info != nil {
		if rt := info.TypeOf(e); rt != nil {
			arg.SetType(typeStringOf(meta, rt))
		}
	}
	return arg
}

// handleIndexExpr processes index expressions with StringPool integration
func handleIndexExpr(e *ast.IndexExpr, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	x := ExprToCallArgument(e.X, info, pkgName, fset, meta)
	index := ExprToCallArgument(e.Index, info, pkgName, fset, meta)

	arg := NewCallArgument(meta)
	arg.SetKind(KindIndex)
	arg.X = x
	arg.Fun = index
	arg.SetPosition(meta.positionString(e.Pos(), fset))
	return arg
}

// handleIndexListExp processes index list expressions with StringPool integration
func handleIndexListExpr(e *ast.IndexListExpr, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	x := ExprToCallArgument(e.X, info, pkgName, fset, meta)
	indices := make([]*CallArgument, len(e.Indices))
	for i, idx := range e.Indices {
		index := ExprToCallArgument(idx, info, pkgName, fset, meta)
		indices[i] = index
	}

	arg := NewCallArgument(meta)
	arg.SetKind(KindIndexList)
	arg.X = x
	arg.Args = indices
	arg.SetPosition(meta.positionString(e.Pos(), fset))
	return arg
}

// handleStarExpr processes star expressions with StringPool integration
func handleStarExpr(e *ast.StarExpr, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	x := ExprToCallArgument(e.X, info, pkgName, fset, meta)

	arg := NewCallArgument(meta)
	arg.SetKind(KindStar)
	arg.X = x
	arg.SetPosition(meta.positionString(e.Pos(), fset))
	return arg
}

// handleArrayType processes array type expressions with StringPool integration
func handleArrayType(e *ast.ArrayType, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	elt := ExprToCallArgument(e.Elt, info, pkgName, fset, meta)

	var lenArg *CallArgument
	if e.Len != nil {
		lenArg = ExprToCallArgument(e.Len, info, pkgName, fset, meta)
	}

	arg := NewCallArgument(meta)
	arg.SetKind(KindArrayType)
	arg.X = elt
	if lenArg != nil {
		arg.SetValue(lenArg.GetValue())
	}
	arg.SetPosition(meta.positionString(e.Pos(), fset))
	return arg
}

// handleSliceExpr processes slice expressions with StringPool integration
func handleSliceExpr(e *ast.SliceExpr, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	x := ExprToCallArgument(e.X, info, pkgName, fset, meta)
	args := []*CallArgument{}
	if e.Low != nil {
		l := ExprToCallArgument(e.Low, info, pkgName, fset, meta)
		args = append(args, l)
	}
	if e.High != nil {
		h := ExprToCallArgument(e.High, info, pkgName, fset, meta)
		args = append(args, h)
	}
	if e.Max != nil {
		m := ExprToCallArgument(e.Max, info, pkgName, fset, meta)
		args = append(args, m)
	}

	arg := NewCallArgument(meta)
	arg.SetKind(KindSlice)
	arg.X = x
	arg.Capped = e.High != nil
	arg.OfArray = info != nil && isArray(info.TypeOf(e.X))
	arg.Args = args
	arg.SetPosition(meta.positionString(e.Pos(), fset))
	return arg
}

// handleCompositeLit processes composite literal expressions
func handleCompositeLit(e *ast.CompositeLit, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	typeExpr := ExprToCallArgument(e.Type, info, pkgName, fset, meta)
	elts := make([]*CallArgument, len(e.Elts))
	for i, elt := range e.Elts {
		elts[i] = ExprToCallArgument(elt, info, pkgName, fset, meta)
	}

	arg := NewCallArgument(meta)
	arg.SetKind(KindCompositeLit)
	arg.X = typeExpr
	arg.Args = elts
	arg.SetPosition(meta.positionString(e.Pos(), fset))
	// An INLINE anonymous struct carries the synthetic key its registration
	// used, exactly as handleIdent does for a variable of one. Without it the
	// literal reached the mapper as a bare composite with no type: its fields
	// live on the `struct_type` type expression, which nothing resolves, so the
	// response documented a status with no content (issue #515).
	//
	// Only an anonymous struct. A named type is found by its own name, and a
	// map or slice literal IS described by its type expression — which is why
	// `map[string]any{…}` resolved through the same helper all along and this
	// shape did not.
	if st, ok := e.Type.(*ast.StructType); ok && st != nil && info != nil {
		if _, isStruct := info.TypeOf(e).(*types.Struct); isStruct {
			arg.SetType(AnonStructKey(e.Pos(), fset, pkgName))
		}
		return arg
	}
	// A NAMED literal records the type go/types proved for it, fully
	// qualified like a call's return type. Its type expression only spells the
	// name as written (`health`, `handlers.Ping`), so without this the value
	// itself carried no type — and a handler registered as a literal
	// (`mux.Handle("/x", health{})`) had nothing to resolve its ServeHTTP
	// from (issue #783). Unnamed map/slice literals keep being described by
	// their type expression.
	//
	// An alias (`type Alias = health`) is recorded as its target: it is the
	// same type, and its own Type record carries none of the target's methods,
	// so `Alias{}` would otherwise resolve no ServeHTTP. Only the literal is
	// unaliased here: a variable's type is rendered as written by handleIdent,
	// and the schema side reads that alias name.
	if info != nil {
		if t := info.TypeOf(e); t != nil {
			if named, isNamed := types.Unalias(t).(*types.Named); isNamed {
				arg.SetType(typeStringOf(meta, named))
			}
		}
	}
	return arg
}

// handleKeyValueExpr processes key-value expressions
func handleKeyValueExpr(e *ast.KeyValueExpr, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	key := ExprToCallArgument(e.Key, info, pkgName, fset, meta)
	value := ExprToCallArgument(e.Value, info, pkgName, fset, meta)

	arg := NewCallArgument(meta)
	arg.SetKind(KindKeyValue)
	arg.X = key
	arg.Fun = value
	arg.SetPosition(meta.positionString(e.Pos(), fset))
	return arg
}

// handleTypeAssertExprWithMetadata processes type assertion expressions with StringPool integration
func handleTypeAssertExpr(e *ast.TypeAssertExpr, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	x := ExprToCallArgument(e.X, info, pkgName, fset, meta)
	typeExpr := ExprToCallArgument(e.Type, info, pkgName, fset, meta)

	arg := NewCallArgument(meta)
	arg.SetKind(KindTypeAssert)
	arg.X = x
	arg.Fun = typeExpr
	arg.SetPosition(meta.positionString(e.Pos(), fset))
	return arg
}

// handleChanType processes channel type expressions
func handleChanType(e *ast.ChanType, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	elt := ExprToCallArgument(e.Value, info, pkgName, fset, meta)

	var dir string
	switch e.Dir {
	case ast.SEND:
		dir = "send"
	case ast.RECV:
		dir = "recv"
	case ast.SEND | ast.RECV:
		dir = "bidir"
	}

	arg := NewCallArgument(meta)
	arg.SetKind(KindChanType)
	arg.X = elt
	arg.SetValue(dir)
	arg.SetPosition(meta.positionString(e.Pos(), fset))
	return arg
}

// handleMapType processes map type expressions
func handleMapType(e *ast.MapType, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	key := ExprToCallArgument(e.Key, info, pkgName, fset, meta)
	value := ExprToCallArgument(e.Value, info, pkgName, fset, meta)

	arg := NewCallArgument(meta)
	arg.SetKind(KindMapType)
	arg.X = key
	arg.Fun = value
	arg.SetPosition(meta.positionString(e.Pos(), fset))
	return arg
}

// handleStructType processes struct types with StringPool integration
func handleStructType(e *ast.StructType, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	fields := make([]*CallArgument, 0, len(e.Fields.List))

	for _, field := range e.Fields.List {
		fieldType := ExprToCallArgument(field.Type, info, pkgName, fset, meta)

		if len(field.Names) == 0 {
			// Embedded field
			arg := NewCallArgument(meta)
			arg.SetKind(KindEmbed)
			arg.X = fieldType
			fields = append(fields, arg)
		} else {
			// Named fields
			for _, name := range field.Names {
				arg := NewCallArgument(meta)
				arg.SetKind(KindField)
				arg.SetName(name.Name)
				arg.Type = fieldType.Type
				fields = append(fields, arg)
			}
		}
	}

	arg := NewCallArgument(meta)
	arg.SetKind(KindStructType)
	arg.Args = fields
	arg.SetPosition(meta.positionString(e.Pos(), fset))
	return arg
}

// handleInterfaceType processes interface type expressions
func handleInterfaceType(e *ast.InterfaceType, meta *Metadata) *CallArgument {
	methods := make([]*CallArgument, len(e.Methods.List))
	for i, method := range e.Methods.List {
		if len(method.Names) > 0 {
			arg := NewCallArgument(meta)
			arg.SetKind(KindInterfaceMethod)
			arg.SetName(method.Names[0].Name)
			methods[i] = arg
		}
	}

	arg := NewCallArgument(meta)
	arg.SetKind(KindInterfaceType)
	arg.Args = methods
	return arg
}

// handleEllipsis processes ellipsis expressions
func handleEllipsis(e *ast.Ellipsis, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	elt := ExprToCallArgument(e.Elt, info, pkgName, fset, meta)

	arg := NewCallArgument(meta)
	arg.SetKind(KindEllipsis)
	arg.X = elt
	arg.SetPosition(meta.positionString(e.Pos(), fset))
	return arg
}

// handleFuncType processes function type expressions
func handleFuncType(e *ast.FuncType, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) *CallArgument {
	var params []*CallArgument
	if e.Params != nil {
		params = make([]*CallArgument, 0, len(e.Params.List))
		for _, field := range e.Params.List {
			// Attach the declared parameter name to the type
			// CallArgument so downstream consumers can identify
			// positional parameters by name (e.g. wrapper-response
			// specialisation). A field can declare multiple names
			// (`a, b int`), so each name yields its own positional
			// arg.
			if len(field.Names) == 0 {
				params = append(params, ExprToCallArgument(field.Type, info, pkgName, fset, meta))
				continue
			}
			for _, name := range field.Names {
				paramArg := ExprToCallArgument(field.Type, info, pkgName, fset, meta)
				paramArg.SetName(name.Name)
				params = append(params, paramArg)
			}
		}
	}

	var typeParams []CallArgument
	if e.TypeParams != nil {
		typeParams = make([]CallArgument, len(e.TypeParams.List))
		for i, field := range e.TypeParams.List {
			fieldType := ExprToCallArgument(field.Type, info, pkgName, fset, meta)
			fieldType.SetName(field.Names[0].Name)
			typeParams[i] = *fieldType
		}
	}

	var results []*CallArgument
	if e.Results != nil {
		results = make([]*CallArgument, len(e.Results.List))
		for i, field := range e.Results.List {
			fieldType := ExprToCallArgument(field.Type, info, pkgName, fset, meta)
			results[i] = fieldType
		}
	}

	funcType := NewCallArgument(meta)
	funcType.SetKind(KindFuncType)
	funcType.Args = params
	funcType.TParams = typeParams

	resultsArg := NewCallArgument(meta)
	resultsArg.SetKind(KindFuncResults)
	resultsArg.Args = results
	funcType.Fun = resultsArg

	return funcType
}

// ExprToString returns a string representation of an expression.
func ExprToString(expr ast.Expr) string {
	if expr == nil {
		return ""
	}
	return fmt.Sprintf("%#v", expr)
}

// CallArgToString converts a CallArgument to its string representation
func CallArgToString(arg *CallArgument) string {
	if arg == nil {
		return ""
	}
	return callArgToString(arg, nil)
}

// callArgToString converts a CallArgument to its string representation
func callArgToString(arg *CallArgument, parent *CallArgument) string {
	switch arg.GetKind() {
	case KindIdent:
		if arg.Type != -1 && parent != nil {
			return arg.GetType()
		}
		return arg.GetName()
	case KindLiteral:
		return strings.Trim(arg.GetValue(), "\"")
	case KindSelector:
		if arg.X != nil {
			argX := callArgToString(arg.X, arg)
			argX = strings.TrimPrefix(argX, "*")

			return fmt.Sprintf("%s.%s", argX, arg.Sel.GetName())
		}
		return arg.Sel.GetName()
	case KindCall:
		if arg.Fun != nil {
			return fmt.Sprintf("%s(%s)", wrapPostfixBase(arg.Fun, arg), strings.Join(callArgToStringArgs(arg.Args, arg), ", "))
		}
		return "call()"
	case KindUnary:
		if arg.X != nil {
			op := arg.GetValue()
			inner := callArgToString(arg.X, arg)
			if unaryOperandNeedsParens(op, arg.X) {
				inner = "(" + inner + ")"
			}
			return fmt.Sprintf("%s%s", op, inner)
		}
		return arg.GetValue()
	case KindBinary:
		if arg.X != nil && arg.Fun != nil {
			op := arg.GetValue()
			left := callArgToString(arg.X, arg)
			right := callArgToString(arg.Fun, arg)
			if binaryOperandNeedsParens(op, arg.X, false) {
				left = "(" + left + ")"
			}
			if binaryOperandNeedsParens(op, arg.Fun, true) {
				right = "(" + right + ")"
			}
			return fmt.Sprintf("%s %s %s", left, op, right)
		}
		return arg.GetValue()
	case KindIndex:
		if arg.X != nil && arg.Fun != nil {
			return fmt.Sprintf("%s[%s]", wrapPostfixBase(arg.X, arg), callArgToString(arg.Fun, arg))
		}
		return "index"
	case KindIndexList:
		if arg.X != nil {
			return fmt.Sprintf("%s[%s]", wrapPostfixBase(arg.X, arg), strings.Join(callArgToStringArgs(arg.Args, arg), ", "))
		}
		return "index_list"
	case KindParen:
		if arg.X != nil {
			return fmt.Sprintf("(%s)", callArgToString(arg.X, arg))
		}
		return "()"
	case KindStar:
		if arg.X != nil {
			return fmt.Sprintf("*%s", callArgToString(arg.X, arg))
		}
		return "*"
	case KindArrayType:
		if arg.X != nil {
			return fmt.Sprintf("[%s]%s", arg.GetValue(), callArgToString(arg.X, arg))
		}
		return fmt.Sprintf("[%s]", arg.GetValue())
	case KindSlice:
		if arg.X != nil && len(arg.Args) >= 2 {
			return fmt.Sprintf("%s[%s:%s]", wrapPostfixBase(arg.X, arg), callArgToString(arg.Args[0], arg), callArgToString(arg.Args[1], arg))
		}
		return "slice"
	case KindCompositeLit:
		if arg.X != nil {
			return fmt.Sprintf("%s{%s}", callArgToString(arg.X, arg), strings.Join(callArgToStringArgs(arg.Args, arg), ", "))
		}
		return "{}"
	case KindKeyValue:
		if arg.X != nil && arg.Fun != nil {
			return fmt.Sprintf("%s: %s", callArgToString(arg.X, arg), callArgToString(arg.Fun, arg))
		}
		return "key: value"
	case KindTypeAssert:
		if arg.X != nil && arg.Fun != nil {
			return fmt.Sprintf("%s.(%s)", wrapPostfixBase(arg.X, arg), callArgToString(arg.Fun, arg))
		}
		return "type_assert"
	case KindFuncLit:
		return arg.GetName()
	case KindChanType:
		if arg.X != nil {
			return fmt.Sprintf("chan %s", callArgToString(arg.X, arg))
		}
		return "chan"
	case KindMapType:
		if arg.X != nil && arg.Fun != nil {
			return fmt.Sprintf("map[%s]%s", callArgToString(arg.X, arg), callArgToString(arg.Fun, arg))
		}
		return "map"
	case KindStructType:
		return fmt.Sprintf("struct{%s}", strings.Join(callArgToStringArgs(arg.Args, arg), ", "))
	case KindInterfaceType:
		return fmt.Sprintf("interface{%s}", strings.Join(callArgToStringArgs(arg.Args, arg), ", "))
	case KindEllipsis:
		if arg.X != nil {
			return fmt.Sprintf("...%s", callArgToString(arg.X, arg))
		}
		return "..."
	case KindFuncType:
		if arg.Fun != nil {
			typeParams := ""
			if len(arg.TParams) > 0 {
				typeParams = fmt.Sprintf("[%s]", strings.Join(tparamCallArgToStringArgs(arg.TParams), ", "))
			}

			return fmt.Sprintf("func%s(%s) %s", typeParams, strings.Join(callArgToStringArgs(arg.Args, arg), ", "), callArgToString(arg.Fun, arg))
		}
		return "func()"
	case KindFuncResults:
		return strings.Join(callArgToStringArgs(arg.Args, arg), ", ")
	default:
		return arg.GetRaw()
	}
}

// callArgToStringArgs converts a slice of CallArguments to string representations
func tparamCallArgToStringArgs(args []CallArgument) []string {
	result := make([]string, len(args))
	for i := range args {
		result[i] = args[i].GetName() + " " + args[i].GetType()
	}
	return result
}

// callArgToStringArgs converts a slice of CallArguments to string representations
func callArgToStringArgs(args []*CallArgument, parent *CallArgument) []string {
	result := make([]string, len(args))
	for i := range args {
		result[i] = callArgToString(args[i], parent)
	}
	return result
}

// binaryOpPrecedence returns Go's binary operator precedence (1..5), or 0 for
// unknown operators. Used when rendering normalized expressions so dropping
// *ast.ParenExpr in ExprToCallArgument preserves grouping in CallArgToString.
func binaryOpPrecedence(op string) int {
	switch op {
	case "||":
		return 1
	case "&&":
		return 2
	case "==", "!=", "<", "<=", ">", ">=":
		return 3
	case "+", "-", "|", "^":
		return 4
	case "*", "/", "%", "<<", ">>", "&", "&^":
		return 5
	default:
		return 0
	}
}

// binaryOperandNeedsParens reports whether a binary child needs parentheses to
// preserve precedence and Go's left-associativity when rendered inside parentOp.
func binaryOperandNeedsParens(parentOp string, child *CallArgument, isRight bool) bool {
	if child == nil || child.GetKind() != KindBinary {
		return false
	}
	pp := binaryOpPrecedence(parentOp)
	cp := binaryOpPrecedence(child.GetValue())
	if pp == 0 || cp == 0 {
		return false
	}
	if isRight {
		return cp <= pp
	}
	return cp < pp
}

// unaryOperandNeedsParens reports whether a unary child needs parentheses when
// rendered under op (a binary sub-expression, or a repeated +/- that would fuse
// into ++/--).
func unaryOperandNeedsParens(op string, child *CallArgument) bool {
	if child == nil {
		return false
	}
	if child.GetKind() == KindBinary {
		return true
	}
	return child.GetKind() == KindUnary && (op == "+" || op == "-") && child.GetValue() == op
}

// postfixOperandNeedsParens reports whether a postfix base (index, slice, call,
// or type assertion) needs parentheses when rendered after dropping *ast.ParenExpr.
func postfixOperandNeedsParens(child *CallArgument) bool {
	if child == nil {
		return false
	}
	switch child.GetKind() {
	case KindBinary, KindUnary, KindStar:
		return true
	default:
		return false
	}
}

func wrapPostfixBase(child, parent *CallArgument) string {
	s := callArgToString(child, parent)
	if postfixOperandNeedsParens(child) {
		return "(" + s + ")"
	}
	return s
}

// ConstStatusOf returns the value of an argument that go/types proved to be an
// integer constant between 100 and 599 (an HTTP status): written as a number
// is a literal, whose text the reader already has, so this answers for the
// named forms only.
func (m *Metadata) ConstStatusOf(arg *CallArgument) (int, bool) {
	if m == nil || arg == nil {
		return 0, false
	}
	v, ok := m.constStatuses[arg.Position]
	// Only the argument that IS the constant: an outer expression starting at
	// the same position has another kind, and its own value or none.
	if !ok || v.kind != arg.GetKind() {
		return 0, false
	}
	return int(v.value), true
}
