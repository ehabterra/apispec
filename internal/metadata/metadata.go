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
	"github.com/ehabterra/apispec/internal/guard"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"hash/fnv"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/tools/go/types/typeutil"

	"github.com/ehabterra/apispec/internal/typemodel"
)

const MainFunc = "main"

// InitFunc is a package initializer's name. Like main it runs without a caller,
// so the facts other functions get recorded through the edge that calls them
// are recorded for it directly (issue #580).
const InitFunc = "init"

// initSep separates a package's later init functions from their ordinal:
// `init#1`, `init#2`. No Go identifier contains it, so no declared function can
// collide with one, and no identity format uses it as a separator.
const initSep = "#"

// IsPackageInit reports whether a recorded function name is one of its
// package's init functions (see declName).
func IsPackageInit(name string) bool {
	return name == InitFunc || strings.HasPrefix(name, InitFunc+initSep)
}

// isEntryFunc reports whether a function runs without anything in the program
// calling it: main, or a package init. A method may be named init and is
// called like any other function.
func isEntryFunc(name, recv string) bool {
	return name == MainFunc || (IsPackageInit(name) && recv == "")
}

// buildInitNames numbers every package's init functions after the first, in
// sorted file order and then declaration order, so the numbering is the same
// on every run (golden rule #1).
//
// A package may declare any number of init functions, even in one file, and
// they used to be recorded under one name. Their assignments then shared one
// key, so `g := r.Group("/alpha")` in one init and `g := r.Group("/beta")` in
// another documented both groups' routes under whichever came last; one file's
// Functions entry kept only its last init (review of #583). The first keeps
// the plain name, so the common one-init package is recorded as before.
func buildInitNames(pkgs map[string]map[string]*ast.File) map[*ast.FuncDecl]string {
	names := map[*ast.FuncDecl]string{}
	for _, pkgName := range slices.Sorted(maps.Keys(pkgs)) {
		files := pkgs[pkgName]
		n := 0
		for _, fileName := range slices.Sorted(maps.Keys(files)) {
			for _, decl := range files[fileName].Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv != nil || fn.Name.Name != InitFunc {
					continue
				}
				if n > 0 {
					names[fn] = InitFunc + initSep + strconv.Itoa(n)
				}
				n++
			}
		}
	}
	return names
}

// declName is the name a function declaration is recorded under: its own,
// except for a package's later init functions (see buildInitNames).
func (m *Metadata) declName(fn *ast.FuncDecl) string {
	if m == nil {
		return fn.Name.Name
	}
	if name, ok := m.initNames[fn]; ok {
		return name
	}
	return fn.Name.Name
}

// CallIdentifierType represents different types of identifiers used in the call graph
type CallIdentifierType int

const (
	// BaseID - Function/method name with package, no position or generics
	BaseID CallIdentifierType = iota
	// GenericID - Includes generic type parameters but no position
	GenericID
	// InstanceID - Includes position and generic type parameters for specific call instances
	InstanceID
)

// CallIdentifier manages different identifier formats for calls
type CallIdentifier struct {
	generics map[string]string
	// Performance optimization: cache for different ID types
	idCache map[CallIdentifierType]string

	pkg      string
	name     string
	recvType string
	position string
}

// DeclaredReceiver is a receiver's type without type parameters or arguments:
// `G` for `G[T]` and `G[int]`. A method of a generic type is one function, but
// its declaration renders the receiver with parameters of its own and a call
// without them or with its arguments. An ID holding what each one wrote kept
// the calls in the body apart from the calls to it (issue #869), and StripToBase
// cut it at the bracket, before the method's name. A receiver is always a named
// type, so the first bracket opens its list.
func DeclaredReceiver(recvType string) string {
	declared, _, _ := strings.Cut(recvType, "[")
	return declared
}

func NewCallIdentifier(pkg, name, recvType, position string, generics map[string]string) *CallIdentifier {
	return &CallIdentifier{
		pkg:      pkg,
		name:     name,
		recvType: DeclaredReceiver(recvType),
		position: position,
		generics: generics,
		idCache:  make(map[CallIdentifierType]string),
	}
}

// ID returns the identifier based on the specified type
func (ci *CallIdentifier) ID(idType CallIdentifierType) string {
	// Check cache first for performance optimization
	if cached, exists := ci.idCache[idType]; exists {
		return cached
	}

	var base string

	// Build base identifier
	if ci.recvType != "" {
		if strings.HasPrefix(ci.recvType, "*") {
			base = fmt.Sprintf("%s.%s.%s", ci.pkg, ci.recvType[1:], ci.name)
		} else {
			base = fmt.Sprintf("%s.%s.%s", ci.pkg, ci.recvType, ci.name)
		}
	} else {
		base = fmt.Sprintf("%s.%s", ci.pkg, ci.name)
	}
	base = strings.TrimPrefix(base, "*")

	var result string
	switch idType {
	case BaseID:
		result = base
	case GenericID:
		// Include generics but no position
		if len(ci.generics) > 0 {
			var genericParts []string
			for param, concrete := range ci.generics {
				genericParts = append(genericParts, fmt.Sprintf("%s=%s", param, concrete))
			}
			slices.Sort(genericParts)
			result = fmt.Sprintf("%s[%s]", base, strings.Join(genericParts, ","))
		} else {
			result = base
		}
	case InstanceID:
		// Include generics and position for instance identification
		var parts []string
		parts = append(parts, base)

		if len(ci.generics) > 0 {
			var genericParts []string
			for param, concrete := range ci.generics {
				genericParts = append(genericParts, fmt.Sprintf("%s=%s", param, concrete))
			}
			slices.Sort(genericParts)
			parts = append(parts, fmt.Sprintf("[%s]", strings.Join(genericParts, ",")))
		}

		if ci.position != "" {
			parts = append(parts, fmt.Sprintf("@%s", ci.position))
		}

		result = strings.Join(parts, "")
		result = strings.TrimPrefix(result, "*")
	default:
		result = base
	}

	// Cache the result for future lookups
	ci.idCache[idType] = result
	return result
}

// Helper function to strip ID to base format
func StripToBase(id string) string {
	callerID := id
	idIndex := strings.IndexAny(id, "@[")

	if idIndex >= 0 {
		callerID = id[:idIndex]
	}
	return callerID
}

// GenerateMetadata extracts all metadata and call graph info
func GenerateMetadata(pkgs map[string]map[string]*ast.File, fileToInfo map[*ast.File]*types.Info, importPaths map[string]string, fset *token.FileSet) *Metadata {
	return GenerateMetadataWithLogger(pkgs, fileToInfo, importPaths, fset, nil, "", "")
}

// VerboseLogger is the cross-cutting logging contract for the analyzer
// pipeline. Printf/Println/Print are progress-style entries gated on a
// verbose flag in the implementation. Warnf is for conditions the consumer
// likely wants to see regardless of verbosity — limit truncations, suspect
// inputs, recoverable extraction failures.
type VerboseLogger interface {
	Printf(format string, args ...any)
	Println(args ...any)
	Print(args ...any)
	Warnf(format string, args ...any)
}

// modulePath, when non-empty, is the authoritative module path (read from
// go.mod by the caller). It's preferred over inferring the path from import
// paths, which is only a heuristic and mis-detects when third-party packages
// are analyzed alongside the project (see the inference block below).
func GenerateMetadataWithLogger(pkgs map[string]map[string]*ast.File, fileToInfo map[*ast.File]*types.Info, importPaths map[string]string, fset *token.FileSet, logger VerboseLogger, modulePath, moduleDir string) *Metadata {
	return GenerateMetadataGuarded(pkgs, fileToInfo, importPaths, fset, logger, modulePath, moduleDir, nil)
}

// GenerateMetadataGuarded is GenerateMetadataWithLogger inside a run that has a
// guard. The metadata keeps it, so the layers that read the metadata poll it
// too.
func GenerateMetadataGuarded(pkgs map[string]map[string]*ast.File, fileToInfo map[*ast.File]*types.Info, importPaths map[string]string, fset *token.FileSet, logger VerboseLogger, modulePath, moduleDir string, run *guard.Guard) *Metadata {
	funcMap := BuildFuncMap(pkgs)

	if logger != nil {
		logger.Println("funcMap Count:", len(funcMap))
	}
	if logger != nil {
		logger.Printf("Processing %d packages...\n", len(pkgs))
	}

	// Determine the current module path. Prefer the authoritative value the
	// caller read from go.mod; only infer it from import paths as a fallback.
	currentModulePath := modulePath
	var packagePaths []string

	// Collect all unique package paths in stable order: importPaths is a map,
	// so ranging it directly would make the fallback module-path inference
	// below depend on iteration order.
	pathSet := make(map[string]bool)
	for _, fileName := range slices.Sorted(maps.Keys(importPaths)) {
		importPath := importPaths[fileName]
		if !pathSet[importPath] {
			pathSet[importPath] = true
			packagePaths = append(packagePaths, importPath)
		}
	}

	// Fallback: infer the module path as the longest common prefix among all
	// package paths. This is heuristic — when third-party deps are analyzed
	// too, the common prefix can collapse (e.g. to "github.com/"), which
	// misclassifies project vs library packages. Hence go.mod is preferred.
	if currentModulePath == "" && len(packagePaths) > 0 {
		currentModulePath = packagePaths[0]
		for _, path := range packagePaths[1:] {
			// Find common prefix
			commonPrefix := ""
			minLen := min(len(path), len(currentModulePath))

			for i := range minLen {
				if currentModulePath[i] != path[i] {
					break
				}
				commonPrefix += string(currentModulePath[i])
			}
			// If we found a common prefix, use it
			if commonPrefix != "" && strings.Contains(commonPrefix, "/") {
				currentModulePath = commonPrefix
			} else {
				// If no common prefix, try to find a reasonable module path
				// Look for the shortest path that contains a domain
				if strings.Contains(path, ".") && (currentModulePath == "" || len(path) < len(currentModulePath)) {
					// Extract the module part (everything before the first internal/ or pkg/ or cmd/)
					parts := strings.Split(path, "/")
					for i, part := range parts {
						if part == "internal" || part == "pkg" || part == "cmd" {
							currentModulePath = strings.Join(parts[:i], "/")
							break
						}
					}
					if currentModulePath == "" {
						currentModulePath = path
					}
				}
			}
		}
	}

	metadata := &Metadata{
		StringPool: NewStringPool(),
		Packages:   make(map[string]*Package),
		CallGraph:  make([]CallGraphEdge, 0),

		ParentFunctions: make(map[string][]*CallGraphEdge),
		stringLists:     map[PackageVar][]string{},
		listWrites:      map[PackageVar]bool{},

		// Initialize performance optimization caches
		traceVariableCache: make(map[string]TraceVariableResult),

		// Set the current module path
		CurrentModulePath: currentModulePath,

		// Where the module lives, so a closure's identity can be stated relative
		// to it rather than to this machine (issue #216).
		moduleDir: moduleDir,

		// External-type facts discovered during the type walk.
		ExternalTypes: make(map[string]ExternalTypeFact),
	}
	metadata.StringPool.guard = run

	// Process packages and files in sorted order: both maps' iteration order
	// would otherwise decide string-pool interning order (and therefore the
	// entire serialized metadata) per run.
	sortedPkgNames := slices.Sorted(maps.Keys(pkgs))
	metadata.initNames = buildInitNames(pkgs)
	// Before anything is recorded: every rendering of a call asks for its callee.
	for _, files := range pkgs {
		for _, file := range files {
			run.Check()
			recordLocalCallees(file, fileToInfo[file], metadata)
		}
	}
	metadata.indexGenericReceivers(pkgs, fileToInfo)
	metadata.recordSentRequests(pkgs, fileToInfo, fset)
	metadata.recordFuncValueUses(pkgs, fileToInfo, fset)
	metadata.recordValueUses(pkgs, fileToInfo, fset)
	for _, pkgName := range sortedPkgNames {
		files := pkgs[pkgName]
		sortedFileNames := slices.Sorted(maps.Keys(files))
		pkg := &Package{
			Files: make(map[string]*File),
		}
		// The declared name comes from the source itself (`package thing`), so
		// it is a fact rather than a convention read off the path. Every file
		// of a package declares the same one, so the first sorted file settles
		// it deterministically.
		for _, fileName := range sortedFileNames {
			if f := files[fileName]; f != nil && f.Name != nil {
				pkg.Name = metadata.StringPool.Get(f.Name.Name)
				break
			}
		}

		// Collect methods for types
		allTypeMethods := make(map[string][]Method)
		allTypes := make(map[string]*Type)

		// First pass: collect all methods
		for _, fileName := range sortedFileNames {
			run.At("file " + fileName)
			run.Check()
			file := files[fileName]
			info := fileToInfo[file]
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
					continue
				}
				recvType := getTypeName(fn.Recv.List[0].Type, info)

				// Extract type parameter names for generics
				typeParams := []string{}
				if fn.Type != nil && fn.Type.TypeParams != nil {
					for _, tparam := range fn.Type.TypeParams.List {
						for _, name := range tparam.Names {
							typeParams = append(typeParams, name.Name)
						}
					}
				}

				// Extract return value origins (#192: all returns + max-arity)
				returnVars, allReturns := extractReturns(fn.Body, info, pkgName, fset, metadata)

				// Use funcMap to get callee function declaration
				var assignmentsInFunc = make(map[string][]Assignment)
				seenLiterals := map[*ast.CompositeLit]bool{}
				params := paramObjects(fn, info)
				ifaceVars := interfaceVars(fn, info, fset)

				ast.Inspect(fn, func(nd ast.Node) bool {
					addLiteralFieldStores(nd, seenLiterals, assignmentsInFunc, info, pkgName, fset, metadata)
					switch expr := nd.(type) {
					case *ast.DeclStmt:
						for _, synth := range declAssigns(expr) {
							if !declaresInterfaceVar(synth, info) {
								continue
							}
							if ifaceVars == nil {
								ifaceVars = &InterfaceVars{}
							}
							if ifaceVars.Decls == nil {
								ifaceVars.Decls = map[string][]Assignment{}
							}
							for _, assign := range processAssignment(synth, file, info, pkgName, fset, fileToInfo, funcMap, metadata) {
								varName := metadata.StringPool.GetString(assign.VariableName)
								ifaceVars.Decls[varName] = append(ifaceVars.Decls[varName], assign)
							}
						}
					case *ast.AssignStmt:
						assignments := processAssignment(expr, file, info, pkgName, fset, fileToInfo, funcMap, metadata)
						markShadowWrites(expr, info, params, assignments, metadata)
						markDeclWrites(expr, info, assignments, metadata)
						for _, assign := range assignments {
							varName := metadata.StringPool.GetString(assign.VariableName)
							assignmentsInFunc[varName] = append(assignmentsInFunc[varName], assign)
						}
					}
					return true
				})

				m := Method{
					Name:          metadata.StringPool.Get(fn.Name.Name),
					Receiver:      metadata.StringPool.Get(recvType),
					Signature:     *ExprToCallArgument(fn.Type, info, pkgName, fset, metadata),
					Position:      metadata.funcPositionIndex(fn, fset),
					Scope:         metadata.StringPool.Get(getScope(fn.Name.Name)),
					Comments:      metadata.StringPool.Get(getComments(fn)),
					AssignmentMap: assignmentsInFunc,
					TypeParams:    typeParams,
					ReturnVars:    returnVars,
					Returns:       allReturns,
					NakedReturn:   hasNakedReturn(fn),
					ResultDefer:   hasResultDefer(fn),
					Filename:      metadata.StringPool.Get(fileName),
					Dispatch:      detectBodyDispatch(fn.Body, info, fset, metadata),
					EndLine:       bodyEndLine(fn, fset),
					Blocks:        collectBlocks(fn.Body, fset, info),
				}
				if names := fn.Recv.List[0].Names; len(names) == 1 && names[0].Name != "_" {
					m.RecvName = names[0].Name
				}
				m.AddressedParams = addressedParams(fn, info)
				m.SteppedParams = steppedParams(fn, info)
				m.AddressedLocals = addressedLocals(fn, info)
				m.ShadowedParams = shadowedParams(fn, info)
				m.InterfaceVars = ifaceVars
				m.ShadowDecls = shadowDecls(fn, info, params, pkgName, fset, metadata)
				m.SliceStores = sliceStores(fn, info, params, pkgName, fset, metadata)
				m.SharedElements = sharedElements(fn, info)
				m.LocalDecls = localDecls(fn, info)
				m.NilAtCalls = nilAtCalls(fn, info, fset, metadata)
				m.LiteralVars = literalVars(fn, info, params, pkgName, fset, metadata)
				m.SignatureStr = metadata.StringPool.Get(CallArgToString(&m.Signature))
				allTypeMethods[recvType] = append(allTypeMethods[recvType], m)
			}
		}

		// Second pass: process each file
		for _, fileName := range sortedFileNames {
			run.At("file " + fileName)
			run.Check()
			file := files[fileName]
			info := fileToInfo[file]
			fullPath := buildFullPath(importPaths[pkgName], fileName)

			// Heuristic pre-sizing to reduce reallocations on large files
			declsCount := len(file.Decls)
			importsCount := len(file.Imports)
			f := &File{
				Types:           make(map[string]*Type),
				Functions:       make(map[string]*Function, declsCount),
				Variables:       make(map[string]*Variable, declsCount),
				StructInstances: make([]StructInstance, 0, declsCount/4),
				Imports:         make(map[int]int, importsCount),
			}

			// Collect constants for this file
			constMap := collectConstants(file, info, pkgName, fset, metadata)

			// Process types
			processTypes(file, info, pkgName, fset, f, allTypeMethods, allTypes, metadata)

			// Register synthetic types for inline anonymous-struct local
			// vars before any expression walk runs handleIdent — otherwise
			// the synthetic key handleIdent emits would point at nothing.
			processLocalAnonymousStructs(file, info, pkgName, fset, f, metadata)

			// Process functions
			processFunctions(file, info, pkgName, fset, f, fileToInfo, funcMap, metadata)

			// Record the method dispatch of function literals, which have no
			// Function record of their own (issue #382). Whole-file, so a
			// closure registered inside a method is covered too.
			detectLitDispatch(file, info, pkgName, fset, metadata)
			recordMethodSpans(file, info, fset, metadata)

			// Process variables and constants
			processVariables(file, info, pkgName, fset, f, metadata)

			// Whole-file, not per function body: an address taken in a
			// package-level initializer (`var p = &name`) or function literal
			// is handed out just the same.
			recordAddressedVars(file, info, metadata)

			// A package-level function literal has no Function record, so the
			// AssignmentMap that holds every other write to a package
			// variable never sees its body (issue #801).
			recordInitializerWrites(file, info, metadata)
			recordNonAssignWrites(file, info, metadata)
			recordStringLists(file, info, metadata)
			recordRequestIndexReads(file, info, pkgName, fset, metadata)

			// Process struct instances and assignments
			processStructInstances(file, info, pkgName, fset, f, constMap, metadata)

			// Process imports
			processImports(file, metadata, f)

			pkg.Types = allTypes
			pkg.Files[fullPath] = f
		}

		metadata.Packages[pkgName] = pkg
	}

	// Analyze interface implementations
	analyzeInterfaceImplementations(metadata.Packages, metadata.StringPool)
	// …then the ones declared outside the analyzed set (stdlib), which the pass
	// above structurally cannot see — issue #178.
	analyzeExternalInterfaceImplementations(pkgs, fileToInfo, metadata)

	if logger != nil {
		logger.Println("Building call graph...")
	}
	// Build the call graph in a stable package order: pkgs is a map, so ranging
	// it directly makes the CallGraph edge order (and therefore roots, traversal
	// order, and the whole generated spec) differ between runs.
	metadata.declared = declaredFuncs(pkgs, fileToInfo)
	metadata.emptyVars = emptyVars(pkgs, fileToInfo)
	for _, pkgName := range sortedPkgNames {
		// Build call graph
		buildCallGraph(pkgs[pkgName], pkgs, pkgName, fileToInfo, fset, funcMap, metadata)
	}
	if logger != nil {
		logger.Printf("Call graph built with %d edges\n", len(metadata.CallGraph))
	}
	metadata.declared, metadata.emptyVars = nil, nil

	metadata.BuildCallGraphMaps()
	metadata.dropRecordable()

	roots := metadata.CallGraphRoots()
	walked := make(map[*CallGraphEdge]bool, len(metadata.CallGraph))
	// copied holds the instances already made below. Two generic functions that
	// call each other (`walk[T]` and `visit[K]`) would each copy the other's call
	// again for every copy entered, without end.
	copied := map[[2]string]bool{}
	for _, edge := range roots {
		metadata.TraverseCallerChildren(edge, walked, func(parent, child *CallGraphEdge) {
			if len(parent.TypeParamMap) > 0 && len(child.TypeParamMap) > 0 {
				missing := false
				for k := range parent.TypeParamMap {
					if _, ok := child.TypeParamMap[k]; !ok {
						missing = true
						break
					}
				}

				if missing {
					newChild := *child
					newChild.InstanceOf = child
					newChild.TypeParamMap = map[string]string{}

					maps.Copy(newChild.TypeParamMap, child.TypeParamMap)
					// Add parent types
					maps.Copy(newChild.TypeParamMap, parent.TypeParamMap)

					// Reset id
					newChild.Caller.identifier = nil
					newChild.Caller.Edge = &newChild
					newChild.Caller.buildIdentifier()

					newChild.Callee.identifier = nil
					newChild.Callee.Edge = &newChild
					newChild.Callee.buildIdentifier()

					instance := [2]string{newChild.Caller.identifier.ID(InstanceID), newChild.Callee.identifier.ID(InstanceID)}
					if copied[instance] {
						return
					}
					copied[instance] = true

					metadata.CallGraph = append(metadata.CallGraph, newChild)
					metadata.Callers[newChild.Caller.identifier.ID(BaseID)] = append(metadata.Callers[newChild.Caller.identifier.ID(BaseID)], &newChild)
				}
			}
		})
	}

	if metadata.calleeIndexEdges != len(metadata.CallGraph) {
		metadata.indexCalleesByNamePkg()
	}

	// Process function return types to fill ResolvedType
	metadata.ProcessFunctionReturnTypes()

	metadata.releaseGenerationCaches()
	return metadata
}

// releaseGenerationCaches drops the memos that only generation can consult.
//
// All are keyed by values that exist only while the packages are loaded — a
// go/types Type or object, a token.Pos of the FileSet being walked, a syntax
// node — so no lookup can reach them once generation returns. They are not
// merely dead weight, either: typeStrCache's keys are the go/types graph itself, so holding it kept every
// loaded package's types (export data included) alive through the whole spec
// stage, which is where the run peaks. On a large service that was ~70 MB of
// live heap, about twice that in RSS, for nothing (issue #742). The first two
// memos rebuild on demand, so a later call with types in hand still works. The
// uses index is keyed by a file's types.Info, which is the same graph.
func (m *Metadata) releaseGenerationCaches() {
	m.typeStrMutex.Lock()
	m.typeStrCache = nil
	m.typeStrMutex.Unlock()
	m.posMutex.Lock()
	m.posCache = nil
	m.posMutex.Unlock()
	m.localCallees = nil
	m.localCalleeAlts = nil
	m.onlyCalled = nil
	// Keyed by syntax files and holding go/types variables: left in place it kept
	// every package's syntax and types alive through the spec stage.
	m.funcFactsByFile.Clear()
	m.recvTypeParams = nil
	m.genericRecvVars = nil
	m.uses = nil
	m.writes = nil
}

// BuildAssignmentRelationships builds assignment relationships for all call graph edges
func (m *Metadata) BuildAssignmentRelationships() map[AssignmentKey]*AssignmentLink {
	relationships := make(map[AssignmentKey]*AssignmentLink)

	for i := range m.CallGraph {
		m.Guard().Check()
		edge := &m.CallGraph[i]

		callerName := m.StringPool.GetString(edge.Caller.Name)
		callerPkg := m.StringPool.GetString(edge.Caller.Pkg)

		// Get root assignments. Sorted: relationships[akey] is last-write-wins,
		// so two files contributing the same key would resolve by map order.
		for _, file := range m.SortedFiles(callerPkg) {
			if fn, ok := file.Functions[callerName]; ok && isEntryFunc(callerName, m.StringPool.GetString(edge.Caller.RecvType)) {
				for recvVarName, assigns := range fn.AssignmentMap {
					assignment := assigns[len(assigns)-1]

					if edge.CalleeRecvVarName != recvVarName {
						continue
					}

					akey := AssignmentKey{
						Name:      recvVarName,
						Pkg:       callerPkg,
						Type:      m.StringPool.GetString(assignment.ConcreteType),
						Container: callerName,
					}

					relationships[akey] = &AssignmentLink{
						AssignmentKey: akey,
						Assignment:    &assignment,
						Edge:          edge,
					}
				}
			}
		}

		// Process assignments for this edge. An entry function's edge carries
		// the caller-scope assignment its call feeds (`same := Same()` in main)
		// beside the callee body's own, under the same name when the factory
		// builds its result in a local called `same` too. The two are different
		// variables, so each scope's latest assignment is linked on its own:
		// taking the latest of the merged list kept only the caller's and lost
		// the callee's (issue #628).
		for recvVarName, assigns := range edge.AssignmentMap {
			callerIdx, calleeIdx := -1, -1
			for i := range assigns {
				if m.inCallerScope(edge, &assigns[i]) {
					callerIdx = i
				} else {
					calleeIdx = i
				}
			}
			// The two keys differ by Container; callee scope goes first, as
			// the walk records it first.
			for _, idx := range [2]int{calleeIdx, callerIdx} {
				if idx < 0 {
					continue
				}
				assignment := assigns[idx]
				akey := AssignmentKey{
					Name:      recvVarName,
					Pkg:       m.StringPool.GetString(assignment.Pkg),
					Type:      m.StringPool.GetString(assignment.ConcreteType),
					Container: m.StringPool.GetString(assignment.Func),
				}
				assignmentEdge, storedParam := m.assignmentProducer(edge, recvVarName, &assignment, idx == callerIdx)
				if assignmentEdge == nil {
					continue
				}
				relationships[akey] = &AssignmentLink{
					AssignmentKey: akey,
					Assignment:    &assignment,
					Edge:          assignmentEdge,
					StoredParam:   storedParam,
				}
			}
		}
	}

	return relationships
}

