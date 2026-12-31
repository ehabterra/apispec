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

package spec

import (
	"fmt"
	"go/constant"
	"slices"
	"strconv"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
	"github.com/ehabterra/apispec/internal/typemodel"
)

// ContextProviderImpl implements ContextProvider
type ContextProviderImpl struct {
	meta *metadata.Metadata

	// blocks is the control-flow region index, built on first use and shared:
	// building it walks every function of every package, and both the response
	// pairing (via the extractor) and path-variable reachability ask for it, so
	// one index per run rather than one per asker.
	blocks *blockIndex

	// assignFuncs indexes assignment-producing calls for mount resolution,
	// built on first use — see assignmentFunction.
	assignFuncs map[assignFuncKey]*metadata.CallArgument

	// aliasNameSet and aliasWrites back identAlias, built on first use.
	aliasNameSet map[string]bool
	aliasWrites  map[aliasFrameKey]aliasWrite

	// reassigned backs reassignedPackageVar, built on first use: package path
	// -> the package-level variables some function body assigns.
	reassigned map[string]map[string]bool

	verbChains map[string]*verbListChain

	// sliceEnds backs sliceEndAt: one answer per call that spreads a slice and
	// way of reading it, whichever invocation and however many tree nodes ask.
	sliceEnds map[sliceEndKey]*sliceEnd

	// storesIn backs sliceReader.stores: whether a function stores in a
	// slice it is passed.
	storesIn map[metadata.HandedSlice]bool

	edgesAt map[int][]*metadata.CallGraphEdge
}

// NewContextProvider creates a new context provider
func NewContextProvider(meta *metadata.Metadata) *ContextProviderImpl {
	return &ContextProviderImpl{
		meta: meta,
	}
}

// GetString gets a string from the string pool
func (c *ContextProviderImpl) GetString(idx int) string {
	if c.meta == nil || c.meta.StringPool == nil {
		return ""
	}
	return c.meta.StringPool.GetString(idx)
}

// GetCalleeInfo gets callee information from a node
func (c *ContextProviderImpl) GetCalleeInfo(node TrackerNodeInterface) (name, pkg, recvType string) {
	if node == nil || node.GetEdge() == nil {
		return "", "", ""
	}
	edge := node.GetEdge()
	return c.GetString(edge.Callee.Name), c.GetString(edge.Callee.Pkg), c.GetString(edge.Callee.RecvType)
}

// GetArgumentInfo gets argument information as a string
func (c *ContextProviderImpl) GetArgumentInfo(arg *metadata.CallArgument) string {
	return c.callArgToString(arg, nil)
}

// ConstantValue implements ContextProvider.
func (c *ContextProviderImpl) ConstantValue(arg *metadata.CallArgument) (string, bool) {
	if arg == nil || c.meta == nil {
		return "", false
	}
	switch arg.GetKind() {
	case metadata.KindLiteral:
		return literalValue(arg.GetValue()), true
	}
	// An identifier or selector carries a value only when go/types evaluated
	// it as a string constant (metadata's setConstStringValue). That is the
	// one way to read a constant declared OUTSIDE the analysed packages —
	// `echo.HeaderContentType` names "Content-Type", but echo's files are
	// never loaded, so the lookup below cannot see its declaration and an
	// echo handler declaring its media type through it declared nothing
	// (issue #374).
	if k := arg.GetKind(); (k == metadata.KindIdent || k == metadata.KindSelector) && arg.GetValue() != "" {
		return literalValue(arg.GetValue()), true
	}
	switch arg.GetKind() {
	case metadata.KindSelector:
		if arg.X == nil || arg.Sel == nil {
			return "", false
		}
		return c.constantInPackage(c.selectorPackageKey(arg.X), arg)
	case metadata.KindIdent:
		return c.constantInPackage(arg.GetPkg(), arg)
	}
	return "", false
}

