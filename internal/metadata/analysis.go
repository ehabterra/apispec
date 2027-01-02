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
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"strings"
)

// pkgQualifierRe matches a leading "pkg." qualifier on a type name. Stripping
// it lets the same type compare equal whether written in-package (Order) or
// cross-package (usecase.Order) — see normalizeSignature.
var pkgQualifierRe = regexp.MustCompile(`[\p{L}_][\p{L}\p{N}_]*\.`)

// normalizeSignature removes package qualifiers from a signature string so a
// method declared in package P (where a same-package type T is written "T")
// compares equal to an interface declared in package Q (where the same type is
// written "P.T"). Without this, structurally-identical methods fail to match
// purely because of where the interface happens to be declared — which is why
// dependency-injected interfaces (e.g. a handler's narrow UseCase interface)
// were never recorded as implemented.
func normalizeSignature(sig string) string {
	return pkgQualifierRe.ReplaceAllString(sig, "")
}

// implementsInterface checks if a struct implements an interface. Signatures
// are compared with package qualifiers normalized (see normalizeSignature), so
// in-package vs cross-package spelling of the same type doesn't defeat the
// match. memo caches normalized signatures by string-pool index.
func implementsInterface(structMethods map[int]int, ifaceType *Type, pool *StringPool, memo map[int]string) bool {
	if len(ifaceType.Methods) == 0 {
		return false // an empty interface is "implemented" by everything — useless for resolution
	}
	norm := func(idx int) string {
		if v, ok := memo[idx]; ok {
			return v
		}
		v := normalizeSignature(pool.GetString(idx))
		memo[idx] = v
		return v
	}
	for _, ifaceMethod := range ifaceType.Methods {
		structSig, exists := structMethods[ifaceMethod.Name]
		if !exists {
			return false
		}
		if norm(structSig) != norm(ifaceMethod.SignatureStr) {
			return false
		}
	}
	return true
}

// getEnclosingFunctionName finds the function that contains a given position
// It can return either a declared function (*ast.FuncDecl) or a function literal (*ast.FuncLit)
func getEnclosingFunctionName(file *ast.File, pos token.Pos, info *types.Info, fset *token.FileSet, meta *Metadata) (string, string, string) {
	// First, check for function literals (they can be nested inside declared functions)
	funcLit := findEnclosingFunctionLiteral(file, pos)
	if funcLit != nil {
		// Return the function literal identifier (e.g., "FuncLitmain.go:42:15")
		position := meta.stablePosition(funcLit.Pos(), fset)
		var signatureStr string
		if fnType := info.TypeOf(funcLit.Type); fnType != nil {
			signatureStr = typeStringOf(meta, fnType)
		}
		return funcLitName(position), "", signatureStr
	}

	// Fallback to declared functions
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if fn.Pos() <= pos && pos <= fn.End() {
			var parts []string

			// Check if this is a method (has a receiver)
			if fn.Recv != nil && len(fn.Recv.List) > 0 {
				recv := fn.Recv.List[0]
				recvType := getTypeName(recv.Type, info)
				parts = append(parts, recvType)
			}

			var signatureStr string
			signature := ExprToCallArgument(fn.Type, info, "", fset, meta)
			signatureStr = CallArgToString(signature)

			return meta.declName(fn), strings.Join(parts, "."), signatureStr
		}
	}
	return "", "", ""
}

// findEnclosingFunctionLiteral returns the innermost function literal
// containing pos, or nil when pos is not inside one.
//
// The walk prunes: a child's range nests inside its parent's, so a subtree
// whose range excludes pos cannot contain it anywhere below either. Descending
// regardless visited every node of the file for every call expression, which
// is O(calls x file size) and measured at 13% of a full run on this repo
// (issue #225). Pruned, each query walks one root-to-leaf path.
//
// Nodes with invalid positions are descended into rather than pruned — their
// range says nothing about their children — which keeps the result identical
// to the exhaustive walk.
func findEnclosingFunctionLiteral(file *ast.File, pos token.Pos) *ast.FuncLit {
	var found *ast.FuncLit

	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			return true
		}

		if n.Pos()+1 > pos || pos > n.End()-1 {
			// Outside this node. Prune only when the range is trustworthy.
			return !n.Pos().IsValid() || !n.End().IsValid()
		}

		if funcLit, ok := n.(*ast.FuncLit); ok {
			// Pre-order, so ancestors arrive outermost first and the last
			// literal recorded is the innermost.
			found = funcLit
		}

		return true
	})

	return found
}

// findParentFunction finds the parent function that contains a function literal
func findParentFunction(file *ast.File, pos token.Pos, info *types.Info, fset *token.FileSet, meta *Metadata) (string, string, string) {
	// Find the function literal first
	funcLit := findEnclosingFunctionLiteral(file, pos)
	if funcLit == nil {
		return "", "", ""
	}

	// Now find the function that contains this function literal
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		// Check if this function contains the function literal
		if fn.Pos() <= funcLit.Pos() && funcLit.End() <= fn.End() {
			var parts []string

			// Check if this is a method (has a receiver)
			if fn.Recv != nil && len(fn.Recv.List) > 0 {
				recv := fn.Recv.List[0]
				recvType := getTypeName(recv.Type, info)
				parts = append(parts, recvType)
			}

			var signatureStr string
			signature := ExprToCallArgument(fn.Type, info, "", fset, meta)
			if signature != nil {
				signatureStr = CallArgToString(signature)
			}

			return meta.declName(fn), strings.Join(parts, "."), signatureStr
		}
	}
	return "", "", ""
}