// inCallerScope reports whether an assignment recorded on edge was written in
// the edge's caller rather than in the callee's body. Only an entry function's
// edges record such assignments — the one the call's result is assigned in —
// so a callee that merely shares its caller's name (`Routes` calling
// `web.Routes`) keeps its body's assignments in the callee scope. A call to
// itself has one scope on both sides, which the callee-body lookup searches.
func (m *Metadata) inCallerScope(edge *CallGraphEdge, a *Assignment) bool {
	if a.Func != edge.Caller.Name {
		return false
	}
	if edge.Caller.Name == edge.Callee.Name && edge.Caller.Pkg == edge.Callee.Pkg && edge.Caller.RecvType == edge.Callee.RecvType {
		return false
	}
	return isEntryFunc(m.StringPool.GetString(edge.Caller.Name), m.StringPool.GetString(edge.Caller.RecvType))
}

// assignmentProducer returns the call whose result the variable holds, or nil
// when there is none.
//
// For an assignment in the callee's body that is a call in that body assigned
// to the variable. For an assignment in the CALLER's own scope — how `main`'s
// `g := r.Group(…)` is recorded on the producing edge — it is edge itself, and
// never a call in the callee's body: a factory that builds its result in a
// local named like the caller's variable (`same := chi.NewRouter()` inside
// `Same()`, `same := Same()` in main) has a call assigned to that name, but it
// is a different variable. Linking the caller's `same` to it gave a router
// mounted from the variable no routes beneath it, so they lost the mount
// prefix (issue #628).
//
// An assignment that stores one of the callee's own parameters is linked to edge
// as the invocation that passed the value, and storedParam names the parameter:
// of everything the call was given, only that argument is the value (#1060).
//
// Anything else has no producer and is left out. A variable assigned inside
// the callee with no call behind it (`x := &T{…}`, `folder := frm.Folder`,
// `counts[k] += 1`) used to fall back to edge too, which is the invocation of
// the function it is written in. For a handler closure that function is the
// route REGISTRATION (`UploadToService(router)`), so any argument reading the
// variable expanded every route it registers beneath itself — other handlers'
// redirects, rate limiters and query parameters documented as this one's
// (issue #550).
func (m *Metadata) assignmentProducer(edge *CallGraphEdge, name string, a *Assignment, callerScope bool) (producer *CallGraphEdge, storedParam string) {
	if callerScope {
		return edge, ""
	}
	for _, nested := range m.Callers[edge.Callee.BaseID()] {
		if nested.CalleeRecvVarName == name && (producer == nil || m.continuesChain(producer, nested)) {
			producer = nested
		}
	}
	if producer != nil {
		return producer, ""
	}
	if m.storesBoundParameter(edge, a) {
		return edge, a.Value.GetName()
	}
	return nil, ""
}

// storesBoundParameter reports whether an assignment in the body of the
// function edge invokes stores exactly one of that function's parameters, and
// edge binds that parameter to an argument. The stored value then IS the
// argument, so edge is its producer, and following it reaches the call that
// built the value:
//
//	app := NewApp(WithOpt(OptAPI()))            // WithOpt returns func(a) { a.opt = r }
//	app.SetSet(SetAPI())                        // func (a *App) SetSet(r Router) { a.set = r }
//	root.Mount("/opt", a.opt)                   // a.opt is OptAPI()'s router
//
// This is the one callee-body shape the rule above must keep: without it a
// router stored in a struct field — the functional-options and setter styles —
// has no producer, and every route it registers loses its mount prefix. A value
// merely DERIVED from a parameter (`r.URL.Path`) is not the argument and stays
// unlinked (issue #550). A handler closure's `r` is bound by the framework, not
// by the registration that edge is, and can share an outer parameter's name
// only by shadowing it, which the declared type tells apart.
func (m *Metadata) storesBoundParameter(edge *CallGraphEdge, a *Assignment) bool {
	v := &a.Value
	if v.GetKind() != KindIdent {
		return false
	}
	name := v.GetName()
	if _, bound := edge.ParamArgMap[name]; !bound {
		return false
	}
	for _, p := range m.calleeParams(edge) {
		if p != nil && p.GetName() == name {
			return sameDeclaredType(m.TypeRefOf(p.Type), m.TypeRefOf(v.Type))
		}
	}
	return false
}

// sameDeclaredType reports whether two references name the same type. A
// signature records a parameter's type as written in its declaration
// (`Router`), while an identifier's type is package-qualified
// (`github.com/go-chi/chi/v5.Router`), so a package is compared only when both
// sides state one; shape and name must always agree.
func sameDeclaredType(a, b *typemodel.TypeRef) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Kind != b.Kind || a.Name != b.Name || len(a.Args) != len(b.Args) {
		return false
	}
	if a.Pkg != "" && b.Pkg != "" && a.Pkg != b.Pkg {
		return false
	}
	for i := range a.Args {
		if !sameDeclaredType(a.Args[i], b.Args[i]) {
			return false
		}
	}
	if (a.Key != nil || b.Key != nil) && !sameDeclaredType(a.Key, b.Key) {
		return false
	}
	if a.Elem != nil || b.Elem != nil {
		return sameDeclaredType(a.Elem, b.Elem)
	}
	return true
}

// calleeParams returns the declared parameters of the function or method edge
// invokes, or nil when its declaration is not in the analyzed packages.
func (m *Metadata) calleeParams(edge *CallGraphEdge) []*CallArgument {
	pkg := m.StringPool.GetString(edge.Callee.Pkg)
	name := m.StringPool.GetString(edge.Callee.Name)
	if edge.Callee.RecvType <= 0 || m.StringPool.GetString(edge.Callee.RecvType) == "" {
		if fn := m.FunctionInPackage(pkg, name); fn != nil {
			return fn.Signature.Args
		}
		return nil
	}
	recv := m.TypeRefOf(edge.Callee.RecvType)
	for recv != nil && recv.Kind == typemodel.KindPointer {
		recv = recv.Elem
	}
	if recv == nil {
		return nil
	}
	t := m.TypeInPackage(pkg, recv.Name)
	if t == nil {
		return nil
	}
	for i := range t.Methods {
		if m.StringPool.GetString(t.Methods[i].Name) == name {
			return t.Methods[i].Signature.Args
		}
	}
	return nil
}

// GetAssignmentRelationships returns the cached assignment relationships
func (m *Metadata) GetAssignmentRelationships() map[AssignmentKey]*AssignmentLink {
	if m.assignmentRelationships == nil {
		m.assignmentRelationships = m.BuildAssignmentRelationships()
	}
	return m.assignmentRelationships
}

// GetWriteLinks returns a link for every write to a variable that is a call,
// each paired with the call at its OWN position: `g = r.Group("/v2")` with the
// Group call written there. GetAssignmentRelationships keeps one link per
// variable, and pairs its last write with the first call that produced any of
// its values, which is exact for a variable written once and not for one written
// again (#1053). That map is what every other consumer reads, unchanged; this is
// for the spec layer's reading of a variable that routing code uses.
func (m *Metadata) GetWriteLinks() []*AssignmentLink {
	if m.writeLinksBuilt {
		return m.writeLinks
	}
	m.writeLinksBuilt = true
	type key struct {
		pos  int
		name string
	}
	links := map[key]*AssignmentLink{}
	add := func(name string, a *Assignment, producer *CallGraphEdge) {
		if producer == nil {
			return
		}
		k := key{a.Position, name}
		if link := links[k]; link != nil {
			if m.continuesChain(link.Edge, producer) {
				link.Edge = producer
			}
			return
		}
		link := &AssignmentLink{
			AssignmentKey: AssignmentKey{
				Name:      name,
				Pkg:       m.StringPool.GetString(a.Pkg),
				Type:      m.StringPool.GetString(a.ConcreteType),
				Container: m.StringPool.GetString(a.Func),
			},
			Assignment: a,
			Edge:       producer,
		}
		links[k] = link
		m.writeLinks = append(m.writeLinks, link)
	}
	for i := range m.CallGraph {
		m.Guard().Check()
		edge := &m.CallGraph[i]
		callerName := m.StringPool.GetString(edge.Caller.Name)
		callerPkg := m.StringPool.GetString(edge.Caller.Pkg)
		// An entry function's own writes.
		if isEntryFunc(callerName, m.StringPool.GetString(edge.Caller.RecvType)) {
			for _, file := range m.SortedFiles(callerPkg) {
				fn, ok := file.Functions[callerName]
				if !ok {
					continue
				}
				for name, assigns := range fn.AssignmentMap {
					if edge.CalleeRecvVarName != name {
						continue
					}
					for j := range assigns {
						if m.writtenByCall(&assigns[j], edge) {
							add(name, &assigns[j], edge)
						}
					}
				}
			}
		}
		for name, assigns := range edge.AssignmentMap {
			for j := range assigns {
				a := &assigns[j]
				if m.inCallerScope(edge, a) {
					if edge.CalleeRecvVarName == name && m.writtenByCall(a, edge) {
						add(name, a, edge)
					}
				} else {
					add(name, a, m.callWritingTo(edge, name, a))
				}
			}
		}
	}
	return m.writeLinks
}

// PassesItself reports whether a write's value is a call that takes the variable
// it writes as an argument, however deep in the call's own arguments.
func PassesItself(v *CallArgument, name string) bool { return passesItself(v, name) }

// passesItself is PassesItself.
func passesItself(v *CallArgument, name string) bool {
	if v == nil || v.GetKind() == KindFuncLit {
		return false
	}
	if v.GetKind() == KindCall {
		for _, a := range v.Args {
			if a != nil && a.GetKind() == KindIdent && a.GetName() == name {
				return true
			}
		}
	}
	return passesItself(v.X, name) || passesItself(v.Fun, name) || slices.ContainsFunc(v.Args, func(a *CallArgument) bool { return passesItself(a, name) })
}

// writtenByCall reports whether the assignment's value is the call edge makes.
func (m *Metadata) writtenByCall(a *Assignment, edge *CallGraphEdge) bool {
	if a.Value.GetKind() != KindCall {
		return false
	}
	pos := a.Value.GetPosition()
	return pos != "" && pos == m.StringPool.GetString(edge.Position)
}

// callWritingTo returns the call in the body of the function edge invokes whose
// result is the value the assignment writes to the variable, or nil.
func (m *Metadata) callWritingTo(edge *CallGraphEdge, name string, a *Assignment) *CallGraphEdge {
	var producer *CallGraphEdge
	for _, nested := range m.Callers[edge.Callee.BaseID()] {
		if nested.CalleeRecvVarName == name && m.writtenByCall(a, nested) && (producer == nil || m.continuesChain(producer, nested)) {
			producer = nested
		}
	}
	return producer
}

// continuesChain reports whether next goes on with the value producer holds.
//
// A statement such as
//
//	s := r.PathPrefix("/p").Subrouter().PathPrefix("/q").Subrouter()
//
// records one edge per call, and every one of them names s as the variable it
// is assigned to; the value s holds is the LAST link, not the first (#1184).
// That holds for a chain of library calls, where each call returns a router
// made from the last.
//
// A chain that STARTS with a project function is another matter: the routes
// live in that function's body, and a library call after it may return the
// same router (`other().With(mw)`) or a new one (`v1(r).Group("/q")`), which
// the metadata cannot tell apart. Those chains keep the older rule, which
// moves on only to a call that has a body of its own, and are left as they
// were (#1215).
//
// Links are matched by the callee's instance identity, which carries the
// selector's position and so tells two calls of one method on one chain apart.
// A pointer comparison would not do: ChainParent is read while the call graph
// is still being built, and the edges the metadata indexes are copies of it.
// Only the receiver chain counts; a call in an ARGUMENT
// (`wrap(r.Group("/a")).Group("/b")`) is not an ancestor of the outer call.
func (m *Metadata) continuesChain(producer, next *CallGraphEdge) bool {
	if next.Position != producer.Position {
		return false
	}
	root := next
	for root.ChainParent != nil {
		root = root.ChainParent
	}
	if m.DeclaredInProject(root) {
		return len(m.Callers[next.Callee.BaseID()]) > 0
	}
	id, own := producer.Callee.InstanceID(), next.Callee.InstanceID()
	continues := false
	for p := next.ChainParent; p != nil; p = p.ChainParent {
		link := p.Callee.InstanceID()
		// Generated code can report a whole chain at one position (//line), and
		// two calls of one method then share an identity. Which of them the
		// variable is linked to could not be told later, so the older link stays.
		if link == own {
			return false
		}
		continues = continues || link == id
	}
	return continues
}

// DeclaredInProject reports whether the function or method edge invokes has a
// declaration in the analysed packages, whatever its body calls: `func id(g) G
// { return g }` makes no call and has none of its own edges, yet it is the
// project's code and not a library's.
func (m *Metadata) DeclaredInProject(edge *CallGraphEdge) bool {
	pkg := m.StringPool.GetString(edge.Callee.Pkg)
	name := m.StringPool.GetString(edge.Callee.Name)
	if len(m.Callers[edge.Callee.BaseID()]) > 0 {
		return true
	}
	if edge.Callee.RecvType <= 0 || m.StringPool.GetString(edge.Callee.RecvType) == "" {
		return m.FunctionInPackage(pkg, name) != nil
	}
	recv := m.TypeRefOf(edge.Callee.RecvType)
	for recv != nil && recv.Kind == typemodel.KindPointer {
		recv = recv.Elem
	}
	if recv == nil {
		return false
	}
	t := m.TypeInPackage(pkg, recv.Name)
	if t == nil {
		return false
	}
	for i := range t.Methods {
		if m.StringPool.GetString(t.Methods[i].Name) == name {
			return true
		}
	}
	return false
}

// BuildFuncMap creates a map of function names to their declarations.
// Method keys carry no package prefix, so cross-package collisions are
// last-writer-wins — iterate in sorted order so the winner is stable per run.
func BuildFuncMap(pkgs map[string]map[string]*ast.File) map[string]*ast.FuncDecl {
	funcMap := make(map[string]*ast.FuncDecl)
	for _, pkgPath := range slices.Sorted(maps.Keys(pkgs)) {
		files := pkgs[pkgPath]
		for _, fileName := range slices.Sorted(maps.Keys(files)) {
			file := files[fileName]
			pkgName := ""
			if file.Name != nil {
				pkgName = file.Name.Name
			}
			ast.Inspect(file, func(n ast.Node) bool {
				// Handle regular functions
				if fn, isFn := n.(*ast.FuncDecl); isFn {
					var key string
					if fn.Recv == nil || len(fn.Recv.List) == 0 {
						// Only for top-level functions, use package prefix if not main
						if pkgName != "" {
							key = pkgPath + "." + fn.Name.Name
						} else {
							key = fn.Name.Name
						}
						funcMap[key] = fn
					} else {
						// For methods, always use TypeName.MethodName (no package prefix)
						var typeName string
						recvType := fn.Recv.List[0].Type
						if starExpr, ok := recvType.(*ast.StarExpr); ok {
							if ident, ok := starExpr.X.(*ast.Ident); ok {
								typeName = ident.Name
							}
						} else if ident, ok := recvType.(*ast.Ident); ok {
							typeName = ident.Name
						}
						if typeName != "" {
							methodKey := pkgPath + "." + typeName + "." + fn.Name.Name
							funcMap[methodKey] = fn
						}
					}
				}
				return true
			})
		}
	}
	return funcMap
}

// buildFullPath creates the full path for a file
func buildFullPath(importPath, fileName string) string {
	if importPath != "" {
		return importPath + "/" + fileName
	}
	return fileName
}

// collectConstants collects all constants from a file
func collectConstants(file *ast.File, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) map[string]string {
	constMap := make(map[string]string)

	for _, decl := range file.Decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok || genDecl.Tok != token.CONST {
			continue
		}

		for _, spec := range genDecl.Specs {
			vspec, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}

			for i, name := range vspec.Names {
				if len(vspec.Values) > i {
					value := CallArgToString(ExprToCallArgument(vspec.Values[i], info, pkgName, fset, meta))
					constMap[name.Name] = value
				}
			}
		}
	}

	return constMap
}

// processTypes processes all type declarations in a file
func processTypes(file *ast.File, info *types.Info, pkgName string, fset *token.FileSet, f *File, allTypeMethods map[string][]Method, allTypes map[string]*Type, metadata *Metadata) {
	for _, decl := range file.Decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok || genDecl.Tok != token.TYPE {
			continue
		}

		for _, spec := range genDecl.Specs {
			if tspec, ok := spec.(*ast.TypeSpec); ok {
				processTypeSpec(tspec, genDecl, info, pkgName, fset, f, allTypeMethods, allTypes, metadata, false)
			}
		}
	}

	// Function-local named types — e.g. `type Login struct{…}` declared inside
	// a handler — are not in file.Decls (they live in function bodies), so the
	// loop above misses them. A request/response bound to such a type would
	// then resolve to a dangling $ref. Walk function bodies to capture them.
	processLocalTypes(file, info, pkgName, fset, f, allTypeMethods, allTypes, metadata)
}

// processTypeSpec records a single type declaration into the file's type table.
// When local is true the spec came from inside a function body; such a type is
// only added if its name isn't already taken by a package-level type in this
// file, so a real package type is never shadowed by a function-local one.
func processTypeSpec(tspec *ast.TypeSpec, decl *ast.GenDecl, info *types.Info, pkgName string, fset *token.FileSet, f *File, allTypeMethods map[string][]Method, allTypes map[string]*Type, metadata *Metadata, local bool) {
	if local {
		if _, exists := f.Types[tspec.Name.Name]; exists {
			return
		}
	}

	t := &Type{
		Name:  metadata.StringPool.Get(tspec.Name.Name),
		Pkg:   metadata.StringPool.Get(pkgName),
		Scope: metadata.StringPool.Get(getScope(tspec.Name.Name)),
	}

	// Extract declared type-parameter names for generic types (e.g. the "T"
	// in `type Page[T any] struct{...}`). The spec layer zips these with the
	// concrete arguments of an instantiation (Page[User]) to substitute
	// parametric fields into real schemas.
	if tspec.TypeParams != nil {
		for _, tparam := range tspec.TypeParams.List {
			for _, name := range tparam.Names {
				t.TypeParams = append(t.TypeParams, name.Name)
			}
		}
	}

	// Extract comments
	t.Comments = metadata.StringPool.Get(typeComments(decl, tspec))

	// Process type kind
	processTypeKind(tspec, info, pkgName, fset, t, allTypes, metadata)

	// Add methods for non-interface types
	if t.Kind != metadata.StringPool.Get("interface") {
		specName := getTypeName(tspec, info)
		t.Methods = allTypeMethods[specName]
		t.Methods = append(t.Methods, allTypeMethods["*"+specName]...)
	}

	f.Types[tspec.Name.Name] = t
}

// processLocalTypes captures named type declarations inside function bodies.
func processLocalTypes(file *ast.File, info *types.Info, pkgName string, fset *token.FileSet, f *File, allTypeMethods map[string][]Method, allTypes map[string]*Type, metadata *Metadata) {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			gd, ok := n.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				return true
			}
			for _, spec := range gd.Specs {
				if tspec, ok := spec.(*ast.TypeSpec); ok {
					processTypeSpec(tspec, gd, info, pkgName, fset, f, allTypeMethods, allTypes, metadata, true)
				}
			}
			return true
		})
	}
}

// processTypeKind determines the kind of type and processes it accordingly
func processTypeKind(tspec *ast.TypeSpec, info *types.Info, pkgName string, fset *token.FileSet, t *Type, allTypes map[string]*Type, metadata *Metadata) {
	t.AliasOf = aliasTargetOf(tspec, info, metadata)
	switch ut := tspec.Type.(type) {
	case *ast.StructType:
		t.Kind = metadata.StringPool.Get("struct")
		processStructFields(ut, pkgName, metadata, t, info)
		recordPromotedMarshaler(tspec, info, t)
		allTypes[tspec.Name.Name] = t

	case *ast.InterfaceType:
		t.Kind = metadata.StringPool.Get("interface")
		processInterfaceMethods(ut, info, pkgName, fset, t, metadata)
		allTypes[tspec.Name.Name] = t

	case *ast.Ident:
		t.Kind = metadata.StringPool.Get("alias")
		t.Target = metadata.StringPool.Get(ut.Name)
		allTypes[tspec.Name.Name] = t

	default:
		// Named types whose underlying type is a slice, array, map, pointer or
		// channel. The kind stays "other" — they are none of the three above —
		// but the underlying type is recorded, without which the spec layer has
		// nothing to build a schema from and defaults every one of them to an
		// empty object (issue #333). Rendered with getTypeName, the same form
		// struct fields are recorded in, so consumers need no second parser.
		t.Kind = metadata.StringPool.Get("other")
		t.Target = metadata.StringPool.Get(getTypeName(tspec.Type, info))
		allTypes[tspec.Name.Name] = t
	}
}

// aliasTargetOf returns the named type a true alias declaration (`type A =
// B`) stands for, or nil for a defined type, for an alias of an unnamed or
// predeclared type, and when no type information is available.
//
// The `=` is the only thing that tells the two forms apart, so it is read from
// the declaration; the target comes from go/types, never from the rendered
// RHS (golden rule #2). types.Unalias follows a chain of aliases to its end,
// so the record names the type every link stands for.
func aliasTargetOf(tspec *ast.TypeSpec, info *types.Info, metadata *Metadata) *AliasTarget {
	if !tspec.Assign.IsValid() || info == nil {
		return nil
	}
	obj, ok := info.Defs[tspec.Name].(*types.TypeName)
	if !ok {
		return nil
	}
	target := types.Unalias(obj.Type())
	pointer := false
	if ptr, ok := target.(*types.Pointer); ok {
		pointer = true
		target = types.Unalias(ptr.Elem())
	}
	named, ok := target.(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return nil
	}
	return &AliasTarget{
		Pkg:     metadata.StringPool.Get(named.Obj().Pkg().Path()),
		Name:    metadata.StringPool.Get(named.Obj().Name()),
		Pointer: pointer,
	}
}

// IsPrimitiveType checks if a type is a Go primitive type
func IsPrimitiveType(typeName string) bool {
	// Remove pointer prefix for checking
	baseType := strings.TrimPrefix(typeName, "*")

	primitiveTypes := []string{
		"string", "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64",
		"float32", "float64", "bool", "byte", "rune",
		"error", "interface{}", "struct{}", "any",
		"complex64", "complex128", "time.Time", "nil",
	}

	if slices.Contains(primitiveTypes, baseType) {
		return true
	}

	// Check for slice of primitives
	if after, ok := strings.CutPrefix(baseType, "[]"); ok {
		elementType := after
		if slices.Contains(primitiveTypes, elementType) {
			return true
		}
	}

	// Check for array of primitives (e.g., [5]int, [N]string, [...]bool)
	if strings.HasPrefix(baseType, "[") {
		// Find the closing bracket
		endIdx := strings.Index(baseType, "]")
		if endIdx > 1 {
			elementType := baseType[endIdx+1:]
			if slices.Contains(primitiveTypes, elementType) {
				return true
			}
		}
	}

	// Check for map with primitive key/value
	if strings.HasPrefix(baseType, "map[") {
		endIdx := strings.Index(baseType, "]")
		if endIdx > 4 {
			keyType := baseType[4:endIdx]
			valueType := strings.TrimSpace(baseType[endIdx+1:])

			// If both key and value are primitives, consider it primitive
			keyIsPrimitive := false
			valueIsPrimitive := false

			for _, primitive := range primitiveTypes {
				if keyType == primitive {
					keyIsPrimitive = true
				}
				if valueType == primitive {
					valueIsPrimitive = true
				}
			}

			if keyIsPrimitive && valueIsPrimitive {
				return true
			}
		}
	}

	return false
}

// marshalerKind classifies how a named type encodes itself to JSON.
// encoding/json calls MarshalJSON in preference to MarshalText, so a type that
// implements MarshalJSON controls its own (possibly non-string) output and is
// the weaker, low-confidence signal — it must be checked first. Only a type
// with MarshalText but no MarshalJSON is guaranteed to encode as a JSON string.
func marshalerKind(n *types.Named) MarshalerKind {
	if hasMarshalerMethod(n, "MarshalJSON") {
		return MarshalerJSON
	}
	if hasMarshalerMethod(n, "MarshalText") {
		return MarshalerText
	}
	return MarshalerNone
}

// hasMarshalerMethod reports whether the named type (via its pointer method set,
// which includes value-receiver methods) has a method `name` with the exact
// marshaler signature `func() ([]byte, error)`. Validating the full signature —
// not just a zero-arg method of the right name — avoids misclassifying an
// unrelated method that merely shares the name.
func hasMarshalerMethod(n *types.Named, name string) bool {
	ms := types.NewMethodSet(types.NewPointer(n))
	for i := 0; i < ms.Len(); i++ {
		m := ms.At(i)
		if m.Obj().Name() != name {
			continue
		}
		if sig, ok := m.Obj().Type().(*types.Signature); ok && isMarshalerSignature(sig) {
			return true
		}
	}
	return false
}