// literalValue is the value a literal's source text denotes. A string literal
// is unquoted as Go reads it: a raw string's backticks and an escape are
// spelling, not value, and trimming double quotes alone documented
// `</items?page=2>; rel="next"` with its backticks (issue #363). Any other
// literal — a number — is its text.
//
// A declaration's rendered initializer is the same source text, and reads the
// same way: `const link = "</items>; rel=\"next\""` is not a value with
// backslashes in it. Text that does not unquote — a hand-written metadata.yaml
// — only loses its quoting, backticks included: a header called `X-Raw`,
// backticks and all, is not one any client can send.
func literalValue(text string) string {
	if strings.HasPrefix(text, "\"") || strings.HasPrefix(text, "`") {
		if v, err := strconv.Unquote(text); err == nil {
			return v
		}
	}
	return strings.Trim(text, "\"`")
}

// constantInPackage looks up the named constant's recorded value in one package.
//
// Files are visited in SORTED order: a name declared in more than one file of the
// same package would otherwise resolve differently between runs, and this value
// reaches the output (a parameter's name) — golden rule #1.
func (c *ContextProviderImpl) constantInPackage(pkgKey string, arg *metadata.CallArgument) (string, bool) {
	pkg, exists := c.meta.Packages[pkgKey]
	if !exists || pkg == nil {
		return "", false
	}
	name := arg.GetName()
	if arg.GetKind() == metadata.KindSelector && arg.Sel != nil {
		name = arg.Sel.GetName()
		if arg.X != nil && arg.X.GetType() != "" {
			name = arg.X.GetType() + "." + name
		}
	}
	if name == "" {
		return "", false
	}
	for _, fileName := range c.meta.SortedFileNames(pkgKey) {
		file := pkg.Files[fileName]
		if file == nil {
			continue
		}
		if variable, ok := file.Variables[name]; ok && variable != nil {
			if c.GetString(variable.Tok) == "var" && c.reassignedPackageVar(pkgKey, name) {
				return "", false
			}
			return c.declaredValue(variable)
		}
	}
	return "", false
}

// reassignedPackageVar reports whether a function or method body assigns the
// package-level variable name of package pkgKey, whether a function literal in
// a package-level initializer does (`var setup = func() { name = … }`, which
// has no AssignmentMap of its own), whether range assignment or ++/-- writes it,
// or whether any code takes its address —
// `flag.StringVar(&name, …)` writes through it without an assignment.
//
// Its initializer is then only the value it STARTS with: `var header =
// "X-Initial"` that main overwrites from the environment names whatever the
// environment says, and documenting X-Initial is a guess the code does not
// make (golden rule #7). Assignment.Target answers it exactly — the type
// checker's object, so a local that shadows the variable is not a write to it.
//
// Metadata read back from YAML carries no Target, and reads every initializer
// as before.
func (c *ContextProviderImpl) reassignedPackageVar(pkgKey, name string) bool {
	if c.reassigned == nil {
		c.reassigned = map[string]map[string]bool{}
		note := func(assigns map[string][]metadata.Assignment) {
			for _, list := range assigns {
				for i := range list {
					pv := list[i].Target
					if pv == nil {
						continue
					}
					pkg := c.GetString(pv.Pkg)
					if c.reassigned[pkg] == nil {
						c.reassigned[pkg] = map[string]bool{}
					}
					c.reassigned[pkg][c.GetString(pv.Name)] = true
				}
			}
		}
		for _, pkg := range c.meta.Packages {
			for _, file := range pkg.Files {
				for _, fn := range file.Functions {
					note(fn.AssignmentMap)
				}
				for _, typ := range file.Types {
					for i := range typ.Methods {
						note(typ.Methods[i].AssignmentMap)
					}
				}
			}
		}
	}
	return c.reassigned[pkgKey][name] ||
		c.meta.PackageVarWrittenWithoutAssign(pkgKey, name) ||
		c.meta.PackageVarAssignedInInitializer(pkgKey, name) ||
		c.meta.PackageVarAddressed(pkgKey, name)
}

// selectorPackageKey derives the package a selector's base refers to, matching
// how the renderer composes it.
func (c *ContextProviderImpl) selectorPackageKey(x *metadata.CallArgument) string {
	if x == nil {
		return ""
	}
	if x.Type == -1 && !c.isPackageQualifier(x) {
		return x.GetPkg() + "/" + x.GetName()
	}
	return x.GetPkg()
}

