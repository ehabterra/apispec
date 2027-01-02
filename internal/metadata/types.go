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
	"go/token"
	"go/types"
	"iter"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/ehabterra/apispec/internal/typemodel"
)

const (
	KindIdent           = "ident"
	KindLiteral         = "literal"
	KindSelector        = "selector"
	KindCall            = "call"
	KindTypeConversion  = "type_conversion"
	KindRaw             = "raw"
	KindString          = "string"
	KindInt             = "int"
	KindFloat64         = "float64"
	KindRune            = "rune"
	KindComplex128      = "complex128"
	KindFuncLit         = "func_lit"
	KindUnary           = "unary"
	KindBinary          = "binary"
	KindIndex           = "index"
	KindIndexList       = "index_list"
	KindStar            = "star"
	KindParen           = "paren"
	KindArrayType       = "array_type"
	KindSlice           = "slice"
	KindCompositeLit    = "composite_lit"
	KindKeyValue        = "key_value"
	KindTypeAssert      = "type_assert"
	KindChanType        = "chan_type"
	KindMapType         = "map_type"
	KindStructType      = "struct_type"
	KindInterfaceType   = "interface_type"
	KindInterfaceMethod = "interface_method"
	KindEmbed           = "embed"
	KindField           = "field"
	KindEllipsis        = "ellipsis"
	KindFuncType        = "func_type"
	KindFuncResults     = "func_results"
)

// StringPool for deduplicating strings across metadata
type StringPool struct {
	strings map[string]int
	values  []string
	// guard is the run's, kept where the layers that read the metadata find it.
	// The pool itself does not poll it: reads are too many and too small for
	// that (#1298), so each long loop polls. Nil outside a run.
	guard *guard.Guard
}

// Guard is the guard of the run that made the metadata, nil when there is none.
func (m *Metadata) Guard() *guard.Guard {
	if m == nil {
		return nil
	}
	return m.StringPool.Guard()
}

// Guard is the guard of the run that made the pool, nil when there is none.
func (sp *StringPool) Guard() *guard.Guard {
	if sp == nil {
		return nil
	}
	return sp.guard
}

func NewStringPool() *StringPool {
	sp := &StringPool{
		strings: make(map[string]int, 1000), // Pre-allocate with estimated capacity
		values:  make([]string, 0, 1000),    // Pre-allocate slice capacity
	}
	sp.reserveEmpty()
	return sp
}

// reserveEmpty keeps slot 0 of the pool as the empty string, so that the Go
// zero value of a pooled-index field means "no string" by construction.
//
// Without it, 0 is the first string interned in the run, so a struct literal
// that omits an index field does not read as absent — it reads as whatever
// that string happens to be. That shipped 211 junk `description` values in a
// real spec (#448), was invisible in fixtures because the junk is plausible
// prose ("literal", "func_type"), and moved between versions with interning
// order, so it surfaced as unexplained drift rather than as a bug (#449).
//
// It is called from Get as well as the constructor: a pool built as a struct
// literal would otherwise reintroduce exactly that, and the check costs one
// length comparison.
func (sp *StringPool) reserveEmpty() {
	if len(sp.values) == 0 {
		sp.values = append(sp.values, "")
	}
}

// NoString is the index that means "no string here". Get returns it for the
// empty string, and GetString maps it back to "".
//
// It is not zero, and zero is no longer a live index either: slot 0 of the pool
// is reserved for "" (reserveEmpty, #449), so an unset field reads as absent
// rather than as the first string interned in the run. Setting a field to
// NoString explicitly when it is absent — as buildAnonStructType does, after
// the omission published pool entry 0 as a doc comment (#448) — states the
// intent at the site and does not rely on that reservation.
const NoString = -1

func (sp *StringPool) Get(s string) int {
	if s == "" {
		return NoString
	}

	if idx, exists := sp.strings[s]; exists {
		return idx
	}

	if sp.strings == nil {
		return NoString
	}

	sp.reserveEmpty()
	idx := len(sp.values)
	sp.strings[s] = idx
	sp.values = append(sp.values, s)
	return idx
}

func (sp *StringPool) GetString(idx int) string {
	if idx >= 0 && idx < len(sp.values) {
		return sp.values[idx]
	}
	return ""
}

// GetSize returns the number of slots in the pool, which is one more than the
// number of interned strings: slot 0 is the reserved empty string (#449). It
// bounds a valid index, so callers iterating i < GetSize() stay in range.
func (sp *StringPool) GetSize() int {
	return len(sp.values)
}

// MarshalYAML implements yaml.Marshaler interface
func (sp *StringPool) MarshalYAML() (interface{}, error) {
	return sp.values, nil
}

// UnmarshalYAML implements yaml.Unmarshaler interface
func (sp *StringPool) UnmarshalYAML(unmarshal func(interface{}) error) error {
	var values []string
	if err := unmarshal(&values); err != nil {
		return err
	}

	sp.values = values
	sp.strings = make(map[string]int)
	for i, s := range values {
		// "" is never interned (Get returns NoString for it), so skipping it
		// makes a round-tripped pool behave exactly like a fresh one.
		if s == "" {
			continue
		}
		sp.strings[s] = i
	}
	// A pool written before slot 0 was reserved is loaded exactly as written,
	// slot 0 included, and that is deliberate.
	//
	// In such a file index 0 is a REAL value: the goldens from before this
	// change reference `kind: 0` — meaning "ident" — a hundred times in one
	// package. Shifting every index to insert "" would rewrite each of those
	// into a different string, and refusing the file would reject data that
	// reads back correctly. "0 means absent" and "0 means the string at slot
	// 0" are indistinguishable once written, which is the bug itself; it can
	// be prevented for new writes (every pool this code creates reserves the
	// slot) but not diagnosed retroactively.
	//
	// TestStringPoolLegacyPoolLoadsAsWritten pins this.
	sp.reserveEmpty()
	return nil
}

// Metadata represents the complete metadata for a Go codebase
type Metadata struct {
	StringPool *StringPool `yaml:"string_pool,omitempty"`

	// initNames gives each package init function after the first its own
	// identity (see declName). Not serialised; built before any function is
	// recorded.
	initNames map[*ast.FuncDecl]string

	// directInvocPos maps the Fun of a direct invocation, factory()(7), to the
	// position that keys the outer invocation's edge (its Lparen). Both calls
	// share call.Pos(), so the argument's own ID names the inner call. Keyed by
	// the Fun pointer, which a ParamArgMap copy shares. Not serialised.
	directInvocPos map[*CallArgument]string
	Packages       map[string]*Package `yaml:"packages,omitempty"`
	CallGraph      []CallGraphEdge     `yaml:"call_graph,omitempty"`

	// recordable caches recordableVars per function. Not serialised.
	recordableMu sync.Mutex
	recordable   map[*ast.FuncType]map[string]bool

	Callers         map[string][]*CallGraphEdge `yaml:"-"`
	ParentFunctions map[string][]*CallGraphEdge `yaml:"-"`
	Callees         map[string][]*CallGraphEdge `yaml:"-"`
	// calleeByNamePkg indexes edges by pooled (callee name, callee pkg) — see
	// calleeEdgesByNamePkg. Not serialised; rebuilt by BuildCallGraphMaps.
	calleeByNamePkg map[calleeNamePkg][]*CallGraphEdge
	// calleeIndexEdges is len(CallGraph) when calleeByNamePkg was built; a
	// mismatch means the graph has grown since and the index must not be used.
	calleeIndexEdges int
	// typeStrCache memoizes go/types rendering — see typeStringOf.
	typeStrCache map[types.Type]string
	typeStrMutex sync.RWMutex

	// posCache memoizes position rendering — see positionIndex.
	posCache map[token.Pos]int
	posMutex sync.RWMutex

	// moduleDir is the filesystem root of the analysed module. It is not part of
	// the recorded facts — it exists so a closure's identity can be stated
	// relative to the module rather than to this machine (see stablePosition,
	// issue #216). Empty when unknown, which leaves paths as they are.
	moduleDir string
	// implementersCache memoizes ImplementersOf, which otherwise re-scans every
	// package and type (with two sorts) on every call.
	implementersCache map[string][]string
	recvTypeParams    map[*types.TypeParam]int
	genericRecvVars   map[types.Object]bool
	implementersMutex sync.RWMutex
	// memo holds what the layers above derive from these facts and reuse for
	// the rest of the run — see Memo.
	memo      map[any]any
	memoMutex sync.Mutex
	// sortedFiles caches each package's file names in sorted order, with the
	// file count they were sorted at. Kept here rather than on Package because
	// Package is copied and serialised — a mutex on it would make it
	// non-copyable (govet copylocks) and leak into the YAML goldens.
	sortedFiles      map[string][]string
	sortedFilesFor   map[string]int
	sortedFilesMutex sync.RWMutex
	// addressedVars records the package-level variables whose address some
	// code takes, by package path then name — see PackageVarAddressed. Not
	// serialised, like Assignment.Target, which it complements.
	addressedVars map[string]map[string]bool
	// initializerWrites records the package-level variables a function
	// literal in a package-level initializer assigns, by package path then
	// name — see PackageVarAssignedInInitializer. Not serialised, like
	// addressedVars.
	initializerWrites map[string]map[string]bool
	// nonAssignWrites covers range-assignment and increment/decrement targets,
	// which do not have an ast.AssignStmt or an AssignmentMap entry.
	nonAssignWrites   map[string]map[string]bool
	stringLists       map[PackageVar][]string
	listWrites        map[PackageVar]bool
	requestIndexReads map[string][]RequestIndexRead
	sentReads         map[int]SentRead
	// sortedTypeNames caches each FILE's type names in sorted order, with the
	// type count they were sorted at — the same shape and the same reason as
	// sortedFiles above, for the inner loop of astFileFromFn.
	sortedTypeNames      map[fileKey][]string
	sortedTypeNamesFor   map[fileKey]int
	sortedTypeNamesMutex sync.RWMutex
	// typeIndex maps a package's declared type names to their declaration,
	// resolved once in sorted-file order so the answer matches a scan.
	// pkgShape records the (files, types) the index was built at, since these
	// lookups can run while metadata is still being assembled.
	typeIndex    map[string]map[string]*Type
	typeIndexFor map[string]pkgShape
	// typeAnywhere is UniqueTypeAnywhere's whole-program index: a bare type
	// name to its one declaration, or to nil when several packages declare it.
	// Built once, without a guard — see UniqueTypeAnywhere for why that is safe.
	typeAnywhere   map[string]*Type
	typeIndexMutex sync.RWMutex

	// funcIndex is TypeInPackage's counterpart for functions: a package's
	// declared function names to their declaration. FunctionAnywhere composes
	// these rather than keeping a whole-program index of its own, so that the
	// per-package pkgShape guard covers the fallback too.
	funcIndex      map[string]map[string]*Function
	funcIndexFor   map[string]pkgShape
	funcAnywhere   map[string]*Function
	funcIndexMutex sync.RWMutex

	// methodIndex is the same index for METHODS: every method name a package
	// declares, mapped to its declaration. It carries the pkgShape guard for
	// the reason issue #380 was filed — the lookup it serves is keyed by
	// package, so an index built while that package was still being assembled
	// (analyzeAssignmentValue traces variables during construction, before
	// Packages[pkg] is installed) would otherwise answer "no such method"
	// forever.
	methodIndex      map[string]map[string]*Method
	methodIndexFor   map[string]pkgShape
	methodIndexMutex sync.RWMutex
	// methodsNamed holds every method of a package by name. See MethodsNamed.
	methodsNamed      map[string]map[string][]*Method
	methodsNamedMutex sync.RWMutex
	Args              map[string][]*CallGraphEdge `yaml:"-"`

	roots []*CallGraphEdge `yaml:"-"`

	// literalFieldCalls names the struct field a call's result is stored in
	// when the call is a keyed element of a struct literal (`&App{lit: API()}`),
	// the literal counterpart of an assignment's left-hand side. Filled while
	// the call graph is built and read by processCallExpression; see
	// literalFieldStores.
	literalFieldCalls map[*ast.CallExpr]string

	// localCallees names the function a call through a local variable runs
	// (`reg := func…; reg(g)`), where it can be pinned to one. Filled before
	// anything is recorded and read through calledAs; keyed by syntax nodes, so
	// it is dropped with the other generation caches.
	localCallees map[*ast.CallExpr]ast.Expr

	// localCalleeAlts lists the functions a call through a local variable may
	// run when an if leaves one of several in that variable (issue #1250).
	// Kept and dropped with localCallees.
	localCalleeAlts map[*ast.CallExpr][]ast.Expr

	// onlyCalled holds the function literals of local variables that are never
	// used but to call them, so that every call of the literal is known. Kept
	// and dropped with localCallees.
	onlyCalled map[*ast.FuncLit]bool

	// valueUses is what ValueUseAt answers, by the position of the argument.
	valueUses map[string]ValueUse

	// tagValues is what switchTagValues found in the file whose calls are being
	// recorded, read by processCallExpression.
	tagValues map[ast.Expr]*KnownInts
	// parsed is what parsedResultsOf found in the file whose calls are being
	// recorded, read by processCallExpression.
	parsed parsedResults
	// gates is what GatesOf answers, by function.
	gates map[string]*Gates
	// through is what WaysThrough answers, by function.
	through map[string][][]CallRef
	// changed is what ChangesInPlace answers, by function.
	changed map[string][]string
	// declared is only set while the gates are recorded.
	declared map[*types.Func]declaredFunc
	// emptyVars, as declared, are the package variables declared without a value.
	emptyVars map[types.Object]bool
	// uses is the positions each object is read at, by the info of the file
	// they are in; built when a literal kept in a local asks (usesOf).
	uses map[*types.Info]map[types.Object][]token.Pos
	// writes counts the values each variable of a file is given (writesOf).
	writes map[*ast.File]map[types.Object]int

	// FuncValueUses are the places a declared function is used as a value rather
	// than called, by the function's types.Func.FullName. Each use is the call
	// it is an argument of (FuncUseSite), or empty when it is used any other way
	// (stored in a field, slice, map or variable, returned, or run through an
	// interface). A function with
	// no entry is only ever called. See Capture.FromFunc.
	FuncValueUses map[string]map[string]bool `yaml:"-"`
	// FuncCallers are the keys of the declared functions that hand a function a
	// value they were given themselves, by the parameter that takes it
	// (FuncParamKey). The function is reached in every way they are.
	FuncCallers map[string]map[string]bool `yaml:"-"`

	// Enhanced fields for tracker tree simplification
	assignmentRelationships map[AssignmentKey]*AssignmentLink `yaml:"-"`
	// writeLinks holds one link per write that is a call, each paired with the
	// call at its own position (#1053); see GetWriteLinks.
	writeLinks      []*AssignmentLink `yaml:"-"`
	writeLinksBuilt bool              `yaml:"-"`

	// Performance optimization caches
	traceVariableCache   map[string]TraceVariableResult                  `yaml:"-"`
	interfaceResolutions map[InterfaceResolutionKey]*InterfaceResolution `yaml:"-"`
	sortedPkgNames       []string                                        `yaml:"-"` // cached, lazily built
	typeRefCache         map[int]*typemodel.TypeRef                      `yaml:"-"` // pooled type string -> parsed ref, lazily built

	// Mutex for thread-safe cache access
	cacheMutex sync.RWMutex `yaml:"-"`

	// funcFactsByFile caches ownParamArgs' reading of each file.
	funcFactsByFile sync.Map `yaml:"-"`

	// Framework dependency analysis
	FrameworkDependencyList *FrameworkDependencyList `yaml:"framework_dependency_list,omitempty"`

	// Current module path for external type detection
	CurrentModulePath string `yaml:"-"`

	// LitDispatch records the r.Method dispatch of every function literal that
	// has one, keyed by the literal's identity ("pkg.FuncLit:<stable position>").
	// A literal has no Function record to hang it on, so a closure handler's
	// dispatch was only visible folded into the enclosing declaration's
	// MethodDispatch, mixed with every other literal's arms — see
	// detectLitDispatch (issue #382). A METHOD does have a record, so its
	// dispatch lives there instead (Method.Dispatch).
	LitDispatch map[string]DispatchScope `yaml:"lit_dispatch,omitempty"`

	// MethodSpans are, by file, the stretches that some verbs never enter, and
	// RequestMethodWritten that the program rewrites a request's method, which
	// makes a route's verb say nothing about them. Not serialised, like
	// ThroughVariable, which their one reader needs too.
	MethodSpans          map[string][]MethodSpan `yaml:"-"`
	RequestMethodWritten bool                    `yaml:"-"`

	// ExternalTypes records facts about external (third-party) named types
	// referenced anywhere in the analyzed code, keyed by full import path
	// (never by short pkg.Type, which two packages can share). The spec
	// layer owns the *policy* (what schema an external type maps to); metadata
	// only reports the *facts* it can see via go/types so the spec layer
	// doesn't need to re-run type analysis.
	ExternalTypes map[string]ExternalTypeFact `yaml:"external_types,omitempty"`
}