func recordPromotedMarshaler(tspec *ast.TypeSpec, info *types.Info, t *Type) {
	if info == nil || tspec.TypeParams != nil {
		return
	}
	obj, ok := info.Defs[tspec.Name].(*types.TypeName)
	if !ok {
		return
	}
	st, ok := obj.Type().Underlying().(*types.Struct)
	if !ok {
		return
	}
	ms := types.NewMethodSet(obj.Type())
	for _, candidate := range []struct {
		name string
		kind MarshalerKind
	}{{"MarshalJSON", MarshalerJSON}, {"MarshalText", MarshalerText}} {
		member, path, _ := types.LookupFieldOrMethod(obj.Type(), true, obj.Pkg(), candidate.name)
		if fn, ok := member.(*types.Func); ok && len(path) == 1 && isMarshalerSignature(fn.Signature()) {
			return
		}
		sel := ms.Lookup(obj.Pkg(), candidate.name)
		if sel == nil {
			continue
		}
		if sig, ok := sel.Type().(*types.Signature); !ok || !isMarshalerSignature(sig) {
			continue
		}
		// A type that only encodes this way is still read from its fields in a
		// request body, and one component serves both. The fields say more.
		if st.NumFields() > 1 && !decodesItself(obj) {
			return
		}
		embed := 0
		for i := 0; i < sel.Index()[0]; i++ {
			if st.Field(i).Embedded() {
				embed++
			}
		}
		if embed < len(t.Embeds) {
			t.PromotedMarshaler = candidate.kind
			t.MarshalerEmbed = t.Embeds[embed]
			if types.IsInterface(st.Field(sel.Index()[0]).Type()) {
				t.MarshalerEmbed = -1
			}
		}
		return
	}
}

// decodesItself reports whether encoding/json hands a value of obj's type to a
// method, its own or a promoted one, instead of filling the fields.
func decodesItself(obj *types.TypeName) bool {
	for _, name := range []string{"UnmarshalJSON", "UnmarshalText"} {
		member, _, _ := types.LookupFieldOrMethod(obj.Type(), true, obj.Pkg(), name)
		if _, ok := member.(*types.Func); ok {
			return true
		}
	}
	return false
}

// isMarshalerSignature reports whether sig is `func() ([]byte, error)`.
func isMarshalerSignature(sig *types.Signature) bool {
	if sig.Params().Len() != 0 || sig.Results().Len() != 2 {
		return false
	}
	byteSlice := types.NewSlice(types.Typ[types.Byte])
	errType := types.Universe.Lookup("error").Type()
	return types.Identical(sig.Results().At(0).Type(), byteSlice) &&
		types.Identical(sig.Results().At(1).Type(), errType)
}

// recordExternalTypeFacts walks t and records an ExternalTypeFact for every
// external (third-party) named type it contains — directly or nested inside
// pointers, slices, arrays, maps and channels. It never mutates the type:
// resolution policy lives entirely in the spec layer. Facts are keyed by the
// full import path only (github.com/google/uuid.UUID): a short pkg.Type name
// is shared by every package of that name, so it cannot say whose fact it is.
func recordExternalTypeFacts(t types.Type, meta *Metadata) {
	recordExternalTypeFactsVisited(t, meta, make(map[*types.TypeName]struct{}))
}

// recordExternalTypeFactsVisited is the cycle-guarded worker. Recursive type
// definitions like `type T []T` would otherwise recurse forever (T → []T → T …);
// each external named type is tracked by its *types.TypeName before recursing.
func recordExternalTypeFactsVisited(t types.Type, meta *Metadata, visited map[*types.TypeName]struct{}) {
	switch tt := t.(type) {
	case *types.Named:
		obj := tt.Obj()
		if obj == nil || obj.Pkg() == nil {
			return
		}
		if !isExternalPackage(obj.Pkg().Path(), meta.CurrentModulePath) {
			return // internal type: it renders as its own component
		}
		if _, seen := visited[obj]; seen {
			return // already walked this named type — break the cycle
		}
		visited[obj] = struct{}{}
		if meta.ExternalTypes == nil {
			meta.ExternalTypes = make(map[string]ExternalTypeFact)
		}
		fact := ExternalTypeFact{
			Marshaler:  marshalerKind(tt),
			Underlying: tt.Underlying().String(),
		}
		meta.ExternalTypes[obj.Pkg().Path()+"."+obj.Name()] = fact
		// Recurse the underlying so e.g. external `type Foo []Bar` also records
		// Bar when it too is external.
		recordExternalTypeFactsVisited(tt.Underlying(), meta, visited)
	case *types.Pointer:
		recordExternalTypeFactsVisited(tt.Elem(), meta, visited)
	case *types.Slice:
		recordExternalTypeFactsVisited(tt.Elem(), meta, visited)
	case *types.Array:
		recordExternalTypeFactsVisited(tt.Elem(), meta, visited)
	case *types.Map:
		recordExternalTypeFactsVisited(tt.Key(), meta, visited)
		recordExternalTypeFactsVisited(tt.Elem(), meta, visited)
	case *types.Chan:
		recordExternalTypeFactsVisited(tt.Elem(), meta, visited)
	}
}

// isExternalPackage checks if a package path represents an external package
func isExternalPackage(pkgPath, currentModulePath string) bool {
	// Standard library packages are not external for our purposes
	// (they don't need to be resolved since they're already primitive)
	if !strings.Contains(pkgPath, "/") && !strings.Contains(pkgPath, ".") {
		return false
	}

	// If the package path starts with the current module path, it's internal
	if strings.HasPrefix(pkgPath, currentModulePath) {
		return false
	}

	// Otherwise, assume it's external to the project
	return true
}

// processStructFields processes fields of a struct type

// AnonStructTypePrefix is the tag carried by every synthetic type that
// represents an inline (anonymous) struct local var. Downstream
// (mapper.canAddRefSchemaForType) uses this to keep those entries
// inlined at their use site instead of promoting them to a $ref.
const AnonStructTypePrefix = "_apispec_anonstruct_"

// AnonStructKey returns the stable synthetic key used to register and
// later look up an inline anonymous-struct type. The key is built from the
// declaring package path plus the declaration's base filename, line, and
// column, so two distinct `var x struct{...}` declarations never collide
// (base filenames are unique within a package's directory). A raw token.Pos
// offset must NOT be used here: fset base offsets depend on the order
// packages.Load registered files, which varies between runs, so offset-based
// keys made the serialized metadata nondeterministic. The key is sanitized to
// [A-Za-z0-9_] so no downstream pkg.Type-splitting path (TypeParts and
// friends) can mangle it, and so it carries no machine-specific directory.
// Sanitizing can collapse distinct inputs ("a-b" and "a_b" both become
// "a_b"), so an FNV hash of the raw pkg path and base filename is appended
// to keep colliding locations distinct.
func AnonStructKey(pos token.Pos, fset *token.FileSet, pkgPath string) string {
	if pos == token.NoPos || fset == nil {
		return ""
	}
	p := fset.Position(pos)
	if !p.IsValid() {
		return ""
	}
	base := filepath.Base(p.Filename)
	sanitize := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
				return r
			}
			return '_'
		}, s)
	}
	h := fnv.New32a()
	h.Write([]byte(pkgPath))
	h.Write([]byte{0})
	h.Write([]byte(base))
	return fmt.Sprintf("%s%s_%s_%d_%d_%08x", AnonStructTypePrefix, sanitize(pkgPath), sanitize(base), p.Line, p.Column, h.Sum32())
}

// IsAnonStructTypeName reports whether name is one of the synthetic
// keys produced by AnonStructKey.
func IsAnonStructTypeName(name string) bool {
	return strings.Contains(name, AnonStructTypePrefix)
}

// processLocalAnonymousStructs walks info.Defs for variables whose
// type is an inline *types.Struct (anonymous struct) and registers a
// proper *Type for each one in f.Types under AnonStructKey(pos). This
// lets every downstream consumer (findTypesInMetadata,
// generateStructSchema, ...) treat them like any other struct type,
// without trying to round-trip the Go-syntax form through go/parser.
func processLocalAnonymousStructs(file *ast.File, info *types.Info, pkgName string, fset *token.FileSet, f *File, metadata *Metadata) {
	if info == nil {
		return
	}
	// info.Defs is a map, so collect matches first and register them sorted
	// by their position-string key — otherwise string-pool interning order
	// flips per run. (Raw token.Pos is not a valid sort key across runs; see
	// AnonStructKey.)
	type anonVar struct {
		st  *types.Struct
		key string
	}
	var vars []anonVar
	for ident, obj := range info.Defs {
		if obj == nil || ident == nil {
			continue
		}
		v, ok := obj.(*types.Var)
		if !ok {
			continue
		}
		st, ok := v.Type().(*types.Struct)
		if !ok {
			continue
		}
		key := AnonStructKey(v.Pos(), fset, pkgName)
		if key == "" {
			continue
		}
		vars = append(vars, anonVar{st: st, key: key})
	}
	// The same treatment for a composite literal written INLINE:
	//
	//	respondJSON(w, 200, struct{ Values []string }{…})
	//
	// It has no *types.Var, so info.Defs does not see it and the loop above
	// never did. Assigning the identical value to a variable first registered a
	// type and documented the body; passing it inline documented a 200 with no
	// content at all — the variable-vs-inline split golden rule #11 warns about
	// for routers, showing up for values (issue #515).
	//
	// Keyed on the LITERAL's position, which handleCompositeLit derives the same
	// way, so the argument's synthetic type name and this registration agree.
	ast.Inspect(file, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok || lit.Type == nil {
			return true
		}
		// Only an anonymous struct. A named type resolves by its own name, and
		// a map or slice literal is described by its type expression.
		if _, ok := lit.Type.(*ast.StructType); !ok {
			return true
		}
		st, ok := info.TypeOf(lit).(*types.Struct)
		if !ok {
			return true
		}
		if key := AnonStructKey(lit.Pos(), fset, pkgName); key != "" {
			vars = append(vars, anonVar{st: st, key: key})
		}
		return true
	})

	slices.SortFunc(vars, func(a, b anonVar) int { return strings.Compare(a.key, b.key) })
	for _, v := range vars {
		if _, exists := f.Types[v.key]; exists {
			continue
		}
		f.Types[v.key] = buildAnonStructType(v.st, v.key, pkgName, metadata)
	}
}

// buildAnonStructType produces a *Type for a *types.Struct by walking
// its fields directly via go/types. Nested anonymous structs land on
// Field.NestedType so generateStructSchema's existing recursion picks
// them up.
func buildAnonStructType(s *types.Struct, name, pkgName string, metadata *Metadata) *Type {
	t := &Type{
		Name: metadata.StringPool.Get(name),
		Pkg:  metadata.StringPool.Get(pkgName),
		Kind: metadata.StringPool.Get("struct"),
		// An inline struct has no doc comment, and saying so has to be
		// explicit: the zero value is pool index 0 — a real string, whichever
		// one the run pooled first — so leaving it unset published that string
		// as the schema's description, on the body and on every property of
		// it. What it read was arbitrary ("literal", "func_type", the type's
		// own synthetic key) and changed with pooling order, so the same source
		// drifted between runs of different versions (#448).
		Comments: NoString,
	}
	for i := 0; i < s.NumFields(); i++ {
		fv := s.Field(i)
		tag := s.Tag(i)
		fieldType := fv.Type()

		f := Field{
			Name:     metadata.StringPool.Get(fv.Name()),
			Type:     metadata.StringPool.Get(fieldType.String()),
			Tag:      metadata.StringPool.Get(tag),
			Comments: NoString, // as above: a field of an inline struct has none
		}

		// Inline-struct field: record it as a NestedType so the
		// schema generator inlines the object instead of trying to
		// resolve "struct{...}" through name lookup. Field types like
		// "[]struct{...}" or "*struct{...}" fall through to the
		// string path for now.
		if nested, ok := fieldType.(*types.Struct); ok {
			f.NestedType = buildAnonStructType(nested, fv.Name()+"_nested", pkgName, metadata)
		}

		t.Fields = append(t.Fields, f)
	}
	return t
}

func processStructFields(structType *ast.StructType, pkgName string, metadata *Metadata, t *Type, info *types.Info) {
	// EmbedTags is positional, so it is filled for every embed and then dropped
	// whole when NONE of them carried a tag — which is nearly always. Kept as a
	// slice of NoString it would be non-empty, defeating its own omitempty and
	// writing `embed_tags: [-1, -1]` into the metadata of every type that embeds
	// anything (CodeRabbit on #488).
	defer func() {
		for _, tag := range t.EmbedTags {
			if tag != NoString {
				return
			}
		}
		t.EmbedTags = nil
	}()
	// EmbedComments is pruned the same way, for the same reason.
	defer func() {
		for _, c := range t.EmbedComments {
			if c != NoString {
				return
			}
		}
		t.EmbedComments = nil
	}()

	for _, field := range structType.Fields.List {
		fieldType := getTypeName(field.Type, info)
		tag := getFieldTag(field)
		comments := getComments(field)

		if !IsPrimitiveType(fieldType) && info != nil {
			var fieldTypeInfo types.Type
			switch ft := field.Type.(type) {
			case *ast.StarExpr:
				fieldTypeInfo = info.TypeOf(ft.X)
			default:
				fieldTypeInfo = info.TypeOf(ft)
			}
			if fieldTypeInfo != nil {
				// Record facts about every external named type referenced by
				// this field (uuid.UUID, decimal.Decimal, []uuid.UUID, ...) so
				// the spec layer can resolve them without re-running go/types.
				// We deliberately keep the external *name* in fieldType — no
				// flattening here — so that config/registry overrides in the
				// spec layer can still match the type by name. The spec layer
				// (resolveExternalType) decides the actual schema; metadata
				// only reports what go/types can see.
				recordExternalTypeFacts(fieldTypeInfo, metadata)
			}
		}

		if len(field.Names) == 0 {
			// Embedded (anonymous) field. The tag travels with it because it is
			// what tells promotion from nesting (Type.EmbedTags), and its
			// position because field order is part of what the struct says
			// (Type.EmbedAt). This loop walks the declaration in source order,
			// so len(t.Fields) is exactly how many named fields precede it.
			t.Embeds = append(t.Embeds, metadata.StringPool.Get(fieldType))
			t.EmbedTags = append(t.EmbedTags, metadata.StringPool.Get(tag))
			t.EmbedAt = append(t.EmbedAt, len(t.Fields))
			t.EmbedComments = append(t.EmbedComments, metadata.StringPool.Get(comments))
			continue
		}

		for _, name := range field.Names {
			scope := getScope(name.Name)
			f := Field{
				Name:     metadata.StringPool.Get(name.Name),
				Type:     metadata.StringPool.Get(fieldType),
				Tag:      metadata.StringPool.Get(tag),
				Scope:    metadata.StringPool.Get(scope),
				Comments: metadata.StringPool.Get(comments),
			}

			// Check if this field has a nested struct type
			if structTypeExpr, ok := field.Type.(*ast.StructType); ok {
				// Create a nested type for this field
				nestedType := &Type{
					Name:     metadata.StringPool.Get(name.Name + "_nested"),
					Pkg:      metadata.StringPool.Get(pkgName),
					Kind:     metadata.StringPool.Get("struct"),
					Scope:    metadata.StringPool.Get(getScope(name.Name)),
					Comments: metadata.StringPool.Get(comments),
				}
				processStructFields(structTypeExpr, pkgName, metadata, nestedType, info)
				f.NestedType = nestedType
			}

			t.Fields = append(t.Fields, f)
		}
	}
}

// processInterfaceMethods processes methods of an interface type
func processInterfaceMethods(interfaceType *ast.InterfaceType, info *types.Info, pkgName string, fset *token.FileSet, t *Type, metadata *Metadata) {
	for _, method := range interfaceType.Methods.List {
		if len(method.Names) > 0 {
			m := Method{
				Name:      metadata.StringPool.Get(method.Names[0].Name),
				Signature: *ExprToCallArgument(method.Type.(*ast.FuncType), info, pkgName, fset, metadata),
				Scope:     metadata.StringPool.Get(getScope(method.Names[0].Name)),
			}
			m.SignatureStr = metadata.StringPool.Get(CallArgToString(&m.Signature))
			m.Comments = metadata.StringPool.Get(getComments(method))
			t.Methods = append(t.Methods, m)
		}
	}
}

// processFunctions processes all function declarations in a file
func processFunctions(file *ast.File, info *types.Info, pkgName string, fset *token.FileSet, f *File, fileToInfo map[*ast.File]*types.Info, funcMap map[string]*ast.FuncDecl, metadata *Metadata) {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil {
			continue
		}

		comments := getComments(fn)

		// Extract type parameter names for generics
		typeParams := []string{}
		if fn.Type != nil && fn.Type.TypeParams != nil {
			for _, tparam := range fn.Type.TypeParams.List {
				for _, name := range tparam.Names {
					typeParams = append(typeParams, name.Name)
				}
			}
		}

		// Extract return value origins (#192: all returns + max-arity)
		returnVars, allReturns := extractReturns(fn.Body, info, pkgName, fset, metadata)

		// Use funcMap to get callee function declaration
		var assignmentsInFunc = make(map[string][]Assignment)
		seenLiterals := map[*ast.CompositeLit]bool{}
		params := paramObjects(fn, info)

		ast.Inspect(fn, func(nd ast.Node) bool {
			addLiteralFieldStores(nd, seenLiterals, assignmentsInFunc, info, pkgName, fset, metadata)
			switch expr := nd.(type) {
			case *ast.AssignStmt:
				assignments := processAssignment(expr, file, info, pkgName, fset, fileToInfo, funcMap, metadata)
				markShadowWrites(expr, info, params, assignments, metadata)
				markDeclWrites(expr, info, assignments, metadata)
				for _, assign := range assignments {
					varName := metadata.StringPool.GetString(assign.VariableName)
					assignmentsInFunc[varName] = append(assignmentsInFunc[varName], assign)
				}
			case *ast.DeclStmt:
				// `var a Iface = Concrete{}` is a declaration, not an AssignStmt,
				// so it isn't caught above — but the concrete right-hand side is
				// exactly what lets interface-typed bodies resolve. Synthesize an
				// assignment per (name, value) and reuse processAssignment.
				for _, synth := range declAssigns(expr) {
					assignments := processAssignment(synth, file, info, pkgName, fset, fileToInfo, funcMap, metadata)
					markShadowWrites(synth, info, params, assignments, metadata)
					markDeclWrites(synth, info, assignments, metadata)
					endWithSpec(expr, synth, fset, assignments)
					for _, assign := range assignments {
						varName := metadata.StringPool.GetString(assign.VariableName)
						assignmentsInFunc[varName] = append(assignmentsInFunc[varName], assign)
					}
				}
			}
			return true
		})

		name := metadata.declName(fn)
		f.Functions[name] = &Function{
			Name:            metadata.StringPool.Get(name),
			Pkg:             metadata.StringPool.Get(pkgName),
			Signature:       *ExprToCallArgument(fn.Type, info, pkgName, fset, metadata),
			Position:        metadata.funcPositionIndex(fn, fset),
			Scope:           metadata.StringPool.Get(getScope(name)),
			Comments:        metadata.StringPool.Get(comments),
			TypeParams:      typeParams,
			ReturnVars:      returnVars,
			Returns:         allReturns,
			NakedReturn:     hasNakedReturn(fn),
			ResultDefer:     hasResultDefer(fn),
			AssignmentMap:   assignmentsInFunc,
			MethodDispatch:  detectMethodDispatch(fn.Body, info, fset),
			EndLine:         bodyEndLine(fn, fset),
			Blocks:          collectBlocks(fn.Body, fset, info),
			AddressedParams: addressedParams(fn, info),
			SteppedParams:   steppedParams(fn, info),
			AddressedLocals: addressedLocals(fn, info),
			ShadowedParams:  shadowedParams(fn, info),
			InterfaceVars:   interfaceVars(fn, info, fset),
			ShadowDecls:     shadowDecls(fn, info, params, pkgName, fset, metadata),
			SliceStores:     sliceStores(fn, info, params, pkgName, fset, metadata),
			SharedElements:  sharedElements(fn, info),
			LocalDecls:      localDecls(fn, info),
			NilAtCalls:      nilAtCalls(fn, info, fset, metadata),
		}

		f.Functions[name].SignatureStr = metadata.StringPool.Get(CallArgToString(&f.Functions[name].Signature))
	}
}

// declAssigns synthesizes the assignments a local `var` declaration makes, one
// per (name, value) pair. `var v, err = f()` has one call for both names, so
// it is one statement, as `v, err := f()` is: split per name, the call went to
// the first name alone, and as the whole result tuple rather than its first
// value (issue #717).
func declAssigns(stmt *ast.DeclStmt) []*ast.AssignStmt {
	gd, ok := stmt.Decl.(*ast.GenDecl)
	if !ok || gd.Tok != token.VAR {
		return nil
	}
	var out []*ast.AssignStmt
	for _, spec := range gd.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok || len(vs.Values) == 0 {
			continue
		}
		if len(vs.Values) == 1 && len(vs.Names) > 1 {
			lhs := make([]ast.Expr, len(vs.Names))
			for i, name := range vs.Names {
				lhs[i] = name
			}
			out = append(out, &ast.AssignStmt{Lhs: lhs, TokPos: vs.Names[0].Pos(), Tok: token.ASSIGN, Rhs: vs.Values})
			continue
		}
		for i, name := range vs.Names {
			if name.Name == "_" || i >= len(vs.Values) {
				continue
			}
			out = append(out, &ast.AssignStmt{
				Lhs:    []ast.Expr{name},
				TokPos: name.Pos(),
				Tok:    token.ASSIGN,
				Rhs:    []ast.Expr{vs.Values[i]},
			})
		}
	}
	return out
}

// endWithSpec ends the writes of a synthesized declaration where its ValueSpec
// ends, not at its own value: the names of a spec are visible only after all of
// it, so in `var dst, err = io.Discard, enc(dst)` enc reads the dst outside.
func endWithSpec(stmt *ast.DeclStmt, synth *ast.AssignStmt, fset *token.FileSet, writes []Assignment) {
	gd, ok := stmt.Decl.(*ast.GenDecl)
	if !ok {
		return
	}
	for _, spec := range gd.Specs {
		if spec.Pos() <= synth.Pos() && synth.Pos() < spec.End() {
			end := fset.Position(spec.End())
			for i := range writes {
				writes[i].EndLine, writes[i].EndCol = end.Line, end.Column
			}
		}
	}
}

// processVariables processes all variable and constant declarations in a file
func processVariables(file *ast.File, info *types.Info, pkgName string, fset *token.FileSet, f *File, metadata *Metadata) {
	groupIndex := 0

	for _, decl := range file.Decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok || (genDecl.Tok != token.VAR && genDecl.Tok != token.CONST) {
			continue
		}

		var tok string
		// genDecl is *ast.GenDecl
		switch genDecl.Tok {
		case token.CONST:
			tok = "const"
			groupIndex++ // Each const declaration group gets a unique index
		case token.VAR:
			tok = "var"
		}

		for _, spec := range genDecl.Specs {
			vspec, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}

			comments := getComments(vspec)
			for i, name := range vspec.Names {
				v := &Variable{
					Name:       metadata.StringPool.Get(name.Name),
					Pkg:        metadata.StringPool.Get(pkgName),
					Tok:        metadata.StringPool.Get(tok),
					Type:       metadata.StringPool.Get(getTypeName(vspec.Type, info)),
					Position:   metadata.varPositionIndex(name, fset),
					Comments:   metadata.StringPool.Get(comments),
					GroupIndex: groupIndex,
				}

				// Enhanced constant processing with types.Info
				if tok == "const" && info != nil {
					if obj := info.ObjectOf(name); obj != nil {
						if c, ok := obj.(*types.Const); ok {
							// Get the actual computed value from types.Info
							if c.Val() != nil {
								v.ComputedValue = c.Val()
							}
							// Get the underlying type
							if c.Type() != nil && c.Type().Underlying() != nil {
								v.ResolvedType = metadata.StringPool.Get(c.Type().Underlying().String())
							}
						}
					}
				}

				if len(vspec.Values) > i {
					init := ExprToCallArgument(vspec.Values[i], info, pkgName, fset, metadata)
					v.Value = metadata.StringPool.Get(CallArgToString(init))
					// The kind travels with the rendering, because the rendering
					// alone cannot say whether it is a value (Variable.ValueKind).
					v.ValueKind = metadata.StringPool.Get(init.GetKind())
					v.InitVar = packageVarOf(vspec.Values[i], info, metadata)
					// A var initialised by a constant expression has a value
					// go/types already evaluated. The rendering alone loses
					// it: its outer quotes are trimmed and its escapes kept,
					// so `var name = "X-\x54est"` read back as X-\x54est
					// (issue #363).
					if tok == "var" && info != nil {
						if tv, ok := info.Types[vspec.Values[i]]; ok && tv.Value != nil {
							v.ComputedValue = tv.Value
						}
					}
				} else if len(vspec.Values) > 0 {
					v.TupleInit = true
				}

				f.Variables[name.Name] = v
			}
		}
	}
}

// processStructInstances processes struct literals and assignments
func processStructInstances(file *ast.File, info *types.Info, pkgName string, fset *token.FileSet, f *File, constMap map[string]string, metadata *Metadata) {
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CompositeLit:
			processStructInstance(x, info, pkgName, fset, f, constMap, metadata)
		}
		return true
	})
}