// isPackageQualifier reports whether an untyped identifier names the package it
// carries. Guessing the package's name from its directory is wrong whenever
// they differ (`package uipkg` in `ui/`, a `go-foo` directory). For a package
// metadata records, its declared name is the fact and alone decides. The
// path-suffix guess survives only for packages outside the loaded set (stdlib,
// dependencies), whose names metadata does not record. A /vN segment is dropped
// only for that guess.
func (c *ContextProviderImpl) isPackageQualifier(arg *metadata.CallArgument) bool {
	if declared := c.meta.PackageDeclaredName(arg.GetPkg()); declared != "" {
		return declared == arg.GetName()
	}
	return strings.HasSuffix(arg.GetPkg(), arg.GetName()) ||
		strings.HasSuffix(DefaultPackageName(arg.GetPkg()), arg.GetName())
}

// callArgToString converts a call argument to a string representation
func (c *ContextProviderImpl) callArgToString(arg *metadata.CallArgument, sep *string) string {
	// Use provided separator or default
	separator := "."
	if sep != nil && *sep != "" {
		separator = *sep
	}

	switch arg.GetKind() {
	case metadata.KindLiteral:
		// Remove quotes from string literals
		return strings.Trim(arg.GetValue(), "\"")

	case metadata.KindKeyValue:
		return ""

	case metadata.KindMapType:
		if arg.X != nil && arg.Fun != nil {
			return fmt.Sprintf("map[%s]%s", c.callArgToString(arg.X, nil), c.callArgToString(arg.Fun, nil))
		}
		return "map"

	case metadata.KindUnary:
		// Handle unary expressions (e.g., *X)
		if arg.X != nil {
			return "*" + c.callArgToString(arg.X, nil)
		}
		return "*"
	case metadata.KindArrayType:
		// Handle index expressions (e.g., arr[i])
		if arg.X != nil {
			return "[]" + c.callArgToString(arg.X, nil)
		}
		return "[]"
	case metadata.KindIndex:
		// Handle index expressions (e.g., arr[i])
		if arg.X != nil {
			return "*" + c.callArgToString(arg.X, nil)
		}
		return "*"
	case metadata.KindCompositeLit:
		// An INLINE anonymous struct is named by the synthetic key metadata
		// registered for it, exactly as a variable of one is. Its type
		// expression is a `struct_type` node whose fields nothing here reads, so
		// rendering X returned "" and the response documented a status with no
		// content — while the identical value assigned to a variable first
		// resolved perfectly (issue #515).
		//
		// Checked before X, and only for this shape: every other literal IS
		// described by its type expression, which is why `map[string]any{…}` and
		// `[]T{…}` through the same helper worked all along.
		if t := arg.GetType(); t != "" && metadata.IsAnonStructTypeName(t) {
			return t
		}
		if arg.X != nil {
			// A composite literal's type expression can be a generic
			// instantiation (Page[User]{...} / Pair[K,V]{...}), possibly
			// wrapped in a slice constructor ([]Envelope[User]{...}). Render
			// it carrying the concrete type arguments — `Base[User]` — so the
			// schema layer can substitute them into the parametric struct's
			// fields, instead of falling back to the bare declaration
			// (Page[T any]) and collapsing every instantiation together.
			if name := c.instantiationName(arg.X); name != "" {
				return name
			}
			return c.callArgToString(arg.X, nil)
		}
		return ""

	case metadata.KindIdent, metadata.KindFuncLit:
		// Try to resolve as a constant value from metadata
		// Sorted: the first file declaring the constant answers.
		for _, file := range c.meta.SortedFiles(arg.GetPkg()) {
			if variable, exists := file.Variables[arg.GetName()]; exists && c.GetString(variable.Tok) == "const" {
				return strings.Trim(c.GetString(variable.Value), "\"")
			}
		}
		// If not a function type, build a qualified type string
		if !strings.HasPrefix(arg.GetType(), "func(") && !strings.HasPrefix(arg.GetType(), "func[") {
			if arg.GetType() != "" {
				// A builtin passes through untouched: a map, a bare builtin
				// name, one pointer deep, or a slice of either. Decided on the
				// argument's memoized structured type (arg.TypeRef()) instead
				// of prefix trims.
				if builtinPassThrough(arg.TypeRef()) {
					return arg.GetType()
				}

				// If we have a package and type, process as custom type.
				// Deliberately still string surgery, not TypeRef rendering:
				// the one-marker trims, the dropped pointer marker, and the
				// requalification of dotted foreign names are component-NAMING
				// behavior that existing specs depend on; it migrates when
				// component naming moves onto Internal() rendering.
				if arg.GetPkg() != "" {
					// Remove slice, pointer, and redundant package prefixes
					argType := strings.TrimPrefix(arg.GetType(), "[]")
					argType = strings.TrimPrefix(argType, "*")
					argType = strings.TrimPrefix(argType, arg.GetPkg()+separator)

					// Re-attach the package only when the type does not already
					// carry one of its own. Asking the parsed type is exact;
					// the previous test — "the string contains no /" — was a
					// stand-in for the same question that answers wrongly for a
					// SHORT qualified name. `time.Time` and `otherpkg.User` are
					// already qualified but have no slash, so they were
					// re-qualified with the package the argument appears in,
					// producing names like `<caller pkg>-->time.Time` that match
					// no metadata entry and no externalTypes key (issue #329).
					// Deeper wrappers can still enclose a nameless interface (#847).
					core := typemodel.Parse(argType).Core()
					if core == nil || (core.Pkg == "" && !core.IsInterfaceLiteral()) {
						// Re-add package prefix
						argType = arg.GetPkg() + TypeSep + argType
					}

					// If original type was a slice, add [] prefix
					if strings.HasPrefix(arg.GetType(), "[]") {
						argType = "[]" + argType
					}
					return argType
				}

				// If no package but has type, return as is
				return arg.GetType()
			}
		}

		var argName string

		// A package qualifier renders as its import path. Rendered as `path/name`,
		// every symbol selected from it carried the import path twice (#909).
		// A /vN segment stays: the path is what the mapper and the handler
		// lookups compare with (#940).
		if arg.GetType() == "" && c.isPackageQualifier(arg) {
			argName = arg.GetPkg()
		} else if arg.GetType() != "" {
			argName = arg.GetPkg() + "." + arg.GetName()
		} else {
			argName = arg.GetPkg() + "/" + arg.GetName()
		}

		// Fallback to variable name
		return argName

	case metadata.KindSelector:
		// Handle selector expressions (e.g., pkg.X.Sel)
		if arg.X != nil {
			pkgKey := c.selectorPackageKey(arg.X)

			if value, ok := c.constantInPackage(pkgKey, arg); ok {
				return value
			}
			// A type written in place (`lib.T{}`, `lib.Num(1)`) carries its package's
			// full path on the selector. Rendering the qualifier from the ident
			// guesses the name wrong for a path whose last element is not the
			// package name (`foo.v4`), so the component was named for another
			// package than the one the same type reaches through a variable (#982).
			if arg.X.GetKind() == metadata.KindIdent && arg.X.GetType() == "" &&
				arg.Sel != nil && arg.Sel.GetPkg() != "" && arg.Sel.GetPkg() == arg.X.GetPkg() &&
				arg.Sel.GetType() == arg.Sel.GetName() {
				return arg.Sel.GetPkg() + "." + arg.Sel.GetName()
			}
			xResult := c.callArgToString(arg.X, strPtr("/"))
			if arg.X.GetKind() == metadata.KindUnary {
				xResult = strings.TrimPrefix(xResult, "*")
			}
			if xResult != "" {
				return xResult + "." + arg.Sel.GetName()
			}
		}
		return arg.Sel.GetName()

	case metadata.KindCall:
		// Handle function call expressions
		if arg.Fun != nil {
			argName := c.callArgToString(arg.Fun, nil)
			if arg.GetPkg() != "" {
				argName = arg.GetPkg() + separator + arg.GetName()
			}

			// if resolvedType := arg.GetResolvedType(); resolvedType != "" {
			// 	argName = resolvedType
			// }

			typeParams := arg.TypeParams()
			if len(typeParams) > 0 {
				// typeParams is a map[paramName]concreteType; iterate by sorted
				// key so the rendered type-argument list is deterministic
				// (otherwise HandleRequest[A, B] vs [B, A] flips between runs).
				names := make([]string, 0, len(typeParams))
				for name := range typeParams {
					names = append(names, name)
				}
				slices.Sort(names)
				typParam := "["
				for _, name := range names {
					typParam += typeParams[name] + ", "
				}
				typParam = typParam[:len(typParam)-2] + "]"
				argName += typParam
			}

			return argName
		}
		return "call(...)"

	case metadata.KindTypeConversion:
		// Handle type conversions like []byte("value")
		if arg.Fun != nil {
			// For type conversions, we want to get the target type
			targetType := c.callArgToString(arg.Fun, nil)

			return targetType
		}
		return ""

	case metadata.KindInterfaceType:
		// interface{}
		return "interface{}"
	case metadata.KindRaw:
		// Raw string value
		return arg.GetRaw()
	}
	// Fallback for unknown kinds
	return ""
}