// MarshalerKind classifies how a type controls its own JSON encoding.
type MarshalerKind uint8

const (
	// MarshalerNone means the type has no custom JSON/Text marshaler, so its
	// schema should be derived from its underlying type.
	MarshalerNone MarshalerKind = iota
	// MarshalerText means the type implements encoding.TextMarshaler. Its JSON
	// output is *provably* a string, so {type: string} is exact.
	MarshalerText
	// MarshalerJSON means the type implements json.Marshaler but not
	// TextMarshaler. The JSON kind (string/number/object/...) is not knowable
	// statically; {type: string} is the modal guess and is low-confidence.
	MarshalerJSON
)

// ExternalTypeFact carries what the analyzer learned about one external named
// type. Underlying is the go/types underlying type string (e.g. "[16]byte",
// "string"); empty when the type couldn't be resolved (opaque dependency).
type ExternalTypeFact struct {
	Marshaler  MarshalerKind `yaml:"marshaler,omitempty"`
	Underlying string        `yaml:"underlying,omitempty"`
}

// TraceVariableResult caches the result of traceVariableOriginHelper
type TraceVariableResult struct {
	OriginVar      string
	OriginPkg      string
	OriginType     *CallArgument
	CallerFuncName string
}

// calleeNamePkg keys the callee (name, pkg) index by POOLED indices — the same
// ints the callers compare, so a lookup needs no string work.
type calleeNamePkg struct {
	name int
	pkg  int
}

// BuildCallGraphMaps builds the various lookup maps
func (m *Metadata) BuildCallGraphMaps() {
	m.Callers = make(map[string][]*CallGraphEdge)
	m.Callees = make(map[string][]*CallGraphEdge)
	m.Args = make(map[string][]*CallGraphEdge)

	for i := range m.CallGraph {
		m.Guard().Check()
		edge := &m.CallGraph[i]

		callerBase := edge.Caller.BaseID()
		calleeBase := edge.Callee.BaseID()

		m.Callers[callerBase] = append(m.Callers[callerBase], edge)
		m.Callees[calleeBase] = append(m.Callees[calleeBase], edge)
		// Index arguments by their base IDs
		for _, arg := range edge.Args {
			argBase := StripToBase(arg.ID())
			m.Args[argBase] = append(m.Args[argBase], edge)
		}
	}
	m.indexCalleesByNamePkg()
}

// indexCalleesByNamePkg builds the index calleeEdgesByNamePkg answers from. It
// is apart from the other maps because generation appends edges after they are
// built, the copies of generic calls, and an index of the shorter graph answers
// nothing.
//
// Buckets are appended in CallGraph order, so iterating one yields the matching
// edges in exactly the order a linear scan would visit them. That is what lets
// the index replace the scan without changing which edge wins.
func (m *Metadata) indexCalleesByNamePkg() {
	m.calleeByNamePkg = make(map[calleeNamePkg][]*CallGraphEdge)
	for i := range m.CallGraph {
		m.Guard().Check()
		edge := &m.CallGraph[i]
		nk := calleeNamePkg{name: edge.Callee.Name, pkg: edge.Callee.Pkg}
		m.calleeByNamePkg[nk] = append(m.calleeByNamePkg[nk], edge)
	}
	m.calleeIndexEdges = len(m.CallGraph)
}

// calleeEdgesByNamePkg returns the edges whose callee is (name, pkg), in
// CallGraph order, and whether the index could answer at all.
//
// It exists to replace a linear scan of every edge — which cost 21% of total
// runtime on a 76k-edge project, since the scan runs per traced variable. The
// contract is deliberately narrow so that swapping it in cannot change results:
//
//   - buckets are built in CallGraph order, so "the first matching edge" means
//     the same edge either way;
//   - ok is false unless the index was built for EXACTLY the current edge count.
//     TraceVariableOrigin runs during call-graph construction too, while edges
//     are still being appended and no index exists yet; those callers keep
//     scanning. The count check is what keeps a half-built graph from being
//     answered from a stale index.
//
// Like Callers/Callees, this relies on edges not being mutated after
// BuildCallGraphMaps — the invariant those maps already depend on.
func (m *Metadata) calleeEdgesByNamePkg(name, pkg int) (edges []*CallGraphEdge, ok bool) {
	if m.calleeByNamePkg == nil || m.calleeIndexEdges != len(m.CallGraph) {
		return nil, false
	}
	return m.calleeByNamePkg[calleeNamePkg{name: name, pkg: pkg}], true
}

// PackageVarAddressed reports whether code anywhere in the loaded packages
// takes the address of package pkgPath's package-level variable name:
// `flag.StringVar(&name, …)`, `p := &name`, or a pointer method called on it.
//
// A write through that address is not an assignment, so no Assignment.Target
// shows it, yet it replaces the variable's initializer just the same. A reader
// asking whether the initializer is still the value needs both facts. Metadata
// read back from YAML records neither, and answers false.
func (m *Metadata) PackageVarAddressed(pkgPath, name string) bool {
	return m.addressedVars[pkgPath][name]
}

// PackageVarAssignedInInitializer reports whether a function literal in a
// package-level variable's initializer assigns package pkgPath's
// package-level variable name: `var setup = func() { name = … }`, or a
// literal nested deeper in an initializer.
//
// Such a literal belongs to no Function or Method, so no AssignmentMap holds
// the write and no Assignment.Target shows it, yet calling the literal
// replaces the variable's initializer just the same. Metadata read back from
// YAML does not record it, and answers false.
func (m *Metadata) PackageVarAssignedInInitializer(pkgPath, name string) bool {
	return m.initializerWrites[pkgPath][name]
}

// PackageVarWrittenWithoutAssign reports a range assignment or increment/decrement
// of a package variable, identified by its type-checker object. Like Assignment.Target,
// this fact is available for live analysis and is not serialized to YAML.
func (m *Metadata) PackageVarWrittenWithoutAssign(pkgPath, name string) bool {
	return m.nonAssignWrites[pkgPath][name]
}

// SortedFileNames returns a package's file names in sorted order.
//
// Sorting IS the determinism guarantee (golden rule #1): several lookups pick
// "the first file that declares X", so the order decides the answer. This removes
// only the repeated sorting, never the order — what it returns is exactly what
// sorting the keys produces, and the cache is rebuilt whenever the file count
// changes, since metadata is still being assembled while some of these lookups
// run.
func (m *Metadata) SortedFileNames(pkgName string) []string {
	pkg, ok := m.Packages[pkgName]
	if !ok || pkg == nil {
		return nil
	}
	m.sortedFilesMutex.RLock()
	names, cached := m.sortedFiles[pkgName]
	builtFor := m.sortedFilesFor[pkgName]
	m.sortedFilesMutex.RUnlock()
	if cached && builtFor == len(pkg.Files) {
		return names
	}

	m.sortedFilesMutex.Lock()
	defer m.sortedFilesMutex.Unlock()
	if names, ok := m.sortedFiles[pkgName]; ok && m.sortedFilesFor[pkgName] == len(pkg.Files) {
		return names // another goroutine won the race
	}
	names = slices.Sorted(maps.Keys(pkg.Files))
	if m.sortedFiles == nil {
		m.sortedFiles = make(map[string][]string, len(m.Packages))
		m.sortedFilesFor = make(map[string]int, len(m.Packages))
	}
	m.sortedFiles[pkgName] = names
	m.sortedFilesFor[pkgName] = len(pkg.Files)
	return names
}

// fileKey identifies one file within one package.
type fileKey struct{ pkg, file string }

// pkgShape is a cheap fingerprint of a package's contents: enough to notice
// that more was recorded since a derived index was built, without hashing it.
type pkgShape struct{ files, types, funcs int }

func shapeOf(pkg *Package) pkgShape {
	shape := pkgShape{files: len(pkg.Files)}
	for _, f := range pkg.Files {
		// A nil file entry counts towards files but has no types — the same
		// guard the index build below applies, and the convention every reader
		// of Package.Files follows (a deserialised metadata.yaml need not be
		// as well-formed as a generated one).
		if f == nil {
			continue
		}
		shape.types += len(f.Types)
		shape.funcs += len(f.Functions)
	}
	return shape
}

// SortedFiles iterates a package's files in sorted-name order, skipping nil
// entries.
//
// It pairs with SortedFileNames, whose cached list it walks: the lookups that
// use it answer from the FIRST file declaring what they are after, so the order
// decides the answer (golden rule #1, issue #340). The nil skip is the
// convention every reader of Package.Files follows — a deserialised
// metadata.yaml need not be as well-formed as a generated one — kept here so
// each call site is a plain loop over real files.
func (m *Metadata) SortedFiles(pkgName string) iter.Seq2[string, *File] {
	return func(yield func(string, *File) bool) {
		pkg, ok := m.Packages[pkgName]
		if !ok || pkg == nil {
			return
		}
		for _, name := range m.SortedFileNames(pkgName) {
			file := pkg.Files[name]
			if file == nil {
				continue
			}
			if !yield(name, file) {
				return
			}
		}
	}
}

// SortedTypes iterates a file's types in sorted-name order, skipping nil
// entries. The SortedFiles rationale applies unchanged: two types in one file
// can declare the same method name, and the first match answers.
func (m *Metadata) SortedTypes(pkgName, fileName string) iter.Seq2[string, *Type] {
	return func(yield func(string, *Type) bool) {
		pkg, ok := m.Packages[pkgName]
		if !ok || pkg == nil {
			return
		}
		file := pkg.Files[fileName]
		if file == nil {
			return
		}
		for _, name := range m.SortedTypeNames(pkgName, fileName) {
			typ := file.Types[name]
			if typ == nil {
				continue
			}
			if !yield(name, typ) {
				return
			}
		}
	}
}

// SortedTypeNames returns a file's type names in sorted order.
//
// Like SortedFileNames, the order IS the determinism guarantee — astFileFromFn
// picks the first method matching a name, so the order decides which file (and
// therefore which types.Info) a lookup resolves to. This caches the order; it
// never changes it.
func (m *Metadata) SortedTypeNames(pkgName, fileName string) []string {
	pkg, ok := m.Packages[pkgName]
	if !ok || pkg == nil {
		return nil
	}
	f, ok := pkg.Files[fileName]
	if !ok || f == nil {
		return nil
	}

	key := fileKey{pkg: pkgName, file: fileName}
	m.sortedTypeNamesMutex.RLock()
	names, cached := m.sortedTypeNames[key]
	builtFor := m.sortedTypeNamesFor[key]
	m.sortedTypeNamesMutex.RUnlock()
	if cached && builtFor == len(f.Types) {
		return names
	}

	m.sortedTypeNamesMutex.Lock()
	defer m.sortedTypeNamesMutex.Unlock()
	if names, ok := m.sortedTypeNames[key]; ok && m.sortedTypeNamesFor[key] == len(f.Types) {
		return names // another goroutine won the race
	}
	names = slices.Sorted(maps.Keys(f.Types))
	if m.sortedTypeNames == nil {
		m.sortedTypeNames = make(map[fileKey][]string)
		m.sortedTypeNamesFor = make(map[fileKey]int)
	}
	m.sortedTypeNames[key] = names
	m.sortedTypeNamesFor[key] = len(f.Types)
	return names
}

// TypeInPackage returns the type a package declares under typeName, or nil.
//
// Equivalent to scanning the package's files in sorted order and taking the
// first declaration of that name, which is what callers did per lookup —
// allocating and sorting every file name each time, for every package, on a
// path that falls back to scanning all packages (issue #322). The scan order is
// preserved exactly: the index is filled in sorted-file order and an earlier
// file wins, so a name declared twice resolves to the same type it did before.
// PackageDeclaredName returns a package's declared name, or "" when metadata
// did not record one (a pool written before the field existed).
func (m *Metadata) PackageDeclaredName(pkgPath string) string {
	pkg, ok := m.Packages[pkgPath]
	if !ok || pkg == nil || pkg.Name <= 0 {
		return ""
	}
	return m.StringPool.GetString(pkg.Name)
}

func (m *Metadata) TypeInPackage(pkgName, typeName string) *Type {
	pkg, ok := m.Packages[pkgName]
	if !ok || pkg == nil {
		return nil
	}
	shape := shapeOf(pkg)

	m.typeIndexMutex.RLock()
	idx, cached := m.typeIndex[pkgName]
	builtFor := m.typeIndexFor[pkgName]
	m.typeIndexMutex.RUnlock()
	if cached && builtFor == shape {
		return idx[typeName]
	}

	m.typeIndexMutex.Lock()
	defer m.typeIndexMutex.Unlock()
	if idx, ok := m.typeIndex[pkgName]; ok && m.typeIndexFor[pkgName] == shape {
		return idx[typeName] // another goroutine won the race
	}
	idx = make(map[string]*Type, shape.types)
	// Safe under typeIndexMutex: SortedFileNames takes sortedFilesMutex only.
	for _, fileName := range m.SortedFileNames(pkgName) {
		f := pkg.Files[fileName]
		if f == nil {
			continue
		}
		// Within one file a type name is unique, so map order cannot decide
		// anything here; across files the first (sorted) file wins, which is
		// the order the replaced scan used.
		for name, typ := range f.Types {
			if _, seen := idx[name]; !seen {
				idx[name] = typ
			}
		}
	}
	if m.typeIndex == nil {
		m.typeIndex = make(map[string]map[string]*Type, len(m.Packages))
		m.typeIndexFor = make(map[string]pkgShape, len(m.Packages))
	}
	m.typeIndex[pkgName] = idx
	m.typeIndexFor[pkgName] = shape
	return idx[typeName]
}

// UniqueTypeAnywhere returns the type declared under a bare name when exactly
// one package declares it, and nil when none or several do.
//
// It is what resolving an UNQUALIFIED type name means — the bare name is all the
// evidence there is, so two declarations leave nothing to choose between and a
// wrong type is worse than none (golden rule #7) — answered from one index
// instead of a TypeInPackage per package. That scan fingerprinted every file of
// every package per lookup, and the response resolvers ask it for every body
// argument they inspect (isInterfaceTypeName, up to three times per node): on a
// large service it was the single largest share of response extraction, and it
// grew with every response call the tree reaches (issue #721).
//
// Within a package the first file in sorted order wins, as in TypeInPackage, so
// the answer is the one the per-package scan gave.
//
// Built once for the whole program, unguarded, on the same layer-boundary
// argument as FunctionAnywhere: every caller is in the spec layer, which runs
// after assembly has returned, so the declaration set is already final.
// TestFunctionAnywhereIsSpecLayerOnly enforces that for this lookup too.
func (m *Metadata) UniqueTypeAnywhere(name string) *Type {
	m.typeIndexMutex.RLock()
	idx := m.typeAnywhere
	m.typeIndexMutex.RUnlock()
	if idx != nil {
		return idx[name]
	}

	// SortedPackageNames takes cacheMutex, not typeIndexMutex; resolve it
	// before taking the write lock all the same, so the two never nest.
	pkgNames := m.SortedPackageNames()

	m.typeIndexMutex.Lock()
	defer m.typeIndexMutex.Unlock()
	if m.typeAnywhere != nil {
		return m.typeAnywhere[name] // another goroutine won the race
	}
	idx = map[string]*Type{}
	for _, pkgName := range pkgNames {
		pkg := m.Packages[pkgName]
		if pkg == nil {
			continue
		}
		// What THIS package declares, first sorted file winning; only then is
		// it compared with the packages before it, so a name a package happens
		// to record in two files is still one declaration, not an ambiguity.
		declared := map[string]*Type{}
		for _, fileName := range m.SortedFileNames(pkgName) {
			f := pkg.Files[fileName]
			if f == nil {
				continue
			}
			for typeName, typ := range f.Types {
				if _, seen := declared[typeName]; !seen {
					declared[typeName] = typ
				}
			}
		}
		for typeName, typ := range declared {
			if _, seen := idx[typeName]; seen {
				idx[typeName] = nil // a second package: ambiguous from here on
				continue
			}
			idx[typeName] = typ
		}
	}
	m.typeAnywhere = idx
	return idx[name]
}