// processStructInstance processes a struct literal
func processStructInstance(cl *ast.CompositeLit, info *types.Info, pkgName string, fset *token.FileSet, f *File, constMap map[string]string, metadata *Metadata) {
	typeName := getTypeName(cl.Type, info)
	if typeName == "" {
		return
	}

	fields := map[int]int{}
	fieldKinds := map[int]int{}
	for _, elt := range cl.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			key := CallArgToString(ExprToCallArgument(kv.Key, info, pkgName, fset, metadata))
			valArg := ExprToCallArgument(kv.Value, info, pkgName, fset, metadata)
			val := CallArgToString(valArg)
			// The kind travels with the rendering, because the rendering alone
			// cannot say whether it is a value (StructInstance.FieldKinds).
			kind := valArg.GetKind()

			// Use constant value if available
			if ident, ok := kv.Value.(*ast.Ident); ok {
				if cval, exists := constMap[ident.Name]; exists {
					val = cval
					// Substituted from the const table, so what is stored is the
					// constant's VALUE and no longer the ident.
					kind = KindLiteral
				}
			}

			// Check if this might be an interface assignment
			// Look for patterns like: InterfaceName: &concreteImpl{...}
			if isEmbeddedInterfaceAssignment(kv, info) {
				registerEmbeddedInterfaceResolution(kv, typeName, pkgName, metadata, info, fset)
			}

			keyIdx := metadata.StringPool.Get(key)
			fields[keyIdx] = metadata.StringPool.Get(val)
			fieldKinds[keyIdx] = metadata.StringPool.Get(kind)
		}
	}

	f.StructInstances = append(f.StructInstances, StructInstance{
		Type:       metadata.StringPool.Get(typeName),
		Pkg:        metadata.StringPool.Get(pkgName),
		Position:   metadata.positionIndex(cl.Pos(), fset),
		Fields:     fields,
		FieldKinds: fieldKinds,
	})
}

// processAssignment processes a variable assignment
func processAssignment(assign *ast.AssignStmt, file *ast.File, info *types.Info, pkgName string, fset *token.FileSet, fileToInfo map[*ast.File]*types.Info, funcMap map[string]*ast.FuncDecl, metadata *Metadata) []Assignment {
	var assignments []Assignment

	lhsLen := len(assign.Lhs)
	rhsLen := len(assign.Rhs)
	maxLen := lhsLen
	if rhsLen > maxLen {
		maxLen = rhsLen
	}
	// `a, b := f()` has one right-hand side for several variables. Pairing by
	// position recorded `a` and dropped every later name, so anything assigned
	// from the second result of a call had no recorded origin at all — the shape
	// `middlewares, handlerFunc := wrap(...)` is ordinary Go, and its handler was
	// invisible to every consumer that traces values (issue #235).
	// Only a CALL distributes one right-hand side across several names in a way
	// worth recording. `v, ok := x.(T)`, `a, b := m[k]` and `v, ok := <-ch` share
	// the shape, but their second name is a bool whose "origin" would be the
	// whole expression — recording that would hand `ok` the concrete type T.
	_, isCall := assign.Rhs[0].(*ast.CallExpr)
	tupleCall := rhsLen == 1 && lhsLen > 1 && isCall
	for i := 0; i < maxLen; i++ {
		var lhsExpr ast.Expr
		var rhsExpr ast.Expr
		returnIndex := 0
		if i < lhsLen {
			// `(API) = …` writes API as `API = …` does: unwrapped, it records
			// the same Target, or a second write site would go uncounted.
			lhsExpr = ast.Unparen(assign.Lhs[i])
		}
		switch {
		case tupleCall:
			// Every name comes from the same call; which result it takes is what
			// ReturnIndex records, so a consumer can resolve the right one.
			rhsExpr = assign.Rhs[0]
			returnIndex = i
		case i < rhsLen:
			rhsExpr = assign.Rhs[i]
		}

		// Find the enclosing function name for this assignment
		funcName, _, _ := getEnclosingFunctionName(file, assign.Pos(), info, fset, metadata)

		// Handle identifier assignments (var = ...)
		switch expr := lhsExpr.(type) {
		case *ast.Ident:
			if expr.Name == "_" {
				// Skip blank identifier
				continue
			}
			if rhsExpr != nil {
				val := *ExprToCallArgument(rhsExpr, info, pkgName, fset, metadata)
				_, concreteTypeArg := analyzeAssignmentValue(rhsExpr, info, funcName, pkgName, metadata, fset)
				concreteType := ""
				if concreteTypeArg != nil {
					concreteType = concreteTypeArg.GetType()
				}
				// The call's type is the whole result tuple, `(*chi.Mux, error)`,
				// which no name holds: `d, _ := Direct()` holds the slot it takes.
				// Keyed by the tuple, `d` matched no lookup by its own type, and a
				// router built in a multi-value constructor lost its mount prefix
				// (issue #717).
				if tupleCall && info != nil {
					if tuple, ok := info.TypeOf(rhsExpr).(*types.Tuple); ok && returnIndex < tuple.Len() {
						concreteType = typeStringOf(metadata, tuple.At(returnIndex).Type())
					}
				}

				if funcName == "" {
					continue
				}

				// if concreteType != "" {
				assignment := Assignment{
					VariableName: metadata.StringPool.Get(expr.Name),
					Pkg:          metadata.StringPool.Get(pkgName),
					ConcreteType: metadata.StringPool.Get(concreteType),
					Position:     metadata.positionIndex(assign.Pos(), fset),
					Scope:        metadata.StringPool.Get(getScope(expr.Name)),
					Value:        val,
					Lhs:          *ExprToCallArgument(lhsExpr, info, pkgName, fset, metadata),
					Func:         metadata.StringPool.Get(funcName),
					Target:       packageVarOf(expr, info, metadata),
				}
				// If RHS is a function call, record callee info
				if callExpr, ok := rhsExpr.(*ast.CallExpr); ok {
					calleeFunc, calleePkg, _, _ := getCalleeFunctionNameAndPackage(callExpr.Fun, file, pkgName, fileToInfo, funcMap, fset, metadata)
					assignment.CalleeFunc = calleeFunc
					assignment.CalleePkg = calleePkg
					assignment.ReturnIndex = returnIndex
					assignment.Tuple = tupleCall
				}
				assignments = append(assignments, assignment)
			}
			// }
		// Handle selector assignments (obj.Field = ...)
		case *ast.SelectorExpr:
			if rhsExpr != nil {
				lhsArg := *ExprToCallArgument(lhsExpr, info, pkgName, fset, metadata)
				assignments = append(assignments, Assignment{
					VariableName: metadata.StringPool.Get(CallArgToString(&lhsArg)),
					Pkg:          metadata.StringPool.Get(pkgName),
					ConcreteType: lhsArg.Type,
					Position:     metadata.positionIndex(assign.Pos(), fset),
					Scope:        metadata.StringPool.Get("selector"),
					Value:        *ExprToCallArgument(rhsExpr, info, pkgName, fset, metadata),
					Lhs:          *ExprToCallArgument(lhsExpr, info, pkgName, fset, metadata),
					// `_, server.API = pair()` takes pair's second result.
					ReturnIndex: returnIndex,
					Tuple:       tupleCall,
					// `server.API = …` from another package writes the same
					// variable a bare `API = …` in its own package does.
					Target: packageVarOf(expr, info, metadata),
				})
			}
		// Handle index assignments (arr[i] = ...)
		case *ast.IndexExpr, *ast.IndexListExpr:
			if rhsExpr != nil {
				assignments = append(assignments, Assignment{
					VariableName: metadata.StringPool.Get(CallArgToString(ExprToCallArgument(lhsExpr, info, pkgName, fset, metadata))),
					Pkg:          metadata.StringPool.Get(pkgName),
					ConcreteType: metadata.StringPool.Get("index"),
					Position:     metadata.positionIndex(assign.Pos(), fset),
					Scope:        metadata.StringPool.Get("index"),
					Value:        *ExprToCallArgument(rhsExpr, info, pkgName, fset, metadata),
					Lhs:          *ExprToCallArgument(lhsExpr, info, pkgName, fset, metadata),
				})
			}
		// Fallback: record any other LHS as a raw assignment
		default:
			if lhsExpr != nil && rhsExpr != nil {
				assignments = append(assignments, Assignment{
					VariableName: metadata.StringPool.Get(CallArgToString(ExprToCallArgument(lhsExpr, info, pkgName, fset, metadata))),
					Pkg:          metadata.StringPool.Get(pkgName),
					ConcreteType: metadata.StringPool.Get("raw"),
					Position:     metadata.positionIndex(assign.Pos(), fset),
					Scope:        metadata.StringPool.Get("raw"),
					Value:        *ExprToCallArgument(rhsExpr, info, pkgName, fset, metadata),
					Lhs:          *ExprToCallArgument(lhsExpr, info, pkgName, fset, metadata),
				})
			}
		}
	}

	end := fset.Position(assign.End())
	for k := range assignments {
		assignments[k].EndLine, assignments[k].EndCol = end.Line, end.Column
	}
	return assignments
}

// processImports processes import statements
func processImports(file *ast.File, metadata *Metadata, f *File) {
	for _, imp := range file.Imports {
		importPath := getImportPath(imp)
		alias := getImportAlias(imp)
		if alias == "" {
			alias = importPath
		}
		f.Imports[metadata.StringPool.Get(alias)] = metadata.StringPool.Get(importPath)
	}
}

// buildCallGraph builds the call graph for all files in a package
// extractReturns walks a function or method body and returns both:
//   - returnVars: the values of the greatest-arity return statement (kept for
//     callers that resolve a returned value by index), and
//   - allReturns: every explicit return statement's values in source order, so a
//     function with several returns (e.g. an error mapper whose branches each
//     return a differently-statused struct) can have each return's fields
//     enumerated (#192, unblocks #187). Naked returns (no explicit results) are
//     skipped — they carry no expression to resolve.
func extractReturns(body *ast.BlockStmt, info *types.Info, pkgName string, fset *token.FileSet, metadata *Metadata) (returnVars []CallArgument, allReturns [][]CallArgument) {
	if body == nil {
		return nil, nil
	}
	maxReturnCount := 0
	ast.Inspect(body, func(n ast.Node) bool {
		// Don't descend into nested closures: a func literal's return statements
		// belong to that closure, not the enclosing function, and would otherwise
		// pollute this function's Returns (and status extraction over them).
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		ret, ok := n.(*ast.ReturnStmt)
		if !ok || len(ret.Results) == 0 {
			return true
		}
		vals := make([]CallArgument, len(ret.Results))
		for i, expr := range ret.Results {
			vals[i] = *ExprToCallArgument(expr, info, pkgName, fset, metadata)
		}
		allReturns = append(allReturns, vals)
		// The first return of the greatest arity wins ReturnVars, matching the
		// prior behavior (strictly-greater comparison, no override on ties).
		if len(ret.Results) > maxReturnCount {
			maxReturnCount = len(ret.Results)
			returnVars = append([]CallArgument(nil), vals...)
		}
		return true
	})
	return returnVars, allReturns
}

// addressedLocals returns the local variables of fn's body whose address it
// takes, in the order the body first does so: `&h`, or a pointer method called
// on h. Only those that hold a function, an interface or a pointer are listed:
// a write through the address then changes which handler the variable stands
// for, where a struct stays of its type whatever is written to it.
//
// So is a number the body makes a slice's length of (`make([]H, n)`), for which
// the list also has what else writes it and is no Assignment: `n++`, and a range
// clause that assigns it.
func addressedLocals(fn *ast.FuncDecl, info *types.Info) []string {
	if fn.Body == nil || info == nil {
		return nil
	}
	var lengths []types.Object
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && len(call.Args) > 1 && isBuiltinCall(call, "make", info) {
			if id, ok := ast.Unparen(call.Args[1]).(*ast.Ident); ok {
				lengths = append(lengths, info.Uses[id])
			}
		}
		return true
	})
	var out []string
	mark := func(e ast.Expr) {
		id, ok := ast.Unparen(e).(*ast.Ident)
		if !ok {
			return
		}
		v, ok := info.Uses[id].(*types.Var)
		if !ok || v.Pos() < fn.Body.Pos() || v.Pos() >= fn.Body.End() || slices.Contains(out, id.Name) {
			return
		}
		switch v.Type().Underlying().(type) {
		case *types.Signature, *types.Interface, *types.Pointer:
			out = append(out, id.Name)
		case *types.Basic:
			if slices.Contains(lengths, types.Object(v)) {
				out = append(out, id.Name)
			}
		}
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.IncDecStmt:
			if len(lengths) > 0 {
				mark(n.X)
			}
		case *ast.RangeStmt:
			if len(lengths) > 0 && n.Tok == token.ASSIGN {
				mark(n.Key)
				mark(n.Value)
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				mark(n.X)
			}
		case *ast.SelectorExpr:
			if takesAddress(info.Selections[n]) {
				mark(n.X)
			}
		}
		return true
	})
	return out
}

// addressedParams returns the parameters of fn whose address its body takes,
// in the order the body first does so: `&res` (or `&res.f`, `&res[i]`), or a
// pointer method called on res, which takes its address implicitly. A closure
// in the body counts, since it can write through the address as well.
func addressedParams(fn *ast.FuncDecl, info *types.Info) []string {
	if fn.Body == nil || info == nil || fn.Type.Params == nil {
		return nil
	}
	params := map[types.Object]bool{}
	for _, field := range fn.Type.Params.List {
		for _, name := range field.Names {
			if obj := info.Defs[name]; obj != nil {
				params[obj] = true
			}
		}
	}
	if len(params) == 0 {
		return nil
	}
	var out []string
	mark := func(e ast.Expr) {
		for {
			switch x := ast.Unparen(e).(type) {
			case *ast.SelectorExpr:
				e = x.X
				continue
			case *ast.IndexExpr:
				e = x.X
				continue
			case *ast.Ident:
				if params[info.Uses[x]] && !slices.Contains(out, x.Name) {
					out = append(out, x.Name)
				}
			}
			return
		}
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				mark(n.X)
			}
		case *ast.SelectorExpr:
			if takesAddress(info.Selections[n]) {
				mark(n.X)
			}
		}
		return true
	})
	return out
}

// steppedParams returns the parameters of fn that its body changes from their
// own value, with `++`, `--` or a compound assignment.
func steppedParams(fn *ast.FuncDecl, info *types.Info) []string {
	if fn.Body == nil || info == nil || fn.Type.Params == nil {
		return nil
	}
	params := map[types.Object]bool{}
	for _, field := range fn.Type.Params.List {
		for _, name := range field.Names {
			if obj := info.Defs[name]; obj != nil {
				params[obj] = true
			}
		}
	}
	var out []string
	mark := func(e ast.Expr) {
		if id, ok := ast.Unparen(e).(*ast.Ident); ok && params[info.Uses[id]] && !slices.Contains(out, id.Name) {
			out = append(out, id.Name)
		}
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.IncDecStmt:
			mark(n.X)
		case *ast.AssignStmt:
			if n.Tok != token.ASSIGN && n.Tok != token.DEFINE {
				for _, lhs := range n.Lhs {
					mark(lhs)
				}
			}
		}
		return true
	})
	return out
}

// recordAddressedVars notes, in Metadata.addressedVars, every package-level
// variable whose address file takes, the way addressedParams does for a
// function's parameters: `&v`, `&v.Field`, `&v[i]`, or a pointer method on v.
// The variable may be declared in another package (`&cfg.Name`).
func recordAddressedVars(file *ast.File, info *types.Info, metadata *Metadata) {
	if info == nil {
		return
	}
	mark := func(e ast.Expr) {
		for {
			if pv := packageVarObject(e, info); pv != nil {
				path := pv.Pkg().Path()
				if metadata.addressedVars == nil {
					metadata.addressedVars = map[string]map[string]bool{}
				}
				if metadata.addressedVars[path] == nil {
					metadata.addressedVars[path] = map[string]bool{}
				}
				metadata.addressedVars[path][pv.Name()] = true
				return
			}
			switch x := ast.Unparen(e).(type) {
			case *ast.SelectorExpr:
				e = x.X
				continue
			case *ast.IndexExpr:
				e = x.X
				continue
			}
			return
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				mark(n.X)
			}
		case *ast.SelectorExpr:
			if takesAddress(info.Selections[n]) {
				mark(n.X)
			}
		}
		return true
	})
}

// recordNonAssignWrites complements Assignment.Target for writes that have no
// ast.AssignStmt. Object identity excludes fields and locally shadowed variables.
func recordNonAssignWrites(file *ast.File, info *types.Info, metadata *Metadata) {
	if info == nil {
		return
	}
	mark := func(expr ast.Expr) {
		if expr == nil {
			return
		}
		pv := packageVarObject(expr, info)
		if pv == nil {
			return
		}
		pkg := pv.Pkg().Path()
		if metadata.nonAssignWrites == nil {
			metadata.nonAssignWrites = map[string]map[string]bool{}
		}
		if metadata.nonAssignWrites[pkg] == nil {
			metadata.nonAssignWrites[pkg] = map[string]bool{}
		}
		metadata.nonAssignWrites[pkg][pv.Name()] = true
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.RangeStmt:
			if n.Tok == token.ASSIGN {
				mark(n.Key)
				mark(n.Value)
			}
		case *ast.IncDecStmt:
			mark(n.X)
		}
		return true
	})
}

// recordInitializerWrites notes, in Metadata.initializerWrites, every
// package-level variable an assignment inside a package-level variable's
// initializer writes. Only a function literal holds statements there, so this
// is the body of `var setup = func() { name = … }` — and of a literal nested
// anywhere in an initializer: a slice of hooks, a struct field, a literal
// inside a literal.
//
// processAssignment records a write only under the function it is in, and
// such a literal is in none: no Function or Method carries its AssignmentMap,
// and recording a Function per literal would grow every real project's
// metadata for a single bit per variable. The variable is identified by the
// type checker's object, as Assignment.Target is, so a local declared in the
// literal with the same name is not a write to it. A write is an assignment,
// an assignment-form range clause (`for _, name = range …`) or an increment;
// a `:=` range clause declares its own variables.
func recordInitializerWrites(file *ast.File, info *types.Info, metadata *Metadata) {
	if info == nil {
		return
	}
	mark := func(pv *types.Var) {
		if pv == nil {
			return
		}
		path := pv.Pkg().Path()
		if metadata.initializerWrites == nil {
			metadata.initializerWrites = map[string]map[string]bool{}
		}
		if metadata.initializerWrites[path] == nil {
			metadata.initializerWrites[path] = map[string]bool{}
		}
		metadata.initializerWrites[path][pv.Name()] = true
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, value := range vs.Values {
				ast.Inspect(value, func(n ast.Node) bool {
					switch n := n.(type) {
					case *ast.AssignStmt:
						for _, lhs := range n.Lhs {
							mark(packageVarObject(lhs, info))
						}
					case *ast.RangeStmt:
						if n.Tok == token.ASSIGN {
							if n.Key != nil {
								mark(packageVarObject(n.Key, info))
							}
							if n.Value != nil {
								mark(packageVarObject(n.Value, info))
							}
						}
					case *ast.IncDecStmt:
						mark(packageVarObject(n.X, info))
					}
					return true
				})
			}
		}
	}
}

// shadowedParams returns the parameters of fn that a declaration in its body
// shadows, in the order the body first does so: `var res = …` or `res := …` in
// an inner block, a range or type-switch variable, a closure's own parameter.
// An identifier spelled like the parameter may then name the local instead, and
// AssignmentMap cannot tell: it keys by name, and a method's map holds no `var`
// declarations or range variables at all.
func shadowedParams(fn *ast.FuncDecl, info *types.Info) []string {
	if fn.Body == nil {
		return nil
	}
	params := paramObjects(fn, info)
	if len(params) == 0 {
		return nil
	}
	var out []string
	mark := func(name string) {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			if param, isParam := params[n.Name]; isParam {
				if obj := info.Defs[n]; obj != nil && obj != param {
					mark(n.Name)
				}
			}
		case *ast.TypeSwitchStmt:
			// The guard `switch res := x.(type)` always declares a new
			// variable, but go/types gives its identifier no object in Defs:
			// it records one per case clause instead (Implicits).
			if as, ok := n.Assign.(*ast.AssignStmt); ok && len(as.Lhs) == 1 {
				if id, ok := as.Lhs[0].(*ast.Ident); ok && params[id.Name] != nil {
					mark(id.Name)
				}
			}
		}
		return true
	})
	return out
}

// shadowDecls returns the writes fn's body makes, by a statement that is no
// assignment, to a local named like one of its parameters, by that name:
//
//	var h = wrap(h)           // Value is wrap(h)
//	var h http.Handler        // Value is empty
//	for _, h := range chain   // Value is chain, which h is an element of
//
// Such a local reads as the parameter unless everything written to it is known,
// and AssignmentMap leaves these out: a method's holds no `var` declaration,
// and neither kind holds a range variable.
//
// A slice variable is recorded whatever its name, since what a slice ends with
// is read from all that was written to it, and so is one that holds a function,
// which a chain may be made of. So is a variable that ranges over a
// parameter, which holds what the caller passed (`for _, h := range hs`), and a
// parameter a range clause assigns (`for _, h = range hs`).
func shadowDecls(fn *ast.FuncDecl, info *types.Info, params map[string]types.Object, pkgName string, fset *token.FileSet, metadata *Metadata) map[string][]Assignment {
	if fn.Body == nil || info == nil {
		return nil
	}
	var out map[string][]Assignment
	add := func(target, value, key ast.Expr, decl, ranged bool) {
		id, ok := ast.Unparen(target).(*ast.Ident)
		if !ok {
			return
		}
		obj := info.ObjectOf(id)
		if obj == nil || id.Name == "_" {
			return
		}
		param, named := params[id.Name]
		shadow := named && obj != param
		overParam := ranged && (named || namesParameter(value, info, params))
		if !shadow && !overParam && !isSlice(obj.Type()) && !isFunc(obj.Type()) {
			return
		}
		write := Assignment{
			VariableName: metadata.StringPool.Get(id.Name),
			Pkg:          metadata.StringPool.Get(pkgName),
			Position:     metadata.positionIndex(id.Pos(), fset),
			Value:        *NewCallArgument(metadata),
			Shadow:       shadow,
			Decl:         decl,
			Range:        ranged,
		}
		if value != nil {
			write.Value = *ExprToCallArgument(value, info, pkgName, fset, metadata)
		}
		if key != nil {
			write.Index = ExprToCallArgument(key, info, pkgName, fset, metadata)
		}
		if out == nil {
			out = map[string][]Assignment{}
		}
		out[id.Name] = append(out[id.Name], write)
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ValueSpec:
			for i, name := range n.Names {
				switch {
				case len(n.Values) == len(n.Names):
					add(name, n.Values[i], nil, true, false)
				case len(n.Values) == 1:
					add(name, n.Values[0], nil, true, false)
				default:
					add(name, nil, nil, true, false)
				}
			}
		case *ast.RangeStmt:
			add(n.Key, n.X, nil, n.Tok == token.DEFINE, true)
			add(n.Value, n.X, n.Key, n.Tok == token.DEFINE, true)
		}
		return true
	})
	return out
}

// localDecls returns what the declarations of local variables in fn's body,
// its closures' included, say about each name (Function.LocalDecls):
//
//	var items []Item          // Unset
//	var items []Item = nil    // Unset
//	var items = []Item{}      // a declaration; the value is an assignment
//	items := fetch()          // a declaration
//	for _, items := range xs  // a declaration
//	json.Decode(&items)       // Addressed
//
// Every declaration form counts towards Decls, because the record keyed by
// name cannot tell two variables of one name apart, and a reader of it must
// know when there are two. Unset and Addressed are kept only for a nilable
// variable, the only kind whose zero value is written as null, and a name is
// listed only when one of the three says something: one declaration of a
// variable that starts with a value and keeps its address is the common case,
// and AssignmentMap already says all there is about it.
func localDecls(fn *ast.FuncDecl, info *types.Info) map[string]LocalDecl {
	if fn.Body == nil || info == nil {
		return nil
	}
	type entry struct {
		decls            int
		unset, addressed bool
	}
	byName := map[string]*entry{}
	of := map[types.Object]*entry{}
	unsetName := map[*ast.Ident]bool{}
	mark := func(e ast.Expr) {
		if id, ok := ast.Unparen(e).(*ast.Ident); ok {
			if en := of[info.Uses[id]]; en != nil {
				en.addressed = true
			}
		}
	}
	var addrOf []ast.Expr
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ValueSpec:
			// Visited before its names, so they are known unset when reached.
			for i, name := range n.Names {
				if len(n.Values) == 0 || (len(n.Values) == len(n.Names) && isPredeclaredNil(n.Values[i], info)) {
					unsetName[name] = true
				}
			}
		case *ast.Ident:
			obj, ok := info.Defs[n]
			if !ok || n.Name == "_" {
				return true
			}
			// A type switch's `v := x.(type)` defines no object of its own
			// (each clause has one), but it declares the name all the same.
			v, isVar := obj.(*types.Var)
			if obj != nil && (!isVar || v.IsField()) {
				return true
			}
			en := byName[n.Name]
			if en == nil {
				en = &entry{}
				byName[n.Name] = en
			}
			en.decls++
			if isVar && nilable(v.Type()) {
				of[obj] = en
				if unsetName[n] {
					en.unset = true
				}
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				addrOf = append(addrOf, n.X)
			}
		case *ast.SelectorExpr:
			// Only the variable itself: `&items[0]` or `&p.f` writes through
			// an element or the pointee, which leaves what it holds alone.
			if takesAddress(info.Selections[n]) {
				addrOf = append(addrOf, n.X)
			}
		}
		return true
	})
	// After the walk: a closure may take the address of a variable it reads
	// before the walk reaches the declaration's object in source order.
	for _, e := range addrOf {
		mark(e)
	}
	var out map[string]LocalDecl
	for name, en := range byName {
		if en.decls < 2 && !en.unset && !en.addressed {
			continue
		}
		if out == nil {
			out = map[string]LocalDecl{}
		}
		out[name] = LocalDecl{Decls: en.decls, Unset: en.unset, Addressed: en.addressed}
	}
	return out
}