// instantiationName renders a composite literal's type expression when it is
// a generic instantiation — directly (Page[User]{...}, Pair[K,V]{...}) or
// wrapped in slice constructors ([]Envelope[User]{...}) — and "" otherwise.
// Preserving the concrete arguments through the wrapper is what keeps a
// slice-of-instantiation element from collapsing onto the declaration
// placeholder (Envelope[T any]).
func (c *ContextProviderImpl) instantiationName(x *metadata.CallArgument) string {
	switch x.GetKind() {
	case metadata.KindIndex:
		if x.X != nil && x.Fun != nil {
			return c.genericInstantiationName(x.X, []*metadata.CallArgument{x.Fun})
		}
	case metadata.KindIndexList:
		if x.X != nil && len(x.Args) > 0 {
			return c.genericInstantiationName(x.X, x.Args)
		}
	case metadata.KindArrayType:
		if x.X != nil {
			if inner := c.instantiationName(x.X); inner != "" {
				return "[]" + inner
			}
		}
	}
	return ""
}

// genericInstantiationName renders a generic type instantiation in the
// canonical internal component-key form (pkg-->Page[User]), preserving the
// concrete type arguments so the schema layer resolves each instantiation to
// its own component (Page[User] vs Page[Product]) rather than collapsing onto
// the bare declaration. The instantiation is built as a structured TypeRef —
// the base's declared parameters (Page[T any]) replaced by the concrete
// arguments — and rendered via Internal(), which keeps the base's package
// qualifier and reduces every argument to its simple form (the component-name
// convention; ", " joins so the sanitizer yields …Pair_User-Product with no
// raw comma).
func (c *ContextProviderImpl) genericInstantiationName(base *metadata.CallArgument, typeArgs []*metadata.CallArgument) string {
	baseStr := c.callArgToString(base, nil)
	if baseStr == "" {
		return ""
	}
	ref := typemodel.Parse(baseStr)
	core := ref.Core()
	core.Args = c.genericArgRefs(typeArgs)
	if len(core.Args) == 0 {
		// No renderable arguments: fall back to the base with its declared
		// parameter brackets stripped, preserving its original encoding.
		if i := strings.Index(baseStr, "["); i >= 0 {
			return baseStr[:i]
		}
		return baseStr
	}
	return ref.Internal()
}