// FunctionInPackage returns the function a package declares under name, or nil.
//
// The function-side twin of TypeInPackage, and for the same reason (issue
// #322): callers scanned the package's files per lookup and, on a miss, fell
// back to sorting every package name and scanning every file of every package.
// On a 100-package service that fallback was 15% of a whole run — it is a
// lookup, so it should cost a map hit.
//
// Filled walking SortedFileNames with an earlier file winning, so a name that
// somehow appears in two files resolves to the same declaration on every run
// rather than to whichever the map handed over first.
func (m *Metadata) FunctionInPackage(pkgName, name string) *Function {
	pkg, ok := m.Packages[pkgName]
	if !ok || pkg == nil {
		return nil
	}
	shape := shapeOf(pkg)

	m.funcIndexMutex.RLock()
	idx, cached := m.funcIndex[pkgName]
	builtFor := m.funcIndexFor[pkgName]
	m.funcIndexMutex.RUnlock()
	if cached && builtFor == shape {
		return idx[name]
	}

	m.funcIndexMutex.Lock()
	defer m.funcIndexMutex.Unlock()
	if idx, ok := m.funcIndex[pkgName]; ok && m.funcIndexFor[pkgName] == shape {
		return idx[name] // another goroutine won the race
	}
	idx = make(map[string]*Function, shape.funcs)
	// Safe under funcIndexMutex: SortedFileNames takes sortedFilesMutex only.
	// Sorted, not map order: Go forbids two files of a package declaring the
	// same function name, but metadata can be deserialised from anywhere, and
	// an index whose answer depends on map order is the determinism bug golden
	// rule #1 exists to stop. Earlier file wins, matching TypeInPackage.
	for _, fileName := range m.SortedFileNames(pkgName) {
		f := pkg.Files[fileName]
		if f == nil {
			continue
		}
		for fnName, fn := range f.Functions {
			if _, seen := idx[fnName]; !seen {
				idx[fnName] = fn
			}
		}
	}
	if m.funcIndex == nil {
		m.funcIndex = make(map[string]map[string]*Function, len(m.Packages))
		m.funcIndexFor = make(map[string]pkgShape, len(m.Packages))
	}
	m.funcIndex[pkgName] = idx
	m.funcIndexFor[pkgName] = shape
	return idx[name]
}

// FunctionAnywhere returns the function declared under a bare name by the first
// package that declares it in sorted package order, or nil.
//
// The sorted order is the determinism guarantee, not an implementation detail:
// when several packages declare the same bare name the answer must not depend
// on map iteration order (golden rule #1).
//
// Built once for the whole program, and deliberately NOT shape-guarded the way
// FunctionInPackage is. The guard would have to fingerprint every file of every
// package per lookup — measured, that costs the entire win this indexing bought
// (a 163-route service goes 6.3s back to ~9s), because the fallback is consulted
// far too often to re-count the program on each call.
//
// What makes build-once safe here is a layer boundary, not luck: functions and
// packages are only ever added while GenerateMetadata assembles the metadata,
// and every caller of this lookup is in the spec layer, which does not run until
// assembly has returned (the spec layer only ever READS Files/Functions).
// FunctionInPackage carries the pkgShape guard precisely because it does NOT
// have that property — metadata-layer code calls it mid-assembly.
//
// So: if you add a caller inside internal/metadata, or start adding declarations
// after assembly, this memo has to grow a guard. TestFunctionAnywhereIsSpecLayerOnly
// fails when the first half of that happens.
func (m *Metadata) FunctionAnywhere(name string) *Function {
	m.funcIndexMutex.RLock()
	idx := m.funcAnywhere
	m.funcIndexMutex.RUnlock()
	if idx != nil {
		return idx[name]
	}

	// SortedPackageNames takes cacheMutex, not funcIndexMutex; resolve it
	// before taking the write lock all the same, so the two never nest.
	pkgNames := m.SortedPackageNames()

	m.funcIndexMutex.Lock()
	defer m.funcIndexMutex.Unlock()
	if m.funcAnywhere != nil {
		return m.funcAnywhere[name] // another goroutine won the race
	}
	idx = map[string]*Function{}
	for _, pkgName := range pkgNames {
		pkg := m.Packages[pkgName]
		if pkg == nil {
			continue
		}
		// Sorted packages outermost, sorted files within them, and
		// first-declaration-wins: a bare name declared more than once must
		// resolve to the same declaration on every run (golden rule #1).
		for _, fileName := range m.SortedFileNames(pkgName) {
			f := pkg.Files[fileName]
			if f == nil {
				continue
			}
			for fnName, fn := range f.Functions {
				if _, seen := idx[fnName]; !seen {
					idx[fnName] = fn
				}
			}
		}
	}
	m.funcAnywhere = idx
	return idx[name]
}

// Memo returns the value stored under key, storing build's result there first
// if there is none.
//
// It gives a layer above a cache whose lifetime is exactly this Metadata's — one
// analysis run. A package-level cache would outlive the run and answer the next
// one (tests generate many specs in one process) from the previous project's
// facts. What is stored is the caller's business: this is a slot, not a
// decision, so spec-layer policy stays in the spec layer (golden rule #4).
//
// Keys follow the context.Value convention: an unexported type owned by the
// calling package, so two callers cannot collide. build runs under the lock and
// must not call Memo itself.
func (m *Metadata) Memo(key any, build func() any) any {
	if m == nil {
		return build()
	}
	m.memoMutex.Lock()
	defer m.memoMutex.Unlock()
	if v, ok := m.memo[key]; ok {
		return v
	}
	v := build()
	if m.memo == nil {
		m.memo = make(map[any]any, 1)
	}
	m.memo[key] = v
	return v
}

// ImplementersOf returns "pkg.Type" for every recorded type that implements the
// named interface, in sorted order, memoized per interface key.
//
// The relation is read from the concrete side (Type.Implements) because an
// interface declared outside the analysed set — net/http.Handler — has no Type
// entry of its own to carry ImplementedBy.
//
// This is a query over recorded facts, so it belongs here rather than in the
// spec layer, and it is memoized because the uncached version scans every
// package × every type and sorted both key sets on EVERY call: 474MB of
// allocation on a large project, since handler-value resolution asks per node.
//
// Determinism: the result is built by iterating sorted keys, so it is identical
// to the uncached computation, and the cache itself is never iterated. Callers
// must treat the returned slice as read-only — it is shared.
func (m *Metadata) ImplementersOf(ifaceKey string) []string {
	if m == nil || ifaceKey == "" {
		return nil
	}
	m.implementersMutex.RLock()
	cached, ok := m.implementersCache[ifaceKey]
	m.implementersMutex.RUnlock()
	if ok {
		return cached
	}

	want := m.StringPool.Get(ifaceKey)
	var out []string
	for _, pkgName := range slices.Sorted(maps.Keys(m.Packages)) {
		p := m.Packages[pkgName]
		for _, typeName := range slices.Sorted(maps.Keys(p.Types)) {
			if slices.Contains(p.Types[typeName].Implements, want) {
				out = append(out, pkgName+"."+typeName)
			}
		}
	}

	m.implementersMutex.Lock()
	if m.implementersCache == nil {
		m.implementersCache = make(map[string][]string, 8)
	}
	m.implementersCache[ifaceKey] = out
	m.implementersMutex.Unlock()
	return out
}

// IsSubset checks if array 'a' is a subset of array 'b'
// Returns true if all elements in 'a' exist in 'b'
func IsSubset(a, b []string) bool {
	// Create a map for O(1) lookups
	bMap := make(map[string]bool)
	for _, item := range b {
		bMap[item] = true
	}

	// Check if all items in 'a' exist in 'b'
	for _, item := range a {
		if !bMap[item] {
			return false
		}
	}

	return true
}

// ExtractGenericTypes extracts the values from generic type parameters in a string
// Supports two formats:
// 1. "path.Function[TParam1=Value1,TParam2=Value2]" -> extracts values after '='
// 2. "path.Function[Type1,Type2,Type3]" -> extracts all comma-separated types
// Returns: []string containing the extracted types
func ExtractGenericTypes(input string) []string {
	// Find the content between square brackets
	re := regexp.MustCompile(`\[([^\]]+)\]`)
	matches := re.FindStringSubmatch(input)

	if len(matches) < 2 {
		return []string{}
	}

	// Extract the parameters string (everything between [ and ])
	params := matches[1]

	// Split by comma to get individual items
	items := strings.Split(params, ",")

	var result []string
	for _, item := range items {
		item = strings.TrimSpace(item)

		// Check if this is a key=value format
		if strings.Contains(item, "=") {
			parts := strings.Split(item, "=")
			if len(parts) == 2 {
				value := strings.TrimSpace(parts[1])
				result = append(result, value)
			}
		} else {
			// This is just a type name (comma-separated format)
			result = append(result, item)
		}
	}

	return result
}

// TraverseCallerChildren walks the call graph from edge and hands action each
// call together with every call made by the function it calls. done holds the
// calls already entered and is shared by the walks of all roots: a call is
// entered once, not once per path that leads to it, because the number of paths
// is exponential in a dense graph.
func (m *Metadata) TraverseCallerChildren(edge *CallGraphEdge, done map[*CallGraphEdge]bool, action func(parent, child *CallGraphEdge)) {
	stack := []*CallGraphEdge{edge}
	for len(stack) > 0 {
		m.Guard().Check()
		parent := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if done[parent] {
			continue
		}
		done[parent] = true
		calleeBase := parent.Callee.BaseID()
		// The action may add calls to the list being read; those are read too.
		first := len(stack)
		for i := 0; i < len(m.Callers[calleeBase]); i++ {
			child := m.Callers[calleeBase][i]
			action(parent, child)
			stack = append(stack, child)
		}
		slices.Reverse(stack[first:])
	}
}

// CallGraphRoots finds root functions using base IDs
// SortedPackageNames returns the package names in stable sorted order, built
// once and cached. Used by lookups that must pick a deterministic match when a
// bare name exists in multiple packages, without re-sorting on every call.
func (m *Metadata) SortedPackageNames() []string {
	m.cacheMutex.RLock()
	cached := m.sortedPkgNames
	m.cacheMutex.RUnlock()
	if cached != nil {
		return cached
	}

	m.cacheMutex.Lock()
	defer m.cacheMutex.Unlock()
	if m.sortedPkgNames != nil { // another goroutine won the race
		return m.sortedPkgNames
	}
	names := make([]string, 0, len(m.Packages))
	for name := range m.Packages {
		names = append(names, name)
	}
	sort.Strings(names)
	m.sortedPkgNames = names
	return names
}

func (m *Metadata) CallGraphRoots() []*CallGraphEdge {
	if len(m.roots) > 0 {
		return m.roots
	}

	// Search for root functions using base IDs
	for i := range m.CallGraph {
		m.Guard().Check()
		edge := &m.CallGraph[i]
		callerBase := edge.Caller.BaseID()

		var isRoot = true

		// Always consider main function as a root
		callerName := m.StringPool.GetString(edge.Caller.Name)
		if callerName == "main" {
			isRoot = true
		} else {
			// Check if this function is called by anyone (using base ID)
			if _, exists := m.Callees[callerBase]; exists {
				isRoot = false
			}

			// Check if this function appears as an argument (using base ID)
			if _, exists := m.Args[callerBase]; exists {
				isRoot = false
			}
		}

		if isRoot {
			m.roots = append(m.roots, edge)
		}
	}

	return m.roots
}

// Package represents a Go package
type Package struct {
	Files map[string]*File `yaml:"files,omitempty"`
	Types map[string]*Type `yaml:"types,omitempty"`
	// Name is the package's DECLARED name (the identifier after `package`),
	// which is not recoverable from the import path that keys this map: a
	// module major version puts the package in a directory named v2, and
	// gopkg.in/yaml.v3 declares `package yaml`. The spec layer needs it to
	// resolve a type qualified by package name back to its path (#457).
	Name int `yaml:"name,omitempty"`
}

// File represents a Go source file
type File struct {
	Types           map[string]*Type     `yaml:"types,omitempty"`
	Functions       map[string]*Function `yaml:"functions,omitempty"`
	Variables       map[string]*Variable `yaml:"variables,omitempty"`
	StructInstances []StructInstance     `yaml:"struct_instances,omitempty"`
	// Selectors       []Selector           `yaml:"selectors"`
	Imports map[int]int `yaml:"imports"` // alias -> path
}

// Type represents a Go type
type Type struct {
	Name          int   `yaml:"name,omitempty"`
	Pkg           int   `yaml:"pkg,omitempty"`
	Kind          int   `yaml:"kind,omitempty"`
	Target        int   `yaml:"target,omitempty"`
	Implements    []int `yaml:"implements,omitempty"`
	ImplementedBy []int `yaml:"implemented_by,omitempty"`
	Embeds        []int `yaml:"embeds,omitempty"`

	// EmbedTags holds each embedded field's struct tag, positionally aligned
	// with Embeds and empty where there is none.
	//
	// The tag decides what an embed MEANS to encoding/json: without one the
	// embedded type's fields are promoted into this struct, and with one
	// (`Named \`json:"named"\``) they are nested under that name instead.
	// Recording only the type name made the two indistinguishable, so the spec
	// layer could not promote an embed without risking the wrong answer for the
	// other form (issue #487).
	//
	// A parallel slice rather than a field on Embeds: every existing reader
	// indexes Embeds as names, and omitempty keeps it out of the goldens of the
	// many types that embed nothing tagged.
	EmbedTags []int `yaml:"embed_tags,omitempty"`

	PromotedMarshaler MarshalerKind `yaml:"promoted_marshaler,omitempty"`
	MarshalerEmbed    int           `yaml:"marshaler_embed,omitempty"`

	// EmbedAt records where each embed sat among the DECLARED fields: the
	// number of named fields that preceded it, positionally aligned with
	// Embeds.
	//
	// Fields and Embeds are each in source order, but splitting them lost how
	// they interleaved — and field order is part of what a struct says. An
	// embed declared first promotes its fields ahead of the outer ones, and a
	// reader sees that order in `required` and in every generated client that
	// preserves it. With this the original sequence is recoverable exactly
	// (issue #487).
	EmbedAt []int `yaml:"embed_at,omitempty"`

	// EmbedComments holds each embed's doc and line comment, positionally
	// aligned with Embeds and NoString where there is none.
	//
	// An embed that is published as ONE property — a tagged embed, or an
	// embedded non-struct — is a field like any other to a reader, and its
	// comment documents that property (description, `Deprecated:`). Promoted
	// struct embeds ignore it: their properties carry their own field comments.
	// Nil when no embed has a comment, so omitempty keeps it out of the goldens.
	EmbedComments []int `yaml:"embed_comments,omitempty"`

	Fields   []Field  `yaml:"fields,omitempty"`
	Scope    int      `yaml:"scope,omitempty"`
	Methods  []Method `yaml:"methods,omitempty"`
	Comments int      `yaml:"comments,omitempty"`
	Tags     []int    `yaml:"tags,omitempty"`

	// Declared type-parameter names for generic types, e.g. ["T"] for
	// `type Page[T any] struct{...}`. The spec layer zips these positionally
	// with the concrete arguments of an instantiation (Page[User]).
	TypeParams []string `yaml:"type_params,omitempty"`

	// AliasOf is set only for a true alias (`type A = B`) of a named type: the
	// type A stands for, as go/types resolves it.
	//
	// Kind and Target cannot say this. `type A = B` and the defined `type A B`
	// both record Kind "alias" and Target "B", yet the alias has every method
	// of B and the defined type none, so a consumer that followed Target to
	// B's methods would be guessing (issue #794). Nil for every other
	// declaration — a defined type, or an alias of an unnamed type such as
	// `= []int` or `= any`, which carries no methods — so omitempty keeps it
	// out of the goldens of the many types that are not aliases.
	AliasOf *AliasTarget `yaml:"alias_of,omitempty"`
}