// isPredeclaredNil reports whether e is the predeclared nil, not a variable
// that took its name.
func isPredeclaredNil(e ast.Expr, info *types.Info) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return false
	}
	_, isNil := info.Uses[id].(*types.Nil)
	return isNil
}

// nilable reports whether a type's zero value is nil.
func nilable(t types.Type) bool {
	switch t.Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Interface, *types.Chan, *types.Signature:
		return true
	}
	return false
}

// sharedElements names the map and array variables of fn's body, whatever their
// type is called, and says which are used in a way that can change their elements
// without saying so (Function.SharedElements). The
// uses that cannot are the plain ones: an index (`l[k] = v`, `l[k]`), a range,
// `len`, `cap`, `delete` and `clear`, and the variable's own declaration or
// assignment. Anything else (an argument, a slice of it, `&l`, an alias, a
// closure's capture of it by a call) hands it to code this pass does not follow.
func sharedElements(fn *ast.FuncDecl, info *types.Info) map[string]bool {
	if fn.Body == nil || info == nil {
		return nil
	}
	seen := map[string]bool{}
	var stack []ast.Node
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, n)
		id, ok := n.(*ast.Ident)
		if !ok || len(stack) < 2 {
			return true
		}
		v, ok := info.Uses[id].(*types.Var)
		if !ok || v.IsField() {
			return true
		}
		switch v.Type().Underlying().(type) {
		case *types.Map, *types.Array:
		default:
			return true
		}
		parent := stack[len(stack)-2]
		plain := false
		switch p := parent.(type) {
		case *ast.IndexExpr:
			// An index is plain unless its address is taken (`&l[0]`).
			plain = p.X == id
			if plain && len(stack) > 2 {
				if u, ok := stack[len(stack)-3].(*ast.UnaryExpr); ok && u.Op == token.AND {
					plain = false
				}
			}
		case *ast.RangeStmt:
			plain = p.X == id || p.Key == id || p.Value == id
		case *ast.AssignStmt:
			for _, l := range p.Lhs {
				plain = plain || l == ast.Expr(id)
			}
		case *ast.CallExpr:
			plain = isBuiltinCall(p, "len", info) || isBuiltinCall(p, "cap", info) || isBuiltinCall(p, "delete", info) || isBuiltinCall(p, "clear", info)
		}
		seen[id.Name] = seen[id.Name] || !plain
		return true
	})
	if len(seen) == 0 {
		return nil
	}
	return seen
}

// sliceStores returns what fn's body puts in a slice variable's elements other
// than by assigning the variable (Function.SliceStores), by the variable's name:
//
//	hs[i] = h                   // Value is h, Index is i
//	for _, hs[0] = range all    // Value is all, which the element is one of
//	copy(hs[1:], all)           // Value is all, as above, Index is 1
//	set(&hs)                    // Value is empty: anything
//	_ = append(hs[:0], h)       // Value is h, written over hs[0]
//	clear(hs)                   // Value is nil
//	change(hs)                  // Handed is change: it may store in hs
//
// Two variables can share one array (`alias := hs`, `rest := hs[1:]`), and a
// store through either is recorded for both, the other one's without an Index.
// Appending shares it one way only: what is stored in `longer` after
// `longer := append(hs, h)` may land in hs, while a store in hs never reaches
// the elements `longer` adds. That is so while hs is all there is to see of its
// array. Appended to a part that stops short (`hs[:0]`, or a variable made from
// one), elements are written over those hs still has, and any variable sharing
// the array sees them. So it is where `make` left room behind the elements: two
// appends to that variable write the same one. Only the variable the result is
// assigned to has no such store: its value is the append.
//
// A store through a part with an upper bound (`hs[:n]`) can reach past the end
// of hs as well, which is where `longer` has its elements if there was room.
//
// Which of the statements runs first is not considered.
func sliceStores(fn *ast.FuncDecl, info *types.Info, params map[string]types.Object, pkgName string, fset *token.FileSet, metadata *Metadata) map[string][]Assignment {
	if fn.Body == nil || info == nil {
		return nil
	}
	type store struct {
		in            types.Object
		at            token.Pos
		value, index  ast.Expr
		first, ranged bool
		none          bool // stores nil, which no expression in the body says
		handed        *HandedSlice
		// over is set for an append to it, which is a store only where that
		// writes over elements (overwrites).
		over *sliceBase
		// past: what is written to has an upper bound, which may lie past the
		// end of the variable.
		past bool
		// to is the variable an append's result is assigned to.
		to types.Object
	}
	var stores []store
	type link struct {
		to   types.Object
		from sliceBase
	}
	var links []link
	results := map[*ast.CallExpr]types.Object{}
	// short holds the variables that may stop before their array does, and
	// bounded those made with an upper bound, which may go on past the end of
	// the variable they were made from.
	short, bounded := map[types.Object]bool{}, map[types.Object]bool{}
	// clipped tells, of the variables the body sets, which are only ever set to a
	// value without room behind it (`hs[:n:n]`): an append to one is always put
	// in another array.
	clipped := map[types.Object]bool{}
	set := func(target ast.Expr, full bool) {
		if id, ok := ast.Unparen(target).(*ast.Ident); ok {
			obj := info.ObjectOf(id)
			before, known := clipped[obj]
			clipped[obj] = full && isLocalVar(obj) && (before || !known)
		}
	}

	into := func(target, value ast.Expr, ranged bool) {
		if base := backingSlice(target, info); base.obj != nil {
			stores = append(stores, store{in: base.obj, at: target.Pos(), value: value, ranged: ranged, past: base.bounded()})
		}
	}
	element := func(target, value ast.Expr, ranged bool) {
		if ix, ok := ast.Unparen(target).(*ast.IndexExpr); ok {
			n := len(stores)
			into(ix.X, value, ranged)
			// An index into a part of the variable is not one into it, and the
			// last of those a range clause goes through is not known.
			if _, whole := ast.Unparen(ix.X).(*ast.Ident); whole && !ranged && len(stores) > n {
				stores[n].index = ix.Index
			}
		}
	}
	copied := func(target, value ast.Expr) {
		n := len(stores)
		into(target, value, true)
		if len(stores) == n {
			return
		}
		target = ast.Unparen(target)
		open := true // to the end of the variable, as far as the source goes
		if part, ok := target.(*ast.SliceExpr); ok {
			target, stores[n].index, open = ast.Unparen(part.X), part.Low, part.High == nil
		}
		_, whole := target.(*ast.Ident)
		if whole = whole && open; !whole {
			stores[n].index = nil
		}
		stores[n].first = whole && stores[n].index == nil
	}
	passed := func(slice, fun ast.Expr, at token.Pos, arg int, spread bool) {
		n := len(stores)
		if into(slice, nil, false); len(stores) > n {
			stores[n].at, stores[n].handed = at, handedSlice(fun, arg, spread, info, metadata)
		}
	}
	addressed := func(target ast.Expr) {
		into(target, nil, false)
		element(target, nil, false)
		set(target, false)
	}
	share := func(target, value ast.Expr) {
		id, ok := ast.Unparen(target).(*ast.Ident)
		if !ok {
			return
		}
		to, from := info.ObjectOf(id), backingSlice(value, info)
		if to == nil || !isSlice(to.Type()) {
			return
		}
		set(id, from.full && !from.grown)
		if from.obj == nil {
			short[to] = short[to] || from.short
			return
		}
		links = append(links, link{to: to, from: from})
		for _, call := range from.appends {
			results[call] = to
		}
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for i, lhs := range n.Lhs {
				value := n.Rhs[0]
				if len(n.Rhs) == len(n.Lhs) {
					value = n.Rhs[i]
					share(lhs, value)
				} else {
					set(lhs, false)
				}
				element(lhs, value, false)
			}
		case *ast.ValueSpec:
			if len(n.Values) == len(n.Names) {
				for i, name := range n.Names {
					share(name, n.Values[i])
				}
			} else if len(n.Values) == 1 {
				for _, name := range n.Names {
					set(name, false)
				}
			}
		case *ast.RangeStmt:
			if n.Tok == token.ASSIGN {
				element(n.Key, n.X, true)
				element(n.Value, n.X, true)
			}
			set(n.Key, false)
			set(n.Value, false)
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				addressed(n.X)
			}
		case *ast.SelectorExpr:
			if sel := info.Selections[n]; takesAddress(sel) {
				addressed(n.X) // hs.Reset() is (&hs).Reset()
			} else if sel != nil && sel.Kind() == types.MethodVal {
				passed(n.X, n, n.Pos(), ReceiverArg, false)
			}
		case *ast.CallExpr:
			switch {
			case isBuiltinCall(n, "copy", info) && len(n.Args) == 2:
				copied(n.Args[0], n.Args[1])
			case isBuiltinCall(n, "clear", info) && len(n.Args) == 1:
				cleared := len(stores)
				if into(n.Args[0], nil, false); len(stores) > cleared {
					stores[cleared].none = true
				}
			case isBuiltinCall(n, "append", info) && len(n.Args) > 1:
				base := backingSlice(n.Args[0], info)
				if base.obj == nil {
					break
				}
				for i, arg := range n.Args[1:] {
					stores = append(stores, store{
						in: base.obj, at: n.Pos(), value: arg, over: &base, to: results[n],
						ranged: n.Ellipsis.IsValid() && i == len(n.Args)-2,
					})
				}
			default:
				for _, i := range sliceArgs(n, info) {
					passed(n.Args[i], n.Fun, n.Pos(), i, n.Ellipsis.IsValid() && i == len(n.Args)-1)
				}
			}
		}
		return true
	})
	if len(stores) == 0 {
		return nil
	}

	// overwrites reports whether an append to base writes over elements another
	// variable has.
	overwrites := func(base sliceBase) bool { return base.short || (!base.full && short[base.obj]) }
	for again := true; again; {
		again = false
		for _, l := range links {
			if !short[l.to] && overwrites(l.from) {
				short[l.to], again = true, true
			}
			if !bounded[l.to] && (l.from.bounded() || bounded[l.from.obj]) {
				bounded[l.to], again = true, true
			}
		}
	}
	// reaches lists, for a variable, those a store in it may change as well, and
	// reachesPast those only one past its end does.
	reaches, reachesPast := map[types.Object][]types.Object{}, map[types.Object][]types.Object{}
	for _, l := range links {
		if l.to == l.from.obj {
			continue
		}
		reaches[l.to] = append(reaches[l.to], l.from.obj)
		if !l.from.grown || overwrites(l.from) {
			reaches[l.from.obj] = append(reaches[l.from.obj], l.to)
		} else if !l.from.full && !clipped[l.from.obj] {
			reachesPast[l.from.obj] = append(reachesPast[l.from.obj], l.to)
		}
	}

	var out map[string][]Assignment
	for _, s := range stores {
		if s.over != nil && !overwrites(*s.over) {
			continue
		}
		write := Assignment{
			Pkg:      metadata.StringPool.Get(pkgName),
			Position: metadata.positionIndex(s.at, fset),
			Value:    *NewCallArgument(metadata),
			Range:    s.ranged,
			Handed:   s.handed,
		}
		if s.value != nil {
			write.Value = *ExprToCallArgument(s.value, info, pkgName, fset, metadata)
		}
		if s.none {
			write.Value.SetKind(KindIdent)
			write.Value.SetName("nil")
			write.Value.SetType("nil")
		}
		var index *CallArgument
		switch {
		case s.index != nil:
			index = ExprToCallArgument(s.index, info, pkgName, fset, metadata)
		case s.first:
			index = NewCallArgument(metadata)
			index.SetKind(KindLiteral)
			index.SetValue("0")
		}
		changed := []types.Object{s.in}
		past := s.over == nil && (s.past || bounded[s.in])
		for i := 0; i < len(changed); i++ {
			obj := changed[i]
			others := reaches[obj]
			if past {
				others = slices.Concat(others, reachesPast[obj])
			}
			for _, other := range others {
				if !slices.Contains(changed, other) {
					changed = append(changed, other)
				}
			}
			if obj == s.to {
				continue
			}
			write, name := write, obj.Name()
			if obj == s.in {
				write.Index = index
			}
			write.VariableName = metadata.StringPool.Get(name)
			write.Shadow = params[name] != nil && params[name] != obj
			if out == nil {
				out = map[string][]Assignment{}
			}
			out[name] = append(out[name], write)
		}
	}
	return out
}

// sliceArgs returns the arguments of a call that the function called takes as a
// slice, and so can store in. One listed for a `...[]H` is not: like any slice
// put in another, it is not followed. None for a conversion or a predeclared
// function.
func sliceArgs(call *ast.CallExpr, info *types.Info) []int {
	fun := info.Types[call.Fun]
	if fun.IsType() || fun.IsBuiltin() || fun.Type == nil {
		return nil
	}
	sig, ok := fun.Type.Underlying().(*types.Signature)
	if !ok {
		return nil
	}
	var out []int
	for i := range call.Args {
		if i >= sig.Params().Len() || (sig.Variadic() && i == sig.Params().Len()-1 && !call.Ellipsis.IsValid()) {
			break
		}
		// One taken as an interface can be asserted back to the slice it is
		// (`v.([]H)[0] = h`), which backingSlice reads as a store in v.
		param := sig.Params().At(i).Type()
		if isSlice(param) || (types.IsInterface(param) && isSlice(info.TypeOf(call.Args[i]))) {
			out = append(out, i)
		}
	}
	return out
}

// handedSlice names the function that a call of fun passes a slice to.
func handedSlice(fun ast.Expr, arg int, spread bool, info *types.Info, metadata *Metadata) *HandedSlice {
	var name, pkg, recv string
	var fn *types.Func
	fun = ast.Unparen(fun)
	switch x := fun.(type) {
	case *ast.IndexExpr: // an instance of a generic function
		fun = x.X
	case *ast.IndexListExpr:
		fun = x.X
	}
	switch x := fun.(type) {
	case *ast.Ident:
		fn, _ = info.Uses[x].(*types.Func)
	case *ast.SelectorExpr:
		// A method expression takes its receiver as the first argument.
		if sel := info.Selections[x]; sel == nil || sel.Kind() == types.MethodVal {
			fn, _ = info.Uses[x.Sel].(*types.Func)
		}
	}
	if fn != nil && fn.Pkg() != nil {
		if r := fn.Origin().Type().(*types.Signature).Recv(); r == nil {
			name, pkg = fn.Name(), fn.Pkg().Path()
		} else if !types.IsInterface(r.Type()) {
			name, pkg, recv = fn.Name(), fn.Pkg().Path(), getReceiverTypeString(r.Type())
		}
	}
	return &HandedSlice{
		Name: metadata.StringPool.Get(name), Pkg: metadata.StringPool.Get(pkg), RecvType: metadata.StringPool.Get(recv),
		Arg: arg, Spread: spread,
	}
}

// sliceBase is the slice variable whose array an expression's value may share.
type sliceBase struct {
	// obj is the variable, nil when the expression names none. Of the rest only
	// short is then set, for an array `make` gives room.
	obj types.Object
	// grown: the value has more appended to it.
	grown bool
	// short: the value may stop before the variable does (`hs[:1]`), so that
	// appending to it writes over the variable's elements.
	short bool
	// full: the value has no room behind it (`hs[:n:n]`), so that appending to
	// it makes another array.
	full bool
	// appends are the calls that grow it, each the base of the one before.
	appends []*ast.CallExpr
}

// bounded reports whether the value is cut at an upper bound, below the end of
// the variable or above it: `hs[:n]` may go on to the end of the array.
func (b sliceBase) bounded() bool { return b.short || b.full }

// backingSlice returns the variable an expression's value may share an array
// with: the variable itself, a part of it, another type of it, or it with more
// appended.
func backingSlice(e ast.Expr, info *types.Info) (base sliceBase) {
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.SliceExpr:
			if x.High != nil && !base.full {
				base.full = x.Max != nil && !base.short && types.ExprString(x.High) == types.ExprString(x.Max) && steady(x.High, info)
				base.short = !base.full
			}
			e = x.X
		case *ast.CallExpr:
			switch {
			case len(x.Args) == 1 && info.Types[x.Fun].IsType():
			case len(x.Args) > 0 && isBuiltinCall(x, "append", info):
				if len(x.Args) > 1 {
					base.grown = true
					base.appends = append(base.appends, x)
				}
			case len(x.Args) == 3 && isBuiltinCall(x, "make", info):
				return sliceBase{short: !base.full}
			default:
				return sliceBase{}
			}
			e = x.Args[0]
		case *ast.TypeAssertExpr:
			// What an interface holds, if it is the slice asserted, is the
			// slice it was given: a store in the result is one in that.
			id, ok := ast.Unparen(x.X).(*ast.Ident)
			if !ok || !isSlice(info.TypeOf(x)) {
				return sliceBase{}
			}
			if base.obj = info.ObjectOf(id); base.obj == nil || !types.IsInterface(base.obj.Type()) {
				return sliceBase{}
			}
			return base
		case *ast.Ident:
			if base.obj = info.ObjectOf(x); base.obj == nil || !isSlice(base.obj.Type()) {
				return sliceBase{}
			}
			return base
		default:
			return sliceBase{}
		}
	}
}

// steady reports whether an expression written twice in one statement has one
// value: nothing in it is called but len, cap and conversions, or received.
func steady(e ast.Expr, info *types.Info) bool {
	out := true
	ast.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			out = out && (info.Types[n.Fun].IsType() || isBuiltinCall(n, "len", info) || isBuiltinCall(n, "cap", info))
		case *ast.UnaryExpr:
			out = out && n.Op != token.ARROW
		}
		return out
	})
	return out
}

// isBuiltinCall reports whether call is one of the predeclared function name,
// and not of something declared under that name.
func isBuiltinCall(call *ast.CallExpr, name string, info *types.Info) bool {
	id, ok := ast.Unparen(call.Fun).(*ast.Ident)
	return ok && id.Name == name && info.Uses[id] == types.Universe.Lookup(name)
}

// literalVars returns, by the position of each function literal in fn's body,
// the variables of fn the literal reads (Method.LiteralVars), once each, and
// every element it reads of one that is a slice (`hs[i]`). Only the length of
// one, `len(hs)`, says nothing of what it holds and does not count.
//
// It tells whether a literal wraps a handler of the caller's, so it is recorded
// where one can take the handler's place: for every literal of a variadic fn,
// which may be stored in a chain, and for one assigned to a parameter
// (`h = func(c *gin.Context) { next(c) }`).
func literalVars(fn *ast.FuncDecl, info *types.Info, params map[string]types.Object, pkgName string, fset *token.FileSet, metadata *Metadata) map[string][]CallArgument {
	if fn.Body == nil || info == nil || len(params) == 0 {
		return nil
	}
	_, variadic := fn.Type.Params.List[len(fn.Type.Params.List)-1].Type.(*ast.Ellipsis)
	var out map[string][]CallArgument
	read := func(lit *ast.FuncLit) {
		at := metadata.positionString(lit.Pos(), fset)
		seen := map[types.Object]bool{}
		outside := func(e ast.Expr) *types.Var {
			id, ok := ast.Unparen(e).(*ast.Ident)
			if !ok {
				return nil
			}
			v, ok := info.Uses[id].(*types.Var)
			if !ok || v.Pos() < fn.Pos() || v.Pos() >= fn.End() || (v.Pos() >= lit.Pos() && v.Pos() < lit.End()) {
				return nil
			}
			return v
		}
		add := func(e ast.Expr) {
			if out == nil {
				out = map[string][]CallArgument{}
			}
			out[at] = append(out[at], *ExprToCallArgument(e, info, pkgName, fset, metadata))
		}
		var visit func(n ast.Node) bool
		visit = func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				return !isBuiltinCall(n, "len", info) && !isBuiltinCall(n, "cap", info)
			case *ast.IndexExpr:
				if v := outside(n.X); v != nil && isSlice(v.Type()) {
					add(n)
					ast.Inspect(n.Index, visit)
					return false
				}
			case *ast.Ident:
				if v := outside(n); v != nil && !seen[v] {
					seen[v] = true
					add(n)
				}
			}
			return true
		}
		ast.Inspect(lit.Body, visit)
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			if variadic {
				read(n)
			}
		case *ast.AssignStmt:
			if variadic || len(n.Lhs) != len(n.Rhs) {
				return true
			}
			for i, lhs := range n.Lhs {
				if lit, ok := ast.Unparen(n.Rhs[i]).(*ast.FuncLit); ok && namesParameter(lhs, info, params) {
					read(lit)
				}
			}
		}
		return true
	})
	return out
}

// isSlice reports whether t is a slice, declared under a name or not.
func isSlice(t types.Type) bool {
	if t == nil {
		return false
	}
	_, ok := t.Underlying().(*types.Slice)
	return ok
}

// isFunc reports whether t is a function type, declared under a name or not.
func isFunc(t types.Type) bool {
	if t == nil {
		return false
	}
	_, ok := t.Underlying().(*types.Signature)
	return ok
}

// isArray reports whether t is an array or a pointer to one, declared under a
// name or not.
func isArray(t types.Type) bool {
	if t == nil {
		return false
	}
	if ptr, ok := t.Underlying().(*types.Pointer); ok {
		t = ptr.Elem()
	}
	_, ok := t.Underlying().(*types.Array)
	return ok
}

// namesParameter reports whether e is the bare name of one of params.
func namesParameter(e ast.Expr, info *types.Info, params map[string]types.Object) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return false
	}
	obj, named := params[id.Name]
	return named && info.ObjectOf(id) == obj
}

// paramObjects maps each named parameter of fn to the variable go/types
// declares for it, or returns nil when there is none to map.
func paramObjects(fn *ast.FuncDecl, info *types.Info) map[string]types.Object {
	if info == nil || fn.Type == nil || fn.Type.Params == nil {
		return nil
	}
	var params map[string]types.Object
	for _, field := range fn.Type.Params.List {
		for _, name := range field.Names {
			if obj := info.Defs[name]; obj != nil {
				if params == nil {
					params = map[string]types.Object{}
				}
				params[name.Name] = obj
			}
		}
	}
	return params
}

// markShadowWrites sets Assignment.Shadow on the assignments stmt records that
// write a variable named like one of the declaration's parameters without
// being it: the identifier on the left resolves to another object, declared by
// this statement (`v := 0` in an inner block) or by an earlier one in a scope
// the statement sits in. Only an identifier is judged; a field or element
// store on the left is left as recorded. The guard of `switch v := x.(type)`
// declares a variable per clause and has no object itself, which Defs records
// as nil.
func markShadowWrites(stmt *ast.AssignStmt, info *types.Info, params map[string]types.Object, assigns []Assignment, metadata *Metadata) {
	if len(params) == 0 || len(assigns) == 0 {
		return
	}
	for i := range assigns {
		name := metadata.StringPool.GetString(assigns[i].VariableName)
		param, ok := params[name]
		if !ok {
			continue
		}
		for _, lhs := range stmt.Lhs {
			if id, ok := ast.Unparen(lhs).(*ast.Ident); ok && id.Name == name {
				obj := info.ObjectOf(id)
				_, declared := info.Defs[id]
				if obj != param && (obj != nil || declared) {
					assigns[i].Shadow = true
				}
				break
			}
		}
	}
}

// markDeclWrites sets Assignment.Decl on the assignments stmt records that
// declare the variable they write: `out := 0`, `var out = 0`. A `:=` that
// reuses a name already declared in the same scope (`out, err := f()`) writes
// that existing variable and is left unmarked, as go/types records it a use.
func markDeclWrites(stmt *ast.AssignStmt, info *types.Info, assigns []Assignment, metadata *Metadata) {
	if info == nil || len(assigns) == 0 {
		return
	}
	for i := range assigns {
		name := metadata.StringPool.GetString(assigns[i].VariableName)
		for _, lhs := range stmt.Lhs {
			if id, ok := ast.Unparen(lhs).(*ast.Ident); ok && id.Name == name {
				// A type switch guard declares one variable per case clause, so
				// go/types gives its identifier no Defs entry (see Implicits).
				assigns[i].Decl = info.Defs[id] != nil || isTypeSwitchGuard(stmt)
				break
			}
		}
	}
}

// isTypeSwitchGuard reports whether stmt is the `v := x.(type)` of a type switch.
func isTypeSwitchGuard(stmt *ast.AssignStmt) bool {
	if stmt.Tok != token.DEFINE || len(stmt.Rhs) != 1 {
		return false
	}
	ta, ok := ast.Unparen(stmt.Rhs[0]).(*ast.TypeAssertExpr)
	return ok && ta.Type == nil
}

// callbackHasParams reports whether the call is handed a function that takes
// parameters, and no function that takes none. A zero-parameter callback is
// how a house router scopes by nesting; a callback with parameters is given
// values of its own, as chi's Route and Group are given a router (issue #1124).
// A call that passes both keeps the nesting reading, which is the one a
// missing prefix cannot recover.
func callbackHasParams(call *ast.CallExpr, info *types.Info) bool {
	if info == nil || call == nil {
		return false
	}
	hasParams, hasZero := false, false
	for _, arg := range call.Args {
		t := info.TypeOf(arg)
		if t == nil {
			continue
		}
		sig, ok := t.Underlying().(*types.Signature)
		if !ok {
			continue
		}
		if sig.Params().Len() == 0 {
			hasZero = true
		} else {
			hasParams = true
		}
	}
	return hasParams && !hasZero
}