// genericArgRefs builds the TypeRefs of a list of type arguments. Arguments
// bind to parameters by position, so one with no rendering (an anonymous
// struct, say) ahead of a rendered one holds its place as `any`; skipping it
// bound every later argument to the wrong parameter. It returns nil when none
// can be rendered.
func (c *ContextProviderImpl) genericArgRefs(typeArgs []*metadata.CallArgument) []*typemodel.TypeRef {
	var refs []*typemodel.TypeRef
	for i, a := range typeArgs {
		if a == nil {
			continue
		}
		ref := c.genericArgRef(a)
		if ref == nil {
			continue
		}
		for len(refs) < i {
			refs = append(refs, typemodel.Parse("any"))
		}
		refs = append(refs, ref)
	}
	return refs
}

// genericArgRef builds the TypeRef of one type argument of a generic
// instantiation. A nested generic argument (the Page[User] in
// Envelope[Page[User]]) recurses with its own concrete arguments attached;
// leaves parse the rendered argument. The structured ref keeps the argument's
// qualifier and wrappers — Internal() reduces arguments to their simple form
// at render time, so a nested instantiation still re-parses cleanly once the
// enclosing type's package is glued back on during field resolution.
func (c *ContextProviderImpl) genericArgRef(a *metadata.CallArgument) *typemodel.TypeRef {
	switch a.GetKind() {
	case metadata.KindIndex:
		if a.X != nil && a.Fun != nil {
			if inner := c.genericArgRef(a.Fun); inner != nil {
				if base := c.genericBaseRef(a.X); base != nil {
					base.Args = []*typemodel.TypeRef{inner}
					return base
				}
			}
		}
	case metadata.KindIndexList:
		if a.X != nil && len(a.Args) > 0 {
			if inners := c.genericArgRefs(a.Args); len(inners) > 0 {
				if base := c.genericBaseRef(a.X); base != nil {
					base.Args = inners
					return base
				}
			}
		}
	case metadata.KindStar:
		// In a type argument a star is a pointer type. The renderer below
		// reads it as a dereference and returns "", which dropped the
		// argument and left the bare declaration (issue #1223).
		if a.X != nil {
			if elem := c.genericArgRef(a.X); elem != nil {
				return &typemodel.TypeRef{Kind: typemodel.KindPointer, Elem: elem}
			}
		}
	case metadata.KindArrayType:
		// Recurse so a pointer or a nested instantiation under the slice
		// ([]*User, []Page[User]) is built the same way. A fixed-size array
		// stays a slice, as the renderer writes it.
		if a.X != nil {
			if elem := c.genericArgRef(a.X); elem != nil {
				return &typemodel.TypeRef{Kind: typemodel.KindSlice, Elem: elem}
			}
		}
	}
	s := c.callArgToString(a, nil)
	if s == "" {
		return nil
	}
	return typemodel.Parse(s)
}