// AliasTarget is the named type a true alias stands for. Recorded from the
// type checker rather than from the declaration's text, so a chain of aliases
// is already followed to its end (`type C = A; type A = B` records B for C)
// and a qualified target carries its package's import path, not the selector
// written at the declaration.
type AliasTarget struct {
	// Pkg is the import path of the package declaring the target and Name its
	// bare name, keyed the way Packages and Types are.
	Pkg  int `yaml:"pkg"`
	Name int `yaml:"name"`

	// Pointer is set when the alias stands for *Name (`type P = *B`): a value
	// of it is a pointer, with the pointer's method set.
	Pointer bool `yaml:"pointer,omitempty"`
}

// Field represents a struct field
type Field struct {
	Name     int `yaml:"name,omitempty"`
	Type     int `yaml:"type,omitempty"`
	Tag      int `yaml:"tag,omitempty"`
	Scope    int `yaml:"scope,omitempty"`
	Comments int `yaml:"comments,omitempty"`

	// For nested struct types, store the nested type definition
	NestedType *Type `yaml:"nested_type,omitempty"`
}

// Method represents a method
type Method struct {
	Name         int          `yaml:"name,omitempty"`
	Receiver     int          `yaml:"receiver,omitempty"`
	Signature    CallArgument `yaml:"signature,omitempty"`
	SignatureStr int          `yaml:"signature_str,omitempty"`
	Position     int          `yaml:"position,omitempty"`
	Scope        int          `yaml:"scope,omitempty"`
	Comments     int          `yaml:"comments,omitempty"`
	Tags         []int        `yaml:"tags,omitempty"`
	Filename     int          `yaml:"filename,omitempty"`

	// Type parameter names for generics
	TypeParams []string `yaml:"type_params,omitempty"`

	// Return value origins for tracing through return values. ReturnVars holds
	// only the greatest-arity return statement (for resolving a returned value by
	// index); Returns holds EVERY explicit return statement's values in source
	// order, so a function with several returns (e.g. an error mapper whose
	// branches each return a differently-statused struct) can have each return's
	// fields enumerated. See #192.
	ReturnVars []CallArgument   `yaml:"return_vars,omitempty"`
	Returns    [][]CallArgument `yaml:"returns,omitempty"`
	// NakedReturn records that the body hands back its named results with a
	// bare `return`, which carries no expression and so is not in Returns:
	// Returns then holds only some of what the function can return.
	NakedReturn bool `yaml:"naked_return,omitempty"`

	ResultDefer bool `yaml:"-"`

	// map of variable name to all assignments (for alias/reassignment tracking)
	AssignmentMap map[string][]Assignment `yaml:"assignments,omitempty"`

	// Dispatch records an `r.Method` control-flow dispatch written in this
	// method's body — the shape that makes one verb-less registration serve
	// several HTTP methods (issue #427).
	//
	// A pointer, and a whole DispatchScope rather than the bare
	// Function.MethodDispatch a declared function carries, for two reasons: a
	// method that dispatches is a rarity among methods, so nil costs one word
	// and serializes nothing; and the scope carries the dispatch body's own
	// range, which is what the split is attributed against — Method.EndLine
	// bounds the whole declaration, not the dispatching statement.
	Dispatch *DispatchScope `yaml:"dispatch,omitempty"`

	// EndLine is the last line of the declaration (the body's closing brace),
	// exactly as Function.EndLine: with Position it bounds the method's body,
	// so a statement located by position can be tested for membership in THIS
	// method rather than merely in the same file (issue #617). Zero for a
	// declaration with no body.
	EndLine int `yaml:"end_line,omitempty"`

	// Blocks records the body's control-flow regions in source order, exactly
	// as Function.Blocks does for a declared function (Parent indexes into THIS
	// slice). Method handlers are the common real shape, and without these
	// every control-flow query inside a method body answered on missing facts:
	// dominance yes, exclusivity and shared regions no (issue #617).
	Blocks []Block `yaml:"blocks,omitempty"`

	// RecvName is the receiver's identifier as the declaration names it (`r` in
	// `func (r *Router) Get(...)`), "" for an unnamed or blank receiver. A call
	// edge binds the callee's parameters by name (ParamArgMap) but not its
	// receiver, so without this a value the body reaches through its receiver
	// (`r.ChiRouter.Get(...)`) cannot be followed back to the expression the
	// method was called on (issue #631). Not serialized, like the edge's
	// Receiver: an in-memory fact for the spec layer.
	RecvName string `yaml:"-"`

	// AddressedParams: see Function.AddressedParams.
	AddressedParams []string `yaml:"-"`
	// SteppedParams: see Function.SteppedParams.
	SteppedParams []string `yaml:"-"`
	// AddressedLocals: see Function.AddressedLocals.
	AddressedLocals []string `yaml:"-"`
	// ShadowedParams: see Function.ShadowedParams.
	ShadowedParams []string `yaml:"-"`
	// InterfaceVars: see Function.InterfaceVars.
	InterfaceVars *InterfaceVars `yaml:"-"`
	// ShadowDecls: see Function.ShadowDecls.
	ShadowDecls map[string][]Assignment `yaml:"-"`
	// SliceStores: see Function.SliceStores.
	SliceStores map[string][]Assignment `yaml:"-"`
	// SharedElements: see Function.SharedElements.
	SharedElements map[string]bool `yaml:"-"`
	// LocalDecls: see Function.LocalDecls.
	LocalDecls map[string]LocalDecl `yaml:"-"`
	// NilAtCalls: see Function.NilAtCalls.
	NilAtCalls map[string][]string `yaml:"-"`
	// LiteralVars lists, by the position of a function literal in the method's
	// body, the variables of the method it reads, and the elements it reads of
	// its slices (see literalVars, which says for which literals). Not
	// serialized, like ShadowDecls.
	LiteralVars map[string][]CallArgument `yaml:"-"`
}

// InterfaceVars is what a body does to its interface-typed variables —
// parameters, results and locals, its closures' included — that AssignmentMap
// does not show. AssignmentMap answers "what was written to this name"; a
// reader asking for EVERY value a variable may hold also needs to know when
// that list is not the whole answer, or is not about that variable alone.
// Variables are told apart by the type checker's object, not by name, and only
// interface-typed ones are judged: any other variable's type already says what
// it holds.
type InterfaceVars struct {
	// Vars lists the variables there is something to say about. One that is
	// missing has its name to itself, and AssignmentMap holds its every write.
	Vars []InterfaceVar
	// Jumps records that the body holds a `goto`. Source order and block
	// nesting then no longer say which of its statements ran first, or at all.
	Jumps bool
	// RewrittenResults lists the results, by index, whose named variable a
	// function literal assigns or whose address is taken. A deferred literal
	// then replaces what a return statement hands back.
	RewrittenResults []int
	// Decls holds the writes `var` declarations make in a method's body, which
	// Method.AssignmentMap leaves out (Function.AssignmentMap has them).
	Decls map[string][]Assignment
	// Unread lists the parameters, of any type, that the body of a function
	// with results never names: what a caller passes for one cannot be part of
	// what the function returns.
	Unread []string
}

// InterfaceVar is one interface-typed variable a body names.
type InterfaceVar struct {
	Name string
	// Indirect records that something other than a recorded assignment can
	// write it: its address is taken (`&h`, wherever it is written — a call's
	// argument, a return, a composite literal, a channel send), or a range
	// clause (`for _, h := range hs`) writes it.
	Indirect bool
	// Given records that it starts with a value no assignment in the body
	// gives it and that is not the caller's argument either: a function
	// literal's parameter, a type switch's clause variable, a package-level
	// variable. It does not list a variable by itself.
	Given bool
	// At lists every identifier that names this variable, when the body uses
	// the name for another one too (`func(h H) {…}` beside a parameter h). An
	// assignment's Lhs or a read of the name belongs to the variable whose At
	// holds its position. Nil when the name is this variable's alone.
	At []SourcePoint
}

// SourcePoint is a place in the file a fact belongs to.
type SourcePoint struct {
	Line, Col int
}

// Function represents a function
type Function struct {
	Name         int          `yaml:"name,omitempty"`
	Pkg          int          `yaml:"pkg,omitempty"`
	Signature    CallArgument `yaml:"signature,omitempty"`
	SignatureStr int          `yaml:"signature_str,omitempty"`
	Position     int          `yaml:"position,omitempty"`
	Scope        int          `yaml:"scope,omitempty"`
	Comments     int          `yaml:"comments,omitempty"`
	Tags         []int        `yaml:"tags,omitempty"`

	// Type parameter names for generics
	TypeParams []string `yaml:"type_params,omitempty"`

	// Return value origins for tracing through return values. ReturnVars holds
	// only the greatest-arity return statement (for resolving a returned value by
	// index); Returns holds EVERY explicit return statement's values in source
	// order, so a function with several returns (e.g. an error mapper whose
	// branches each return a differently-statused struct) can have each return's
	// fields enumerated. See #192.
	ReturnVars []CallArgument   `yaml:"return_vars,omitempty"`
	Returns    [][]CallArgument `yaml:"returns,omitempty"`
	// NakedReturn records that the body hands back its named results with a
	// bare `return`, which carries no expression and so is not in Returns:
	// Returns then holds only some of what the function can return.
	NakedReturn bool `yaml:"naked_return,omitempty"`

	ResultDefer bool `yaml:"-"`

	// map of variable name to all assignments (for alias/reassignment tracking)
	AssignmentMap map[string][]Assignment `yaml:"assignments,omitempty"`

	// AddressedParams names the parameters whose address the body takes —
	// `rewrite(&res)`, or `res.Clean()` on a pointer method. A write through
	// that address is not an assignment, so AssignmentMap cannot show it: a
	// parameter named here may hold something other than what the caller
	// passed. Not serialized, like Method.RecvName: an in-memory fact for the
	// spec layer.
	AddressedParams []string `yaml:"-"`
	// SteppedParams names the parameters the body changes from their own value,
	// `code++` or `code += 100`: AssignmentMap has no entry for the first and
	// only the right side of the second. Not serialized, like AddressedParams.
	SteppedParams []string `yaml:"-"`
	// AddressedLocals is AddressedParams for the variables the body declares,
	// of those that can stand for a handler or give a slice its length, and of
	// the latter those `n++` changes too (see addressedLocals). Not serialized,
	// like AddressedParams.
	AddressedLocals []string `yaml:"-"`
	// ShadowedParams names the parameters a declaration in the body shadows —
	// `var res = …` in a branch, a range variable, a closure parameter. A
	// return of `res` may then hand back the local, not what the caller
	// passed. Not serialized, like AddressedParams.
	ShadowedParams []string `yaml:"-"`
	// InterfaceVars says where AssignmentMap is not the whole story of an
	// interface-typed variable, nil when it is. Not serialized, like
	// AddressedParams.
	InterfaceVars *InterfaceVars `yaml:"-"`
	// ShadowDecls holds, by name, the `var` declarations and range clauses
	// that write a local named like a parameter, or any variable that holds a
	// slice or a function (see shadowDecls). Every other write to one is an AssignmentMap entry, and a
	// function's initialized `var` is in both. Also read by the middleware
	// variable resolver, as the declarations that tell whose a write is
	// (`var mw T` in an inner block, a range variable that shadows `mw`) and the
	// initial value of a method's `var mw = jwtAuth()`. Not serialized, like
	// AddressedParams.
	ShadowDecls map[string][]Assignment `yaml:"-"`
	// SliceStores holds, by name, what the body puts in a slice variable
	// without assigning it: `hs[i] = h`, `copy(hs, …)`, a write through `&hs`,
	// an append to a part of it (`append(hs[:0], h)`), a call it is passed to
	// (Assignment.Handed), or any of them through a variable that shares its
	// array (see sliceStores). What was last assigned
	// to one listed here need not be all it holds. Not serialized, like
	// AddressedParams.
	SliceStores map[string][]Assignment `yaml:"-"`
	// SharedElements holds, by name, the variables of a map or an array type the
	// body uses, named types and aliases included. True for one used other than
	// by indexing, ranging over or measuring them: handed to a call, copied from
	// or into (`copy(a[:], …)`, `maps.Copy`), sliced, aliased or addressed. Their
	// elements may then change where the body does not say, which SliceStores
	// records for slices only. Not serialized, like AddressedParams.
	SharedElements map[string]bool `yaml:"-"`
	// LocalDecls holds, by name, what the body's declarations of local
	// variables say that AssignmentMap cannot: how many variables share the
	// name, whether one starts at its zero value (`var items []Item`, which
	// assigns nothing), and whether the body takes its address, when anything
	// may be written through it. See localDecls for which names are listed.
	// Not serialized, like AddressedParams.
	LocalDecls map[string]LocalDecl `yaml:"-"`
	// NilAtCalls holds, by the rendered position of a call in the body, the
	// names of the local nilable variables that may hold nil when the call
	// runs; a call entered with none maps to an empty slice. nil when the
	// body was not analyzed (a goto, or metadata loaded from disk), in which
	// case a reader falls back to the position-free rule. See nilAtCalls.
	// Not serialized.
	NilAtCalls map[string][]string `yaml:"-"`

	// MethodDispatch records the arms of an `r.Method` control-flow dispatch
	// (a `switch r.Method` or an `if r.Method == …` chain) inside the function
	// body, so a net/http handler that branches on the verb can be split into
	// one operation per HTTP method. Empty for handlers that don't dispatch.
	MethodDispatch []MethodBranch `yaml:"method_dispatch,omitempty"`

	// EndLine is the last line of the declaration (the body's closing brace),
	// so a statement located by position can be tested for membership in THIS
	// function rather than merely in the same FILE — which is all Position
	// alone supports, and is why method-dispatch attribution has to fall back
	// to a same-file test. Zero for a declaration with no body (an assembly or
	// cgo stub).
	EndLine int `yaml:"end_line,omitempty"`

	// Blocks records the body's control-flow regions in source order. See Block:
	// it is what lets a consumer tell that two statements sit in arms of one
	// conditional that cannot both run, which line order alone cannot say.
	Blocks []Block `yaml:"blocks,omitempty"`
}

// DispatchScope is one function body's r.Method dispatch: the arms, plus where
// that body is written so a call site can be attributed to an arm.
//
// It exists for the two handler shapes a plain Function record cannot describe:
// a function literal, which has no record at all, and a method, whose record
// carries no line range to scope arms with.
type DispatchScope struct {
	// File is the pooled ABSOLUTE path of the file holding the body. A literal's
	// own identity carries a MODULE-RELATIVE filename, so that a closure's name
	// (and the operationId built from it) is the same in every checkout
	// (stablePosition, issue #216) — while every recorded call-site position is
	// absolute. The two cannot be compared, so the absolute form is recorded
	// here for the consumer that has to.
	File int `yaml:"file,omitempty"`

	// Body is the body's range. It is what lets a call site be tested for
	// membership in THIS body rather than merely in the same FILE — the
	// distinction that matters as soon as one function registers two closures,
	// or a handler shares its file with the helpers it calls.
	Body Block `yaml:"body,omitempty"`

	// Branches are the dispatch arms, exactly as Function.MethodDispatch
	// records them for a declared function.
	Branches []MethodBranch `yaml:"branches,omitempty"`
}