// capturedVariable says where the variable a function literal's call is made on
// is declared, when it is not the literal itself: a local or parameter of a
// function around it. A package variable, a field and anything the literal
// declares are not captured.
func (m *Metadata) capturedVariable(edge *CallGraphEdge, id *ast.Ident, call *ast.CallExpr, file *ast.File, info *types.Info, fset *token.FileSet, pkgName string) *Capture {
	if info == nil {
		return nil
	}
	v, ok := info.Uses[id].(*types.Var)
	if !ok || v.IsField() || v.Pkg() == nil || v.Parent() == nil || v.Parent() == v.Pkg().Scope() {
		return nil
	}
	lit := findEnclosingFunctionLiteral(file, call.Pos())
	if lit == nil || (lit.Pos() <= v.Pos() && v.Pos() <= lit.End()) {
		return nil
	}
	name, parts, sig := getEnclosingFunctionName(file, v.Pos(), info, fset, m)
	if name == "" {
		return nil
	}
	from := edge.NewCall(m.StringPool.Get(name), m.StringPool.Get(pkgName), -1, m.StringPool.Get(parts), m.StringPool.Get(getScope(name)))
	from.SignatureStr = m.StringPool.Get(sig)
	late, dead, handedTo, stored, outer := literalRunsLater(file, call.Pos(), v.Pos())
	if dead {
		return nil
	}
	// A literal kept in a local runs where the local is called, so the calls
	// that are scoped by an enclosing call there scope what the literal registers.
	for _, name := range stored {
		for _, use := range m.usesOf(info, info.ObjectOf(name)) {
			if use == name.Pos() {
				continue
			}
			_, _, at, _, _ := literalRunsLater(file, use, v.Pos())
			handedTo = append(handedTo, at...)
			handedTo = append(handedTo, callTaking(file, use))
		}
	}
	c := &Capture{From: *from, FromFunc: declaredFuncKey(file, info, v.Pos(), name), Rewritten: m.writesOf(file, info, v) > 1, Late: late, Param: isParamVar(v)}
	if outer != nil {
		c.At = m.positionIndex(outer.Pos(), fset)
	}
	for _, h := range handedTo {
		if h != nil {
			c.HandedTo = append(c.HandedTo, m.positionIndex(h.Pos(), fset))
		}
	}
	return c
}

// literalRunsLater reports about the function literals that hold pos and not
// declared. later: one is written where it is not run, which is any use but
// calling it on the spot or handing it to a call (`defer` and `go` call it, but
// not now). handedTo: the calls one is an argument of. dead: one is thrown away (`_ = func() {…}`), so it never runs.
func literalRunsLater(file *ast.File, pos, declared token.Pos) (later, dead bool, handedTo []*ast.CallExpr, stored []*ast.Ident, outer *ast.FuncLit) {
	var stack []ast.Node
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if (n.Pos()+1 > pos || pos > n.End()-1) && n.Pos().IsValid() && n.End().IsValid() {
			return false
		}
		if lit, isLit := n.(*ast.FuncLit); isLit && (declared < lit.Pos() || lit.End() < declared) {
			if outer == nil {
				outer = lit
			}
			switch literalUseOf(lit, stack) {
			case literalHanded:
				call, _ := parentOf(stack).(*ast.CallExpr)
				handedTo = append(handedTo, call)
				later = later || postponed(call, stack)
			case literalLater:
				later = true
			case literalStored:
				later = true
				dead = dead || discarded(lit, stack)
				if name := storedName(lit, stack); name != nil {
					stored = append(stored, name)
				}
			}
		}
		stack = append(stack, n)
		return true
	})
	return later, dead, handedTo, stored, outer
}

type literalUse int

const (
	literalNow    literalUse = iota // called on the spot
	literalHanded                   // handed to a call
	literalLater                    // deferred, started as a goroutine, or kept somewhere
	literalStored                   // kept in a local variable
)

// postponed reports whether a call on stack is the one of a `defer` or `go`, so
// that a literal it is handed runs later than it is written.
func postponed(call *ast.CallExpr, stack []ast.Node) bool {
	return slices.ContainsFunc(stack, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.DeferStmt:
			return n.Call == call
		case *ast.GoStmt:
			return n.Call == call
		}
		return false
	})
}

// parentOf is what holds a node below stack's last one, past parentheses, or nil.
func parentOf(stack []ast.Node) ast.Node {
	for i := len(stack) - 1; i >= 0; i-- {
		if _, paren := stack[i].(*ast.ParenExpr); !paren {
			return stack[i]
		}
	}
	return nil
}

// literalUseOf classifies how a literal, below stack's last node, is used.
func literalUseOf(lit *ast.FuncLit, stack []ast.Node) literalUse {
	var child ast.Node = lit
	i := len(stack) - 1
	for ; i >= 0; i-- {
		if _, paren := stack[i].(*ast.ParenExpr); !paren {
			break
		}
		child = stack[i]
	}
	if i < 0 {
		return literalLater
	}
	switch parent := stack[i].(type) {
	case *ast.CallExpr:
		if parent.Fun != child {
			return literalHanded
		}
		if i > 0 {
			switch stack[i-1].(type) {
			case *ast.GoStmt, *ast.DeferStmt:
				return literalLater
			}
		}
		return literalNow
	case *ast.AssignStmt, *ast.ValueSpec:
		return literalStored
	}
	return literalLater
}

// storedName is the local a literal below stack's last node is assigned to.
func storedName(lit *ast.FuncLit, stack []ast.Node) *ast.Ident {
	switch parent := parentOf(stack).(type) {
	case *ast.AssignStmt:
		if len(parent.Lhs) == len(parent.Rhs) {
			for i, rhs := range parent.Rhs {
				if ast.Unparen(rhs) == lit {
					id, _ := parent.Lhs[i].(*ast.Ident)
					return id
				}
			}
		}
	case *ast.ValueSpec:
		if len(parent.Names) == len(parent.Values) {
			for i, v := range parent.Values {
				if ast.Unparen(v) == lit {
					return parent.Names[i]
				}
			}
		}
	}
	return nil
}

// callTaking is the innermost call that has the identifier at pos as an
// argument, or nil.
func callTaking(file *ast.File, pos token.Pos) *ast.CallExpr {
	var found *ast.CallExpr
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil || n.Pos() > pos || pos > n.End() {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok {
			for _, a := range call.Args {
				if a.Pos() == pos {
					found = call
				}
			}
		}
		return true
	})
	return found
}

// usesOf is the positions that read obj, found in info's file.
func (m *Metadata) usesOf(info *types.Info, obj types.Object) []token.Pos {
	if obj == nil {
		return nil
	}
	if m.uses == nil {
		m.uses = map[*types.Info]map[types.Object][]token.Pos{}
	}
	index := m.uses[info]
	if index == nil {
		index = map[types.Object][]token.Pos{}
		for id, o := range info.Uses {
			index[o] = append(index[o], id.Pos())
		}
		for _, at := range index {
			slices.Sort(at) // info.Uses is a map: what reads this interns in its order
		}
		m.uses[info] = index
	}
	return index[obj]
}

// writesOf counts the values a variable is given in its file: where it is
// declared (a parameter gets one there), by assignment, and by a range clause.
// Taking its address counts as well, since anything may be written through it.
func (m *Metadata) writesOf(file *ast.File, info *types.Info, v types.Object) int {
	if m.writes == nil {
		m.writes = map[*ast.File]map[types.Object]int{}
	}
	counts := m.writes[file]
	if counts == nil {
		counts = map[types.Object]int{}
		note := func(e ast.Expr) {
			if id, ok := ast.Unparen(e).(*ast.Ident); ok {
				counts[info.ObjectOf(id)]++
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				for _, lhs := range n.Lhs {
					note(lhs)
				}
			case *ast.ValueSpec:
				if len(n.Values) > 0 {
					for _, name := range n.Names {
						note(name)
					}
				}
			case *ast.RangeStmt:
				note(n.Key)
				note(n.Value)
			case *ast.Field:
				for _, name := range n.Names {
					note(name)
				}
			case *ast.UnaryExpr:
				if n.Op == token.AND {
					note(n.X)
				}
			}
			return true
		})
		m.writes[file] = counts
	}
	return counts[v]
}

// discarded reports whether a literal is assigned to the blank identifier, which
// is how Go lets one that nothing runs be written. A local that holds one must
// be read, and what reads it is not followed here.
func discarded(lit *ast.FuncLit, stack []ast.Node) bool {
	blank := func(e ast.Expr) bool {
		id, ok := e.(*ast.Ident)
		return ok && id.Name == "_"
	}
	switch parent := parentOf(stack).(type) {
	case *ast.AssignStmt:
		for i, rhs := range parent.Rhs {
			if ast.Unparen(rhs) == lit && len(parent.Lhs) == len(parent.Rhs) && blank(parent.Lhs[i]) {
				return true
			}
		}
	case *ast.ValueSpec:
		for i, v := range parent.Values {
			if ast.Unparen(v) == lit && len(parent.Names) == len(parent.Values) && blank(parent.Names[i]) {
				return true
			}
		}
	}
	return false
}

// takesAddress reports whether a method selection takes its operand's address
// implicitly: a pointer method selected on a value that is not a pointer.
func takesAddress(sel *types.Selection) bool {
	if sel == nil || sel.Kind() != types.MethodVal {
		return false
	}
	sig, ok := sel.Obj().Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	if _, ptrRecv := sig.Recv().Type().(*types.Pointer); !ptrRecv {
		return false
	}
	_, ptrOperand := sel.Recv().Underlying().(*types.Pointer)
	return !ptrOperand
}

// hasNakedReturn reports whether fn returns its named results with a bare
// `return` — the one return statement extractReturns cannot record. A closure's
// returns are its own, as there.
func hasNakedReturn(fn *ast.FuncDecl) bool {
	if fn.Body == nil || fn.Type.Results == nil || fn.Type.Results.NumFields() == 0 {
		return false
	}
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(n.Results) == 0 {
				found = true
			}
		}
		return !found
	})
	return found
}

func hasResultDefer(fn *ast.FuncDecl) bool {
	if fn.Body == nil || fn.Type.Results == nil || len(fn.Type.Results.List) == 0 || len(fn.Type.Results.List[0].Names) == 0 {
		return false
	}
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.DeferStmt:
			found = true
		}
		return !found
	})
	return found
}

func buildCallGraph(files map[string]*ast.File, pkgs map[string]map[string]*ast.File, pkgName string, fileToInfo map[*ast.File]*types.Info, fset *token.FileSet, funcMap map[string]*ast.FuncDecl, metadata *Metadata) {
	// Stable file order within the package (files is a map) so call-graph edge
	// order is deterministic across runs.
	fileNames := make([]string, 0, len(files))
	for fileName := range files {
		fileNames = append(fileNames, fileName)
	}
	sort.Strings(fileNames)
	for _, fileName := range fileNames {
		metadata.Guard().Check()
		file := files[fileName]
		var argMap = map[string]*CallArgument{}
		var calleeMap = map[string]*CallGraphEdge{}

		info := fileToInfo[file]

		// The assignment each right-hand-side call stores into, recorded when
		// the statement is met (before its calls are). Parentheses and type
		// conversions are looked through: `x = Router(NewRouter())` stores
		// NewRouter()'s result, and the conversion is not a call the graph
		// records, so without that the store had no producer at all.
		rhsAssign := map[*ast.CallExpr]*ast.AssignStmt{}
		metadata.tagValues = switchTagValues(file, info)
		metadata.parsed = parsedResultsOf(file, info)
		metadata.recordGates(file, info, pkgName, fset)
		seenLiterals := map[*ast.CompositeLit]bool{}

		ast.Inspect(file, func(n ast.Node) bool {
			if n == nil {
				return true
			}

			// A struct literal is visited before its elements, so its keyed
			// call elements are named here before the calls themselves are.
			if lit, pointer := fieldLiteralAt(n, seenLiterals); lit != nil {
				for _, store := range literalFieldStores(lit, pointer, info, pkgName, fset, metadata) {
					if call, ok := store.valueExpr.(*ast.CallExpr); ok {
						if metadata.literalFieldCalls == nil {
							metadata.literalFieldCalls = map[*ast.CallExpr]string{}
						}
						metadata.literalFieldCalls[call] = store.name
					}
				}
			}

			if call, ok := n.(*ast.CallExpr); ok {
				// A conversion is met before the call it converts, and is not the
				// producer: it leaves a pending assignment for that call
				// (`x = Router(NewRouter())`).
				if unwrapConversions(call, info) != ast.Expr(call) {
					processCallExpression(call, file, pkgs, pkgName, nil, fileToInfo, funcMap, fset, metadata, info, calleeMap, argMap)
					return true
				}
				// An assignment belongs to a call only if the call IS one of its
				// right-hand sides, matched by identity. A single "pending"
				// statement went wrong both ways: `c := &Ctx{…}` has no call there
				// and was handed to the next call the walk met — `c.JSON(…)` on the
				// following line — which recorded itself as the producer of `c`
				// (issue #550); and in `a, b := f(func() int { n := x(); … }()), g()`
				// the nested `n := x()` displaced the outer statement before the
				// walk reached g, leaving the producer of `b` with no assignment
				// (issue #631).
				processCallExpression(call, file, pkgs, pkgName, rhsAssign[call], fileToInfo, funcMap, fset, metadata, info, calleeMap, argMap)
			} else if assign, ok := n.(*ast.AssignStmt); ok {
				for _, rhs := range assign.Rhs {
					if call, ok := unwrapConversions(rhs, info).(*ast.CallExpr); ok {
						rhsAssign[call] = assign
					}
				}
			} else if decl, ok := n.(*ast.DeclStmt); ok {
				// `var v = Build()` stores Build()'s result as `v := Build()`
				// does; without the statement the call produced no variable.
				for _, assign := range declAssigns(decl) {
					for _, rhs := range assign.Rhs {
						if call, ok := unwrapConversions(rhs, info).(*ast.CallExpr); ok {
							rhsAssign[call] = assign
						}
					}
				}
			}

			return true
		})

		// Chained callees key calleeMap by callPosition(call) while handleCallExpr
		// keeps arg.Position at call.Pos() for assignment matching. Index chained
		// edges by their call.Pos() as a fallback so inline chained arguments like
		// newBuilder().Handler() still link to their CallGraphEdge.
		calleeByCallPos := make(map[string]*CallGraphEdge)
		for _, edge := range calleeMap {
			if edge.Callee.Position != edge.Position && edge.Position >= 0 {
				if id := edge.Callee.InstanceID(); id != "" {
					if at := strings.IndexByte(id, '@'); at >= 0 {
						alt := id[:at] + "@" + metadata.StringPool.GetString(edge.Position)
						// Several links of a chain share the key: the first one written.
						if first := calleeByCallPos[alt]; first == nil || edge.Callee.Position < first.Callee.Position {
							calleeByCallPos[alt] = edge
						}
					}
				}
			}
		}
		lookupCallee := func(arg *CallArgument) *CallGraphEdge {
			if key := argCallKey(arg); key != "" {
				if edge, ok := calleeMap[key]; ok {
					// The argument is this call, so it takes the call's ID: its own
					// names the first call of the chain, and what is registered on
					// `reg(r.Group("/a").Group("/b"))` hung beside the group.
					calleeID := strings.TrimPrefix(edge.Callee.InstanceID(), "*")
					arg.idstr = &calleeID
					return edge
				}
			}
			id := arg.ID()
			if edge, ok := calleeMap[id]; ok {
				return edge
			}
			return calleeByCallPos[id]
		}
		for _, arg := range argMap {
			if edge := lookupCallee(arg); edge != nil {
				arg.Edge = edge
			}
		}
		// A parameter's argument is a copy of the call's own, taken before the
		// calls it holds were linked above: link it the same way, or a call
		// passed inline (`reg(dirAt(gt, "/c"))`) has no edge wherever it is
		// read through the parameter it was passed for (issue #760).
		for _, edge := range calleeMap {
			for param, arg := range edge.ParamArgMap {
				if arg.Edge != nil || arg.GetKind() != KindCall {
					continue
				}
				if linked := lookupCallee(&arg); linked != nil {
					arg.Edge = linked
					edge.ParamArgMap[param] = arg
				}
			}
		}
	}
}

func getTypeWithGenerics(expr ast.Expr, info *types.Info) types.Type {
	var (
		instance types.Object
		found    bool
	)

	if indexExpr, ok := expr.(*ast.IndexExpr); ok {
		return getTypeWithGenerics(indexExpr.X, info)
	}

	// First try to get instance information for generics
	switch fun := expr.(type) {
	case *ast.Ident:
		instance, found = info.Uses[fun]
	case *ast.SelectorExpr:
		instance, found = info.Uses[fun.Sel]
	case *ast.ParenExpr:
		if ident, ok := fun.X.(*ast.Ident); ok {
			instance, found = info.Uses[ident]
		}
	}
	if found {
		typ := instance.Type()
		if basicTyp, ok := typ.(*types.Basic); !ok || basicTyp.Kind() != types.Invalid {
			return typ
		}
	}

	// Fallback to TypeOf for non-generic types
	if typ := info.TypeOf(expr); typ != nil {
		return typ
	}

	return nil
}

// processCallExpression processes a function call expression and returns the
// edge recorded for it: the edge already in calleeMap when the call was met
// before, or nil when the call records none (a type conversion, or a callee
// that could not be named). A chained call's ChainParent is read from this
// result, never from the end of CallGraph: the receiver may record no edge at
// all (`(Router(r)).GET(…)`) or have recorded one earlier.
// argCallKey returns the call-graph key of a call argument that is chained on
// another call, built from the position of its method selector, or "" when the
// argument is not such a call. Every call of one chain shares call.Pos(), which
// is the argument's Position, so looking a chained argument up by ID() finds
// the first call of a chain that repeats a method name, while the chained
// callee is keyed by its selector (callPosition; CodeRabbit review on PR #1159).
func argCallKey(arg *CallArgument) string {
	if arg == nil || arg.GetKind() != KindCall || arg.Fun == nil || arg.Meta == nil {
		return ""
	}
	fun := arg.Fun
	if fun.GetKind() == KindCall {
		// factory()(7): key the outer invocation by its Lparen.
		if lp := arg.Meta.directInvocPos[fun]; lp != "" {
			id := arg.ID()
			pos := arg.GetPosition()
			if pos != "" && lp != pos && strings.HasSuffix(id, "@"+pos) {
				return strings.TrimSuffix(id, "@"+pos) + "@" + lp
			}
		}
		return ""
	}
	if fun.GetKind() != KindSelector || fun.Sel == nil || fun.Sel.Position < 0 {
		return ""
	}
	chained := false
	for x := fun.X; x != nil; {
		switch x.GetKind() {
		case KindCall:
			chained = true
			x = nil
		case KindSelector:
			x = x.X
		default:
			// An instantiation (recv.Step[int]()) is recorded as its own kind;
			// look through it to the selector or call it instantiates.
			if x.X == nil || (x.GetKind() != KindIndex && x.GetKind() != KindIndexList) {
				return ""
			}
			x = x.X
		}
	}
	if !chained {
		return ""
	}
	id := arg.ID()
	pos := arg.GetPosition()
	sel := arg.Meta.StringPool.GetString(fun.Sel.Position)
	if pos == "" || sel == "" || sel == pos || !strings.HasSuffix(id, "@"+pos) {
		return ""
	}
	return strings.TrimSuffix(id, "@"+pos) + "@" + sel
}

// chainRepeatsName reports whether call, or a call it is chained on, is a
// method call named name.
func chainRepeatsName(call *ast.CallExpr, name string) bool {
	for call != nil {
		switch fn := ast.Unparen(call.Fun).(type) {
		case *ast.SelectorExpr:
			if fn.Sel.Name == name {
				return true
			}
			// A field selection between calls (b.Step("a").Field.Step("b"))
			// does not end the chain.
			recv := ast.Unparen(fn.X)
			for {
				sel, ok := recv.(*ast.SelectorExpr)
				if !ok {
					break
				}
				recv = ast.Unparen(sel.X)
			}
			switch x := recv.(type) {
			case *ast.CallExpr:
				call = x
			case *ast.IndexExpr:
				c, _ := ast.Unparen(x.X).(*ast.CallExpr)
				call = c
			case *ast.IndexListExpr:
				c, _ := ast.Unparen(x.X).(*ast.CallExpr)
				call = c
			default:
				return false
			}
		case *ast.CallExpr:
			call = fn
		default:
			return false
		}
	}
	return false
}

// callPosition returns a source position that distinguishes chained calls in
// one statement (e.g. app.Get("/a", h).Get("/b", h)). Every call in a chain
// shares the root receiver's call.Pos(), so using call.Pos() gave two same-verb
// calls the same InstanceID and dropped the rest from calleeMap (issue #1037).
// Unchained calls keep call.Pos() so existing position records stay unchanged.
func callPosition(call *ast.CallExpr) token.Pos {
	switch fn := ast.Unparen(call.Fun).(type) {
	case *ast.SelectorExpr:
		for x := ast.Unparen(fn.X); x != nil; {
			switch inner := x.(type) {
			case *ast.CallExpr:
				// Only a chain that calls the same method again needs the
				// selector to tell the calls apart. A chain of different
				// methods already has distinct IDs at call.Pos(), and moving
				// the outer call off that position loses the mount prefix of
				// the calls it is chained on when the chain is passed as an
				// argument (CodeRabbit review on PR #1159).
				if chainRepeatsName(inner, fn.Sel.Name) {
					return fn.Sel.Pos()
				}
				return call.Pos()
			case *ast.SelectorExpr:
				x = ast.Unparen(inner.X)
			case *ast.IndexExpr:
				x = ast.Unparen(inner.X)
			case *ast.IndexListExpr:
				x = ast.Unparen(inner.X)
			default:
				return call.Pos()
			}
		}
	case *ast.CallExpr:
		return call.Lparen
	}
	return call.Pos()
}

// capturedParams lists, sorted, the parameters the arguments of call read that
// the function literal around it captures from the function that defines it
// (CallGraphEdge.CapturedParams). The test is where the variable is declared:
// inside the literal it is the literal's own parameter or local.
func capturedParams(call *ast.CallExpr, file *ast.File, info *types.Info) []string {
	if info == nil {
		return nil
	}
	lit := findEnclosingFunctionLiteral(file, call.Pos())
	if lit == nil {
		return nil
	}
	// The binding is made through the call into the declared function, so only
	// a name declared in that function's own signature can be bound. A parameter
	// of another literal between the two (a shadowing name) belongs to that
	// literal's caller, which is not the helper.
	var decl *ast.FuncDecl
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Pos() <= lit.Pos() && lit.End() <= fn.End() {
			decl = fn
			break
		}
	}
	if decl == nil {
		return nil
	}
	inSignature := func(v *types.Var) bool {
		end := decl.Type.End()
		return v.Pos() >= decl.Pos() && v.Pos() < end
	}
	var names []string
	for _, arg := range append([]ast.Expr{call.Fun}, call.Args...) {
		ast.Inspect(arg, func(n ast.Node) bool {
			// The body of a literal passed as an argument is read by its own
			// calls, with its own scope.
			if _, nested := n.(*ast.FuncLit); nested {
				return false
			}
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			if v, isVar := info.Uses[id].(*types.Var); isVar && isParamVar(v) && !v.IsField() &&
				inSignature(v) && !slices.Contains(names, id.Name) {
				names = append(names, id.Name)
			}
			return true
		})
	}
	slices.Sort(names)
	return names
}

// shadowedByLiteral lists, sorted, the names the arguments of a call written in
// a function literal READ that are another variable than the parameter (or
// receiver) of the declared function around it with the same name: a parameter
// of the literal or of one between, or a local one declares
// (CallGraphEdge.ShadowedParams). Only a proved shadow of a name the call itself
// reads is listed: a parameter read only where the call's value is computed
// (`path := "/loc"+p` outside the literal, then `r.Get(path, h)` inside) is the
// helper's, even when the literal's own parameter is also called p.
func shadowedByLiteral(call *ast.CallExpr, file *ast.File, info *types.Info) []string {
	if info == nil {
		return nil
	}
	lit := findEnclosingFunctionLiteral(file, call.Pos())
	if lit == nil {
		return nil
	}
	var decl *ast.FuncDecl
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Pos() <= lit.Pos() && lit.End() <= fn.End() {
			decl = fn
			break
		}
	}
	if decl == nil {
		return nil
	}
	// The function's own parameters, by name.
	own := map[string]types.Object{}
	for _, fl := range []*ast.FieldList{decl.Recv, decl.Type.Params} {
		if fl == nil {
			continue
		}
		for _, f := range fl.List {
			for _, id := range f.Names {
				if obj := info.Defs[id]; obj != nil && id.Name != "_" {
					own[id.Name] = obj
				}
			}
		}
	}
	var names []string
	for _, arg := range append([]ast.Expr{call.Fun}, call.Args...) {
		ast.Inspect(arg, func(n ast.Node) bool {
			// The body of a literal passed as an argument is read by its own
			// calls, with its own scope (a `p := ...` there is not the helper's p).
			if _, nested := n.(*ast.FuncLit); nested {
				return false
			}
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			if obj, isParam := own[id.Name]; isParam {
				if used := info.Uses[id]; used != nil && used != obj && !slices.Contains(names, id.Name) {
					if v, isVar := used.(*types.Var); isVar && !v.IsField() {
						names = append(names, id.Name)
					}
				}
			}
			return true
		})
	}
	slices.Sort(names)
	return names
}

// provedStatus is the value of an argument the type checker proved to be an
// integer constant between 100 and 599, else 0. It reads the value of the whole
// expression, so a literal in any base, a conversion and constant arithmetic are
// exact, and an expression that merely starts with a constant is not it.
func provedStatus(info *types.Info, arg ast.Expr) int {
	tv, ok := info.Types[arg]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return 0
	}
	if n, exact := constant.Int64Val(tv.Value); exact && n >= 100 && n <= 599 {
		return int(n)
	}
	return 0
}