// isTypeConversion checks if a CallExpr represents a type conversion rather than a function call
func isTypeConversion(call *ast.CallExpr, info *types.Info) bool {
	if info == nil {
		return false
	}

	// Check if the function part is a type rather than a function
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		// Check if this identifier refers to a type
		if obj := info.ObjectOf(fun); obj != nil {
			_, isTypeName := obj.(*types.TypeName)
			return isTypeName
		}
	case *ast.SelectorExpr:
		// Check if this selector refers to a type (e.g., pkg.TypeName)
		if obj := info.ObjectOf(fun.Sel); obj != nil {
			_, isTypeName := obj.(*types.TypeName)
			return isTypeName
		}
	case *ast.ArrayType, *ast.SliceExpr, *ast.MapType, *ast.ChanType:
		// These are definitely type expressions
		return true
	case *ast.StarExpr:
		// Pointer type conversion
		return true
	case *ast.InterfaceType, *ast.StructType, *ast.FuncType:
		// These are type expressions
		return true
	}

	// Additional check: if the call has exactly one argument and the Fun resolves to a type
	if len(call.Args) == 1 {
		if tv, exists := info.Types[call.Fun]; exists && tv.IsType() {
			return true
		}
	}

	return false
}

// isCodePointConversion reports whether conversion call turns something other
// than text into a string — in practice an integer, which converts to the
// character with that code point (`string(rune(47))` is "/"). A string, a byte
// slice and a rune slice keep their text through the conversion; any other
// operand, a type parameter that admits an integer included, does not.
func isCodePointConversion(call *ast.CallExpr, info *types.Info) bool {
	if info == nil || len(call.Args) != 1 {
		return false
	}
	to, from := info.TypeOf(call), info.TypeOf(call.Args[0])
	if to == nil || from == nil || !isStringType(to) {
		return false
	}
	if isStringType(from) {
		return false
	}
	if sl, ok := from.Underlying().(*types.Slice); ok {
		if el, ok := sl.Elem().Underlying().(*types.Basic); ok {
			return el.Kind() != types.Byte && el.Kind() != types.Rune
		}
	}
	return true
}

// keepsIntegerValue reports whether conversion call turns an integer into an
// integer type that cannot change its value.
func keepsIntegerValue(call *ast.CallExpr, info *types.Info) bool {
	if info == nil || len(call.Args) != 1 {
		return false
	}
	to, from := integerType(info.TypeOf(call)), integerType(info.TypeOf(call.Args[0]))
	if to == nil || from == nil {
		return false
	}
	// A constant that did not fit would not compile.
	if info.Types[call].Value != nil || to.Kind() == from.Kind() {
		return true
	}
	toSigned, fromSigned := to.Info()&types.IsUnsigned == 0, from.Info()&types.IsUnsigned == 0
	least, _ := integerBits(to.Kind())
	_, most := integerBits(from.Kind())
	switch {
	case toSigned == fromSigned:
		return least >= most
	case toSigned:
		return least > most // the sign takes a bit
	}
	return false // a negative number has no unsigned one
}

// integerType is the integer type behind t, or nil.
func integerType(t types.Type) *types.Basic {
	if t == nil {
		return nil
	}
	if b, ok := t.Underlying().(*types.Basic); ok && b.Info()&types.IsInteger != 0 {
		return b
	}
	return nil
}

// integerBits is the least and the most bits an integer kind can have. int, uint
// and uintptr are 32 or 64, by the platform the program is built for.
func integerBits(k types.BasicKind) (least, most int) {
	switch k {
	case types.Int8, types.Uint8:
		return 8, 8
	case types.Int16, types.Uint16:
		return 16, 16
	case types.Int32, types.Uint32:
		return 32, 32
	case types.Int64, types.Uint64:
		return 64, 64
	}
	return 32, 64
}