// Block is one control-flow region of a function body: an `if` or `else` arm, a
// `switch`/`select` case, a loop body, a bare block, or a function literal's
// body. Recorded as a source range rather than as statements, because every
// consumer of this locates code by the position it already has on a call edge.
//
// Ranges carry COLUMNS, not just lines. A one-line `if err != nil { return }`
// and a call in an `if`'s init statement (`if err := f(); err != nil {`) both
// share a line with the arm they are not inside, so a line-only range answers
// containment wrongly for exactly the shapes control flow is being consulted
// about. MethodBranch predates this and stays line-only; it compares against a
// case clause, where the distinction does not arise.
type Block struct {
	Kind      BlockKind `yaml:"kind,omitempty"`
	StartLine int       `yaml:"start_line,omitempty"`
	StartCol  int       `yaml:"start_col,omitempty"`
	EndLine   int       `yaml:"end_line,omitempty"`
	EndCol    int       `yaml:"end_col,omitempty"`

	// Parent is the 1-BASED index into Function.Blocks (or Method.Blocks) of
	// the enclosing block, or 0 for a block sitting directly in the body.
	// One-based so that "no parent" is the zero value and the field stays out
	// of serialized metadata; a plain index could not distinguish "block 0"
	// from "none".
	Parent int `yaml:"parent,omitempty"`

	// Terminates records that control cannot fall out of this region into the
	// statement after its conditional — the region ends in a `return`, a
	// `panic` or a call that ends the program (`log.Fatal`, `os.Exit`). A branch statement does not count (see Leaves).
	//
	// It is what makes Go's dominant idiom legible. In
	// `if bad { …; return }` followed by the success path, the two are
	// alternatives even though only one of them is written inside an arm: the
	// arm exits, so nothing after the `if` runs when it did. Without this the
	// only alternatives visible are sibling arms of an if/else, and the
	// early-return form — far more common — reads as sequential code.
	//
	// False whenever the answer is not syntactically certain, so a consumer
	// never treats sequential statements as alternatives on a guess.
	Terminates bool `yaml:"terminates,omitempty"`

	// Leaves is the 1-BASED index (as Parent) of the enclosing region whose
	// remaining code is skipped because this one ends in a `break` or
	// `continue`: the loop body a `continue` restarts or a loop `break` ends,
	// or the case a switch or select `break` ends — the clause, because the
	// statement after the switch still runs. Zero when the region ends in
	// anything else, and when it is that region itself, which leaves nothing
	// behind it.
	//
	// Kept apart from Terminates on purpose: a branch lands inside the
	// function, so code past the target region still runs after it, and
	// counting it as an exit would make that code an alternative of the arm.
	// `goto` and `fallthrough` record nothing here — where a goto lands is
	// not a region, and fallthrough continues into the next clause (see
	// FallsThrough).
	Leaves int `yaml:"leaves,omitempty"`

	// FallsThrough records that this switch case ends in `fallthrough`, so
	// the next clause in the source runs after it. That clause shares this
	// one's Group yet is no alternative of it: a chain of falling-through
	// clauses runs as one path, and only clauses no chain connects are
	// exclusive.
	FallsThrough bool `yaml:"falls_through,omitempty"`

	// StopsEarly records that a loop need not get to its last turn: a `break`
	// of it, or anything in it that leaves it for a place further out — a
	// `return`, a `goto`, a `break` or `continue` of a statement around it. A
	// function literal's own do not count. Unlike Leaves, it is set wherever in
	// the body the statement is written. Not serialized, like Head.
	StopsEarly bool `yaml:"-"`

	// Group ties together the arms of ONE conditional — every arm of an
	// if/else-if/else chain, or every case of one switch or select — with a
	// 1-based id unique within the declaration, and only within it: the next
	// function or method numbers its own from 1 again. Two blocks sharing a
	// group are alternatives: at most one of them runs. Zero for a region whose
	// siblings are not alternatives (a loop body, a bare block, a function
	// literal).
	//
	// This is the fact that line ranges alone cannot supply. Nesting says a
	// statement is INSIDE a region; only the group says two regions are
	// mutually exclusive.
	Group int `yaml:"group,omitempty"`

	// Head is where a `for` statement's condition begins, or its post
	// statement when it has no condition; zero on every other region. Both are
	// written ahead of the body and run again after each pass of it, so the
	// loop repeats from Head to the body's end, not over the body alone. Not
	// serialized: an in-memory fact for the spec layer.
	Head SourcePoint `yaml:"-"`

	SkipFrom SourcePoint `yaml:"-"`
	SkipTo   SourcePoint `yaml:"-"`

	// Guard is the condition of an `if` that compares a variable with a
	// constant integer, as `if code == 0` does. Not serialized, like Head.
	Guard *IntGuard `yaml:"-"`
}

// IntGuard is the condition `Var Op Value` of an `if` arm. A value that fails
// it never runs the arm; one that meets it runs the arm unless Later is set.
type IntGuard struct {
	Var   string
	Op    token.Token // a comparison: EQL, LSS, LEQ, GTR or GEQ
	Value int
	Later bool // an `else if`, or a condition behind an init statement
}

// BlockKind names what opened a Block. A string rather than a packed enum
// because these are shared constants (no per-block allocation) and they are
// read in byte-compared golden metadata, where a number would be unreadable.
type BlockKind string

const (
	// BlockIf is the body of an `if` — including each `else if` in a chain,
	// which is an alternative arm of the same conditional, not a nested one.
	BlockIf BlockKind = "if"
	// BlockElse is the final `else` arm of an if chain.
	BlockElse BlockKind = "else"
	// BlockCase is one `case` of a switch, type switch, or select.
	BlockCase BlockKind = "case"
	// BlockDefault is the `default` arm of a switch or select. It is an
	// alternative like any case, and unlike MethodBranch — which drops it,
	// having no verb to name it by — it is recorded here.
	BlockDefault BlockKind = "default"
	// BlockLoop is a `for` or `range` body: entered zero or more times, and
	// exclusive with nothing, so it carries no group.
	BlockLoop BlockKind = "loop"
	// BlockGoto is a `goto` statement. Where it lands is not recorded, so a
	// consumer that needs source order to be run order asks whether the
	// function has one.
	BlockGoto BlockKind = "goto"
	// BlockPlain is a bare `{ … }` block.
	BlockPlain BlockKind = "block"
	// BlockFuncLit is a function literal's body. Recorded inside the enclosing
	// declaration because a literal gets no Function record of its own, so
	// without this its extent is invisible.
	BlockFuncLit BlockKind = "func"
	// BlockScope is the extent of the names an `if`/`switch`/`for` initializer
	// declares: from the init statement to the end of the whole statement,
	// every `else` arm included. It is a SCOPE fact only — the init runs
	// unconditionally, so it is not a conditional region, carries no group and
	// never terminates, and is not another block's Parent. A consumer asking
	// what must have run (dominance, exclusivity) ignores it; one asking which
	// binding a name denotes at a position reads it.
	BlockScope BlockKind = "scope"
)

// MethodBranch is one arm of an `r.Method` dispatch: the HTTP method(s) it
// handles and the source line range of its body, used to attribute each
// branch's request/response to the right operation.
//
// An arm with no Methods is part of the dispatch but answers no verb the type
// checker can name: the `default:` case, a trailing `else`, or a case on a
// non-constant or unknown method. It is recorded so a consumer can tell code
// written in such an arm, which no named verb runs, from code written outside
// the dispatch, which every verb runs. A dispatch is only recorded when at
// least one arm names a verb.
//
// A verb-less arm still runs for some verbs: Excludes lists the ones an arm
// above it takes first (a `default:` excludes every verb the switch names;
// `else if r.URL.Path == "/a"` after `if r.Method == GET` excludes GET). A
// verb outside Excludes can reach the arm, so what is written in it is not
// provably another verb's alone.
type MethodBranch struct {
	Methods   []string `yaml:"methods,omitempty"`    // e.g. ["GET"] or ["GET","HEAD"]
	Excludes  []string `yaml:"excludes,omitempty"`   // verbs that never reach a verb-less arm
	StartLine int      `yaml:"start_line,omitempty"` // first line of the branch body (inclusive)
	EndLine   int      `yaml:"end_line,omitempty"`   // last line of the branch body (inclusive)
}

// Variable represents a variable
type Variable struct {
	Name         int `yaml:"name,omitempty"`
	Tok          int `yaml:"tok,omitempty"`
	Pkg          int `yaml:"pkg,omitempty"`
	Type         int `yaml:"type,omitempty"`
	ResolvedType int `yaml:"resolved_type,omitempty"` // underlying type from types.Info
	Value        int `yaml:"value,omitempty"`

	// ValueKind is the KIND of the initializer Value was flattened from — a
	// literal, a call, a binary expression, an ident.
	//
	// Value is the initializer RENDERED, which is only a value when the
	// initializer was one. Without the kind a consumer cannot tell
	// `var K = "X-Thing"` from `var K = envOr("CFG", "X-Default")`, and reading
	// the second as a value put a rendered Go expression into a response
	// document as a header NAME — something no client can send (issue #452).
	ValueKind     int         `yaml:"value_kind,omitempty"`
	ComputedValue interface{} `yaml:"computed_value,omitempty"` // actual value from types.Info (constants, and vars a constant expression initialises)
	Position      int         `yaml:"position,omitempty"`
	Comments      int         `yaml:"comments,omitempty"`
	GroupIndex    int         `yaml:"group_index,omitempty"` // which const group this belongs to

	// TupleInit records that the declaration initializes the variable with
	// one result of a multi-value call (`var _, API = pair()`). Value stays
	// empty — the call is no one name's value — so without this a consumer
	// asking whether the declaration gave the variable a value at all reads
	// "no" for it.
	TupleInit bool `yaml:"tuple_init,omitempty"`

	// InitVar is the package-level variable the initializer names, of this
	// package or another (`var sink = io.Discard`), nil when it names none.
	// Value renders the same thing by the file's import name, which does not
	// say which package it is. Not serialized, like Assignment.Target.
	InitVar *PackageVar `yaml:"-"`
}

// Selector represents a selector expression
type Selector struct {
	Expr     CallArgument `yaml:"expr,omitempty"`
	Kind     int          `yaml:"kind,omitempty"`
	Position int          `yaml:"position,omitempty"`
}

// StructInstance represents a struct literal instance
type StructInstance struct {
	Type     int         `yaml:"type,omitempty"`
	Pkg      int         `yaml:"pkg,omitempty"`
	Position int         `yaml:"position,omitempty"`
	Fields   map[int]int `yaml:"fields,omitempty"`

	// FieldKinds is the KIND of the expression each field was set from, keyed
	// like Fields.
	//
	// Fields holds those expressions RENDERED, which is a value only when the
	// expression was one — the same distinction Variable.ValueKind exists for
	// (issue #452). Without it, `Settings{Key: compute()}` hands back
	// `func() string()` as though it were the field's contents, and a header
	// name read from that field is one no client can send (issue #455).
	FieldKinds map[int]int `yaml:"field_kinds,omitempty"`
}

// LocalDecl is what a body's declarations of one local name say
// (Function.LocalDecls).
type LocalDecl struct {
	// Decls counts the declarations of the name: `var`, `:=`, a range
	// variable, a closure parameter, a type switch's symbol. Two or more are
	// two variables a name-keyed record cannot tell apart.
	Decls int
	// Unset reports that a declaration of a nilable variable gives it no
	// value, or the predeclared nil, so it holds nil until something is
	// written to it. Method bodies record no `var` initialiser in
	// AssignmentMap, so `= nil` is told here for both.
	Unset bool
	// Addressed reports that the body takes the address of a nilable
	// variable of this name — `&v`, or a pointer method called on v — so a
	// write through that address, which is no assignment, may change what it
	// holds. Told apart by the type checker's object.
	Addressed bool
}

// Assignment represents a variable assignment
type Assignment struct {
	VariableName int          `yaml:"variable_name,omitempty"`
	Pkg          int          `yaml:"pkg,omitempty"`
	ConcreteType int          `yaml:"concrete_type,omitempty"`
	Position     int          `yaml:"position,omitempty"`
	Scope        int          `yaml:"scope,omitempty"`
	Value        CallArgument `yaml:"value,omitempty"`
	Lhs          CallArgument `yaml:"lhs,omitempty"`
	Func         int          `yaml:"func,omitempty"`

	// For assignments from function calls
	CalleeFunc  string `yaml:"callee_func,omitempty"`
	CalleePkg   string `yaml:"callee_pkg,omitempty"`
	ReturnIndex int    `yaml:"return_index,omitempty"`
	// Tuple marks a name taken from a call that yields several values (`a, b
	// := f()`), whichever slot it holds: ReturnIndex 0 alone cannot tell the
	// first of several results from a call's only one. Not serialized, like
	// Target.
	Tuple bool `yaml:"-"`
	// Shadow marks a write to a local that merely shares its name with a
	// parameter of the declaration it is written in — declared in an inner
	// block, a `var` in a branch, a closure's own parameter — and so is not a
	// write to that parameter. AssignmentMap keys by name and cannot tell the
	// two apart; a consumer asking whether a function overwrites a parameter
	// needs to. Not serialized, like Tuple.
	Shadow bool `yaml:"-"`
	// Decl marks a write that declares the variable it writes (`out := v`,
	// `var out = v`) rather than assigning an existing one. A declaration's
	// name is visible only inside the block it is written in, so a reader of
	// that name outside the block reads another variable — which a name-keyed
	// AssignmentMap otherwise conflates. Not serialized, like Shadow.
	Decl bool `yaml:"-"`
	// Range marks a write a range clause makes: Value is what is ranged over,
	// and the variable holds an element or an index of it. Not serialized,
	// like Shadow.
	Range bool `yaml:"-"`
	// Index says which element a write goes to or comes from: the index of a
	// slice store, with a copy's being the first one it writes, unless it writes
	// to a part with an upper bound (`copy(hs[:1], …)`), and the key of
	// the range clause for a variable that takes its value. Nil when there is
	// none, or it is not known. Not serialized, like Shadow.
	Index *CallArgument `yaml:"-"`
	// Handed is set for a slice store that is only a possible one: the slice is
	// an argument of a call (`change(hs)`), and the function called may store
	// in it. Value is then empty. Not serialized, like Shadow.
	Handed *HandedSlice `yaml:"-"`

	// Target is the package-level variable the assignment writes, when it
	// writes one: `API = engine.Group("/api")` inside a function. Nil for a
	// local, including a local that shadows a package variable of the same
	// name — VariableName alone cannot tell the two apart. Not serialized: an
	// in-memory fact for the spec layer, like CallGraphEdge.Receiver.
	Target *PackageVar `yaml:"-"`
	// EndLine and EndCol are where the statement that makes the write ends; it
	// starts at Position. A read between the two is made before the statement
	// writes: in `dst, err = io.Discard, enc(dst)` enc takes the old dst. Zero
	// for a write that is no assignment. Not serialized, like Shadow.
	EndLine int `yaml:"-"`
	EndCol  int `yaml:"-"`
}

// ReceiverArg is the HandedSlice.Arg of a method's receiver.
const ReceiverArg = -1

// HandedSlice is a call that is passed a slice, which shares its array with the
// parameter that takes it. Name, Pkg and RecvType are pooled and name the
// function or method as a Call does. Name is NoString where the source does not
// say which body runs: a function value, an interface's method.
type HandedSlice struct {
	Name, Pkg, RecvType int
	// Arg is the parameter the slice is passed for, ReceiverArg where a method
	// is called on it.
	Arg int
	// Spread: it is passed as a variadic parameter's elements (`reg(p, hs...)`).
	Spread bool
}

// PackageVar identifies a variable declared at package scope by its declaring
// package's path and its name, both pooled. A function that assigns one and a
// function that reads it share nothing else: they are different scopes, often
// in different packages, and a read through a selector (`server.API`) has no
// variable name of its own to match by (issue #582).
type PackageVar struct {
	Pkg  int
	Name int
}

// ConversionKind is what a type conversion does to its value.
type ConversionKind uint8

const (
	// ConversionOther is a conversion that says nothing of the value.
	ConversionOther ConversionKind = iota
	// ConversionCodePoint turns an integer into a string: `string(rune(47))` is
	// "/", the character with that code point, not the digits. Every other
	// conversion to a string type keeps the text it is given, so this is the one
	// a reader of the value must not look through.
	ConversionCodePoint
	// ConversionKeepsInteger is from one integer type to another that holds
	// every value of the first, on every platform: int(code) with
	// `type Code int` is the number it is given, int8(code) need not be.
	ConversionKeepsInteger
)