// argParamsOf records the declared parameter type of each argument of a call
// that passes an HTTP status constant (see ArgParams), or nil.
func argParamsOf(call *ast.CallExpr, info *types.Info, meta *Metadata) *ArgParams {
	if info == nil || len(call.Args) == 0 {
		return nil
	}
	hasStatus := false
	for _, a := range call.Args {
		if provedStatus(info, a) != 0 {
			hasStatus = true
			break
		}
	}
	if !hasStatus {
		return nil
	}
	ft := info.TypeOf(call.Fun)
	if ft == nil {
		return nil
	}
	sig, ok := ft.Underlying().(*types.Signature)
	if !ok || sig == nil {
		return nil
	}
	params := sig.Params()
	out := make(ArgParams, len(call.Args))
	for i := range call.Args {
		var t types.Type
		name := ""
		switch {
		case sig.Variadic() && i >= params.Len()-1 && !call.Ellipsis.IsValid():
			if sl, ok := params.At(params.Len() - 1).Type().(*types.Slice); ok {
				t = sl.Elem()
			}
		case i < params.Len():
			t, name = params.At(i).Type(), params.At(i).Name()
		}
		if t == nil {
			continue
		}
		pt := ParamType{Name: name, Type: meta.StringPool.Get(typeStringOf(meta, t)), Status: provedStatus(info, call.Args[i])}
		if b, ok := t.Underlying().(*types.Basic); ok && b.Info()&types.IsInteger != 0 {
			pt.Integer = true
		}
		out[i] = pt
	}
	return &out
}

func processCallExpression(call *ast.CallExpr, file *ast.File, pkgs map[string]map[string]*ast.File, pkgName string, parentAssign *ast.AssignStmt, fileToInfo map[*ast.File]*types.Info, funcMap map[string]*ast.FuncDecl, fset *token.FileSet, metadata *Metadata, info *types.Info, calleeMap map[string]*CallGraphEdge, argMap map[string]*CallArgument) *CallGraphEdge {
	// Skip type conversions as they are not function calls
	if isTypeConversion(call, info) {
		return nil
	}

	// Several functions an if may leave in the variable: each gets an edge, so
	// what each of them registers is kept (issue #1250). The call through the
	// variable keeps its own edge too: it is the one an expression holding the
	// call is linked to, as neither function alone stands for it.
	if metadata != nil {
		for _, fn := range metadata.localCalleeAlts[call] {
			called := *call
			called.Fun = fn
			recordCall(call, &called, true, file, pkgs, pkgName, nil, fileToInfo, funcMap, fset, metadata, info, calleeMap, argMap)
		}
	}
	return recordCall(call, metadata.calledAs(call), false, file, pkgs, pkgName, parentAssign, fileToInfo, funcMap, fset, metadata, info, calleeMap, argMap)
}

// recordCall records the edge of call running the function called names: call
// itself, or its copy with the function a local variable holds. oneOf marks a
// function that is one of several the variable may hold.
func recordCall(call, called *ast.CallExpr, oneOf bool, file *ast.File, pkgs map[string]map[string]*ast.File, pkgName string, parentAssign *ast.AssignStmt, fileToInfo map[*ast.File]*types.Info, funcMap map[string]*ast.FuncDecl, fset *token.FileSet, metadata *Metadata, info *types.Info, calleeMap map[string]*CallGraphEdge, argMap map[string]*CallArgument) *CallGraphEdge {
	callerFunc, callerParts, callerSignatureStr := getEnclosingFunctionName(file, call.Pos(), info, fset, metadata)
	calleeFunc, calleePkg, calleeParts, calleeWritten := getCalleeFunctionNameAndPackage(called.Fun, file, pkgName, fileToInfo, funcMap, fset, metadata)

	var calleeSignatureStr string
	calleeType := getTypeWithGenerics(called.Fun, info)
	if calleeType != nil {
		calleeSignatureStr = calleeType.String()
	}

	if callerFunc != "" && calleeFunc != "" {
		// Determine if the caller is a function literal
		var parentFunction *Call

		if strings.HasPrefix(callerFunc, FuncLitPrefix) {
			callerInstance := pkgName + "." + callerFunc + "@" + callerFunc[strings.Index(callerFunc, ":")+1:]

			if _, ok := calleeMap[callerInstance]; !ok {
				// For function literals, we need to find the parent function
				// that contains this function literal
				parentFunc, parentParts, signatureStr := findParentFunction(file, call.Pos(), info, fset, metadata)
				if parentFunc != "" {
					parentScope := getScope(parentFunc)
					parentFunction = &Call{
						Meta:         metadata,
						Name:         metadata.StringPool.Get(parentFunc),
						Pkg:          metadata.StringPool.Get(pkgName),
						Position:     -1, // No position for parent function
						RecvType:     metadata.StringPool.Get(parentParts),
						Scope:        metadata.StringPool.Get(parentScope),
						SignatureStr: metadata.StringPool.Get(signatureStr),
					}
				}
			}
		}

		// Collect arguments
		args := make([]*CallArgument, len(call.Args))
		var argVars []*PackageVar
		for i, arg := range call.Args {
			args[i] = ExprToCallArgument(arg, info, pkgName, fset, metadata)
			args[i].Known = metadata.tagValues[arg]
			if pv := packageVarOf(arg, info, metadata); pv != nil {
				if argVars == nil {
					argVars = make([]*PackageVar, len(call.Args))
				}
				argVars[i] = pv
			}
		}

		// Build parameter-to-argument mapping
		paramArgMap := make(map[string]CallArgument)
		typeParamMap := make(map[string]string)

		// Get the *types.Object for the function being called
		// This is crucial for getting the *declared* generic type parameters
		extractParamsAndTypeParams(called, info, args, paramArgMap, typeParamMap)

		callPos := metadata.positionIndex(callPosition(call), fset)
		cgEdge := &CallGraphEdge{
			Args:              args,
			ArgVars:           argVars,
			Position:          metadata.positionIndex(call.Pos(), fset),
			ParamArgMap:       paramArgMap,
			TypeParamMap:      typeParamMap,
			ParentFunction:    parentFunction,
			Spread:            call.Ellipsis.IsValid(),
			ParsedBy:          metadata.parsed.calls[call],
			ParsedKeys:        metadata.parsed.keys[call],
			CallbackHasParams: callbackHasParams(call, info),
			meta:              metadata,
		}
		cgEdge.ThroughVariable = called != call
		cgEdge.OneOf = oneOf
		if lit, ok := called.Fun.(*ast.FuncLit); ok {
			cgEdge.CalleeOnlyCalled = metadata.onlyCalled[lit]
		}
		cgEdge.OwnParamArgs = metadata.ownParamArgs(call, file, info)
		if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
			cgEdge.OwnParamReceiver = metadata.ownParamIdent(sel.X, call, file, info)
		}
		if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok && info != nil {
			cgEdge.OnLocal = onLocal(sel.X, info)
		}
		// Only an unresolved variable needs the shadowed-function guard.
		switch fnExpr := ast.Unparen(called.Fun).(type) {
		case *ast.SelectorExpr:
			cgEdge.OwnReceiverCall = metadata.isOwnReceiverCall(fnExpr, info)
		case *ast.Ident:
			if info != nil {
				if obj := info.Uses[fnExpr]; obj != nil && (isLocalVar(obj) || isParamVar(obj)) {
					cgEdge.CalleeVariable = true
				}
			}
		}

		cgEdge.ArgParams = argParamsOf(call, info, metadata)

		if parentFunction != nil {
			metadata.ParentFunctions[parentFunction.ID()] = append(metadata.ParentFunctions[parentFunction.ID()], cgEdge)
			cgEdge.CapturedParams = capturedParams(call, file, info)
			cgEdge.ShadowedParams = shadowedByLiteral(call, file, info)
		}

		// Determine scope for caller
		callerScope := getScope(callerFunc)

		cgEdge.Caller = *cgEdge.NewCall(
			metadata.StringPool.Get(callerFunc),
			metadata.StringPool.Get(pkgName),
			-1, // No position for caller
			metadata.StringPool.Get(callerParts),
			metadata.StringPool.Get(callerScope),
		)
		cgEdge.Caller.SignatureStr = metadata.StringPool.Get(callerSignatureStr)

		// Determine scope for callee
		calleeScope := getScope(calleeFunc)

		cgEdge.Callee = *cgEdge.NewCall(
			metadata.StringPool.Get(calleeFunc),
			metadata.StringPool.Get(calleePkg),
			callPos,
			metadata.StringPool.Get(calleeParts),
			metadata.StringPool.Get(calleeScope),
		)
		cgEdge.Callee.SignatureStr = metadata.StringPool.Get(calleeSignatureStr)
		if calleeWritten != "" {
			cgEdge.Callee.SetWrittenRecvType(metadata.StringPool.Get(calleeWritten))
		}

		// Use instance ID for calleeMap indexing to avoid conflicts.
		// Alternatives of one call can share that ID: `a.Get` and `b.Get` are
		// the same method at the same position. The function expression's
		// position keeps both edges, and their arguments, apart.
		if oneOf && called.Fun != nil {
			cgEdge.OneOfKey = fset.Position(called.Fun.Pos()).String()
		}
		calleeInstance := cgEdge.Callee.InstanceID()
		if cgEdge.OneOfKey != "" {
			calleeInstance += "|oneof:" + cgEdge.OneOfKey
		}
		if existing, ok := calleeMap[calleeInstance]; ok {
			return existing
		}
		// Registered only for the edge that is kept, since argMap is how its
		// arguments are linked to the calls they are (arg.Edge). A call another
		// is chained on is met twice, once for the chain and once by the walk,
		// and the second meeting's arguments, of an edge dropped above, used to
		// take the place of the first's: `m.Handle(p, wrap(h)).Methods("POST")`
		// left `wrap(h)` with no edge, so nothing it wraps was reachable from
		// the registration (issue #850).
		for _, arg := range args {
			key := arg.ID()
			if oneOf {
				// The same arguments, once per function the call may run.
				key = calleeInstance + "|" + key
			}
			argMap[key] = arg
		}

		// Use funcMap to get callee function declaration
		var assignmentsInFunc = make(map[string][]Assignment)

		var fnType *ast.FuncType
		var body *ast.BlockStmt
		var calleeAstFile *ast.File
		if lit, ok := called.Fun.(*ast.FuncLit); ok {
			fnType, body, calleeAstFile = lit.Type, lit.Body, file
		} else if !cgEdge.CalleeVariable {
			calleeAstFile = astFileFromFn(calleePkg, calleeFunc, calleeParts, pkgs, metadata)
		}
		if body == nil && calleeAstFile != nil {
			var funcName string

			if calleeParts == "" {
				funcName = calleePkg + "." + calleeFunc
			} else {
				calleeParts = strings.TrimPrefix(calleeParts, "*")

				funcName = calleePkg + "." + calleeParts + "." + calleeFunc
			}

			if fn, ok := funcMap[funcName]; ok {
				fnType, body = fn.Type, fn.Body
			}
		}

		if body != nil {
			fnInfo := fileToInfo[calleeAstFile]
			seenLiterals := map[*ast.CompositeLit]bool{}
			ast.Inspect(body, func(nd ast.Node) bool {
				if nd == nil {
					return true
				}

				addLiteralFieldStores(nd, seenLiterals, assignmentsInFunc, fnInfo, calleePkg, fset, metadata)

				var stmts []*ast.AssignStmt
				switch expr := nd.(type) {
				case *ast.AssignStmt:
					stmts = append(stmts, expr)
				case *ast.DeclStmt:
					// The tracker binds router names per function. Apply the
					// same shared-name and return checks in a called literal.
					for _, d := range declAssigns(expr) {
						if declIsRecordable(metadata.recordableVars(fnType, body, fnInfo), d) {
							stmts = append(stmts, d)
						}
					}
				}
				for _, expr := range stmts {
					// IMPORTANT: The `file` argument in processAssignment should be the file of the *callee*,
					// not the caller. Otherwise, info.ObjectOf might return nil for objects not in the caller's file.
					// We need to find the correct `*ast.File` object for the callee's declaration.
					// This lookup is more complex than just using `pos.Filename` because `pkgs` is keyed by package path,
					// and `fileToInfo` maps `*ast.File` pointers.
					assignments := processAssignment(expr, calleeAstFile, fnInfo, calleePkg, fset, fileToInfo, funcMap, metadata)
					for _, assign := range assignments {
						varName := CallArgToString(&assign.Lhs)
						assignmentsInFunc[varName] = append(assignmentsInFunc[varName], assign)
					}
				}
				return true
			})
		}

		var assignVarName string
		// If this call's result is assigned to a variable in the caller, record that mapping as an assignment entry
		if parentAssign != nil {
			assignments := processAssignment(parentAssign, file, info, pkgName, fset, fileToInfo, funcMap, metadata)
			// In a parallel assignment, `a, b := f(), g()`, each call produces
			// one name only. Every name was recorded on every call, and the
			// last one named the call's result, so f stood as the producer of
			// `b` and a router built by g was linked to f's routes (issue #631).
			own := parallelTarget(parentAssign, call, info, pkgName, fset, metadata)
			for _, assign := range assignments {
				varName := CallArgToString(&assign.Lhs)
				if own != "" && varName != own {
					continue
				}
				assignVarName = varName
				if isEntryFunc(callerFunc, callerParts) {
					assignmentsInFunc[varName] = append(assignmentsInFunc[varName], assign)
				}
			}
		}
		if assignVarName == "" {
			assignVarName = metadata.literalFieldCalls[call]
		}

		// Create the call graph edge
		var calleeVarName string
		var chainParent *CallGraphEdge
		var chainRoot string
		var chainDepth int

		var receiver *CallArgument
		if sel, ok := called.Fun.(*ast.SelectorExpr); ok {
			receiver = methodReceiver(sel, info, pkgName, fset, metadata)
			cgEdge.ReceiverVar = packageVarOf(sel.X, info, metadata)
			// Parentheses around the receiver — `(g).GET(…)`,
			// `(e.Group("/v1")).GET(…)` — name the same call on the same
			// variable or chain as the bare form, so the group prefix and the
			// variable grouping apply to it (issue #884).
			recvExpr := ast.Unparen(sel.X)
			if ident, ok := recvExpr.(*ast.Ident); ok && ident.Obj != nil {
				// Simple method call on a variable (e.g., "app.Method()")
				calleeVarName = ident.Name
				chainRoot = ident.Name
				chainDepth = 0
				if strings.HasPrefix(callerFunc, FuncLitPrefix) {
					cgEdge.Capture = metadata.capturedVariable(cgEdge, ident, call, file, info, fset, pkgName)
				}
			} else if chainCall, ok := recvExpr.(*ast.CallExpr); ok {
				// Chained method call (e.g., "app.Group().Use()")
				// Find the parent call in our current callees. A receiver that
				// is a conversion — `(Router(r)).GET(…)` — records no edge, so
				// the chain has no parent to link to.
				chainParent = processCallExpression(chainCall, file, pkgs, pkgName, parentAssign, fileToInfo, funcMap, fset, metadata, info, calleeMap, argMap)
				if chainParent != nil {
					chainRoot = chainParent.CalleeVarName
					chainDepth = chainParent.ChainDepth + 1
				}

				// Fallback: try to extract root variable from the chain
				if chainRoot == "" {
					if rootVar := extractRootVariable(recvExpr); rootVar != "" {
						calleeVarName = rootVar
						chainRoot = rootVar
						if chainParent == nil {
							chainDepth = 1
						}
					}
				}
			}
		}

		cgEdge.AssignmentMap = assignmentsInFunc
		cgEdge.CalleeVarName = calleeVarName
		cgEdge.CalleeRecvVarName = assignVarName
		cgEdge.ChainParent = chainParent
		cgEdge.Receiver = receiver
		if info != nil {
			if fn := typeutil.StaticCallee(info, call); fn != nil {
				cgEdge.StaticCallee = (fn.Signature().Recv() != nil) == (metadata.StringPool.GetString(cgEdge.Callee.RecvType) != "")
			}
			if rt := info.TypeOf(call); rt != nil {
				if _, tuple := rt.(*types.Tuple); !tuple {
					cgEdge.ResultType = typeStringOf(metadata, rt)
				}
			}
		}
		cgEdge.ChainRoot = chainRoot
		cgEdge.ChainDepth = chainDepth

		// Apply type parameter resolution
		applyTypeParameterResolution(cgEdge)

		calleeMap[calleeInstance] = cgEdge

		metadata.CallGraph = append(metadata.CallGraph, *cgEdge)
		return cgEdge
	}
	return nil
}

// literalFieldStore is one keyed element of a struct literal, recorded as the
// store into that field it amounts to.
type literalFieldStore struct {
	Assignment
	name      string   // the field key, as CallArgToString names `x.field`
	valueExpr ast.Expr // the element's value
}

// fieldLiteralAt returns the struct literal n is, and whether its value is a
// pointer (`&T{…}`), once per literal: the walk meets `&T{…}` as the unary
// expression and then again as its operand, and the operand must not be
// recorded a second time as a value.
func fieldLiteralAt(n ast.Node, seen map[*ast.CompositeLit]bool) (*ast.CompositeLit, bool) {
	pointer := false
	lit, _ := n.(*ast.CompositeLit)
	if u, ok := n.(*ast.UnaryExpr); ok && u.Op == token.AND {
		lit, _ = ast.Unparen(u.X).(*ast.CompositeLit)
		pointer = true
	}
	if lit == nil || seen[lit] {
		return nil, false
	}
	seen[lit] = true
	return lit, pointer
}

// addLiteralFieldStores adds the field stores of the struct literal nd is, if
// any, to a function's assignment map — beside the explicit `x.f = …` stores
// the same walk records.
func addLiteralFieldStores(nd ast.Node, seen map[*ast.CompositeLit]bool, into map[string][]Assignment, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) {
	lit, pointer := fieldLiteralAt(nd, seen)
	if lit == nil {
		return
	}
	for _, store := range literalFieldStores(lit, pointer, info, pkgName, fset, meta) {
		into[store.name] = append(into[store.name], store.Assignment)
	}
}

// literalFieldStores records each keyed element of a struct literal whose value
// is a call as the store into that field it is (issue #565):
//
//	app := &App{lit: LitAPI()}   // the same fact as  app.lit = LitAPI()
//
// Without it the field has no producer, so a router placed there and mounted
// later (`root.Mount("/lit", a.lit)`) loses its prefix on every route.
//
// The store is built exactly as the explicit assignment's would be: the
// left-hand side goes through ExprToCallArgument as a selector on a synthetic
// variable of the literal's type, with a private types.Info that knows only
// that variable and the element's key — the field go/types already resolved.
// Every rendering downstream (the key, the field type, the container type a
// reader of `a.lit` looks the producer up by) is then the one `app.lit = …`
// produces, not a second copy of it.
//
// Only calls are recorded: a call is the one value a store needs a producer
// for, and recording every literal field would add an entry per struct literal
// in every function body the call graph reaches.
func literalFieldStores(lit *ast.CompositeLit, pointer bool, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) []literalFieldStore {
	if info == nil || lit == nil {
		return nil
	}
	typ := info.TypeOf(lit)
	if typ == nil {
		return nil
	}
	if _, isStruct := typ.Underlying().(*types.Struct); !isStruct {
		return nil
	}
	if pointer {
		typ = types.NewPointer(typ)
	}
	var stores []literalFieldStore
	for _, el := range lit.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		// A conversion is not the call that produced the value: the store
		// belongs to the call it converts (`lit: Router(NewRouter())`).
		if _, isCall := unwrapConversions(kv.Value, info).(*ast.CallExpr); !isCall {
			continue
		}
		field, ok := info.Uses[key].(*types.Var)
		if !ok || !field.IsField() {
			continue
		}
		holder := &ast.Ident{Name: "_", NamePos: lit.Pos()}
		lhsInfo := &types.Info{Uses: map[*ast.Ident]types.Object{
			holder: types.NewVar(lit.Pos(), field.Pkg(), holder.Name, typ),
			key:    field,
		}}
		lhs := ExprToCallArgument(&ast.SelectorExpr{X: holder, Sel: key}, lhsInfo, pkgName, fset, meta)
		name := CallArgToString(lhs)
		stores = append(stores, literalFieldStore{
			Assignment: Assignment{
				VariableName: meta.StringPool.Get(name),
				Pkg:          meta.StringPool.Get(pkgName),
				ConcreteType: lhs.Type,
				Position:     meta.positionIndex(kv.Pos(), fset),
				Scope:        meta.StringPool.Get("selector"),
				Value:        *ExprToCallArgument(kv.Value, info, pkgName, fset, meta),
				Lhs:          *lhs,
			},
			name:      name,
			valueExpr: unwrapConversions(kv.Value, info),
		})
	}
	return stores
}

// parallelTarget returns the name a call's result is stored in when the call is
// one right-hand side of a parallel assignment (`a, b := f(), g()`), rendered as
// the recorded Lhs is; "" for any other assignment, where every name the
// statement records comes from the call (`a, b := f()`, `x := f()`).
func parallelTarget(assign *ast.AssignStmt, call *ast.CallExpr, info *types.Info, pkgName string, fset *token.FileSet, metadata *Metadata) string {
	if len(assign.Rhs) < 2 || len(assign.Rhs) != len(assign.Lhs) {
		return ""
	}
	for i, rhs := range assign.Rhs {
		if unwrapConversions(rhs, info) == call {
			return CallArgToString(ExprToCallArgument(ast.Unparen(assign.Lhs[i]), info, pkgName, fset, metadata))
		}
	}
	return ""
}

// unwrapConversions strips parentheses and type conversions (`T(x)`, which
// go/types records as a type, not a function) off expr, returning the value
// being converted.
func unwrapConversions(expr ast.Expr, info *types.Info) ast.Expr {
	for {
		expr = ast.Unparen(expr)
		call, ok := expr.(*ast.CallExpr)
		if !ok || info == nil || len(call.Args) != 1 {
			return expr
		}
		if tv, ok := info.Types[call.Fun]; !ok || !tv.IsType() {
			return expr
		}
		expr = call.Args[0]
	}
}

// methodReceiver renders the expression a method call is made on, for the
// shapes ChainParent does not already cover. A chained receiver (`a.B().C()`)
// is left to ChainParent, which also keeps this from rendering a chain once per
// link; a package qualifier (`http.NewRequest`) is not a receiver at all.
func methodReceiver(sel *ast.SelectorExpr, info *types.Info, pkgName string, fset *token.FileSet, metadata *Metadata) *CallArgument {
	if _, chained := ast.Unparen(sel.X).(*ast.CallExpr); chained {
		return nil
	}
	if id, ok := sel.X.(*ast.Ident); ok {
		var obj types.Object
		if info != nil {
			obj = info.ObjectOf(id)
		}
		if _, isPkg := obj.(*types.PkgName); isPkg {
			return nil
		}
		// Unresolved by the type checker AND by the file's own scope: nothing
		// says this is a value rather than a package name, so it is not recorded
		// as one. Losing it only makes a receiver unknown, never wrong.
		if obj == nil && id.Obj == nil {
			return nil
		}
	}
	return ExprToCallArgument(sel.X, info, pkgName, fset, metadata)
}

// packageVarOf reports the package-level variable expr names — bare (`API`)
// or through its package (`server.API`) — and nil for anything else: a local,
// a parameter, a field, a package name. The type checker's object is what
// decides it, so a local shadowing a package variable is never taken for it.
func packageVarOf(expr ast.Expr, info *types.Info, metadata *Metadata) *PackageVar {
	v := packageVarObject(expr, info)
	if v == nil {
		return nil
	}
	return &PackageVar{
		Pkg:  metadata.StringPool.Get(v.Pkg().Path()),
		Name: metadata.StringPool.Get(v.Name()),
	}
}

// packageVarObject is the package-level variable expr names, directly or
// through its package's name, or nil.
func packageVarObject(expr ast.Expr, info *types.Info) *types.Var {
	if info == nil {
		return nil
	}
	var id *ast.Ident
	switch e := ast.Unparen(expr).(type) {
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		x, ok := e.X.(*ast.Ident)
		if !ok {
			return nil
		}
		if _, isPkg := info.ObjectOf(x).(*types.PkgName); !isPkg {
			return nil
		}
		id = e.Sel
	default:
		return nil
	}
	v, ok := info.ObjectOf(id).(*types.Var)
	if !ok || v.IsField() || v.Pkg() == nil || v.Parent() != v.Pkg().Scope() {
		return nil
	}
	return v
}

// astFileFromFn locates the *ast.File declaring fnName in pkgName. recvType
// (may be empty for plain functions) disambiguates methods: several types can
// share a method name (e.g. Name()), and the previous name-only scan over the
// unsorted Files map returned whichever match the map order surfaced last,
// making the recorded callee assignments flip between runs. Files and types
// are walked in sorted order so even the fallback (name match on a different
// receiver) is deterministic.
func astFileFromFn(pkgName, fnName, recvType string, pkgs map[string]map[string]*ast.File, metadata *Metadata) *ast.File {
	pkg, pkgExists := metadata.Packages[pkgName]
	if !pkgExists {
		return nil
	}
	recvType = strings.TrimPrefix(recvType, "*")

	// Track method and function candidates separately: for a receiver lookup
	// (recvType != "") a same-named method on another type is a far better
	// guess than a same-named top-level function, and the file returned here
	// feeds fileToInfo/processAssignment — the wrong AST/info pair silently
	// corrupts the extracted assignments.
	var funcFallback, methodFallback *ast.File
	for _, fileName := range metadata.SortedFileNames(pkgName) {
		f := pkg.Files[fileName]
		if _, ok := f.Functions[fnName]; ok {
			if recvType == "" {
				return pkgs[pkgName][fileName]
			}
			if funcFallback == nil {
				funcFallback = pkgs[pkgName][fileName]
			}
		}
		for _, typeName := range metadata.SortedTypeNames(pkgName, fileName) {
			for _, method := range f.Types[typeName].Methods {
				if metadata.StringPool.GetString(method.Name) != fnName {
					continue
				}
				methodFile := pkgs[pkgName][metadata.StringPool.GetString(method.Filename)]
				if recvType != "" && strings.TrimPrefix(metadata.StringPool.GetString(method.Receiver), "*") == recvType {
					return methodFile
				}
				if methodFallback == nil {
					methodFallback = methodFile
				}
			}
		}
	}

	if methodFallback != nil {
		return methodFallback
	}
	return funcFallback
}