// isStringType reports whether t is a string type, a named one included.
func isStringType(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

// getCalleeFunctionNameAndPackage extracts function name, package, and receiver
// type from a call expression, plus the fully-qualified receiver the call was
// WRITTEN against when that differs from the one recorded (see
// promotedMethodOwner); the fourth result is "" otherwise.
func getCalleeFunctionNameAndPackage(expr ast.Expr, file *ast.File, pkgName string, fileToInfo map[*ast.File]*types.Info, funcMap map[string]*ast.FuncDecl, fset *token.FileSet, meta *Metadata) (string, string, string, string) {
	switch x := expr.(type) {
	case *ast.Ident:
		// Simple identifier - assume it's a function in the current package
		return x.Name, pkgName, "", ""

	case *ast.SelectorExpr:
		name, pkg, recv := selectorCallee(x, file, pkgName, fileToInfo)
		if info := fileToInfo[file]; info != nil && recv != "" {
			if declPkg, declRecv, ok := promotedMethodOwner(info, x); ok {
				return name, declPkg, declRecv, pkg + "." + recv
			}
		}
		return name, pkg, recv, ""

	case *ast.CallExpr:
		return getCalleeFunctionNameAndPackage(x.Fun, file, pkgName, fileToInfo, funcMap, fset, meta)

	case *ast.IndexExpr:
		// Handle indexed expressions like array[index] or map[key]
		// Recursively analyze the indexed expression (X) to find function calls
		return getCalleeFunctionNameAndPackage(x.X, file, pkgName, fileToInfo, funcMap, fset, meta)

	case *ast.IndexListExpr:
		// Handle generic function or type instantiations like Func[T1, T2]
		// Recursively analyze the X field to find function calls
		return getCalleeFunctionNameAndPackage(x.X, file, pkgName, fileToInfo, funcMap, fset, meta)
	case *ast.FuncLit:
		return funcLitName(meta.stablePosition(x.Pos(), fset)), pkgName, "", ""

	}
	return "", "", "", ""
}

// selectorCallee names a selector call by the type its receiver expression is
// written as: `app.Group` on a `*App` is (Group, App's package, "*App").
func selectorCallee(x *ast.SelectorExpr, file *ast.File, pkgName string, fileToInfo map[*ast.File]*types.Info) (string, string, string) {
	if ident, ok := x.X.(*ast.Ident); ok {
		// If not an import, try to resolve as variable/method
		if info, exists := fileToInfo[file]; exists {
			if obj := info.ObjectOf(ident); obj != nil {
				if pkg, ok := obj.(*types.PkgName); ok {
					return x.Sel.Name, pkg.Imported().Path(), ""
				} else if varObj, ok := obj.(*types.Var); ok {
					if pkg, recv, ok := receiverOwner(varObj.Type()); ok {
						return x.Sel.Name, orPkg(pkg, pkgName), recv
					}
				}
			}
		}
		// Default: assume it's a method call in current package
		return x.Sel.Name, pkgName, ""
	}

	// Handle more complex receiver expressions
	if info, exists := fileToInfo[file]; exists {
		if tv := info.Types[x.X]; tv.Type != nil {
			if pkg, recv, ok := receiverOwner(tv.Type); ok {
				return x.Sel.Name, orPkg(pkg, pkgName), recv
			}
		}
	}
	return x.Sel.Name, pkgName, ""
}

// receiverOwner names the package and receiver string of a receiver
// expression's type: a named type or a pointer to one, or an interface. pkg is
// "" when the type carries no package of its own (a universe type, a literal
// interface) and the caller's package stands in. ok is false for any other
// type, which records no receiver.
func receiverOwner(t types.Type) (pkg, recv string, ok bool) {
	recv = getReceiverTypeString(t)
	switch t := t.(type) {
	case *types.Named:
		if t.Obj().Pkg() != nil {
			return t.Obj().Pkg().Path(), recv, true
		}
		return "", recv, true
	case *types.Pointer:
		if named, isNamed := t.Elem().(*types.Named); isNamed && named.Obj().Pkg() != nil {
			return named.Obj().Pkg().Path(), recv, true
		}
	case *types.Interface:
		return "", recv, true
	}
	return "", "", false
}

func orPkg(pkg, fallback string) string {
	if pkg == "" {
		return fallback
	}
	return pkg
}

// promotedMethodOwner reports the package and receiver of the type that
// DECLARES a method reached through an embedded field.
//
// `type App struct{ *gin.Engine }; app.Group(...)` is written against App but
// runs gin's (*RouterGroup).Group, two embeddings down. Naming the callee by the
// receiver expression's type records `App.Group` — a method no one declares,
// which no framework receiver pattern names and no function lookup finds — so
// the call is invisible to every matcher (issue #643). The same holds for a
// framework's own embedding: `engine.GET` runs the RouterGroup's GET.
//
// Only a method VALUE selected through at least one embedded field is
// promoted (an Index longer than one). A method the outer type declares itself
// shadows the embedded one and is selected directly, so it keeps its own
// receiver. An interface's method set is flat, so a call on an interface value
// is never promoted here either; an interface embedded in a STRUCT is, and its
// declaring receiver is that interface.
//
// The generic origin is used so a method promoted from an instantiated generic
// type is named by its declaration (`Base`, not `Base[int]`), the form every
// function lookup keys on. A method with no package (the universe `error`'s
// Error) has no declaring package to record and stays as written.
func promotedMethodOwner(info *types.Info, x *ast.SelectorExpr) (pkg, recv string, ok bool) {
	sel, found := info.Selections[x]
	if !found || sel.Kind() != types.MethodVal || len(sel.Index()) < 2 {
		return "", "", false
	}
	fn, isFn := sel.Obj().(*types.Func)
	if !isFn || fn.Pkg() == nil {
		return "", "", false
	}
	sig, isSig := fn.Origin().Type().(*types.Signature)
	if !isSig || sig.Recv() == nil {
		return "", "", false
	}
	recv = getReceiverTypeString(sig.Recv().Type())
	if recv == "" {
		return "", "", false
	}
	return fn.Pkg().Path(), recv, true
}

// getReceiverTypeString gets a string representation of the receiver type

// typeStringOf renders a go/types type, memoized per type identity.
//
// go/types.TypeString allocated 2.2GB (29% of all allocation) on a large
// project: the metadata walk renders the same types over and over, and every
// render builds a fresh string through a bytes.Buffer. Types are immutable and
// every call site here uses the same (nil) qualifier, so the rendering is a pure
// function of the type — caching it changes nothing about the result, only how
// often it is computed.
//
// Deterministic by construction: one input, one output, and the cache is never
// iterated. A structurally-equal type reached through a different pointer simply
// misses the cache and renders again, which is a cost, never a difference.
func typeStringOf(meta *Metadata, t types.Type) string {
	if t == nil {
		return ""
	}
	if meta == nil {
		return t.String()
	}
	meta.typeStrMutex.RLock()
	cached, ok := meta.typeStrCache[t]
	meta.typeStrMutex.RUnlock()
	if ok {
		return cached
	}
	s := t.String()
	meta.typeStrMutex.Lock()
	if meta.typeStrCache == nil {
		meta.typeStrCache = make(map[types.Type]string, 1024)
	}
	meta.typeStrCache[t] = s
	meta.typeStrMutex.Unlock()
	return s
}

func getReceiverTypeString(t types.Type) string {
	switch t := t.(type) {
	case *types.Named:
		name := t.Obj().Name()
		return name
	case *types.Pointer:
		// Handle pointer types like *MyStruct
		return "*" + getReceiverTypeString(t.Elem())
	case *types.Interface:
		return "interface"
	default:
		return ""
	}
}

// analyzeAssignmentValue analyzes the value being assigned to determine concrete types using full metadata tracing
func analyzeAssignmentValue(expr ast.Expr, info *types.Info, funcName string, pkgName string, metadata *Metadata, fset *token.FileSet) (string, *CallArgument) {
	if expr == nil {
		return pkgName, nil
	}

	// Use type info if available (works for stdlib and user code)
	if info != nil {
		if typ := info.TypeOf(expr); typ != nil {
			arg := NewCallArgument(metadata)
			arg.SetKind(KindIdent)
			arg.SetType(typeStringOf(metadata, typ))
			return pkgName, arg
		}
	}

	switch e := expr.(type) {
	case *ast.Ident:
		// Use TraceVariableOrigin for identifiers
		_, originPkg, originType, _ := TraceVariableOrigin(e.Name, funcName, pkgName, metadata)
		return originPkg, originType

	case *ast.SelectorExpr:
		// Try to resolve selector as var.field or package.type
		if ident, ok := e.X.(*ast.Ident); ok {
			// Try tracing the base identifier
			_, basePkg, baseType, _ := TraceVariableOrigin(ident.Name, funcName, pkgName, metadata)
			return basePkg, baseType
		}
		// Fallback: just get type name
		arg := NewCallArgument(metadata)
		arg.SetKind(KindIdent)
		arg.SetType(getTypeName(e, info))
		return pkgName, arg

	case *ast.CallExpr:
		// For function calls, try to trace the return value
		if funIdent, ok := e.Fun.(*ast.Ident); ok {
			// Direct function call
			_, originPkg, originType, _ := TraceVariableOrigin(funIdent.Name, funcName, pkgName, metadata)
			return originPkg, originType
		}
		if sel, ok := e.Fun.(*ast.SelectorExpr); ok {
			// Method or package function call
			if _, ok := sel.X.(*ast.Ident); ok {
				_, originPkg, originType, _ := TraceVariableOrigin(sel.Sel.Name, funcName, pkgName, metadata)
				return originPkg, originType
			}
		}

		callType := ExprToCallArgument(e, info, pkgName, fset, metadata)
		// Fallback: just get type name
		return pkgName, callType

	case *ast.TypeAssertExpr:
		// Type assertion: try to get asserted type
		if e.Type != nil {
			callType := ExprToCallArgument(e.Type, info, pkgName, fset, metadata)
			return pkgName, callType
		}
		arg := NewCallArgument(metadata)
		arg.SetKind(KindIdent)
		arg.SetType("interface{}")
		return pkgName, arg

	case *ast.StarExpr:
		// Pointer dereference: trace the base
		return analyzeAssignmentValue(e.X, info, funcName, pkgName, metadata, fset)

	case *ast.CompositeLit:
		// Struct or array literal: get type name
		callType := ExprToCallArgument(e.Type, info, pkgName, fset, metadata)
		return pkgName, callType

	default:
		callType := ExprToCallArgument(e, info, pkgName, fset, metadata)
		return pkgName, callType
	}
}

// TraceVariableOrigin recursively traces the origin and type of a variable/parameter through the call graph.
// It supports cross-file and cross-package tracing.
// Returns: origin variable/parameter name, package, type (if resolvable), and the caller's function name.
func TraceVariableOrigin(
	varName string,
	funcName string,
	pkgName string,
	metadata *Metadata,
) (originVar string, originPkg string, originType *CallArgument, callerFuncName string) {
	visited := make(map[string]struct{})
	return traceVariableOriginHelper(varName, funcName, pkgName, metadata, visited)
}

func traceVariableOriginHelper(
	varName string,
	funcName string,
	pkgName string,
	metadata *Metadata,
	visited map[string]struct{},
) (originVar string, originPkg string, originType *CallArgument, callerFuncName string) {
	if varName == "" {
		return varName, pkgName, nil, funcName
	}

	// Optimize key generation using string builder
	var keyBuilder strings.Builder
	estimatedLen := len(pkgName) + len(funcName) + len(varName) + 3
	keyBuilder.Grow(estimatedLen)
	keyBuilder.WriteString(pkgName)
	keyBuilder.WriteByte('.')
	keyBuilder.WriteString(funcName)
	keyBuilder.WriteByte(':')
	keyBuilder.WriteString(varName)
	key := keyBuilder.String()

	if _, ok := visited[key]; ok {
		return varName, pkgName, nil, funcName // Prevent infinite recursion, return current funcName as caller
	}
	visited[key] = struct{}{}

	// Check cache first for performance optimization
	if metadata.traceVariableCache != nil {
		metadata.cacheMutex.RLock()
		cached, exists := metadata.traceVariableCache[key]
		metadata.cacheMutex.RUnlock()
		if exists {
			return cached.OriginVar, cached.OriginPkg, cached.OriginType, cached.CallerFuncName
		}
	}

	// Helper function to cache and return results
	cacheAndReturn := func(originVar, originPkg, callerFuncName string, originType *CallArgument) (string, string, *CallArgument, string) {
		result := TraceVariableResult{
			OriginVar:      originVar,
			OriginPkg:      originPkg,
			OriginType:     originType,
			CallerFuncName: callerFuncName,
		}
		// Only cache results if packages are populated (to avoid caching incomplete results during metadata generation)
		if metadata.traceVariableCache != nil && len(metadata.Packages) > 0 {
			metadata.cacheMutex.Lock()
			metadata.traceVariableCache[key] = result
			metadata.cacheMutex.Unlock()
		}
		return originVar, originPkg, originType, callerFuncName
	}

	// Cache string pool lookups
	funcNameIndex := metadata.StringPool.Get(funcName)
	pkgNameIndex := metadata.StringPool.Get(pkgName)

	// Look for a call graph edge where this function is the callee.
	//
	// The index answers this in one lookup once the call graph is complete; the
	// scan below is the path taken while the graph is still being built (this
	// function runs during construction too). Both visit matching edges in
	// CallGraph order and stop at the first, so they cannot disagree — the scan
	// just costs O(edges) per traced variable, which dominated the profile on
	// large projects.
	indexed, useIndex := metadata.calleeEdgesByNamePkg(funcNameIndex, pkgNameIndex)
	edgeCount := len(metadata.CallGraph)
	if useIndex {
		edgeCount = len(indexed)
	}
	for i := 0; i < edgeCount; i++ {
		var edge *CallGraphEdge
		if useIndex {
			edge = indexed[i]
		} else {
			edge = &metadata.CallGraph[i]
		}
		if useIndex || (edge.Callee.Name == funcNameIndex && edge.Callee.Pkg == pkgNameIndex) {
			callerName := metadata.StringPool.GetString(edge.Caller.Name)
			callerPkg := metadata.StringPool.GetString(edge.Caller.Pkg)

			// Type param (generic)
			if concrete, ok := edge.TypeParamMap[varName]; ok && concrete != "" {
				arg := NewCallArgument(metadata)
				arg.SetKind(KindIdent)
				arg.SetType(concrete)
				return cacheAndReturn(varName, pkgName, callerName, arg)
			}

			// See if this parameter is mapped
			if arg, ok := edge.ParamArgMap[varName]; ok {
				paramName := CallArgToString(&arg)

				spaceIndex := strings.LastIndex(paramName, " ")
				if spaceIndex > -1 {
					paramName = paramName[spaceIndex+1:]
				}
				bracketIndex := strings.Index(paramName, "(")
				if bracketIndex > -1 {
					paramName = paramName[:bracketIndex]
				}

				baseVar, basePkg, baseType, f := traceVariableOriginHelper(paramName, callerName, callerPkg, metadata, visited)
				return baseVar, basePkg, baseType, f
			}

			break // No need to search again for another edge
		}
	}

	// Try to find assignment in the same pkg. Sorted: the loop returns on the
	// FIRST file that declares the variable or the function, so map order would
	// decide which declaration answers — and the answer is cached for the rest
	// of the run (issue #340).
	for _, file := range metadata.SortedFiles(pkgName) {
		if v, ok := file.Variables[varName]; ok {
			arg := NewCallArgument(metadata)
			arg.SetKind(KindIdent)
			arg.Type = v.Type
			return cacheAndReturn(varName, pkgName, funcName, arg)
		}

		if fn, ok := file.Functions[funcName]; ok {
			if assigns, ok := fn.AssignmentMap[varName]; ok && len(assigns) > 0 {
				// Use the most recent assignment (last in slice)
				assign := assigns[len(assigns)-1]
				// If the assignment is an alias (Value.Kind == kindIdent), recursively trace the RHS to the base variable
				if assign.Value.GetKind() == KindIdent && assign.Value.GetName() != varName {
					baseVar, basePkg, t, f := traceVariableOriginHelper(assign.Value.GetName(), funcName, pkgName, metadata, visited)
					return baseVar, basePkg, t, f
				}
				// If the assignment is from a function call, follow the return value
				if assign.CalleeFunc != "" && assign.CalleePkg != "" {
					var retVars []CallArgument
					var returns [][]CallArgument
					var calleeAssigns map[string][]Assignment
					var CalleeParams []*CallArgument
					found := false
					for _, calleeFile := range metadata.SortedFiles(assign.CalleePkg) {
						if calleeFn, ok := calleeFile.Functions[assign.CalleeFunc]; ok {
							retVars, returns, calleeAssigns, CalleeParams, found = calleeFn.ReturnVars, calleeFn.Returns, calleeFn.AssignmentMap, calleeFn.Signature.Args, true
							break
						}
					}

					// The METHOD lookup is PACKAGE-wide, so it sits after the
					// file loop rather than inside it.
					//
					// It used to run per file, scanning only that file's types
					// and then caching its miss under a package-scoped key — so
					// the second file read `exists, nil` from the cache and
					// skipped its own scan. A method was found only if it was
					// declared in the package's FIRST file, and otherwise the
					// trace stopped at the local assignment: the variable
					// resolved to itself, the tracker found no producer, and
					// whatever that producer's subtree carried — request and
					// response bodies, parameters reached through a builder —
					// was silently absent (issue #380).
					//
					// A function still wins over a method: the loop above
					// stops at the first file that declares one.
					if !found {
						if calleeMethod := metadata.methodInPackage(assign.CalleePkg, assign.CalleeFunc); calleeMethod != nil {
							retVars, returns, calleeAssigns, CalleeParams, found = calleeMethod.ReturnVars, calleeMethod.Returns, calleeMethod.AssignmentMap, calleeMethod.Signature.Args, true
						}
					}
					if found && assign.ReturnIndex < len(retVars) {
						retArg, isVar := returnedVariable(retVars[assign.ReturnIndex], returns, assign.ReturnIndex)
						// A returned local that only ever holds a composite literal
						// (`r := &Router{...}; return r`) is a value with no producing
						// call, as much as `return &Router{...}` is: the callee's local
						// is a name nothing produced, so the caller's own variable is
						// the origin (issue #712). A parameter given a default
						// literal (`if r == nil { r = &Router{} }`) is not: it is
						// bound to the caller's argument, which the trace into the
						// callee follows. Nor is a field read, whose name only
						// happens to match a local. A method receiver is not in the
						// signature, so a receiver reassigned a literal takes the
						// shortcut: nothing bound it before either.
						if isVar && returnsBareLocal(retVars[assign.ReturnIndex], returns, assign.ReturnIndex) &&
							!isParamNamed(CalleeParams, retArg.GetName()) &&
							onlyLiteralAssignments(calleeAssigns[retArg.GetName()]) {
							isVar = false
						}
						if !isVar {
							// Not one variable — a call, a composite literal, or
							// different values on different paths: the value has
							// no single name in the callee, so the caller's own
							// variable is the furthest origin there is, and its
							// assignment is the producer (issue #640). Following
							// the first return of several would pick one of them
							// (golden rule #7).
							return cacheAndReturn(varName, pkgName, funcName, &retArg)
						}
						_, _, t, f := traceVariableOriginHelper(retArg.GetName(), assign.CalleeFunc, assign.CalleePkg, metadata, visited)
						return retArg.GetName(), assign.CalleePkg, t, f
					}
				}
				return cacheAndReturn(varName, pkgName, funcName, &assign.Value)
			}
		}
	}

	// Fallback: return as is
	result := TraceVariableResult{
		OriginVar:      varName,
		OriginPkg:      pkgName,
		OriginType:     nil,
		CallerFuncName: funcName,
	}
	// Only cache results if packages are populated (to avoid caching incomplete results during metadata generation)
	if metadata.traceVariableCache != nil && len(metadata.Packages) > 0 {
		metadata.cacheMutex.Lock()
		metadata.traceVariableCache[key] = result
		metadata.cacheMutex.Unlock()
	}
	return varName, pkgName, nil, funcName
}

// returnedVariable unwraps the value a callee hands back at return index idx
// and reports whether it is one variable the trace can follow. ret is the
// value ReturnVars records there; returns holds every return statement, and
// each must name the same variable, a nil aside. ReturnVars keeps only the
// first statement of the greatest arity, so on its own it answers with
// `return nil, err` for a helper that returns its router last, and with the
// first branch of a helper that returns one of two routers. A field read
// (`return s.router`) is followed to the field, and an address-of
// (`return &r`) to the variable it takes.
//
// A composite literal is a value, never a variable: its X is the literal's
// TYPE, so `return &Router{...}` used to come out as the "variable" Router —
// a name no scope declares, which no producer lookup could match (issue #640).
//
// When the answer is false, the value handed back is ret unwrapped — the
// recorded return, not whichever branch broke the agreement — so the caller's
// origin type stays what it was before the agreement check existed rather
// than depending on statement order.
//
// A statement too short for idx is skipped, so a tuple spread
// (`return other()` beside `return r, nil`) is not checked: what the spread
// call returns at idx is unknown here, and the trace follows r as it always
// has.
//
// Agreement is decided on the expressions as written, before unwrapping:
// `return a.router` and `return b.router` both unwrap to router, yet they
// read two different fields, so they disagree — as do `return router` and
// `return s.router`.
func returnedVariable(ret CallArgument, returns [][]CallArgument, idx int) (CallArgument, bool) {
	var first *CallArgument
	for i := range returns {
		if idx >= len(returns[i]) || isNilIdent(returns[i][idx]) {
			continue
		}
		expr := &returns[i][idx]
		if !isNamedVar(unwrapReturned(*expr)) || (first != nil && !sameReturnedExpr(*first, *expr)) {
			return unwrapReturned(ret), false
		}
		if first == nil {
			first = expr
		}
	}
	if first == nil {
		v := unwrapReturned(ret)
		return v, isNamedVar(v) && !isNilIdent(v)
	}
	return unwrapReturned(*first), true
}

// sameReturnedExpr reports whether two return expressions name the same
// variable by the same path: identical identifiers, field reads with the same
// base and field, and the same unary operator over the same operand. Any other
// shape — a selector over a call result, say — is never the same, which only
// costs the trace its callee-side origin, never a wrong one.
func sameReturnedExpr(a, b CallArgument) bool {
	if a.GetKind() != b.GetKind() {
		return false
	}
	switch a.GetKind() {
	case KindIdent:
		return a.Name == b.Name && a.Pkg == b.Pkg
	case KindSelector:
		return a.X != nil && b.X != nil && a.Sel != nil && b.Sel != nil &&
			sameReturnedExpr(*a.X, *b.X) && sameReturnedExpr(*a.Sel, *b.Sel)
	case KindUnary:
		return a.Value == b.Value && a.X != nil && b.X != nil && sameReturnedExpr(*a.X, *b.X)
	}
	return false
}

// unwrapReturned strips field reads and address-of operators from a return
// expression, down to the variable or value beneath them.
func unwrapReturned(ret CallArgument) CallArgument {
	for {
		switch {
		case ret.GetKind() == KindSelector && ret.Sel != nil:
			ret = *ret.Sel
		case ret.GetKind() == KindUnary && ret.X != nil:
			ret = *ret.X
		default:
			return ret
		}
	}
}

// onlyLiteralAssignments reports whether every recorded assignment to a variable
// stores a composite literal, `&T{...}` included — a value no call produced. A
// variable with no recorded assignment is not one: it may be a named result,
// and the trace should not decide anything from an absence of facts.
//
// What is recorded differs by kind. A function's map holds its assignments and
// its `var r = f()` declarations; a method's map holds only assignments, so a
// `var` form in a method is invisible here. Type-switch bindings
// (`switch r := x.(type)`) are assignments and are recorded; `for _, r := range`
// bindings are not. The map is keyed by name across the whole body, nested
// literals and inner blocks included. So a same-named literal in an inner scope,
// next to a binding that is not recorded, can make a variable look literal-only.
// The traced origin can then change from the callee's local to the caller's
// variable; before #712 it was already unresolved there, since neither has a
// producer.
//
// The same holds when the returned name is really a package variable and an inner
// block declares a same-named literal local: the map has no scope, so the shortcut
// applies. The traced origin then changes from the package variable to the caller's
// variable. Before #712 the trace stopped at the package variable, whose producer
// is linked only to reads of the variable itself (ReceiverVar, ArgVars), never to a
// caller's variable traced through a getter, so no producer was lost. No test pins
// this case.
func onlyLiteralAssignments(assigns []Assignment) bool {
	if len(assigns) == 0 {
		return false
	}
	for i := range assigns {
		a := &assigns[i]
		if a.CalleeFunc != "" || a.Target != nil {
			return false
		}
		v := a.Value
		if v.GetKind() == KindUnary && v.GetValue() == "&" && v.X != nil {
			v = *v.X
		}
		if v.GetKind() != KindCompositeLit {
			return false
		}
	}
	return true
}

// returnsBareLocal reports whether every value a function returns at index idx
// is a bare identifier or its address (`r`, `&r`), as written. returnedVariable
// unwraps a field read (`s.router`) down to its last name, which says nothing
// about a local of the same name. With no return statement recorded it falls
// back to the recorded return value alone, as returnedVariable does.
func returnsBareLocal(ret CallArgument, returns [][]CallArgument, idx int) bool {
	bare := func(a CallArgument) bool {
		if a.GetKind() == KindUnary && a.GetValue() == "&" && a.X != nil {
			a = *a.X
		}
		return a.GetKind() == KindIdent
	}
	seen := false
	for i := range returns {
		if idx >= len(returns[i]) || isNilIdent(returns[i][idx]) {
			continue
		}
		if !bare(returns[i][idx]) {
			return false
		}
		seen = true
	}
	return seen || bare(ret)
}

// isParamNamed reports whether a declared parameter has the given name.
func isParamNamed(params []*CallArgument, name string) bool {
	for _, p := range params {
		if p != nil && p.GetName() == name {
			return true
		}
	}
	return false
}

func isNamedVar(a CallArgument) bool { return a.GetKind() == KindIdent && a.Name != -1 }

func isNilIdent(a CallArgument) bool { return a.GetKind() == KindIdent && a.GetName() == "nil" }

// methodInPackage finds a method by name anywhere in a package.
//
// Previously the scan ran per FILE and cached its miss under a package-scoped
// key, so a method declared anywhere but the first file was never found — and
// that negative answer was reused for the rest of the run. The trace then
// stopped at the local assignment: the variable resolved to itself, the tracker
// found no producer, and whatever that producer's subtree carried was silently
// absent (issue #380).
//
// Indexed per package rather than memoized per (package, method), because the
// correct lookup has to read every file: answering one method name would
// otherwise walk the whole package, and a package is asked about many names.
// Building once turns N of those walks into one.
func (m *Metadata) methodInPackage(pkgName, methodName string) *Method {
	if m == nil || pkgName == "" || methodName == "" {
		return nil
	}
	return m.packageMethodIndex(pkgName)[methodName]
}

// MethodsNamed lists the methods of a package that have a name, one for each type
// that declares it, by file and then by type name: several lookups take the first
// that fits, so the order decides the answer (golden rule #1).
//
// It is for the stages after the metadata is complete, and so it is built once,
// without the guard of packageMethodIndex.
func (m *Metadata) MethodsNamed(pkgName, methodName string) []*Method {
	m.methodsNamedMutex.RLock()
	idx, built := m.methodsNamed[pkgName]
	m.methodsNamedMutex.RUnlock()
	if built {
		return idx[methodName]
	}
	m.methodsNamedMutex.Lock()
	defer m.methodsNamedMutex.Unlock()
	if idx, built := m.methodsNamed[pkgName]; built {
		return idx[methodName] // another goroutine won the race
	}
	idx = map[string][]*Method{}
	for fileName := range m.SortedFiles(pkgName) {
		for _, t := range m.SortedTypes(pkgName, fileName) {
			for i := range t.Methods {
				name := m.StringPool.GetString(t.Methods[i].Name)
				idx[name] = append(idx[name], &t.Methods[i])
			}
		}
	}
	if m.methodsNamed == nil {
		m.methodsNamed = make(map[string]map[string][]*Method, len(m.Packages))
	}
	m.methodsNamed[pkgName] = idx
	return idx[methodName]
}

// packageMethodIndex maps every method name a package declares to its
// declaration, built once per package.
//
// Files and types are walked in sorted order and the FIRST match for a name is
// kept, which is what makes the answer the same on every run: two types in one
// package can declare the same method name (issue #340).
//
// The pkgShape guard is not optional here. analyzeAssignmentValue traces
// variables while metadata is still being assembled, so this can be asked about
// a package whose files are not installed yet; caching what that returns would
// make the package permanently methodless — the exact failure #380 was about,
// in a new place. Mirrors TypeInPackage.
func (m *Metadata) packageMethodIndex(pkgName string) map[string]*Method {
	pkg, ok := m.Packages[pkgName]
	if !ok || pkg == nil {
		return nil
	}
	shape := shapeOf(pkg)

	m.methodIndexMutex.RLock()
	idx, cached := m.methodIndex[pkgName]
	builtFor := m.methodIndexFor[pkgName]
	m.methodIndexMutex.RUnlock()
	if cached && builtFor == shape {
		return idx
	}

	m.methodIndexMutex.Lock()
	defer m.methodIndexMutex.Unlock()
	if idx, ok := m.methodIndex[pkgName]; ok && m.methodIndexFor[pkgName] == shape {
		return idx // another goroutine won the race
	}
	idx = make(map[string]*Method, shape.types)
	// Safe under methodIndexMutex: SortedFileNames and SortedTypes take
	// sortedFilesMutex / sortedTypeNamesMutex only.
	for _, fileName := range m.SortedFileNames(pkgName) {
		for _, t := range m.SortedTypes(pkgName, fileName) {
			for _, method := range t.Methods {
				name := m.StringPool.GetString(method.Name)
				if name == "" {
					continue
				}
				if _, seen := idx[name]; !seen {
					idx[name] = &method
				}
			}
		}
	}
	if m.methodIndex == nil {
		m.methodIndex = make(map[string]map[string]*Method, len(m.Packages))
		m.methodIndexFor = make(map[string]pkgShape, len(m.Packages))
	}
	m.methodIndex[pkgName] = idx
	m.methodIndexFor[pkgName] = shape
	return idx
}