// CallArgument represents a function call argument or expression
type CallArgument struct {
	// Keep the cached string header off arguments whose ID is never requested.
	idstr    *string
	Kind     int                    `yaml:"kind"`              // ident, literal, selector, call, raw
	Name     int                    `yaml:"name,omitempty"`    // for ident
	Value    int                    `yaml:"value,omitempty"`   // for literal
	X        *CallArgument          `yaml:"x,omitempty"`       // for selector/call
	Sel      *CallArgument          `yaml:"sel,omitempty"`     // for selector
	Fun      *CallArgument          `yaml:"fun,omitempty"`     // for call
	Args     []*CallArgument        `yaml:"args,omitempty"`    // for call
	TParams  []CallArgument         `yaml:"tparams,omitempty"` // for generic types
	Raw      int                    `yaml:"raw,omitempty"`     // fallback
	Extra    map[string]interface{} `yaml:"extra,omitempty"`   // extensibility
	Pkg      int                    `yaml:"pkg,omitempty"`     // for ident
	Type     int                    `yaml:"type,omitempty"`    // for ident
	Position int                    `yaml:"position,omitempty"`

	// Callee edge for the same call if it's kind is call
	Edge *CallGraphEdge `yaml:"-"`

	// fields for argument-to-parameter and type parameter mapping
	ParamArgMap  map[string]CallArgument `yaml:"-"` // parameter name -> argument
	TypeParamMap map[string]string       `yaml:"-"` // type parameter name -> concrete type

	ReceiverGeneric *ReceiverGeneric `yaml:"-"`

	// Type parameter resolution information
	ResolvedType  int  `yaml:"resolved_type,omitempty"`   // The concrete type after type parameter resolution
	IsGenericType bool `yaml:"is_generic_type,omitempty"` // Whether this argument represents a generic type

	// Spread records, for a call, that its final argument is spread with `...`
	// — see CallGraphEdge.Spread. It is set on the argument form because a call
	// nested as an argument (`append(c.h, h...)`) has no edge of its own to
	// carry it. Placed beside IsGenericType so it fits that field's padding.
	Spread bool `yaml:"-"`

	// HandlerParam records, for a call, whether the signature of the function it
	// calls has a parameter that is an HTTP handler (net/http's Handler or
	// HandlerFunc, or a func(http.ResponseWriter, *http.Request, ...)): a call
	// that is handed one wraps it. HandlerParamUnknown is a callee whose
	// signature the type checker did not give.
	HandlerParam HandlerParamKind `yaml:"-"`

	// Conversion records, for a type conversion, what it does to the value it
	// is given, where a reader of the value has to know. Beside Spread for the
	// same padding.
	Conversion ConversionKind `yaml:"-"`

	// Local records, for an identifier, that it names a variable declared in a
	// function body or as a named result, never a parameter. A call's
	// ParamArgMap binds by name, and inside `{ v := wrap(v); Encode(v) }` the
	// name v is a parameter's only by coincidence: the caller's argument for
	// that parameter is not what the identifier holds. Beside Conversion for the
	// same padding.
	Local bool `yaml:"-"`

	// Param records, for an identifier, that it names a parameter or a
	// receiver, a function literal's included. Name and Pkg are then those of a
	// declared function the parameter happens to share a name with, which is not
	// what it holds. Beside Local for the same padding.
	Param bool `yaml:"-"`

	// Capped records, for a slice expression, that it has an upper bound:
	// `hs[1:]` ends where hs does and `hs[:1]` need not, while Args lists the
	// bounds written without saying which they are. Beside Param for the same
	// padding.
	Capped bool `yaml:"-"`

	// OfArray records, for a slice expression, that its operand is an array or
	// a pointer to one: the slice then ends with the array's last slot, whether
	// anything was put there or not. Beside Capped for the same padding.
	OfArray bool `yaml:"-"`

	GenericTypeName int `yaml:"generic_type_name,omitempty"` // The generic type parameter name (e.g., "TRequest", "TData")

	ReceiverType *CallArgument `yaml:"receiver_type,omitempty"` // The type of the receiver

	// Runs is, for a call through a local variable (`mk()` after `mk := func…`),
	// the function the variable holds there; nil when Fun names the callee
	// itself or the variable cannot be pinned to one. Fun stays the call as
	// written; Runs gives it the identity the call graph records it under.
	Runs *CallArgument `yaml:"runs,omitempty"`

	// Reference to metadata for StringPool access
	Meta *Metadata `yaml:"-"`

	// Var is the package-level variable an identifier or selector names
	// (`sink`, `io.Discard`), nil when it names anything else: the name and
	// type alone cannot tell one from a parameter that shadows it. Not
	// serialized: an in-memory fact for the spec layer.
	Var *PackageVar `yaml:"-"`

	// Known lists the integers the argument can be where the call is written:
	// under `case 401, 403:` of `switch code`, an argument `code` is one of the
	// two. Nil when no switch says. Set on a call's own arguments only (issue
	// #933).
	Known *KnownInts `yaml:"-"`
}

// Helper methods to get string values from StringPool indices
func (a *CallArgument) GetKind() string {
	if a != nil && a.Meta != nil && a.Kind >= 0 && a.Meta.StringPool != nil {
		kind := a.Meta.StringPool.GetString(a.Kind)
		return kind
	}
	return ""
}

func (a *CallArgument) GetName() string {
	if a.Name >= 0 && a.Meta.StringPool != nil {
		return a.Meta.StringPool.GetString(a.Name)
	}
	return ""
}

func (a *CallArgument) GetValue() string {
	if a.Value >= 0 && a.Meta.StringPool != nil {
		return a.Meta.StringPool.GetString(a.Value)
	}
	return ""
}

func (a *CallArgument) GetRaw() string {
	if a != nil && a.Meta != nil && a.Raw >= 0 && a.Meta.StringPool != nil {
		return a.Meta.StringPool.GetString(a.Raw)
	}
	return ""
}

func (a *CallArgument) GetPkg() string {
	if a.Pkg >= 0 && a.Meta.StringPool != nil {
		return a.Meta.StringPool.GetString(a.Pkg)
	}
	return ""
}

func (a *CallArgument) GetType() string {
	if a.Type >= 0 && a.Meta.StringPool != nil {
		typ := a.Meta.StringPool.GetString(a.Type)
		return typ
	}
	return ""
}

func (a *CallArgument) GetPosition() string {
	if a.Position >= 0 && a.Meta.StringPool != nil {
		return a.Meta.StringPool.GetString(a.Position)
	}
	return ""
}

// GetScope returns the scope string from StringPool
func (c *Call) GetScope() string {
	if c.Scope >= 0 && c.Meta.StringPool != nil {
		return c.Meta.StringPool.GetString(c.Scope)
	}
	return ""
}

func (a *CallArgument) GetResolvedType() string {
	if a.ResolvedType >= 0 && a.Meta.StringPool != nil {
		return a.Meta.StringPool.GetString(a.ResolvedType)
	}

	if a.Meta != nil {
		a.Meta.processFunctionCallReturnType(a)
	}

	return ""
}

func (a *CallArgument) GetGenericTypeName() string {
	if a.GenericTypeName >= 0 && a.Meta.StringPool != nil {
		return a.Meta.StringPool.GetString(a.GenericTypeName)
	}
	return ""
}

// NewCallArgument creates a new CallArgument with metadata reference
func NewCallArgument(meta *Metadata) *CallArgument {
	if meta == nil {
		panic("metadata is nil")
	}

	return &CallArgument{
		Kind:            -1,
		Name:            -1,
		Value:           -1,
		Raw:             -1,
		Pkg:             -1,
		Type:            -1,
		Position:        -1,
		ResolvedType:    -1,
		GenericTypeName: -1,
		Meta:            meta,
	}
}

// SetString methods to set string values using StringPool
func (a *CallArgument) SetKind(kind string) {
	if a.Meta.StringPool != nil {
		a.Kind = a.Meta.StringPool.Get(kind)
	}
}

func (a *CallArgument) SetName(name string) {
	if a.Meta.StringPool != nil {
		a.Name = a.Meta.StringPool.Get(name)
	}
}

func (a *CallArgument) SetValue(value string) {
	if a.Meta.StringPool != nil {
		a.Value = a.Meta.StringPool.Get(value)
	}
}

func (a *CallArgument) SetRaw(raw string) {
	if a.Meta.StringPool != nil {
		a.Raw = a.Meta.StringPool.Get(raw)
	}
}

func (a *CallArgument) SetPkg(pkg string) {
	if a.Meta.StringPool != nil {
		a.Pkg = a.Meta.StringPool.Get(pkg)
	}
}

func (a *CallArgument) SetType(typeStr string) {
	if a.Meta.StringPool != nil {
		a.Type = a.Meta.StringPool.Get(typeStr)
	}
}

func (a *CallArgument) SetPosition(position string) {
	if a.Meta.StringPool != nil {
		a.Position = a.Meta.StringPool.Get(position)
	}
}

func (a *CallArgument) SetResolvedType(resolvedType string) {
	if a.Meta.StringPool != nil {
		a.ResolvedType = a.Meta.StringPool.Get(resolvedType)
	}
}

func (a *CallArgument) TypeParams() map[string]string {
	if a.TypeParamMap == nil {
		a.TypeParamMap = map[string]string{}
	}

	// Propagate type resolving
	if a.Edge != nil && len(a.Edge.TypeParamMap) > 0 {
		maps.Copy(a.TypeParamMap, a.Edge.TypeParamMap)
	}

	return a.TypeParamMap
}

func (a *CallArgument) ID() string {
	var pos string

	if a.idstr != nil {
		return *a.idstr
	}

	position := a.GetPosition()
	if position != "" {
		pos = "@" + position
	}

	id, typeParam := a.id(".")

	full := strings.TrimPrefix(id+typeParam+pos, "*")
	full = strings.TrimPrefix(full, "&")
	if full != "" {
		a.idstr = &full
	}
	return full
}

// ID returns a unique identifier for the call argument
func (a *CallArgument) id(sep string) (string, string) {
	var typeParam string

	typeParams := a.TypeParams()
	if len(typeParams) > 0 {
		var genericParts []string
		for param, concrete := range typeParams {
			genericParts = append(genericParts, fmt.Sprintf("%s=%s", param, concrete))
		}
		sort.Slice(genericParts, func(i, j int) bool { return genericParts[i] < genericParts[j] })
		typeParam = fmt.Sprintf("[%s]", strings.Join(genericParts, ","))
	}

	kind := a.GetKind()
	switch kind {
	case KindIdent:
		typeStr := a.GetType()
		pkgStr := a.GetPkg()
		nameStr := a.GetName()

		if typeStr != "" && sep == "/" {
			return typeStr, typeParam
		} else if pkgStr != "" {
			if sep == "/" {
				return "", typeParam
			}
			return pkgStr + sep + nameStr, typeParam
		}
		return nameStr, typeParam
	case KindLiteral:
		return a.GetValue(), typeParam
	case KindSelector:
		if a.X != nil {
			if a.X.GetType() != "" {
				sep = "."
			}

			xID, xTypeParam := a.X.id("/")
			if xID == "" {
				xID = a.Sel.GetPkg()
			}
			// If ReceiverType is available, use it to construct the ID
			if a.ReceiverType != nil {
				receiverType := a.ReceiverType.GetName()
				receiverPkg := a.ReceiverType.GetPkg()
				if receiverPkg != "" && receiverType != "" {
					xID = receiverPkg + sep + receiverType
				}
			}

			id := xID + sep + a.Sel.GetName()

			if xTypeParam != "" {
				typeParam = xTypeParam
			}

			return id, typeParam
		}
		return a.Sel.GetName(), typeParam
	case KindCall:
		fun := a.Fun
		if a.Runs != nil {
			fun = a.Runs
		}
		if fun != nil {
			funID, funTypeParam := fun.id(".")
			if funTypeParam != "" {
				typeParam = funTypeParam
			}

			return funID, typeParam
		}
		return KindCall, typeParam
	case KindFuncLit:
		pkgStr := a.GetPkg()
		nameStr := a.GetName()

		return pkgStr + sep + nameStr, typeParam
	case KindTypeConversion:
		if a.Fun != nil {
			// For type conversions, use the type name as the identifier
			funID, funTypeParam := a.Fun.id(".")
			if funTypeParam != "" {
				typeParam = funTypeParam
			}

			return funID, typeParam
		}
		return KindTypeConversion, typeParam
	case KindUnary:
		if a.X != nil {
			xID, xTypeParam := a.X.id("/")
			if xID == "" {
				xID = a.GetPkg()
			}
			id := a.GetValue() + xID

			if xTypeParam != "" {
				typeParam = xTypeParam
			}

			return id, typeParam
		}
		return "", ""
	case KindCompositeLit:
		if a.X != nil {
			xID, xTypeParam := a.X.id("/")
			if xID == "" {
				xID = a.GetPkg()
			}
			id := xID

			if xTypeParam != "" {
				typeParam = xTypeParam
			}

			return id, typeParam
		}
		return "", ""
	case KindIndex:
		if a.X != nil {
			xID, xTypeParam := a.X.id("/")
			if xID == "" {
				xID = a.GetPkg()
			}
			id := xID

			if xTypeParam != "" {
				typeParam = xTypeParam
			}

			return id, typeParam
		}
		return "", ""
	default:
		return a.GetRaw(), typeParam
	}
}

type Call struct {
	Meta *Metadata      `yaml:"-"`
	Edge *CallGraphEdge `yaml:"-"`

	// Separate fields for different ID components
	identifier *CallIdentifier `yaml:"-"`

	// Performance optimization: cache for frequently accessed IDs
	instanceIDCache string `yaml:"-"`
	baseIDCache     string `yaml:"-"`

	// Keep existing fields for serialization
	Name     int `yaml:"name,omitempty"`
	Pkg      int `yaml:"pkg,omitempty"`
	Position int `yaml:"position,omitempty"`
	RecvType int `yaml:"recv_type,omitempty"`
	Scope    int `yaml:"scope,omitempty"`

	// New field for function signature
	SignatureStr int `yaml:"signature_str,omitempty"`

	// writtenRecvType is the receiver this call was WRITTEN against, kept when
	// RecvType names a different one: the type that DECLARES a method promoted
	// through an embedded field (issue #643), or the concrete type a resolved
	// call graph proves runs. Both are facts and neither subsumes the other
	// (golden rule #7): the recorded type is what actually executes, and the
	// written one is what a pattern scoped to the source's own type names.
	//
	// Without it, resolving is a net loss for any interface-scoped pattern.
	// net/http's param config excludes `Header().Get(k)` reads whose receiver
	// originates from `net/http.ResponseWriter`; resolve that receiver to the
	// project's own writer type and the exclusion matches nothing, so a response
	// header is documented as a request parameter (issue #260).
	//
	// It is stored FULLY QUALIFIED (`pkg.Recv`, the fqOwner form), because its
	// package is generally not the call's: `app.Group` on `type App struct{
	// *gin.Engine }` is recorded in gin's package but written against main's
	// App, and qualifying the written form with Pkg would name a type that does
	// not exist.
	//
	// Stored as pool index + 1 so that UNSET is 0 rather than -1, which is what
	// keeps `omitempty` working: an unset -1 would serialise on every call in
	// every metadata golden. Only a call that differs sets it. It is exported
	// only because metadata round-trips through YAML (LoadMetadata); read and
	// write it through WrittenRecvType / SetWrittenRecvType, which own the
	// encoding.
	WrittenRecv int `yaml:"written_recv,omitempty"`
}

// WrittenRecvType returns the pooled index of the fully-qualified receiver this
// call was written against, or -1 when the recorded RecvType is already that
// receiver.
func (c *Call) WrittenRecvType() int {
	return c.WrittenRecv - 1
}

// SetWrittenRecvType records the fully-qualified receiver (`pkg.Recv`) a call
// was written against, when RecvType records a different one. Passing -1 (the
// pool's "no string") clears it.
func (c *Call) SetWrittenRecvType(idx int) {
	if idx < 0 {
		c.WrittenRecv = 0
		return
	}
	c.WrittenRecv = idx + 1
}

// ID returns different types of identifiers based on context
func (c *Call) ID() string {
	return c.InstanceID() // Default to instance ID for backward compatibility
}

// BaseID returns the base identifier without position or generics
func (c *Call) BaseID() string {
	// Check cache first for performance optimization
	if c.baseIDCache != "" {
		return c.baseIDCache
	}

	if c.identifier == nil {
		c.buildIdentifier()
	}

	c.baseIDCache = c.identifier.ID(BaseID)
	return c.baseIDCache
}