// extractRootVariable recursively extracts the root variable from a chained expression
func extractRootVariable(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return extractRootVariable(e.X)
	case *ast.CallExpr:
		if sel, ok := e.Fun.(*ast.SelectorExpr); ok {
			return extractRootVariable(sel.X)
		}
	}
	return ""
}

func extractParamsAndTypeParams(call *ast.CallExpr, info *types.Info, args []*CallArgument, paramArgMap map[string]CallArgument, typeParamMap map[string]string) {
	if info == nil {
		return
	}
	var funcObj types.Object
	switch fun := call.Fun.(type) {
	case *ast.FuncLit:
		if sig, ok := info.TypeOf(fun).(*types.Signature); ok {
			bindParams(sig, args, paramArgMap, typeParamMap)
		}
		return
	case *ast.Ident:
		funcObj = info.ObjectOf(fun)
	case *ast.SelectorExpr:
		funcObj = info.ObjectOf(fun.Sel)
	case *ast.IndexExpr: // For calls like `Func[T]()`
		if ident, ok := fun.X.(*ast.Ident); ok {
			funcObj = info.ObjectOf(ident)
		} else if sel, ok := fun.X.(*ast.SelectorExpr); ok {
			funcObj = info.ObjectOf(sel.Sel)
		}
	case *ast.IndexListExpr: // For calls like `Func[T1, T2]()`
		if ident, ok := fun.X.(*ast.Ident); ok {
			funcObj = info.ObjectOf(ident)
		} else if sel, ok := fun.X.(*ast.SelectorExpr); ok {
			funcObj = info.ObjectOf(sel.Sel)
		}
	}

	if funcObj != nil {
		if fobj, isFunc := funcObj.(*types.Func); isFunc {
			if sig, isSig := fobj.Type().(*types.Signature); isSig {
				// Handle generic type parameters from the *declared* function signature
				if sig.TypeParams() != nil {
					// Attempt to extract explicit type arguments from the call expression syntax
					var explicitTypeArgExprs []ast.Expr
					switch fun := call.Fun.(type) {
					case *ast.IndexExpr:
						explicitTypeArgExprs = []ast.Expr{fun.Index}
					case *ast.IndexListExpr:
						explicitTypeArgExprs = fun.Indices
					case *ast.SelectorExpr:
						// For cases like pkg.Func[T] or receiver.Method[T]
						switch selX := fun.X.(type) {
						case *ast.IndexExpr:
							explicitTypeArgExprs = []ast.Expr{selX.Index}
						case *ast.IndexListExpr:
							explicitTypeArgExprs = selX.Indices
						}
					case *ast.Ident, *ast.ParenExpr: // Handle cases where type arguments are inferred
						// If it's an Ident (e.g., HandleRequest(handler)) or wrapped in Parens,
						// type arguments are inferred, not explicitly in call.Fun syntax.
						// We will use info.Instances below to get inferred types.
						explicitTypeArgExprs = nil // Ensure it's nil or empty
					default:
						explicitTypeArgExprs = nil // Default case, no explicit type arguments
					}

					// If explicit type arguments are provided, use them
					if len(explicitTypeArgExprs) > 0 {
						var inferred *types.TypeList
						if ident := calleeIdent(calledFuncExpr(call.Fun, info)); ident != nil {
							inferred = info.Instances[ident].TypeArgs
						}
						for i := 0; i < sig.TypeParams().Len(); i++ {
							tparam := sig.TypeParams().At(i)
							name := tparam.Obj().Name()

							if i < len(explicitTypeArgExprs) {
								typeArgExpr := explicitTypeArgExprs[i]
								if typeOfTypeArg := info.TypeOf(typeArgExpr); typeOfTypeArg != nil {
									typeParamMap[name] = typeOfTypeArg.String()
								} else {
									typeParamMap[name] = getTypeName(typeArgExpr, info)
								}
							} else if i < inferred.Len() {
								// Only the leading arguments are written; the
								// rest are inferred.
								typeParamMap[name] = inferred.At(i).String()
							}
						}
					} else {
						// No explicit type arguments in the call syntax.
						// This means type inference is happening.
						// We need to get the instantiated types from the *call expression itself*.

						// Handle type inference for different call expression types
						var instance types.Instance
						var found bool

						switch fun := call.Fun.(type) {
						case *ast.Ident:
							instance, found = info.Instances[fun]
						case *ast.SelectorExpr:
							// For selector expressions like pkg.Func, try to get the instance
							instance, found = info.Instances[fun.Sel]
						case *ast.ParenExpr:
							// For parenthesized expressions like (Func), unwrap and try again
							if ident, ok := fun.X.(*ast.Ident); ok {
								instance, found = info.Instances[ident]
							}
						}

						if found && instance.TypeArgs != nil {
							for i := 0; i < sig.TypeParams().Len(); i++ {
								tparam := sig.TypeParams().At(i)
								name := tparam.Obj().Name()
								if i < instance.TypeArgs.Len() {
									inferredType := instance.TypeArgs.At(i)
									typeParamMap[name] = inferredType.String()
								}
							}
						} else {
							// Try to infer types from function arguments
							// This is crucial for cases like HandleRequest(handleSendEmail)
							// where the type parameters are inferred from the argument types
							if len(args) > 0 {
								// Look at the first argument to infer type parameters
								firstArg := args[0]
								if firstArg.GetKind() == KindIdent {
									// Try to get the type of the argument
									if argType := info.TypeOf(call.Args[0]); argType != nil {
										// For function arguments, try to extract parameter types
										if sig, isSig := argType.(*types.Signature); isSig {
											// Check if this is a function type that can help infer generic parameters
											if sig.Params().Len() > 0 {
												// The first parameter type of the argument function
												// should correspond to the first type parameter of the generic function
												firstParamType := sig.Params().At(0).Type()
												if sig.TypeParams().Len() > 0 {
													// This is a generic function argument
													// Try to map its type parameters to the callee's type parameters
													for i := 0; i < sig.TypeParams().Len(); i++ {
														tparam := sig.TypeParams().At(i)
														calleeTParam := sig.TypeParams().At(i)
														if i < sig.TypeParams().Len() {
															// Map the argument's type parameter to the callee's type parameter
															typeParamMap[calleeTParam.Obj().Name()] = tparam.Obj().Name()
														}
													}
												} else {
													// Non-generic function argument
													// The first parameter type should map to the first type parameter
													if sig.TypeParams().Len() > 0 {
														firstTParam := sig.TypeParams().At(0)
														typeParamMap[firstTParam.Obj().Name()] = firstParamType.String()
													}
												}
											}
										}
									}
								}
							}
						}
					}
				}

				// A method expression (`T.wrap(v, h)`) is given its receiver
				// first, which is none of the parameters.
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && len(args) > 0 && info.Types[sel.X].IsType() {
					args = args[1:]
				}

				// Handle regular parameters
				bindParams(sig, args, paramArgMap, typeParamMap)
			}
		}
	}
}

// onLocal reports whether e is a variable declared in a function, or a field of
// one or of a method's receiver.
func onLocal(e ast.Expr, info *types.Info) bool {
	field := false
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.SelectorExpr:
			field = true
			e = x.X
		case *ast.Ident:
			v, ok := info.Uses[x].(*types.Var)
			return ok && (v.Kind() == types.ParamVar || v.Kind() == types.LocalVar || field && v.Kind() == types.RecvVar)
		default:
			return false
		}
	}
}

// bindParams maps each parameter of a called signature to the argument it is
// given.
func bindParams(sig *types.Signature, args []*CallArgument, paramArgMap map[string]CallArgument, typeParamMap map[string]string) {
	tup := sig.Params()
	for i := 0; i < tup.Len() && i < len(args); i++ {
		// A call argument carries its own callee's type arguments;
		// copying the enclosing call's bindings onto it overwrites
		// same-named parameters and corrupts its call-graph lookup key.
		if args[i].GetKind() != KindCall {
			if args[i].TypeParamMap == nil {
				args[i].TypeParamMap = map[string]string{}
			}

			// Propagate type mapping to args
			maps.Copy(args[i].TypeParamMap, typeParamMap)
		}

		paramArgMap[tup.At(i).Name()] = *args[i]
	}
}

// analyzeInterfaceImplementations analyzes which structs implement which interfaces.
// All four loops range over maps, so iterate keys in sorted order — the append
// order of Implements/ImplementedBy (and pool interning) must not vary per run.
func analyzeInterfaceImplementations(pkgs map[string]*Package, pool *StringPool) {
	sigMemo := make(map[int]string) // normalized signature by string-pool index
	pkgNames := slices.Sorted(maps.Keys(pkgs))
	// Pre-sort each package's type names once — the interface scan below runs
	// per struct, so sorting inside that loop would redo the same work
	// O(structs × packages) times.
	sortedTypeNames := make(map[string][]string, len(pkgs))
	for _, pkgName := range pkgNames {
		sortedTypeNames[pkgName] = slices.Sorted(maps.Keys(pkgs[pkgName].Types))
	}
	for _, pkgName := range pkgNames {
		pkg := pkgs[pkgName]
		for _, structName := range sortedTypeNames[pkgName] {
			pool.Guard().Check()
			stct := pkg.Types[structName]
			if stct.Kind != pool.Get("struct") {
				continue
			}

			structMethods := make(map[int]int) // name -> signature string
			for _, method := range stct.Methods {
				structMethods[method.Name] = method.SignatureStr
			}

			for _, interfacePkgName := range pkgNames {
				interfacePkg := pkgs[interfacePkgName]
				for _, interfaceName := range sortedTypeNames[interfacePkgName] {
					intrf := interfacePkg.Types[interfaceName]
					if intrf.Kind != pool.Get("interface") {
						continue
					}

					if implementsInterface(structMethods, intrf, pool, sigMemo) {
						stct.Implements = append(stct.Implements, pool.Get(interfacePkgName+"."+interfaceName))
						intrf.ImplementedBy = append(intrf.ImplementedBy, pool.Get(pkgName+"."+structName))
					}
				}
			}
		}
	}
}

// analyzeExternalInterfaceImplementations records user types that implement
// interfaces declared OUTSIDE the analyzed package set — standard-library ones
// above all (net/http.Handler, io.Writer, error, …). Issue #178.
//
// analyzeInterfaceImplementations can only pair types it has recorded, and an
// imported package's interface declarations are never materialised as Type
// entries, so a user type implementing http.Handler had an empty Implements
// list. That blocks every question of the form "does T implement stdlib
// interface I?" — the write-destination gate (#170), the request-body source
// gate (#153), and expanding a handler passed as an http.Handler value (#204).
//
// Rather than synthesising Type entries for imported interfaces, this answers
// the question with go/types directly: the loaded type information is already
// available, and types.Implements is exact where a re-derived signature
// comparison is approximate.
//
// Scope: the candidates are the interfaces the analyzed code actually
// *references* — named in its own source, or appearing in the signature of
// something it calls. A type implementing io.Writer in a program that never
// mentions io.Writer is therefore not recorded. That is deliberate: scanning
// every interface in every imported package would be costly and mostly noise,
// and the motivating cases all have the interface in the registration's
// signature — http.Handler (#204), http.ResponseWriter (#170), io.Reader (#153).
//
// The pointer method set is used because Go's method sets put pointer-receiver
// methods only on *T, and a handler is virtually always registered as &T{}.
func analyzeExternalInterfaceImplementations(
	pkgs map[string]map[string]*ast.File,
	fileToInfo map[*ast.File]*types.Info,
	meta *Metadata,
) {
	// Candidate interfaces: every named interface referenced anywhere in the
	// analyzed code whose declaring package is NOT itself analyzed. Keyed by
	// "importpath.Name" so the recorded form matches the in-package analysis.
	external := make(map[string]*types.Interface)
	seen := make(map[types.Type]bool)
	var consider func(t types.Type, depth int)
	consider = func(t types.Type, depth int) {
		// The walk must reach interfaces named only in a *signature*: the
		// dominant shape is `mux.Handle("/x", h)`, where http.Handler appears
		// solely as Handle's parameter type and never in the user's own source.
		// Depth is bounded and types are visited once — info.Types is large on
		// real projects, and named types can be mutually recursive.
		if t == nil || depth > 4 || seen[t] {
			return
		}
		seen[t] = true
		switch t := t.(type) {
		case *types.Named:
			if t.Obj() == nil {
				return
			}
			iface, ok := t.Underlying().(*types.Interface)
			// Method count, not Empty(): `comparable` and type-set constraints
			// (~int|~string) are non-empty interfaces that almost everything
			// "implements", which is noise rather than a behavioral fact.
			if !ok || iface.NumMethods() == 0 {
				return
			}
			pkg := t.Obj().Pkg()
			if pkg == nil {
				// Universe scope: `error`. Recorded unqualified, as written.
				external[t.Obj().Name()] = iface
				return
			}
			if _, analyzed := pkgs[pkg.Path()]; analyzed {
				return // already covered by the in-package analysis
			}
			external[pkg.Path()+"."+t.Obj().Name()] = iface
		case *types.Signature:
			for _, tup := range []*types.Tuple{t.Params(), t.Results()} {
				for i := 0; i < tup.Len(); i++ {
					consider(tup.At(i).Type(), depth+1)
				}
			}
		case *types.Pointer:
			consider(t.Elem(), depth+1)
		case *types.Slice:
			consider(t.Elem(), depth+1)
		case *types.Array:
			consider(t.Elem(), depth+1)
		case *types.Map:
			consider(t.Key(), depth+1)
			consider(t.Elem(), depth+1)
		case *types.Chan:
			consider(t.Elem(), depth+1)
		}
	}
	for _, info := range fileToInfo {
		meta.Guard().Check()
		for _, obj := range info.Uses {
			if obj != nil {
				consider(obj.Type(), 0)
			}
		}
		for _, tv := range info.Types {
			consider(tv.Type, 0)
		}
	}
	if len(external) == 0 {
		return
	}
	ifaceNames := slices.Sorted(maps.Keys(external))

	// Walk the analyzed declarations in sorted order so appends stay
	// deterministic (the Implements/ImplementedBy ordering invariant).
	for _, pkgName := range slices.Sorted(maps.Keys(pkgs)) {
		metaPkg, ok := meta.Packages[pkgName]
		if !ok {
			continue
		}
		files := pkgs[pkgName]
		for _, fileName := range slices.Sorted(maps.Keys(files)) {
			meta.Guard().Check()
			info, ok := fileToInfo[files[fileName]]
			if !ok || info == nil {
				continue
			}
			for _, decl := range files[fileName].Decls {
				gd, ok := decl.(*ast.GenDecl)
				if !ok || gd.Tok != token.TYPE {
					continue
				}
				for _, spec := range gd.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok {
						continue
					}
					recorded, ok := metaPkg.Types[ts.Name.Name]
					if !ok || recorded == nil {
						continue
					}
					obj, ok := info.Defs[ts.Name].(*types.TypeName)
					if !ok || obj == nil || obj.Type() == nil {
						continue
					}
					named, ok := obj.Type().(*types.Named)
					if !ok {
						continue
					}
					ptr := types.NewPointer(named)
					for _, ifaceName := range ifaceNames {
						if !types.Implements(ptr, external[ifaceName]) {
							continue
						}
						idx := meta.StringPool.Get(ifaceName)
						if !slices.Contains(recorded.Implements, idx) {
							recorded.Implements = append(recorded.Implements, idx)
						}
					}
				}
			}
		}
	}
}

// applyTypeParameterResolution applies ParamArgMap and TypeParamMap to CallArgument structures
// to fill them with correct resolved type information
func applyTypeParameterResolution(edge *CallGraphEdge) {
	if edge == nil {
		return
	}

	// Apply type parameter resolution to all arguments
	for i := range edge.Args {
		arg := edge.Args[i]
		applyTypeParameterResolutionToArgument(arg, edge.ParamArgMap, arg.TypeParamMap)
	}

	// Apply type parameter resolution to ParamArgMap values
	for paramName, arg := range edge.ParamArgMap {
		resolvedArg := arg
		applyTypeParameterResolutionToArgument(&resolvedArg, edge.ParamArgMap, edge.TypeParamMap)
		edge.ParamArgMap[paramName] = resolvedArg
	}
}

// applyTypeParameterResolutionToArgument applies type parameter resolution to a single CallArgument
func applyTypeParameterResolutionToArgument(arg *CallArgument, paramArgMap map[string]CallArgument, typeParamMap map[string]string) {
	if arg == nil {
		return
	}

	// Check if this argument represents a generic type parameter
	if arg.Type != -1 {
		// Check if the type is a generic type parameter (e.g., "TRequest", "TData")
		if concreteType, exists := typeParamMap[arg.GetType()]; exists || len(arg.TypeParamMap) > 0 {
			arg.ResolvedType = arg.Meta.StringPool.Get(concreteType)
			arg.IsGenericType = true
			arg.GenericTypeName = arg.Type
		}
	}

	// Recursively apply to nested arguments
	if arg.X != nil {
		applyTypeParameterResolutionToArgument(arg.X, paramArgMap, arg.X.TypeParamMap)
	}
	if arg.Fun != nil {
		applyTypeParameterResolutionToArgument(arg.Fun, paramArgMap, arg.Fun.TypeParamMap)
	}
	for i := range arg.Args {
		applyTypeParameterResolutionToArgument(arg.Args[i], paramArgMap, arg.Args[i].TypeParamMap)
	}
}

// isEmbeddedInterfaceAssignment checks if a key-value pair represents an interface assignment
func isEmbeddedInterfaceAssignment(kv *ast.KeyValueExpr, info *types.Info) bool {
	// Check if the value is a concrete type assignment (like &concreteType{...})
	switch val := kv.Value.(type) {
	case *ast.UnaryExpr:
		// Handle &concreteType{...} patterns
		if val.Op == token.AND {
			if compositeLit, ok := val.X.(*ast.CompositeLit); ok {
				concreteType := getTypeName(compositeLit.Type, info)
				if concreteType != "" && !strings.Contains(concreteType, ".") {
					// This looks like an interface assignment
					return true
				}
			}
		}
	case *ast.CompositeLit:
		// Handle direct struct literals
		concreteType := getTypeName(val.Type, info)
		if concreteType != "" && !strings.Contains(concreteType, ".") {
			return true
		}
	}

	return false
}

// registerEmbeddedInterfaceResolution registers an interface-to-concrete type mapping
func registerEmbeddedInterfaceResolution(kv *ast.KeyValueExpr, structTypeName, pkgName string, metadata *Metadata, info *types.Info, fset *token.FileSet) {
	// Get the interface field name
	fieldName := ""
	if ident, ok := kv.Key.(*ast.Ident); ok {
		fieldName = ident.Name
	} else {
		return
	}

	// Get the concrete type
	concreteType := ""
	switch val := kv.Value.(type) {
	case *ast.UnaryExpr:
		// Handle &concreteType{...} patterns
		if val.Op == token.AND {
			if compositeLit, ok := val.X.(*ast.CompositeLit); ok {
				concreteType = "*" + getTypeName(compositeLit.Type, info)
			}
		}
	case *ast.CompositeLit:
		// Handle direct struct literals
		concreteType = getTypeName(val.Type, info)
	}

	if concreteType != "" && fieldName != "" {
		position := metadata.positionString(kv.Pos(), fset)
		metadata.RegisterInterfaceResolution(fieldName, structTypeName, pkgName, concreteType, position)
	}
}

// lhsRoot strips selectors, indexes, dereferences, type assertions and
// parentheses off the left side of an assignment: `t.g[i] = v` writes into t.
func lhsRoot(e ast.Expr) ast.Expr {
	for {
		switch x := e.(type) {
		case *ast.SelectorExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.ParenExpr:
			e = x.X
		case *ast.TypeAssertExpr:
			e = x.X
		default:
			return e
		}
	}
}

// returnedNames collects the names a function hands back: those in its return
// statements and named results, plus, to a fixpoint, every name such a value
// is built from (assignments and `var` declarations rooted at a returned name,
// including stores through a field or element, and calls that take a returned
// name, such as a setter or append). A flow into an error-typed value does not
// count, decided by the go/types type: an error carries no router, and
// `if err := reg(g); err != nil { return err }` must not hold g back.
//
// A call that mentions a returned name counts all its names, so a group may be
// held back without need; its output is then that of a variable that is not
// recorded. Flows through a range clause, a channel, a pointer alias or a
// closure that stores are not followed: the tracker does not follow them either.
func returnedNames(fn *ast.FuncType, body *ast.BlockStmt, info *types.Info) map[string]bool {
	returned := map[string]bool{}
	// Only a variable carries a value: not nil, a function, a method or a field.
	mark := func(e ast.Node) (grew bool) {
		ast.Inspect(e, func(x ast.Node) bool {
			id, ok := x.(*ast.Ident)
			if !ok || returned[id.Name] {
				return true
			}
			if v, isVar := info.ObjectOf(id).(*types.Var); isVar && !v.IsField() {
				returned[id.Name] = true
				grew = true
			}
			return true
		})
		return grew
	}
	isReturned := func(e ast.Node) (hit bool) {
		ast.Inspect(e, func(x ast.Node) bool {
			if id, ok := x.(*ast.Ident); ok && returned[id.Name] && !isErrorType(info.TypeOf(id)) {
				hit = true
			}
			return !hit
		})
		return hit
	}
	if fn.Results != nil {
		for _, f := range fn.Results.List {
			for _, n := range f.Names {
				returned[n.Name] = true
			}
		}
	}
	var stmts []*ast.AssignStmt
	var calls []*ast.CallExpr
	// A return in a function literal hands its value to whoever calls the
	// literal. It reaches fn's caller only with the literal itself, which mark
	// reads whole.
	var collect func(root ast.Node, own bool)
	collect = func(root ast.Node, own bool) {
		ast.Inspect(root, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				collect(n.Body, false)
				return false
			case *ast.ReturnStmt:
				for _, e := range n.Results {
					if own && !isErrorType(info.TypeOf(e)) {
						mark(e)
					}
				}
			case *ast.AssignStmt:
				stmts = append(stmts, n)
			case *ast.DeclStmt:
				stmts = append(stmts, declAssigns(n)...)
			case *ast.CallExpr:
				calls = append(calls, n)
			}
			return true
		})
	}
	collect(body, true)
	for grew := true; grew; {
		grew = false
		for _, st := range stmts {
			for i, l := range st.Lhs {
				id, ok := lhsRoot(l).(*ast.Ident)
				if !ok || !returned[id.Name] || isErrorType(info.TypeOf(l)) {
					continue
				}
				if len(st.Rhs) == len(st.Lhs) {
					grew = mark(st.Rhs[i]) || grew
				} else {
					for _, r := range st.Rhs {
						grew = mark(r) || grew
					}
				}
			}
		}
		for _, c := range calls {
			if isReturned(c) {
				grew = mark(c) || grew
			}
		}
	}
	return returned
}

// dropRecordable releases the per-function cache, which keeps syntax trees
// alive, once nothing reads it any more.
func (m *Metadata) dropRecordable() {
	m.recordableMu.Lock()
	m.recordable = nil
	m.recordableMu.Unlock()
}

// declIsRecordable reports whether every name d declares is in the recordable
// set of its function.
func declIsRecordable(ok map[string]bool, d *ast.AssignStmt) bool {
	for _, l := range d.Lhs {
		id, isID := l.(*ast.Ident)
		if !isID {
			return false
		}
		if id.Name != "_" && !ok[id.Name] {
			return false
		}
	}
	return true
}

// recordableVars returns the names of fn's local `var` declarations that may be
// recorded as assignments: a name that no other variable of fn, and nothing
// visible around it, has (go/types scopes), and that fn does not return. The
// tracker binds router names per function rather than per variable, so a
// shared name could not say which variable a route belongs to. A returned
// variable stays out because its caller binds the result to its own name, and
// the callee's name would then be read at every use of a same-named variable
// there. Computed once per function; the cache is dropped once the call graph
// is built, since it keys on syntax trees.
func (m *Metadata) recordableVars(fn *ast.FuncType, body *ast.BlockStmt, info *types.Info) map[string]bool {
	m.recordableMu.Lock()
	defer m.recordableMu.Unlock()
	if out, ok := m.recordable[fn]; ok {
		return out
	}
	out := map[string]bool{}
	if m.recordable == nil {
		m.recordable = map[*ast.FuncType]map[string]bool{}
	}
	m.recordable[fn] = out
	if info == nil || body == nil || info.Scopes[fn] == nil {
		return out
	}
	top := info.Scopes[fn]
	count := map[string]int{}
	var walk func(*types.Scope)
	walk = func(sc *types.Scope) {
		for _, n := range sc.Names() {
			count[n]++
		}
		for i := 0; i < sc.NumChildren(); i++ {
			walk(sc.Child(i))
		}
	}
	walk(top)
	returned := returnedNames(fn, body, info)
	for name, n := range count {
		if n != 1 || returned[name] {
			continue
		}
		if _, o := top.Parent().LookupParent(name, token.NoPos); o != nil {
			continue
		}
		out[name] = true
	}
	return out
}