// genericBaseRef parses a generic base expression to its named core with the
// declared type-parameter brackets dropped (the concrete arguments replace
// them).
func (c *ContextProviderImpl) genericBaseRef(a *metadata.CallArgument) *typemodel.TypeRef {
	s := c.callArgToString(a, nil)
	if s == "" {
		return nil
	}
	base := typemodel.Parse(s).Core()
	if base == nil || base.Name == "" {
		return nil
	}
	base.Args = nil
	return base
}

// DefaultPackageName returns the default package name for an package path (last non-version segment)
func DefaultPackageName(pkgPath string) string {
	parts := strings.Split(pkgPath, "/")
	if len(parts) == 0 {
		return ""
	}
	last := parts[len(parts)-1]
	// If last is a version (e.g., v5), use the one before it
	if len(parts) > 1 && strings.HasPrefix(last, "v") && len(last) > 1 && last[1] >= '0' && last[1] <= '9' {
		return pkgPath[:len(pkgPath)-len(last)-1]
	}
	return pkgPath
}

// builtinPassThrough reports whether ref is a builtin type shape the argument
// renderer returns verbatim: a map, or a builtin name that is bare, one
// pointer deep, or a slice of either ([]byte, []*int, *string, error, any). An
// interface written in place has no package either.
// Deeper wrappers (**T, [][]T) and package-qualified names are not builtins.
func builtinPassThrough(ref *typemodel.TypeRef) bool {
	if ref == nil {
		return false
	}
	if ref.Kind == typemodel.KindMap {
		return true
	}
	inner := ref
	if inner.Kind == typemodel.KindSlice {
		inner = inner.Elem
	}
	if inner != nil && inner.Kind == typemodel.KindPointer {
		inner = inner.Elem
	}
	if inner == nil || inner.Kind != typemodel.KindNamed || inner.Pkg != "" || len(inner.Args) > 0 {
		return false
	}
	switch inner.Name {
	case "string", "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64",
		"float32", "float64", "bool", "byte", "rune",
		"error", "interface{}", "any":
		return true
	}
	return inner.IsInterfaceLiteral()
}