// InstanceID returns the full instance identifier with position and generics
func (c *Call) InstanceID() string {
	// Check cache first for performance optimization
	if c.instanceIDCache != "" {
		return c.instanceIDCache
	}

	if c.identifier == nil {
		c.buildIdentifier()
	}

	c.instanceIDCache = c.identifier.ID(InstanceID)
	return c.instanceIDCache
}

func (c *Call) buildIdentifier() {
	// Handle case where Meta is nil (e.g., in tests)
	if c.Meta == nil {
		c.identifier = NewCallIdentifier(
			"",  // pkg
			"",  // name
			"",  // recvType
			"",  // position
			nil, // generics
		)
		return
	}

	var generics map[string]string
	if c.Edge != nil && c.Edge.TypeParamMap != nil {
		generics = make(map[string]string)
		for k, v := range c.Edge.TypeParamMap {
			generics[k] = v
		}
	}

	c.identifier = NewCallIdentifier(
		c.Meta.StringPool.GetString(c.Pkg),
		c.Meta.StringPool.GetString(c.Name),
		c.Meta.StringPool.GetString(c.RecvType),
		c.Meta.StringPool.GetString(c.Position),
		generics,
	)
}

// Capture says where a variable that a function literal reads is declared.
type Capture struct {
	// From is the function that declares the variable, named as the Caller of the
	// calls written there is: a declared function, or the literal that holds the
	// declaration. The variable's writes are made in it.
	From Call
	// Late is set when a literal between the call and From is not run where it is
	// written: stored, deferred or started as a goroutine. The variable then holds
	// what it holds when that literal is called, which the writes above the
	// literal do not say.
	Late bool
	// At is the position of the outermost literal between the call and From: where
	// the variable is read when that literal runs where it is written.
	At int
	// Rewritten is set when the variable is given more than one value, or its
	// address is taken, so what a Late literal reads is not known.
	Rewritten bool
	// HandedTo are the positions (as Position of a CallGraphEdge) of the calls a
	// literal between the call and From is an argument of. Such a call may give
	// what runs inside it a scope of its own
	// (`r.Group("/api", func() { r.Get("/x", h) })`).
	HandedTo []int
	// Param is set when the captured variable is a parameter of From (whether
	// From is a function literal or a declared function/method), rather than a
	// local variable declared in its body (issue #1133).
	Param bool `yaml:"-"`
	// FromFunc keys From in Metadata.FuncValueUses when From is a declared
	// function or method; empty when From is a function literal.
	FromFunc string `yaml:"-"`
}

// CallGraphEdge represents an edge in the call graph
type CallGraphEdge struct {
	Caller        Call                    `yaml:"caller,omitempty"`
	Callee        Call                    `yaml:"callee,omitempty"`
	Position      int                     `yaml:"position,omitempty"`
	Args          []*CallArgument         `yaml:"args,omitempty"`
	AssignmentMap map[string][]Assignment `yaml:"assignments,omitempty"`

	// New fields for argument-to-parameter and type parameter mapping
	ParamArgMap  map[string]CallArgument `yaml:"param_arg_map,omitempty"`  // parameter name -> argument
	TypeParamMap map[string]string       `yaml:"type_param_map,omitempty"` // type parameter name -> concrete type

	CalleeVarName     string `yaml:"callee_var_name,omitempty"`
	CalleeRecvVarName string `yaml:"callee_recv_var_name,omitempty"`
	OwnReceiverCall   bool   `yaml:"-"`

	// InstanceOf is the call this edge was copied from when the bindings of a
	// generic caller were merged into its own. Nil on a call as written. A copy
	// keeps the bindings by the parameter's NAME, so two instances that share one
	// cannot be told apart in it: the spec layer reads them off the calls that
	// led to this one instead. Not serialized.
	InstanceOf *CallGraphEdge `yaml:"-"`

	// Capture is set when the receiver `g` of `g.GET(…)` is a variable the call's
	// function literal takes from a function around it, not one it declares
	// (issue #1061). Not serialized, like Receiver.
	Capture *Capture `yaml:"-"`

	// CallbackHasParams is set when an argument of the call is a function that
	// takes at least one parameter, and no function argument takes none. chi's
	// Route and Group hand the callback a router; a house router whose Group
	// callback is `func()` scopes by nesting instead (issue #1124). Not
	// serialized, like Capture.
	CallbackHasParams bool `yaml:"-"`

	// Receiver is the expression a METHOD call is made on when that is not
	// itself a call: `w` in `w.Header()`, `req.Header` in `req.Header.Set(…)`,
	// `h` in `h.Set(…)`. A chained call's receiver is its ChainParent instead,
	// and a package-qualified function call (`http.NewRequest`) has none.
	//
	// CalleeVarName records only the bare-identifier case, by name, so a call
	// made on a FIELD (`req.Header.Set`) kept no trace of what it was made on —
	// and a header written onto an outbound request could not be told from the
	// response's own (issue #543). Not serialized: it is an in-memory fact for
	// the spec layer, like ChainParent.
	Receiver *CallArgument `yaml:"-"`

	// ReceiverVar is the package-level variable a method call is made on, read
	// bare (`API.GET(…)`) or through its package (`server.API.GET(…)`). Nil
	// when the receiver is anything else. CalleeVarName cannot carry it: it is
	// empty for the selector form, and for a bare read from another file of the
	// package, where the parser's per-file object resolution leaves the ident
	// unresolved. Not serialized, like Receiver.
	ReceiverVar *PackageVar `yaml:"-"`
	// ArgVars parallels Args with the package-level variable each argument
	// names (`r.Mount("/api", API)`), nil where it names none and nil as a
	// whole for a call passing none. An argument's recorded type is the
	// variable's DECLARED one — chi.Router, where its assignment recorded
	// *chi.Mux — so it cannot be matched to that assignment by its key. Not
	// serialized, like Receiver.
	ArgVars []*PackageVar `yaml:"-"`

	// ResultType is the static type of the call's result, when it has exactly
	// one: `echo.NewHTTPError(…)` is `*github.com/labstack/echo/v4.HTTPError`.
	// A dependency's declarations are not loaded, so this — read off the
	// type checker at the call — is the only record of what an external
	// constructor returns (issue #556). Empty for a tuple or no result. Not
	// serialized, and not pooled, so the metadata goldens are unaffected.
	ResultType string `yaml:"-"`

	StaticCallee bool `yaml:"-"`

	// CalleeVariable marks an unresolved call through a local variable or
	// parameter. Callee.ID() still carries pkg.name,
	// so the spec layer must not expand a package function that merely shares
	// the name (issue #1038). Not serialized, like StaticCallee.
	CalleeVariable bool `yaml:"-"`

	// ThroughVariable marks a call through a local variable that was pinned to
	// the function it holds (see recordLocalCallees), and so has that function
	// as its callee. Not serialized, like StaticCallee.
	ThroughVariable bool `yaml:"-"`
	// OneOf marks a ThroughVariable call whose variable an if may leave as one
	// of several functions (issue #1250). Each has an edge like this one, at the
	// same position and with the same arguments. Two method values can name the
	// same method, so OneOfKey, not the callee alone, tells the edges apart.
	OneOf bool `yaml:"-"`
	// OneOfKey is the position of the function expression this alternative
	// runs. Empty when OneOf is false. Not serialized.
	OneOfKey string `yaml:"-"`
	// CalleeOnlyCalled marks a ThroughVariable call of a function literal that is
	// used in no other way: not handed on, stored or copied. All its calls are
	// then in the call graph. Not serialized, like StaticCallee.
	CalleeOnlyCalled bool `yaml:"-"`

	// OwnParamArgs has a bit for each argument that is, by its go/types object,
	// a parameter of the function the call is written in and never written (the
	// function itself, not one around it). Not serialized, like OnLocal.
	OwnParamArgs uint32 `yaml:"-"`
	// OwnParamReceiver is the same for the router the call is made on, when that
	// is a plain identifier.
	OwnParamReceiver bool `yaml:"-"`

	// OnLocal marks a method call on a parameter or another local variable of the
	// function it is written in (`g.GET(…)` in `func reg(g *gin.RouterGroup)`),
	// or on a field of one or of the method's receiver (`s.g.GET(…)`). A variable
	// a literal captures is described by Capture instead. Not serialized, like
	// StaticCallee.
	OnLocal bool `yaml:"-"`

	// Spread records that the call's final argument is spread with `...`:
	// `r.Get(pattern, h...)` passes the slice h as the variadic elements
	// themselves, where `r.Get(pattern, h)` passes h as ONE element. The two are
	// the same argument list to everything else recorded here, and they differ
	// in which value the callee's last element is — the endpoint handler of a
	// variadic registrar (issue #612). Not serialized: an in-memory fact for the
	// spec layer, like Receiver.
	Spread bool `yaml:"-"`

	// ParsedBy is the parse the call's string result goes into and nowhere
	// else, when a failed parse is answered with an error: `Atoi` for
	// `c.Param("id")` in `id, err := strconv.Atoi(c.Param("id"))`. Nil when the
	// function accepts any string (issue #911). ParsedKeys is the same for a
	// call that returns a map (`mux.Vars(r)`), by the constant key read; a key
	// that is also read unparsed is present and nil, and a nil map says nothing
	// is known of the keys. Not serialized, like Receiver.
	ParsedBy   *ParsedResult            `yaml:"-"`
	ParsedKeys map[string]*ParsedResult `yaml:"-"`

	// Chain tracking for chained method calls like app.Group().Use()
	ChainParent *CallGraphEdge `yaml:"-"`                     // Reference to parent call in chain
	ChainRoot   string         `yaml:"chain_root,omitempty"`  // Root variable name (e.g., "app")
	ChainDepth  int            `yaml:"chain_depth,omitempty"` // Depth in chain (0 = root)

	// NEW: Parent function tracking for function literals
	ParentFunction *Call `yaml:"parent_function,omitempty"` // The function that contains this call (for function literals)

	// CapturedParams names the parameters of an enclosing function that the
	// arguments of a call written in a function literal read: the literal
	// captures them, and the call into the function that defines it binds
	// them. A parameter of the literal itself, or a variable it declares, is
	// not listed, so a name the literal shadows is never taken for the outer
	// one. Sorted; nil for the many calls that capture none.
	CapturedParams []string `yaml:"-"`

	// ShadowedParams names the variables the arguments of a call written in a
	// function literal read that share the name of a parameter of the function
	// that defines the literal but are another variable (a parameter of the
	// literal, of a literal between, or a local it declares). Only a proved
	// shadow of a name the call itself reads is listed. Sorted; nil for the
	// many calls that shadow nothing.
	ShadowedParams []string `yaml:"-"`

	// ArgParams is the declared parameter type of each argument, recorded only
	// for a call that passes an HTTP status constant (see ArgParams).
	ArgParams *ArgParams `yaml:"-"`

	meta *Metadata
}

func (edge *CallGraphEdge) NewCall(name, pkg, position, recvType, scope int) *Call {
	return &Call{
		Edge:     edge,
		Meta:     edge.meta,
		Name:     name,
		Pkg:      pkg,
		Position: position,
		RecvType: recvType,
		Scope:    scope,
	}
}

// GlobalAssignment represents a global variable assignment
type GlobalAssignment struct {
	ConcreteType string `yaml:"-"`
	PkgName      string `yaml:"-"`
}

// NEW: Enhanced metadata structures for tracker tree simplification

// ArgumentType represents the classification of an argument
type ArgumentType int

const (
	ArgTypeDirectCallee ArgumentType = iota // Direct function call (existing callee)
	ArgTypeFunctionCall                     // Function call as argument
	ArgTypeVariable                         // Variable reference
	ArgTypeLiteral                          // Literal value
	ArgTypeSelector                         // Field/method selector
	ArgTypeComplex                          // Complex expression
	ArgTypeUnary                            // Unary expression (*ptr, &val)
	ArgTypeBinary                           // Binary expression (a + b)
	ArgTypeIndex                            // Index expression (arr[i])
	ArgTypeComposite                        // Composite literal (struct{})
	ArgTypeTypeAssert                       // Type assertion (val.(type))
)

// VariableOrigin represents the origin of a variable
type VariableOrigin struct {
	OriginArg  *CallArgument
	OriginVar  string
	OriginPkg  string
	OriginFunc string
}

// AssignmentLink represents a link between an assignment and a call graph edge
type AssignmentLink struct {
	Assignment    *Assignment
	Edge          *CallGraphEdge
	AssignmentKey AssignmentKey
	// StoredParam names the parameter the assignment stores, when no call in the
	// function's body produces the value: Edge is then the invocation of that
	// function, and the value is the one argument it passed for the parameter.
	StoredParam string
}

// VariableLink represents a link between a variable and a call graph edge
type VariableLink struct {
	Edge       *CallGraphEdge
	Argument   *CallArgument
	ParamKey   ParamKey
	OriginVar  string
	OriginPkg  string
	OriginFunc string
}

// ProcessedArgument represents a processed argument with enhanced information
type ProcessedArgument struct {
	Argument   *CallArgument
	Edge       *CallGraphEdge
	ArgContext string
	Children   []*ProcessedArgument
	ArgType    ArgumentType
	ArgIndex   int
}

// AssignmentKey represents a key for assignment relationships
type AssignmentKey struct {
	Name      string
	Pkg       string
	Type      string
	Container string
}

func (k AssignmentKey) String() string {
	return k.Pkg + k.Type + k.Name + k.Container
}

// ParamKey represents a key for parameter relationships
type ParamKey struct {
	Name      string
	Pkg       string
	Container string
}

// InterfaceResolution represents a mapping from an interface type to its concrete implementation
type InterfaceResolution struct {
	InterfaceType string `yaml:"interface_type,omitempty"`
	StructType    string `yaml:"struct_type,omitempty"`
	Pkg           string `yaml:"pkg,omitempty"`
	ConcreteType  string `yaml:"concrete_type,omitempty"`
	Position      string `yaml:"position,omitempty"`
}

// InterfaceResolutionKey represents a key for interface resolution
type InterfaceResolutionKey struct {
	InterfaceType string
	StructType    string
	Pkg           string
}

func (k InterfaceResolutionKey) String() string {
	return k.Pkg + k.StructType + k.InterfaceType
}

// TrackerLimits holds configuration for tree/graph traversal limits
type TrackerLimits struct {
	MaxNodesPerTree    int
	MaxChildrenPerNode int
	MaxArgsPerFunction int
	MaxNestedArgsDepth int
	MaxRecursionDepth  int

	// MaxInstancesPerKey bounds copies of one callee within an instance scope —
	// see the lazy tree's DefaultMaxInstancesPerKey for what the number trades
	// off. Zero means that default.
	MaxInstancesPerKey int

	// MaxResponseInstancesPerKey is the same bound for the calls a response
	// pattern is looking for — see the lazy tree's
	// DefaultMaxResponseInstancesPerKey.
	MaxResponseInstancesPerKey int

	// MaxNodesPerRoute bounds the nodes materialised BELOW one route
	// registration, so a single deep handler cannot consume the allowance the
	// rest of the routes still need. MaxNodesPerTree then bounds only the
	// wiring walk that finds registrations in the first place.
	//
	// The split is the point (issue #264): with one global budget spent
	// depth-first, truncation is total — the routes not yet discovered are lost
	// outright. Per route it is local: a handler too deep to document fully
	// costs its own detail and nothing else's. Zero means
	// DefaultMaxNodesPerRoute.
	//
	// Read by the lazy tree only. The eager tree has no notion of a route scope
	// and bounds a route with MaxRecursionDepth, so setting this changes nothing
	// under --legacy-tracker.
	MaxNodesPerRoute int
}