// strPtr returns a pointer to the given string (helper for separator passing)
func strPtr(s string) *string { return &s }

// declaredValue returns what a declared name HOLDS, and reports false when the
// declaration does not settle it.
//
// Variable.Value is the initializer rendered, which is a value only when the
// initializer was one. Returning it regardless put a rendered Go expression
// into the document as a parameter name:
//
//	var AuthUser = key("REVERSE_PROXY_AUTHENTICATION_USER").MustString("X-WEBAUTH-USER")
//	req.Header.Get(AuthUser)
//
//	name: func(s string) setting.k(REVERSE_PROXY_AUTHENTICATION_USER).MustString(X-WEBAUTH-USER)
//
// — a header no client can send, and the same class of defect as rendering an
// argument as a path (issue #461). On gitea that expression rendered empty,
// producing a parameter with no name at all, which is where issue #452 started.
//
// A value whose initializer is a call, a binary expression or another name is
// NOT resolved from its rendering. It may well be knowable — `"X-" + "Joined"`
// is — but the flattened rendering is not the place to learn it, and a wrong
// name is worse than an absent parameter (golden rule #7). go/types is: a
// constant expression, const or var, carries the value it evaluated
// (Variable.ComputedValue).
func (c *ContextProviderImpl) declaredValue(variable *metadata.Variable) (string, bool) {
	// A string constant's value as go/types evaluated it, first. Read through
	// StringVal it is exact: not String(), which TRUNCATES past 72 characters
	// and appends "..." — on gitea that silently shortened a 76-character route
	// const and moved a whole endpoint to a path no client could call:
	//
	//	/_apis/…/steps/{step_index}/summary  ->  /_apis/…/steps/{step_index}...
	//
	// Nor the rendered literal, which metadata records with its outer quotes
	// trimmed and its escapes left as written: `const link = "</items>;
	// rel=\"next\""` renders as `</items>; rel=\"next\` (issue #363).
	if cv, ok := variable.ComputedValue.(constant.Value); ok && cv.Kind() == constant.String {
		return constant.StringVal(cv), true
	}
	// Without a computed value, the rendering is what there is.
	switch c.GetString(variable.ValueKind) {
	case metadata.KindLiteral:
		return literalValue(c.GetString(variable.Value)), true
	}
	// A computed constant — `A + B`, an iota — has no literal to read, and
	// go/types has already evaluated it. StringVal unquotes a string constant
	// exactly; anything else formats as itself.
	if variable.ComputedValue != nil {
		return computedValueString(variable.ComputedValue), true
	}
	switch c.GetString(variable.ValueKind) {
	case "":
		// Metadata written before ValueKind existed, where the rendering is all
		// there is. Kept resolving rather than regressing every deserialised
		// metadata.yaml at once.
		return strings.Trim(c.GetString(variable.Value), "\""), true
	}
	return "", false
}

// computedValueString renders a constant go/types evaluated.
//
// NOT via %v: a go/constant formats through String(), which truncates past 72
// characters and appends "..." — a silent corruption for anything long, and
// route paths and header names are exactly the long strings this resolves.
// StringVal returns a string constant's value in full and unquoted;
// ExactString covers the numeric and boolean forms without truncating.
func computedValueString(v any) string {
	if cv, ok := v.(constant.Value); ok {
		if cv.Kind() == constant.String {
			return constant.StringVal(cv)
		}
		return cv.ExactString()
	}
	// A deserialised metadata.yaml carries it as a plain value.
	return strings.Trim(fmt.Sprintf("%v", v), "\"")
}