// ProcessFunctionReturnTypes processes all functions and methods in the metadata
// to fill their ResolvedType based on their ReturnVars, assuming the first return value is the target type
func (m *Metadata) ProcessFunctionReturnTypes() {
	// Walk in sorted order: resolution can intern new strings into the pool,
	// so map-range order here would leak into the serialized metadata.
	for _, pkgName := range m.SortedPackageNames() {
		pkg := m.Packages[pkgName]
		for _, fileName := range m.SortedFileNames(pkgName) {
			m.Guard().Check()
			file := pkg.Files[fileName]
			// Process functions
			for _, funcName := range slices.Sorted(maps.Keys(file.Functions)) {
				fn := file.Functions[funcName]
				m.processFunctionReturnType(fn)
				file.Functions[funcName] = fn
			}

			// Process methods in types
			for _, typeName := range slices.Sorted(maps.Keys(file.Types)) {
				typ := file.Types[typeName]
				for i := range typ.Methods {
					m.processMethodReturnType(&typ.Methods[i])
				}
				file.Types[typeName] = typ
			}
		}
	}

	// Process call graph edges to set ResolvedType on function call arguments
	m.processCallGraphReturnTypes()
}

// processFunctionReturnType processes a single function to set its ResolvedType
func (m *Metadata) processFunctionReturnType(fn *Function) {
	// Set the Meta reference for the signature
	fn.Signature.Meta = m

	// Extract return type from function signature
	resolvedType := m.extractReturnTypeFromSignature(fn.Signature)

	if resolvedType != "" {
		fn.Signature.SetResolvedType(resolvedType)
	}
}

// processMethodReturnType processes a single method to set its ResolvedType
func (m *Metadata) processMethodReturnType(method *Method) {
	// Set the Meta reference for the signature
	method.Signature.Meta = m

	// Extract return type from method signature
	resolvedType := m.extractReturnTypeFromSignature(method.Signature)

	if resolvedType != "" {
		method.Signature.SetResolvedType(resolvedType)
	}
}

// extractReturnTypeFromSignature extracts the return type from a function signature
func (m *Metadata) extractReturnTypeFromSignature(signature CallArgument) string {
	// Set the Meta reference
	signature.Meta = m

	switch signature.GetKind() {
	case KindFuncType:
		// For function types, extract the return type from the results
		if signature.Fun != nil && signature.Fun.GetKind() == KindFuncResults {
			if len(signature.Fun.Args) > 0 {
				// Get the first return type
				firstReturn := signature.Fun.Args[0]
				firstReturn.Meta = m
				return m.extractTypeFromCallArgument(firstReturn)
			}
		}
	case KindCall:
		// For function calls, try to extract return type
		if signature.Fun != nil {
			signature.Fun.Meta = m
			return m.extractTypeFromCallArgument(signature.Fun)
		}
	default:
		// For other types, try to extract type directly
		return m.extractTypeFromCallArgument(&signature)
	}

	return ""
}

// extractTypeFromCallArgument extracts the type from a CallArgument
func (m *Metadata) extractTypeFromCallArgument(arg *CallArgument) string {
	// Set the Meta reference
	arg.Meta = m

	switch arg.GetKind() {
	case KindIdent:
		// For identifiers, return the type if available
		if arg.Type != -1 {
			return arg.GetType()
		}
		return arg.GetName()
	case KindSelector:
		// For selectors, try to resolve the field type
		return m.resolveSelectorReturnType(arg, "")
	case KindCall:
		// For function calls, try to resolve the return type
		return m.resolveCallReturnType(arg, "")
	case KindCompositeLit:
		// For composite literals, resolve the type
		return m.resolveCompositeReturnType(arg, "")
	case KindUnary:
		// For unary expressions, resolve the underlying type
		return m.resolveUnaryReturnType(arg, "")
	case KindLiteral:
		// For literals, return the literal type
		return arg.GetType()
	case KindArrayType:
		// For array types, extract the element type
		if arg.X != nil {
			arg.X.Meta = m
			elementType := m.extractTypeFromCallArgument(arg.X)
			if arg.GetValue() != "" {
				return "[" + arg.GetValue() + "]" + elementType
			}
			return "[]" + elementType
		}
		return "[]" + arg.GetType()
	case KindSlice:
		// For slice types, extract the element type
		if arg.X != nil {
			arg.X.Meta = m
			elementType := m.extractTypeFromCallArgument(arg.X)
			return "[]" + elementType
		}
		return "[]" + arg.GetType()
	case KindMapType:
		// For map types, extract key and value types
		if arg.X != nil && arg.Fun != nil {
			arg.X.Meta = m
			arg.Fun.Meta = m
			keyType := m.extractTypeFromCallArgument(arg.X)
			valueType := m.extractTypeFromCallArgument(arg.Fun)
			if keyType != "" && valueType != "" {
				return "map[" + keyType + "]" + valueType
			}
		}
		// Try to get type from the Type field as fallback
		if arg.Type != -1 {
			return arg.GetType()
		}
		return "map"
	case KindStar:
		// For pointer types, add asterisk
		if arg.X != nil {
			arg.X.Meta = m
			baseType := m.extractTypeFromCallArgument(arg.X)
			return "*" + baseType
		}
		return "*" + arg.GetType()
	default:
		// Fallback to the type field
		return arg.GetType()
	}
}

// determineResolvedTypeFromReturnVar determines the resolved type from a return variable
func (m *Metadata) determineResolvedTypeFromReturnVar(returnVar *CallArgument, pkgName, contextName string) string {
	// Set the Meta reference
	returnVar.Meta = m

	switch returnVar.GetKind() {
	case KindIdent:
		// For identifiers, try to resolve the type through variable tracing
		return m.resolveIdentReturnType(returnVar, pkgName, contextName)
	case KindSelector:
		// For selectors, resolve the field type
		return m.resolveSelectorReturnType(returnVar, pkgName)
	case KindCall:
		// For function calls, resolve the return type
		return m.resolveCallReturnType(returnVar, pkgName)
	case KindCompositeLit:
		// For composite literals, resolve the type
		return m.resolveCompositeReturnType(returnVar, pkgName)
	case KindUnary, KindStar:
		// For unary expressions, resolve the underlying type
		return m.resolveUnaryReturnType(returnVar, pkgName)
	case KindLiteral:
		// For literals, return the literal type
		return returnVar.GetType()
	default:
		// Fallback to the type field
		return returnVar.GetType()
	}
}

// resolveIdentReturnType resolves the type of an identifier return value
func (m *Metadata) resolveIdentReturnType(returnVar *CallArgument, pkgName, contextName string) string {
	varName := returnVar.GetName()

	// First, check if it's a variable in the current package
	// Sorted: the first file declaring the variable (or the context
	// function) answers, so map order would decide the type.
	for _, file := range m.SortedFiles(pkgName) {
		// Check variables
		if variable, exists := file.Variables[varName]; exists {
			return m.StringPool.GetString(variable.Type)
		}

		// Check function assignments
		if fn, exists := file.Functions[contextName]; exists {
			if assignments, exists := fn.AssignmentMap[varName]; exists && len(assignments) > 0 {
				// Use the most recent assignment
				assign := assignments[len(assignments)-1]
				if assign.ConcreteType != -1 {
					return m.StringPool.GetString(assign.ConcreteType)
				}
				// Try to resolve from the assignment value
				assign.Value.Meta = m
				return m.determineResolvedTypeFromReturnVar(&assign.Value, pkgName, contextName)
			}
		}
	}

	// If not found, return the variable name as type
	return varName
}

// resolveSelectorReturnType resolves the type of a selector return value
func (m *Metadata) resolveSelectorReturnType(returnVar *CallArgument, pkgName string) string {
	if returnVar.X == nil || returnVar.Sel == nil {
		return returnVar.GetType()
	}

	// Set Meta references
	returnVar.X.Meta = m
	returnVar.Sel.Meta = m

	baseType := m.determineResolvedTypeFromReturnVar(returnVar.X, pkgName, "")
	fieldName := returnVar.Sel.GetName()

	if fieldType, ok := m.FindFieldType(baseType, fieldName); ok {
		return fieldType
	}

	// Fallback to concatenated form
	return baseType + "." + fieldName
}

// FindFieldType resolves the type of field fieldName on the type named
// baseType by scanning the metadata. First match wins, so packages and files
// are walked in sorted order — otherwise the resolved type can flip between
// runs when the same bare name exists in several packages. The type name is
// tried both bare and package-prefixed.
func (m *Metadata) FindFieldType(baseType, fieldName string) (string, bool) {
	for _, pkgName := range m.SortedPackageNames() {
		pkg := m.Packages[pkgName]
		for _, fileName := range m.SortedFileNames(pkgName) {
			file := pkg.Files[fileName]
			typeNames := []string{baseType, pkgName + "." + baseType}
			for _, typeName := range typeNames {
				if typ, exists := file.Types[typeName]; exists {
					for _, field := range typ.Fields {
						if m.StringPool.GetString(field.Name) == fieldName {
							return m.StringPool.GetString(field.Type), true
						}
					}
				}
			}
		}
	}
	return "", false
}

// resolveCallReturnType resolves the type of a function call return value
func (m *Metadata) resolveCallReturnType(returnVar *CallArgument, pkgName string) string {
	if returnVar.Fun == nil {
		return "func()"
	}

	// Set Meta reference
	returnVar.Fun.Meta = m

	// Try to determine return type from function signature
	funcType := m.determineResolvedTypeFromReturnVar(returnVar.Fun, pkgName, "")

	// If it's a function type, extract return type
	if strings.HasPrefix(funcType, "func(") {
		// Simple extraction of return type
		if strings.Contains(funcType, ")") {
			parts := strings.Split(funcType, ")")
			if len(parts) > 1 {
				returnType := strings.TrimSpace(parts[1])
				if returnType != "" {
					return returnType
				}
			}
		}
	}

	return funcType
}

// resolveCompositeReturnType resolves the type of a composite literal return value
func (m *Metadata) resolveCompositeReturnType(returnVar *CallArgument, pkgName string) string {
	if returnVar.X == nil {
		return returnVar.GetType()
	}

	// Set Meta reference
	returnVar.X.Meta = m

	// For composite literals, the type is usually in the X field
	return m.determineResolvedTypeFromReturnVar(returnVar.X, pkgName, "")
}

// resolveUnaryReturnType resolves the type of a unary expression return value
func (m *Metadata) resolveUnaryReturnType(returnVar *CallArgument, pkgName string) string {
	if returnVar.X == nil {
		return returnVar.GetType()
	}

	// Set Meta reference
	returnVar.X.Meta = m

	baseType := m.determineResolvedTypeFromReturnVar(returnVar.X, pkgName, "")

	// Handle pointer dereferencing
	if strings.HasPrefix(returnVar.GetType(), "*") {
		// Dereference
		if after, ok := strings.CutPrefix(baseType, "*"); ok {
			return after
		}
		return baseType
	}

	// Add pointer
	return "*" + baseType
}

// processCallGraphReturnTypes processes call graph edges to set ResolvedType on function call arguments
func (m *Metadata) processCallGraphReturnTypes() {
	for i := range m.CallGraph {
		m.Guard().Check()
		edge := &m.CallGraph[i]

		// Set Meta references
		edge.Caller.Meta = m
		edge.Callee.Meta = m

		// Process all arguments in the call
		for j := range edge.Args {
			arg := edge.Args[j]
			arg.Meta = m

			// If this is a function call, try to resolve its return type
			if arg.GetKind() == KindCall {
				m.processFunctionCallReturnType(arg)
			}
		}
	}
}

// processFunctionCallReturnType processes a function call argument to set its ResolvedType
func (m *Metadata) processFunctionCallReturnType(arg *CallArgument) {
	if arg.Sel != nil {
		m.processFunctionCallReturnType(arg.Sel)
	}
	if arg.Fun == nil {
		return
	}

	// Set Meta reference
	arg.Fun.Meta = m

	// Try to find the function being called
	var funcName, pkgName string

	switch arg.Fun.GetKind() {
	case KindSelector:
		funcName = arg.Fun.Sel.GetName()
		pkgName = arg.Fun.GetPkg()
	case KindCall:
		funcName = arg.GetName()
		pkgName = arg.GetPkg()
	case KindIdent:
		funcName = arg.Fun.GetName()
		pkgName = arg.Fun.GetPkg()
	}

	if funcName == "" {
		return
	}

	// Look for the function in metadata
	// Sorted: the first declaration found answers (golden rule #1).
	for fileName, file := range m.SortedFiles(pkgName) {
		// Check functions
		if fn, exists := file.Functions[funcName]; exists {
			setCallResultType(arg, fn.Signature.ResolvedType)
			return
		}

		// Check methods. Sorted: two types in a file can declare the same
		// method name, and the first match returns.
		for _, typ := range m.SortedTypes(pkgName, fileName) {
			for _, method := range typ.Methods {
				if m.StringPool.GetString(method.Name) == funcName {
					setCallResultType(arg, method.Signature.ResolvedType)
					return
				}
			}
		}
	}
}

// setCallResultType records the result type of a call whose callee was found
// in the metadata, on the call and on its Fun.
//
// The call's own static type wins when it was recorded: it is go/types' type
// of the call expression, so it is package-qualified and instantiated. The
// signature's resolved type is the result as WRITTEN in the declaration —
// `*listResponse`, with no package, or `T` for a generic — which made the
// mapper key a second, bare-named component for a type a composite literal
// names with its package, and could point a body at a same-named type in
// another package (issue #908). The signature only answers when the call has
// no static type: a tuple result, which handleCall skips on purpose.
func setCallResultType(arg *CallArgument, signatureResolved int) {
	resolved := signatureResolved
	if arg.GetType() != "" {
		resolved = arg.Type
	}
	if resolved == -1 {
		return
	}
	arg.ResolvedType = resolved
	arg.Fun.ResolvedType = resolved
}

// RegisterInterfaceResolution registers a mapping from an interface type to its concrete implementation
func (m *Metadata) RegisterInterfaceResolution(interfaceType, structType, pkg, concreteType, position string) {
	if m.interfaceResolutions == nil {
		m.interfaceResolutions = make(map[InterfaceResolutionKey]*InterfaceResolution)
	}

	key := InterfaceResolutionKey{
		InterfaceType: interfaceType,
		StructType:    structType,
		Pkg:           pkg,
	}

	m.interfaceResolutions[key] = &InterfaceResolution{
		InterfaceType: interfaceType,
		StructType:    structType,
		Pkg:           pkg,
		ConcreteType:  concreteType,
		Position:      position,
	}
}

// GetInterfaceResolution retrieves the concrete type for an interface in a specific context
func (m *Metadata) GetInterfaceResolution(interfaceType, structType, pkg string) (string, bool) {
	if m.interfaceResolutions == nil {
		return "", false
	}

	key := InterfaceResolutionKey{
		InterfaceType: interfaceType,
		StructType:    structType,
		Pkg:           pkg,
	}

	if resolution, exists := m.interfaceResolutions[key]; exists {
		return resolution.ConcreteType, true
	}

	return "", false
}

// HandlerParamKind says whether a called function takes an HTTP handler.
type HandlerParamKind uint8

const (
	// HandlerParamUnknown: the callee's signature is not known.
	HandlerParamUnknown HandlerParamKind = iota
	// HandlerParamNone: the signature is known and takes no handler.
	HandlerParamNone
	// HandlerParamTaken: the signature has a handler parameter.
	HandlerParamTaken
)

// ParamType is the declared type of the parameter an argument is passed to.
type ParamType struct {
	// Name is the parameter's name, empty for a variadic one.
	Name string
	// Type is the pooled type string of the parameter, as the callee declares it
	// (`net/http.ResponseWriter`, `int`; for a variadic parameter the element,
	// `any` for `...any`).
	Type int
	// Integer is set when the parameter's type is an integer type, a named one
	// included (`type Status int`).
	Integer bool
	// Status is the integer constant the type checker proved the ARGUMENT to
	// be (`401`, `http.StatusUnauthorized`, `int(401)`, `200+201`, a constant
	// of your own), when it is between 100 and 599; 0 for anything else, an
	// expression that is not a constant included. It is the value of the whole
	// argument, so `base+n` and `unauth.String()` never borrow `base`'s.
	Status int
}

// ArgParams is the declared parameter type of each argument of a call, in
// order. It is recorded only for a call that passes an HTTP status constant
// (100 to 599), the one question that reads it: whether the status goes to an
// integer parameter and the response writer to a writer or context parameter,
// which is a fact of the callee's signature that go/types gives even for code
// outside the analysed packages. A call that takes `any` or `...any`
// (fmt.Sprint, a logger) satisfies neither.
type ArgParams []ParamType
