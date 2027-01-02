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

package spec

// LazyTree — docs/TRACKER_REDESIGN.md step 4 (groundwork).
//
// A second TrackerTreeInterface implementation that computes the call tree
// on demand instead of materializing the DAG's unfolding up front:
//
//   - a node is (edge/argument, parent); children are computed on first
//     access from meta.Callers plus the edge's arguments, and the *edge
//     list* per function key is memoized (the expensive part), while node
//     objects stay per-path so every node has exactly one true parent —
//     per-route isolation needs no shared-node discipline;
//   - cycles are cut by an ancestor-key check on the node's own path (the
//     per-path state the eager tree's global maps approximate);
//   - traversals visit each function key once globally, so they are linear
//     in the graph, not in its exponential unfolding.
//
// The eager tree's mutation overlays are represented here as query-time
// relations built once in buildRelations: chain order, receiver-variable
// and struct-field producer links (assignIndex, the eager assignmentKey
// composition), param bindings, interface-implementer fan-out, and
// handler-factory closure expansion. Parity is tracked by the fixture
// harness (TestLazyTreeParity) and the per-codebase meter
// (TestTreeParityDirs); the eager tree remains the production default
// until operation content — not just path sets — matches.

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
	"github.com/ehabterra/apispec/internal/typemodel"
)

// LazyTree implements TrackerTreeInterface over metadata, expanding on demand.
type LazyTree struct {
	meta *metadata.Metadata
	// cp answers the spec layer's assignment lookups (closureValueKey) over
	// meta; built on first use.
	cp     *ContextProviderImpl
	limits metadata.TrackerLimits
	roots  []TrackerNodeInterface

	// handlerMethods are the framework's handler-interface methods (net/http's
	// "ServeHTTP"), used to expand a handler passed as a value — see
	// handlerValueKeys and issue #204. Empty for func-handler frameworks.
	handlerMethods []string

	// entrypointStats records what the entrypoint gate decided, so the UI can
	// report it (the numbers otherwise live only in a --verbose line).
	entrypointStats EntrypointStats

	// truncated records that expansion stopped at the node budget rather than
	// because there was nothing left to expand. It is the difference between a
	// spec that is complete and one that simply ends, and it used to be visible
	// only as a line on stderr (issue #233).
	truncated bool

	// calleeEdges memoizes, per function base key, the filtered+ordered call
	// edges used to expand any node of that function. Computed once.
	calleeEdges map[string][]*metadata.CallGraphEdge

	// Relations the eager tree encodes by mutating node linkage, kept here as
	// plain indexes consulted during expansion (the step-5 direction):
	//
	// chainChildren: chained calls (r.HandleFunc(...).Methods("GET")) grouped
	// under the chain parent's callee ID — what processChainRelationships
	// wires by appending to Children.
	chainChildren map[string][]*metadata.CallGraphEdge
	// receiverChildren: calls made on a variable, grouped under the callee ID
	// of the call that produced the variable (g := app.Group("/x"); g.GET(...)
	// lists the g.GET edge under the Group call) — what the eager build wires
	// through assignmentIndex/variableNodes.
	receiverChildren map[string][]*metadata.CallGraphEdge
	// claimed marks edges owned by a receiverChildren producer. The eager
	// build's AddChildren pass detaches such nodes from their call-site
	// parent, so they appear only under the producer (a group's routes under
	// the Group call, not under main) — mirrored here by excluding them from
	// the plain caller expansion.
	claimed map[*metadata.CallGraphEdge]bool
	// groupUnknown marks a registration a function literal makes on a variable of
	// the function around it, when the literal runs after the variable may have
	// changed (issue #1061).
	groupUnknown map[string]bool
	// capturedJoined are the registrations joinCaptured moved onto the variable
	// they read. capturedUnder lists those a parameter of a function literal
	// declares and nothing claimed: the literal is called by the router, so no
	// call site binds the parameter, and the call belongs with the literal's
	// own calls (issue #1124).
	capturedJoined []*metadata.CallGraphEdge
	capturedUnder  map[string][]*metadata.CallGraphEdge
	// helperRoutes are the registrations placed by the calls of the function
	// literal they are written in (see routeHelpers).
	helperRoutes []helperRoute
	// fieldMounts memoizes mountsOfField.
	fieldMounts map[*metadata.CallArgument]map[string]bool
	// argWrite is the producer of a reused variable named as a call's argument,
	// by the write that certainly reaches the call (#1053). A call that several
	// writes may reach has no entry.
	argWrite map[argSite]*metadata.AssignmentLink
	// argWrites is the writes that may reach such a call when there are several:
	// a helper's calls on its parameter are bound to each of them (#1071).
	argWrites map[argSite][]*metadata.AssignmentLink
	// groupWrites is the writes of the variables that hold one of several groups
	// at some call, by the call that makes the group (see groupLineage).
	groupWrites map[*metadata.CallGraphEdge]groupWrite
	// copyWrites is the links addCopyWrites made: writes that copy another router
	// variable, with no call of their own.
	copyWrites map[*metadata.AssignmentLink]bool
	// copyEdges is the calls those links stand for.
	copyEdges map[*metadata.CallGraphEdge]bool
	// groupWriteAt names, by producer key, the call of each groupWrites entry.
	groupWriteAt map[string]*metadata.CallGraphEdge
	// mountPrefix reports whether a call mounts or groups routes under a prefix
	// of its own. Installed by the extractor, as edgeMatches is; nil adds none.
	mountPrefix func(*metadata.CallGraphEdge) bool
	// scopesCallback reports whether a call runs the function it is handed on a
	// router of its own (Route, Group, Mount). Installed by the extractor; nil
	// means no call does.
	scopesCallback func(*metadata.CallGraphEdge) bool
	// mountSites are the calls mountPrefix accepts, by useSite (see mountsAmong).
	mountSites map[string]bool
	// reachMemo is reachKnown's answers by function and parameter.
	reachMemo map[string]bool
	// calleeKeyAt maps a call site (position + callee name) to the node key of
	// the edge written there; see argProducerKey.
	calleeKeyAt map[string][]string
	// boundAt is the per-CALL-SITE counterpart of claimed, for a helper's calls
	// on its parameter: keyed by the helper call's instance key, it lists the
	// edges that call site's argument binding moved under the argument's
	// producer.
	//
	// A binding is a fact about ONE call site — `declare(w.Header())` binds
	// declare's `h` there and nowhere else — so what it removes from the
	// helper's body is removed along that call site only. Marking the edges
	// claimed instead took them out of the helper for every caller, and a call
	// site whose own binding failed (`h := w.Header(); declare(h)`) was left
	// with the helper's writes on no path at all (issue #546).
	boundAt map[string]map[*metadata.CallGraphEdge]bool
	// returnBound, indexed by node key handle: edges claimed by a variable a
	// helper returned, added beneath the copies of the producing node that
	// belong to the claiming invocation (see returnBinding, issue #633). A
	// slice rather than a map because every expansion consults it.
	returnBound [][]returnBinding
	// movedBy records, per helper edge a parameter binding moved under a
	// producer, the call sites that moved it there. One names the invocation a
	// moved copy of the edge runs in, which the tree above that copy no longer
	// shows (see argInvocation, issue #639); two or more give each site a
	// frame of its own (see noteMoved, issue #703), and movedFrames records
	// the frames hung.
	movedBy     map[movedEdge][]movedSite
	movedFrames map[movedFrame]bool
	// argBound memoises, per argument, the producers argProducerIDs resolves it
	// to that have returnBound entries: an argument node stands for its
	// producer, so it can carry them too (see returnBoundSpecs).
	argBound map[argEdge][]int32
	// bindingFrames lists, per producer key, the helper-call ARGUMENTS that bound
	// the producer's value to a parameter — one per call site — and
	// paramEdgesAt lists, per such argument, the helper's calls on that
	// parameter. Together they hang a helper's registrations under the producer
	// INSIDE the call that bound them (producer → binding argument → r.GET),
	// rather than directly under the producer.
	//
	// The frame is the point. The group's prefix reaches a registration by
	// containment under the producer, but every other argument of that
	// registration — the handler, the path — is a parameter of the helper,
	// bound only by the helper call's ParamArgMap and read from the parent
	// frame. Hung straight under the producer the registration had the prefix
	// and no binding, while its copy inside the helper call had the binding and
	// no prefix, so `reg(api, named)` documented `/api/x` with an unresolved
	// handler AND `/x` with the real one (issue #615). An argument node's edge
	// is its call's edge, which is exactly the frame both lookups need, and it
	// is per call site, so `reg(api, "/a", h1); reg(api, "/b", h2)` stay two
	// routes instead of one shared node binding neither.
	bindingFrames map[string][]childSpec
	paramEdgesAt  map[*metadata.CallArgument][]*metadata.CallGraphEdge
	// pkgVarProducer: per package-level variable, the one assignment that
	// gave it its value (see packageVarProducers, issue #582).
	pkgVarProducer map[metadata.PackageVar]*metadata.AssignmentLink
	// pkgVarFramed lists, per helper-call argument naming a package-level
	// variable, the helper's calls its binding framed under the variable's
	// producer — calls the copy of that argument under its own call does not
	// list again (see notePackageVarFrame).
	pkgVarFramed map[*metadata.CallArgument]map[*metadata.CallGraphEdge]bool
	// pkgVarForwards memoizes, per function, parameter and hop count, whether
	// the function passes the parameter on to a call outside the analysed
	// packages within the hops left (see reachesExternalCall).
	pkgVarForwards map[forwardKey]bool
	// forwardSpecs lists, per binding argument, what a forwarded binding hangs
	// beneath that argument's frame (issue #636): the frames of the calls that
	// forward its parameter on — WrapReg(a) → the IdReg(parent) argument inside
	// WrapReg — and, on the last of them, the helper's calls (g.GET). Listed
	// only beneath a copy hung as a frame (LazyNode.forwardedSpecs). An
	// invocation frame (invFrames) lists what it holds here too.
	forwardSpecs map[*metadata.CallArgument][]childSpec
	// invFrames holds, per claim and call site, the invocation frame that
	// carries the call site beneath the claim's producer, and frameArgs marks
	// the arguments those frames are made of, which plan nothing of their own
	// (see lazytree_frames.go, issue #685). What a frame holds is listed
	// through forwardSpecs.
	invFrames map[invFrameKey]childSpec
	frameArgs map[*metadata.CallArgument]bool
	// inlineSpecs is forwardSpecs for a call argument that is itself the
	// forwarded group (`WrapReg(r.Group("/rc"))`), listed beneath every copy of
	// that argument node (see forwardAttach.inline).
	inlineSpecs    map[*metadata.CallArgument][]childSpec
	relationsBuilt bool
	budgetWarned   bool

	// instanceTruncations counts the copies the per-scope instance cap refused,
	// and instanceFirst* records the first refusal. Unlike MaxNodesPerTree, this
	// cap used to say nothing at all when it fired, so a starved response body
	// looked like a type the mapper could not resolve (issue #224). Naming the
	// SCOPE is the point: whether the scope that ran out is a handler (the cap
	// working as intended on a deep diamond) or something that spans many routes
	// (a group closure, where one route's expansion is eating another's budget)
	// is exactly the distinction the number alone cannot make.
	instanceTruncations int
	// watched holds, for each position a placed route's calls are written at,
	// what became of the calls there (see watchCalls).
	watched map[int]watchedCall

	// childLimitKeys is the set of functions that had a call dropped by
	// MaxChildrenPerNode, keyed by the function the dropped call sits in, so one
	// function is one finding however many copies of its node the tree holds.
	// Only route wiring is recorded: a drop outside any route, or of a call that
	// registers a route or leads to one. Nothing is rendered until the first
	// drop (issue #1204).
	childLimitKeys map[childLimitFunc]struct{}

	// cutArgs holds, for each call with more arguments than MaxArgsPerFunction,
	// the ones that were left out, and cutArgEdges those calls in the order they
	// were planned. argCutMatters is the subset where a left-out argument leads
	// to something the document is made of: only those are reported, once the
	// call is expanded, keyed by position in argLimitKeys so a call is one
	// finding however many copies of it the tree holds (issue #1212).
	cutArgs       map[*metadata.CallGraphEdge][]childSpec
	cutArgEdges   []*metadata.CallGraphEdge
	argCutMatters map[*metadata.CallGraphEdge]bool
	argLimitKeys  map[argLimitKey]*metadata.CallGraphEdge
	reachCut      map[planKey]bool // see canReachCut

	instanceFirstScope string
	instanceFirstLimit int
	instanceFirstKey   string
	instanceWarned     bool

	// assignIndex mirrors the eager tree's assignmentIndex byte-for-byte: the
	// SAME assignmentKey composition (name, pkg, concrete type, container —
	// with the selector-Lhs container override) mapping to the producing
	// call's callee ID. Consumed at argument expansion with the same
	// TraceVariableOrigin-composed lookups the eager processArguments uses,
	// so variable and struct-field arguments resolve to their producers the
	// same way (functional options, builder wiring, plain var mounts).
	assignIndex map[assignmentKey]string
	// assignSlot is the result index the assignIndex winner takes from its
	// producing call, recorded only when that call yields several values:
	// `_, s := Second()` holds Second's second result, `f, _ := First()` its
	// first. A call returning several routers produces them all, so the slot
	// is what tells a mount which one it owns (issue #717); a key absent here
	// took a call's only result.
	assignSlot map[assignmentKey]int
	// producerArgs: producer callee ID (an option/builder call like
	// WithCartRouter(x)) -> the producer IDs of its own arguments, so a
	// field lookup that lands on the option call can step through to the
	// value that was stored (CartAPIs(...) above).
	producerArgs map[string][]string
	// storedProducers holds the producers of the variables and fields that store
	// a parameter, which the assignIndex winner does not name (see storedArgs).
	storedProducers map[assignmentKey][]string
	// producerLink: producer callee ID -> the write of the call that produced
	// the value, so a route's variable argument can carry a producer outside
	// the analysed packages itself (see externalProducerEdge).
	producerLink map[string]*metadata.AssignmentLink

	// nodesBuilt counts distinct callee keys — what MaxNodesPerTree bounds. It is
	// NOT the number of nodes: see nodesMaterialized, and issue #247 for why the
	// two are reported separately rather than one being made to mean the other. The per-path cycle guard
	// bounds each path, but a dense cyclic graph still has exponentially many
	// distinct acyclic paths — the same blow-up MaxNodesPerTree exists to
	// stop in the eager tree. Once the budget is spent, expansion returns
	// leaves.
	nodesBuilt int

	// nodesMaterialized counts every LazyNode created, which is the work the
	// unfolding actually does. Reported, not budgeted (#247).
	nodesMaterialized int

	// typeParams memoizes GetTypeParamMap per node. A side table rather than a
	// node field because only generic call sites ever read it, while the field
	// would be paid for by every node materialised — see LazyNode.routeScope.
	typeParams map[*LazyNode]map[string]string

	// instanceCount counts node copies per (instance scope, callee ID) —
	// see DefaultMaxInstancesPerKey. A node is (edge, parent), so a callee reached
	// along many paths gets many copies; business-layer diamonds make that
	// exponential and would drain the node budget before traversal reaches
	// later router wiring. Nested by scope to avoid a key concatenation per
	// child instantiation (visible in profiles).
	instanceCount map[int32]map[int32]int
	// instanceCountVar is instanceCount for the nodes reached through a function
	// variable. A closure called five times in one handler spent the copies the
	// handler's own calls need, and a later answer lost its media type
	// (issue #999). With their own count the two cannot starve each other, and
	// each stays bounded.
	instanceCountVar map[int32]map[int32]int

	// keyStrings / keyIDs intern node keys to int32 handles.
	//
	// A node key is a composed identity ("pkg.Type.Method@file:line:col"), and a
	// real service materialises millions of nodes: carried as a string header
	// each one costs 16 bytes of the node's 80, which is the difference between
	// two of Go's size classes. Interning is the right tool HERE — unlike the
	// extraction chain, which was interned in 9dc5046 and then beaten in 031bd38
	// by not materialising the identity at all — because this identity is not
	// derivable on demand: it is the lookup key into chainChildren /
	// receiverChildren and the comparand of onPath's ancestor walk, so deriving
	// it would rebuild a composed string per comparison, which is the quadratic
	// allocation shape 9dc5046 existed to remove.
	//
	// The handle also makes onPath and the per-scope counters compare and hash
	// an int32 instead of a string.
	keyStrings []string
	keyIDs     map[string]int32
	// funcFieldImpls resolves a call through a func-typed struct field
	// (c.Action()) to the functions that field holds — the urfave/cli wiring
	// style that left gitea with zero routes (issue #143).
	funcFieldImpls funcFieldDispatch

	// entrypointPatterns declare func-typed fields whose stored value a library
	// calls back with no edge from this module, so the function must be rooted
	// for its subtree to exist at all (issue #220). Empty unless the project
	// imports a command library (or declares its own pattern).
	entrypointPatterns []EntrypointPattern
	// routeMatch gates which entrypoints earn a root: only those whose subtree
	// can reach a route registration.
	routeMatch func(*metadata.CallGraphEdge) bool
	// edgeMatches reports whether any configured matcher family accepts an edge
	// — the base case of the barren-subtree prune (issue #318, see prune.go).
	// Nil is the off switch, and the default: a consumer that wants the full
	// unfolding (the diagram server builds its own tree and never runs the
	// extractor) simply never installs one.
	edgeMatches func(*metadata.CallGraphEdge) bool
	// reach is the memoized per-identity answer; nil until built, and nil
	// forever when pruning is off.
	reach      map[planKey]bool
	reachBuilt bool
	// reachAdd extends reach with what is below a call no root leads to.
	reachAdd func(childSpec)

	// terminalRouteMatch matches only the calls that register ONE route. It is
	// what opens a budget scope; routeMatch (which also matches mounts and
	// groups) must not, or every route inside a group shares one allowance —
	// see TerminalRouteMatcher.
	terminalRouteMatch func(*metadata.CallGraphEdge) bool

	// responseCallMatch marks the calls a response pattern is looking for, so
	// the instance cap can spare them (see GetChildren). Nil leaves the cap
	// applying to everything, which is what it did before issue #224.
	responseCallMatch func(*metadata.CallGraphEdge) bool
	// samePass marks a recursive call that reads the same however it was
	// reached; one copy of it serves a route (recursive_pass.go).
	samePass func(*metadata.CallGraphEdge) bool
	// keepsCopy tells a call written in a handler whose recursive passes are
	// not those of the handler's other calls; set with samePass.
	keepsCopy func(*metadata.CallGraphEdge) bool
	// wiresNothing tells a call in a function that sets up no route
	// (chain_copies.go).
	wiresNothing func(*metadata.CallGraphEdge) bool
	// passesRead holds the samePass calls built, by scope.
	passesRead map[passOf]bool
	// routeReach is routeMatch's transitive closure — the functions whose
	// expansion leads to a route registration. Used to ORDER a node's callee
	// children so the budget is spent on routing code first (issue #264); never
	// to drop any. Built once, on first use.
	routeReach     map[string]bool
	routeReachOnce bool

	// childLimitRouteReach follows only known callees for child-limit reporting.
	childLimitRouteReach map[string]bool
	childLimitSearch     map[string]bool
	droppedCallResults   map[*metadata.CallGraphEdge]droppedCallResult

	// routeScopeNodes counts nodes materialised under each route registration,
	// indexed by scope id (0 is the shared wiring walk above every
	// registration). Slice rather than map: ids are dense and handed out in
	// order, and this is read on every materialised node.
	routeScopeNodes []int
	// routeScopeVarNodes is routeScopeNodes for the nodes reached through a
	// function variable: see instanceCountVar.
	routeScopeVarNodes map[int32]int
	// varMoved are the calls a variable call moves beneath another node: see
	// noteVarMoved.
	varMoved map[movedCall]bool
	// routeScopeKeys names the registration each id stands for, for reporting.
	routeScopeKeys []string
	// routeScopeCut marks scopes already counted as truncated, so the report
	// counts ROUTES rather than blocked expansion attempts — a truncated scope is
	// re-entered many times as the walk unwinds, which read as "58 of 6".
	routeScopeCut []bool
	// routeTruncations counts route subtrees cut short by their own budget, and
	// routeFirstTruncated names the first. Unlike the whole-walk truncation this
	// is LOCAL — the rest of the routes are unaffected — so it is reported
	// separately rather than folded into Truncated.
	routeTruncations    int
	routeFirstTruncated string
	routeWarned         bool
	// logger reports how many entrypoints were rooted vs skipped.
	logger metadata.VerboseLogger

	// argInstanceIDs holds the exact (position-qualified) IDs of every
	// top-level call argument in the graph. Used by edgesFor to skip a
	// callee edge only when THAT call site is already represented as an
	// argument node — meta.Args is keyed by position-stripped base ID, so
	// using it directly would let one `foo(q.Get("x"))` anywhere suppress
	// every `Values.Get` call site in the project.
	argInstanceIDs map[string]bool

	// funcTypes memoizes funcValued by type string (see funcValued).
	funcTypes map[string]bool
	// closureBoundArgs memoizes closureBound per call-site argument.
	closureBoundArgs map[*metadata.CallArgument]bool

	// boundArgs interns the value bound to a parameter at one invocation, so a
	// substituted child has ONE identity across the prune's index and the
	// expansion (see internBoundArg).
	boundArgs map[boundArgKey]*metadata.CallArgument
	// handed memoizes handedValues per parameter; an empty entry is an answer.
	handed map[paramKey][]*metadata.CallArgument
	// routeArgs holds the arguments of route registrations and every value
	// nested in one or handed down to one (see routeArg).
	routeArgs map[*metadata.CallArgument]bool
	// closureFactories memoizes returnsClosure by callee.
	closureFactories map[string]bool
	// returnedFuncs memoizes returnedFunctionKeys by the constructor and result.
	returnedFuncs map[returnedResult][]string
	// producerSlot is which result of the producing call a variable was given,
	// for producerLink, which keeps one variable of a call that has several.
	producerSlot map[producerVar]int

	// spreadElems memoizes the children a spread chain is replaced by, per
	// (invocation, call), and where they are written — see spreadElementsFor.
	spreadElems map[spreadKey]spreadElements

	// plans memoizes each node content-identity's expansion plan — the
	// "(edgeID, relevant bindings)" memoization from the redesign doc §7:
	// bindings are embedded in instance keys, so binding-distinct instances
	// key distinct plans. Per-path work reduces to guards + allocation.
	plans map[planKey][]childSpec

	// genericTypes memoizes metadata.ExtractGenericTypes (regexp-backed),
	// which otherwise re-parses the same key for every node copy.
	genericTypes map[string][]string

	// traceCache memoizes metadata.TraceVariableOrigin, which dominates the
	// CPU profile when re-run for every per-path node copy of the same
	// argument (var, caller fn, caller pkg) -> (originVar, originPkg, originFunc).
	traceCache map[string][3]string

	// nodeSlab hands out LazyNodes in chunks instead of one heap object each.
	// Unfolding a DAG into paths is inherently allocation-heavy — a call reached
	// along many paths gets a node per path — and on a large project those
	// individual allocations dominated both the allocator and the collector: 4.1GB
	// of the 11.5GB a gitea run allocated came from this one site, with GC frames
	// (madvise, scanObjectsSmall) taking ~60% of CPU. A slab keeps the same node
	// lifetime and identity, and simply stops asking the allocator per node.
	nodeSlab []LazyNode

	// seenKeys backs the node budget: distinct callee IDs ever materialized,
	// the same graph-sized unit as the eager tree's shared-node cap —
	// deliberately NOT scoped, or many scopes would exhaust the budget with
	// copies of the same graph.
	//
	// The value is a bit set, not a bool, because two counts are needed over the
	// same keys and a second map would double the largest allocation in the run:
	// seenAny is the reported total (nodesBuilt), seenWiring the subset first
	// reached ABOVE any route registration — the only keys the wiring budget may
	// be charged for. Keeping those apart is what makes the two budgets of #264
	// independent; see wiringNodesBuilt.
	seenKeys map[string]uint8

	// wiringNodesBuilt counts distinct callee keys reached by the WIRING walk —
	// the keys above every route registration. MaxNodesPerTree bounds this, not
	// nodesBuilt.
	//
	// Charging the wiring budget for keys discovered INSIDE route subtrees makes
	// the two budgets one budget again, and inverts the whole fix: expanding a
	// route in more detail then costs the walk its ability to find the NEXT
	// route. Measured on a ~900-route project before the split was completed,
	// raising the per-route allowance made the spec smaller — 181 paths at
	// 20,000, 163 at 200,000, 103 at 1,000,000 — which is the same "improving
	// expansion makes the spec worse" defect #264 exists to remove, reintroduced
	// one level down.
	wiringNodesBuilt int
}

// Bits in seenKeys. seenAny is every key ever materialized; seenWiring marks the
// keys the wiring walk reached, which is the subset MaxNodesPerTree bounds.
const (
	seenAny uint8 = 1 << iota
	seenWiring
)

// DefaultMaxInstancesPerKey bounds node copies of the same callee WITHIN one
// instance scope (the subtree of the nearest argument-node ancestor —
// approximately "per handler"). Scoping matters: a response helper shared by
// every handler legitimately needs one copy per route for per-route value
// tracing, while call diamonds inside a single handler's business logic
// multiply copies combinatorially and must be cut — the role the eager
// tree's per-ID recursion cap plays.
//
// 25, not 10, because 10 measurably starved a real ~330-route chi service: 274
// of 350 success bodies came out with no schema, and raising the cap recovered
// them (issue #224).
//
// WHY that service starved is not settled, and the comment here used to assert
// an explanation it could not support — that a `r.Route("/x", func(r chi.Router)
// {…})` group closure, being itself an argument node, becomes the scope for
// every route in the group. That mechanism does not reproduce:
// testdata/group_closure_instances registers 15 routes inside one group closure,
// all writing through one shared helper, and every route keeps its body down to
// `--max-instances-per-key 1` — because the handler argument node, not the group
// closure, is the nearest argument ancestor and therefore the scope.
//
// So the cap is per-handler in that shape. Rather than guess again,
// noteInstanceTruncation names the scope that ran out whenever the cap fires,
// which is the one fact that distinguishes a bounded diamond from a starved
// route — and that report is what finally identified the real shape: an
// argument node ABOVE the handlers, not below them. See the bottom of this
// comment.
//
// The value is measured, not guessed — and the measurement is a TRADE, because
// raising the cap costs projects that gain nothing from it:
//
//	cap   that service        a 107-route gin service
//	 10    76 / 390 bodies     42s  (107 paths)
//	 25   387 / 390 bodies     66s  (107 paths)
//	 40   390 / 390 bodies     82s  (107 paths)
//	400   390 / 390 bodies    ~2x again
//
// 25 recovered 99.2% of the bodies for +0.6s on the starved service, while 40
// bought the last three and cost the second service another 16s for no extra
// route at all.
//
// RAISED TO 100. 25 held for as long as it took another service to grow into
// it, and the way it failed is the argument: on a ~374-route service, adding
// three handlers in an unrelated feature pushed a shared response helper past
// 25 copies and silently deleted the body of an endpoint nobody had touched.
// Nine 2xx bodies were empty at 25 and none at 100. The failure is not "large
// projects need more" — it is that the threshold moves when you edit somewhere
// else, so no project can know it is safe (evidence on #224).
//
// Re-measured for the new value. All four rows are ONE session on one machine,
// because absolute wall clock is machine-dependent and earlier runs of the top
// row on other hardware read 13.4s / 15.3s — only the ratio between the two
// columns is comparable, and "empty" means a 2xx that rendered as
// `application/json: {}`, content present and schema missing:
//
//	                          cap 25            cap 100
//	374-route chi service      8s, 9 empty       9s, 0 empty
//	163-route chi service      7s, identical    13s, identical
//	this repo (34 routes)      8.6s, 1 empty     9.2s, 0 empty
//	19-path medium project     1s, identical     1s, identical
//
// The thing being bought changed, which is why this trade reads differently
// from the 25-vs-40 one above: 40 bought three bodies, 100 buys the property
// that adding an endpoint cannot silently remove documentation from another.
//
// The cost is NOT uniform, and the second row is the honest part of this
// decision: that service emits a byte-identical spec at both caps and takes
// 1.8x as long at 100 — it pays the entire cost for nothing. The cap fires
// there 3.6M times, first inside an error-formatting diamond (fmt.Errorf in a
// mongo mapper) that no response body depends on: the cap is doing its job, and
// a higher cap simply buys each of those dead copies 4x more work. Projects in
// that position should set --max-instances-per-key 25 explicitly; what they
// give up by doing so is only the guarantee that the number stays safe when
// the code is edited somewhere else.
//
// This is still a mitigation, not the fix. The cap is applied to the wrong
// UNIT (#224): scoped per route rather than per argument ancestor, a handful of
// copies would be ample everywhere and no project would pay for another's
// shape.
//
// The number moved; the shape did not. What still starves is an argument node
// whose subtree spans many routes — NOT the group closure the retracted
// explanation above blamed. On the 374-route service the first scope to run out
// at 25 was `notify.New.params`: the argument node of a constructor call in the
// composition root, above every handler it reaches. Which node that is depends
// on how an app is wired, which is precisely why no fixed number is safe.
// LOWERED TO 75, and the reason is that the measurement above no longer
// reproduces. The nine empty bodies that bought 100 were a BUG, not a budget:
// a nested registration overwrote a resolved path with a placeholder, so a
// deeper walk produced WORSE output (#494, #497) and then a re-extraction wiped
// the route outright (#498, #501). Re-measured after both, on its own metric —
// a 2xx whose content is present and whose schema is missing:
//
//	                                 cap 25   cap 50   cap 75   cap 100
//	that service, now 549 paths       0/620    0/620    0/620     0/620
//	gitea (970 paths)                 0/506    0/508    0/508     0/508
//	photoprism (112 paths)            0/111    0/111    0/111     0/111
//
// Zero at every setting, including on the service the raise was made for. What
// the cap still buys is a handful of PARAMETERS and request bodies, and it
// stops buying them before 100:
//
//	                    25 -> 50            50 -> 75          75 -> 100   cost 25 -> 100
//	549-path service    +2 Retry-After      +1 Retry-After    nothing     flat
//	gitea               +2 req, +1 resp     +4 ops' params    +3 ops'     +34%
//	                                                          params,
//	                                                          -2 lost to
//	                                                          truncation
//	photoprism          nothing             nothing           nothing     +84%
//	106-path service    nothing             nothing           nothing     flat
//	19-path project     nothing             nothing           nothing     flat
//
// So 75 is the smallest value that buys everything measurable on five projects,
// and nothing anywhere gains from 75 -> 100. The old argument for 100 — that a
// number which is safe today stops being safe when you edit elsewhere — is
// unchanged in principle and is why this is 75 rather than 25: 25 is where both
// large services measurably lose parameters.
//
// The per-route budget is the reason 100 can be actively worse. Copies are
// charged to MaxNodesPerRoute, so a higher cap truncates more route subtrees —
// on gitea 1/2/6/8 at 25/50/75/100, and the two extra at 100 cost `/compare`
// its `sort` and `template` query parameters. Confirmed by re-running at 100
// with a 5x per-route budget, which restores them.
const DefaultMaxInstancesPerKey = 75

// countsIn returns the node counts of one instance scope, made on first use.
func countsIn(all *map[int32]map[int32]int, scope int32) map[int32]int {
	if *all == nil {
		*all = map[int32]map[int32]int{}
	}
	counts := (*all)[scope]
	if counts == nil {
		counts = map[int32]int{}
		(*all)[scope] = counts
	}
	return counts
}

// instanceBudget is the cap in force for this tree: the configured value, or the
// default. It is configurable because the right number depends on a project's
// shape — an argument node whose subtree reaches 40 routes needs more than one
// reaching 5 — and until the cap is scoped per route (issue #224) raising it is
// the only way to document a project whose wiring puts that node high. Lowering
// it is equally legitimate: see DefaultMaxInstancesPerKey for a service that
// pays 1.8x at the default for a byte-identical spec.
func (t *LazyTree) instanceBudget() int {
	if t.limits.MaxInstancesPerKey > 0 {
		return t.limits.MaxInstancesPerKey
	}
	return DefaultMaxInstancesPerKey
}

// noteInstanceTruncation records — and, once, reports — a copy the instance cap
// refused.
//
// It warns rather than staying quiet because this cap is the one limit in the
// tree that used to truncate in silence: MaxNodesPerTree prints when it stops,
// and a starved response body from THIS cap was indistinguishable from a type
// the mapper could not resolve. Measured on a large real project, the cap fires
// 902,332 times in a default run, so the warning is deliberately once-only and
// carries the count in the stats instead.
//
// Scope and key are both named. The scope answers the question the count cannot:
// a handler scope that runs out is the cap doing its job on a deep diamond, while
// a scope spanning several routes means one route's expansion is consuming
// another's budget.
// The budget is passed in rather than re-read, because two of them can fire:
// a response call is bounded by MaxResponseInstancesPerKey and everything else
// by MaxInstancesPerKey, so recomputing here would report a drop at a response
// budget of 2 as a 100-copy cap. A report that names the wrong number is worse
// than a quiet one — it sends the reader to the flag that would not have helped.
// The scope arrives as its two HANDLES rather than as a rendered label, and the
// label is built for the FIRST truncation only — the one every report names.
//
// It used to take the string, so every caller built it — a concatenation of two
// interned keys — on each refused copy. The cap fires 31,401,153 times on gitea,
// which made this one line of output 6.89 GB of allocation, 42% of everything
// the run allocated. That is the "never materialise a composed identity per
// child" rule in CLAUDE.md, and this is what breaking it costs.
func (t *LazyTree) noteInstanceTruncation(scope, route int32, key string, budget int) {
	t.instanceTruncations++
	// Counted on every drop, described on the first. The counter is what says
	// which one that is: keying off instanceFirstKey would re-render the label
	// for as long as the keys kept coming back empty.
	if t.instanceTruncations > 1 {
		return
	}
	t.instanceFirstScope = t.scopeLabel(scope, route)
	t.instanceFirstKey = key
	t.instanceFirstLimit = budget

	t.instanceWarned = true
	name := "MaxInstancesPerKey"
	if budget == t.responseInstanceBudget() && budget != t.instanceBudget() {
		name = "MaxResponseInstancesPerKey"
	}
	fmt.Fprintf(os.Stderr,
		"Warning: %s limit (%d) reached, dropping repeated call copies (first: key %s in scope %s)\n",
		name, budget, key, t.instanceFirstScope)
}

// registers reports whether a call is a route, group or mount registration, or
// leads to one.
func (t *LazyTree) registers(edge *metadata.CallGraphEdge) bool {
	if t.routeMatch == nil || edge == nil {
		return false
	}
	if t.routeMatch(edge) {
		return true
	}
	// A call through a variable (`f := regN; f(m)`) is judged by the function the
	// variable holds, as buildPlan expands it, and never by a package function
	// that happens to share the variable's name. A target that cannot be pinned
	// down expands to nothing, so it leads nowhere. Only one level is followed:
	// a target that registers through yet another variable is not seen.
	if edge.CalleeVariable {
		target := t.calleeVariableTargetKey(edge)
		return target != "" && t.leadsToRoute(target)
	}
	return t.leadsToRoute(edge.Callee.BaseID())
}

// noteChildLimit records a call MaxChildrenPerNode refused to build, after the
// checks that decide it would have been built. The cap used to say nothing, so
// routes registered past it were missing, or documented without the prefix of a
// group call that was left out, and --strict passed (issue #1204).
//
// Keyed by function so a shared helper is one finding. The name is rendered for
// the first drop only: this runs per refused call.
func (n *LazyNode) noteChildLimit(edge *metadata.CallGraphEdge, belowRoute bool) {
	if edge == nil {
		return
	}
	t := n.tree
	fn := childLimitFunc{edge.Caller.Pkg, edge.Caller.Name, edge.Caller.RecvType}
	if _, ok := t.childLimitKeys[fn]; ok {
		return
	}
	if belowRoute && !n.registersDroppedCall(edge) {
		return
	}
	if t.childLimitKeys == nil {
		t.childLimitKeys = map[childLimitFunc]struct{}{}
	}
	t.childLimitKeys[fn] = struct{}{}
	if len(t.childLimitKeys) > 1 {
		return
	}
	fmt.Fprintf(os.Stderr,
		"Warning: MaxChildrenPerNode limit (%d) reached: more calls on one router, or in one function, than are read. First call left out: %s at %s. Routes may be missing or at a wrong path (raise --max-children)\n",
		t.limits.MaxChildrenPerNode, t.childLimitName(fn), getString(t.meta, edge.Position))
}

// noteArgLimit records an expanded call whose arguments past MaxArgsPerFunction
// would have added to the document. They used to be ignored in silence: a gin
// route with 100 middleware in one call lost its handler, and --strict passed
// (issue #1212).
func (t *LazyTree) noteArgLimit(edge *metadata.CallGraphEdge) {
	if edge == nil || !t.argCutMatters[edge] {
		return
	}
	key := argLimitKey{edge.Position, edge.Callee.Position}
	if _, ok := t.argLimitKeys[key]; ok {
		return
	}
	if t.argLimitKeys == nil {
		t.argLimitKeys = map[argLimitKey]*metadata.CallGraphEdge{}
	}
	t.argLimitKeys[key] = edge
	if len(t.argLimitKeys) > 1 {
		return
	}
	fmt.Fprintf(os.Stderr,
		"Warning: MaxArgsPerFunction limit (%d) reached: a call has more arguments than are read. First call cut short: %s. Responses or parameters may be missing (raise --max-args)\n",
		t.limits.MaxArgsPerFunction, t.argLimitName(edge))
}

// argLimitKey tells the cut calls apart. The calls of one chain begin at the
// same position, so the position of the callee's name is part of the key.
type argLimitKey struct{ call, callee int }

// argLimitName renders a cut call as `pkg.caller calls callee at file:line:col`.
func (t *LazyTree) argLimitName(edge *metadata.CallGraphEdge) string {
	caller := t.childLimitName(childLimitFunc{edge.Caller.Pkg, edge.Caller.Name, edge.Caller.RecvType})
	at := getString(t.meta, edge.Callee.Position)
	if at == "" {
		at = getString(t.meta, edge.Position)
	}
	return caller + " calls " + getString(t.meta, edge.Callee.Name) + " at " + at
}

// argLimitNames lists the calls the limit cut, sorted, at most max.
func (t *LazyTree) argLimitNames(max int) []string {
	names := make([]string, 0, len(t.argLimitKeys))
	for _, edge := range t.argLimitKeys {
		names = append(names, t.argLimitName(edge))
	}
	sort.Strings(names)
	if len(names) > max {
		names = names[:max]
	}
	return names
}

// childLimitFunc identifies a function by its pooled name parts, so recording
// a drop renders nothing.
type childLimitFunc struct{ pkg, name, recv int }

func (t *LazyTree) childLimitName(fn childLimitFunc) string {
	name := getString(t.meta, fn.name)
	if recv := getString(t.meta, fn.recv); recv != "" {
		name = "(" + recv + ")." + name
	}
	if pkg := getString(t.meta, fn.pkg); pkg != "" {
		name = pkg + "." + name
	}
	return name
}

// childLimitNames lists the functions the limit cut, sorted, at most max.
func (t *LazyTree) childLimitNames(max int) []string {
	names := make([]string, 0, len(t.childLimitKeys))
	for k := range t.childLimitKeys {
		names = append(names, t.childLimitName(k))
	}
	sort.Strings(names)
	if len(names) > max {
		names = names[:max]
	}
	return names
}

// scopeLabelText renders an instance scope for a human. The empty scope is the
// wiring level — above any argument node — and "" would read as missing data.
func scopeLabelText(scope string) string {
	if scope == "" {
		return "<router wiring>"
	}
	return scope
}

// leadsToRoute reports whether expanding a callee key can reach a route
// registration. Unknown answers "yes": this orders work, and a wrong "no" would
// push real routing code behind everything else.
func (t *LazyTree) leadsToRoute(key string) bool {
	if t.routeMatch == nil {
		return true
	}
	if !t.routeReachOnce {
		t.routeReachOnce = true
		t.routeReach = routeReachSet(t.meta, t.routeMatch)
	}
	if t.routeReach == nil {
		return true
	}
	return t.routeReach[metadata.StripToBase(key)]
}

// orderTowardRoutes moves the callee children that lead to a route registration
// ahead of those that do not, leaving each group's relative order alone.
//
// This is the whole of issue #264 at the tree level. The node budget is one
// allowance for the entire walk, and the extractor's traversal is depth-first:
// whatever is expanded first spends it. On a ~900-route project that was
// `modules/setting` and `modules/log`, and the run documented 12 paths before
// truncating — not because routing code is expensive, but because the budget was
// gone before the walk reached it.
//
// Ordering rather than pruning is the safe half of that fix. Nothing is dropped,
// so a subtree the reach set misses — and it will miss some, since reachability
// through data flow is undecidable in general — is merely expanded later. Pruning
// was tried and reverted: it deleted 124 of 312 operations.
//
// ARGUMENT children are deliberately left in place at the front. A route group's
// closure is an argument, not a callee, and it is the single most route-dense
// child a node can have; reordering around it could only hurt.
func (t *LazyTree) orderTowardRoutes(plan []childSpec, from int) {
	if t.routeMatch == nil || from >= len(plan) {
		return
	}
	seg := plan[from:]
	leading := make([]childSpec, 0, len(seg))
	trailing := make([]childSpec, 0, len(seg))
	for _, spec := range seg {
		if t.leadsToRoute(spec.key) {
			leading = append(leading, spec)
		} else {
			trailing = append(trailing, spec)
		}
	}
	if len(leading) == 0 || len(trailing) == 0 {
		return // nothing to reorder; keep the slice untouched
	}
	copy(seg, leading)
	copy(seg[len(leading):], trailing)
}

// DefaultMaxNodesPerRoute bounds the nodes materialised below ONE route
// registration.
//
// It exists because a single global budget makes truncation total: expansion is
// depth-first, so the routes not yet reached when it runs out are lost outright
// rather than documented in less detail. Measured on a ~900-route project, that
// was 12 paths of ~900 — the budget spent inside modules/setting before the walk
// reached the routers at all.
//
// Per route, a handler too deep to document fully costs its own detail and
// nothing else's, which is the difference between a spec that is missing 98% of
// its endpoints and one where a few endpoints are missing a schema.
//
// THE VALUE IS SET BY WHAT IT MUST NOT COST, not by what it saves. A per-route
// cap is a NEW restriction: before it, a route's detail was bounded only by the
// global budget, so every project that never hit that budget was effectively
// unbounded below its registrations. Anything low enough to be a useful ceiling
// is therefore a regression for those projects, and a silent one — a truncated
// route loses a request body or a response schema, not a path, so the spec still
// looks complete. Measured against per-project snapshots: at 20,000 three real
// projects lost detail on endpoints they had always documented; 200,000 cleared
// all but one endpoint, whose four responses need somewhere past 400,000; a
// million restores exact parity everywhere.
//
// It buys the ceiling cheaply because deep routes are rare. On the project with
// that endpoint, a million costs nothing measurable (9.0s either way) — only the
// one deep route expands further. Where routes ARE deep it is the whole trade:
// a ~900-route project documents 491 paths at 20,000, 581 at 200,000 and 640 at
// a million, for 66s / 112s / 166s. Paying that by default is the right way
// round, because a project with no deep route does not pay it at all, and one
// that has them was losing endpoints silently.
const DefaultMaxNodesPerRoute = 1000000

// routeBudget is the per-registration cap in force for this tree.
func (t *LazyTree) routeBudget() int {
	if t.limits.MaxNodesPerRoute > 0 {
		return t.limits.MaxNodesPerRoute
	}
	return DefaultMaxNodesPerRoute
}

// scopeOf returns the budget scope a child of n belongs to: a new one when n is
// itself a route registration, otherwise n's own.
//
// A registration opens a scope rather than joining one, so everything the route
// pulls in — its handler, that handler's helpers, their types — is charged to
// that route and to nothing else.
func (t *LazyTree) scopeOf(n *LazyNode) int32 {
	if n == nil {
		return 0
	}
	if n.routeScope != 0 || t.terminalRouteMatch == nil || n.edge == nil || !t.terminalRouteMatch(n.edge) {
		return n.routeScope
	}
	// First registration on this path: open a scope for it.
	if len(t.routeScopeNodes) == 0 {
		t.routeScopeNodes = []int{0} // id 0 is the wiring walk
		t.routeScopeKeys = []string{""}
	}
	t.routeScopeNodes = append(t.routeScopeNodes, 0)
	t.routeScopeKeys = append(t.routeScopeKeys, t.keyString(n.key))
	return int32(len(t.routeScopeNodes) - 1)
}

// budgetExhausted reports whether the WIRING budget is spent — the walk that
// finds route registrations in the first place.
//
// It no longer bounds the whole tree. Detail below a registration is bounded per
// route (routeBudget), so a deep handler cannot consume the allowance the
// undiscovered routes still need (issue #264) — which is why the count it reads
// is wiringNodesBuilt and not the global nodesBuilt.
func (t *LazyTree) budgetExhausted() bool {
	return t.limits.MaxNodesPerTree > 0 && t.wiringNodesBuilt >= t.limits.MaxNodesPerTree
}

// countKey records that a callee key was materialised in the given budget
// scope, keeping the two counts the two budgets read.
//
// The wiring bit is set on its own occasion rather than only the first time a
// key is seen at all: a key can be reached below a route first and by the wiring
// walk afterwards, and skipping it then would let a walk that happens to descend
// into a route early understate its own cost without bound.
func (t *LazyTree) countKey(key string, scope int32) {
	if t.seenKeys == nil {
		t.seenKeys = map[string]uint8{}
	}
	seen := t.seenKeys[key]
	if seen&seenAny == 0 {
		t.nodesBuilt++
	}
	if scope == 0 && seen&seenWiring == 0 {
		seen |= seenWiring
		t.wiringNodesBuilt++
	}
	t.seenKeys[key] = seen | seenAny
}

// routeBudgetExhausted reports whether this node's route has spent its own
// allowance. Scope 0 — the wiring walk — is bounded by budgetExhausted instead.
func (t *LazyTree) routeBudgetExhausted(scope int32, viaVar bool) bool {
	if viaVar {
		return scope > 0 && t.routeScopeVarNodes[scope] >= t.routeBudget()
	}
	return scope > 0 && int(scope) < len(t.routeScopeNodes) && t.routeScopeNodes[scope] >= t.routeBudget()
}

// noteRouteTruncation records a route subtree cut short by its own budget, and
// warns once. The route's own key is named: unlike the whole-walk truncation,
// this says exactly which endpoint is under-documented.
func (t *LazyTree) noteRouteTruncation(scope int32) {
	for len(t.routeScopeCut) <= int(scope) {
		t.routeScopeCut = append(t.routeScopeCut, false)
	}
	if t.routeScopeCut[scope] {
		return // already counted: one route, however often its subtree is re-entered
	}
	t.routeScopeCut[scope] = true
	t.routeTruncations++
	key := ""
	if int(scope) < len(t.routeScopeKeys) {
		key = t.routeScopeKeys[scope]
	}
	if t.routeFirstTruncated == "" {
		t.routeFirstTruncated = key
	}
	if !t.routeWarned {
		t.routeWarned = true
		fmt.Fprintf(os.Stderr,
			"Warning: MaxNodesPerRoute limit (%d) reached, truncating one route's detail (first at %s)\n",
			t.routeBudget(), key)
	}
}

// genericTypesOf is a memoized metadata.ExtractGenericTypes.
func (t *LazyTree) genericTypesOf(key string) []string {
	if types, ok := t.genericTypes[key]; ok {
		return types
	}
	types := metadata.ExtractGenericTypes(key)
	if t.genericTypes == nil {
		t.genericTypes = map[string][]string{}
	}
	t.genericTypes[key] = types
	return types
}

// traceOrigin is a memoized metadata.TraceVariableOrigin: the same
// (variable, enclosing function) is traced once per tree instead of once per
// node copy.
func (t *LazyTree) traceOrigin(varName, callerName, callerPkg string) (string, string, string) {
	key := varName + "\x00" + callerName + "\x00" + callerPkg
	if r, ok := t.traceCache[key]; ok {
		return r[0], r[1], r[2]
	}
	originVar, originPkg, _, originFunc := metadata.TraceVariableOrigin(varName, callerName, callerPkg, t.meta)
	if t.traceCache == nil {
		t.traceCache = map[string][3]string{}
	}
	t.traceCache[key] = [3]string{originVar, originPkg, originFunc}
	return originVar, originPkg, originFunc
}

// recvKey identifies a variable by its declaring scope, so two same-named
// variables in different functions never share a producer.
type recvKey struct{ name, pkg, fn string }

// argProducerKey resolves the call whose result was passed into a parameter,
// so the callee's calls on that parameter can be re-parented under it. Two
// argument shapes produce a router:
//
//	g := v1.Group("/x"); register(g)   // IDENT — the producer is the
//	                                   // assignment's right-hand call
//	register(v1.Group("/x"))           // CALL  — the argument IS the producer
//
// The call form has no assignment to key on, which is why it needs its own
// branch: without one the callee's registrations hang outside the group and
// are documented without its prefix (issue #407). Nothing here is
// framework-specific — a value produced in an argument list belongs to the
// call that produced it whatever the value is.
func (t *LazyTree) argProducerKey(arg metadata.CallArgument, edge *metadata.CallGraphEdge, producerByVar map[recvKey]string) (string, bool) {
	switch arg.GetKind() {
	case metadata.KindIdent:
		if rel := t.argWrite[argSite{edge, arg.GetName()}]; rel != nil {
			return producerKeyOf(rel), true
		}
		callerFn, callerPkg := getString(t.meta, edge.Caller.Name), getString(t.meta, edge.Caller.Pkg)
		// A local with no assignment link is read from its own assignment,
		// never through an origin trace into another body (see localProducer);
		// an alias (`alias := g`) is read as the local it copies.
		name := arg.GetName()
		for aliases := 0; ; aliases++ {
			if _, linked := producerByVar[recvKey{name: name, pkg: callerPkg, fn: callerFn}]; linked {
				break
			}
			e, _, alias, local := t.localProducer(name, &edge.Caller)
			if !local {
				break
			}
			if alias != "" && aliases < maxReturnHops {
				name = alias
				continue
			}
			if e == nil {
				return "", false
			}
			return strings.TrimPrefix(e.Callee.ID(), "*"), true
		}
		originVar, originPkg, originFunc := t.traceOrigin(name, callerFn, callerPkg)
		if key, ok := producerByVar[recvKey{name: originVar, pkg: originPkg, fn: originFunc}]; ok {
			return key, true
		}
		return t.packageVarArgKey(arg, edge)
	case metadata.KindSelector:
		return t.packageVarArgKey(arg, edge)
	case metadata.KindCall:
		// A call with no Fun has no identity of its own — its ID degenerates to
		// the bare kind, which would collect every such argument under one key
		// and claim their edges away from where they belong.
		if arg.Fun == nil {
			return "", false
		}
		// A call argument's node key IS its ID, both where it hangs under the
		// registration call and where the receiver chain reaches it under the
		// enclosing group — so the callee's registrations land under both, and
		// the one carrying the mount prefix wins in dropSubsumedMountPrefixes.
		//
		// The argument's own ID is a second rendering of the call, and it can
		// disagree with the node. A method promoted through an embedded field
		// (`engine.Group(...)`, Group declared on the embedded RouterGroup) was
		// the case that found it (issue #635): the edge named the receiver's
		// type. The edge now names the declaring type as the argument does
		// (#643), so no fixture reaches the fallback below, but the edge at the
		// same call site stays the source of truth whenever the two renderings
		// part, so prefer its key.
		//
		// One site can carry several edges with different keys (a generic
		// instantiation copy shares Position and Name). When the argument's own
		// ID is already one of them it is right; with several candidates and no
		// match, picking one would be a guess (rule 7), so keep the argument ID.
		own := arg.ID()
		keys := t.calleeKeyAt[calleeSiteKey(arg.GetPosition(), calleeNameOf(arg.Fun))]
		for _, k := range keys {
			if k == strings.TrimPrefix(own, "*") {
				return own, true
			}
		}
		if len(keys) == 1 {
			return keys[0], true
		}
		return own, true
	}
	return "", false
}

// calleeSiteKey identifies a call by where it is written and what it names.
func calleeSiteKey(pos, name string) string { return pos + "\x00" + name }

// buildRelations constructs the chain and receiver-variable indexes once.
func (t *LazyTree) buildRelations() {
	if t.relationsBuilt {
		return
	}
	t.relationsBuilt = true
	t.chainChildren = map[string][]*metadata.CallGraphEdge{}
	t.receiverChildren = map[string][]*metadata.CallGraphEdge{}
	t.claimed = map[*metadata.CallGraphEdge]bool{}
	t.calleeKeyAt = make(map[string][]string, len(t.meta.CallGraph))
	t.boundAt = map[string]map[*metadata.CallGraphEdge]bool{}
	t.bindingFrames = map[string][]childSpec{}
	t.paramEdgesAt = map[*metadata.CallArgument][]*metadata.CallGraphEdge{}
	t.pkgVarFramed = map[*metadata.CallArgument]map[*metadata.CallGraphEdge]bool{}
	t.forwardSpecs = map[*metadata.CallArgument][]childSpec{}
	t.inlineSpecs = map[*metadata.CallArgument][]childSpec{}
	t.invFrames = map[invFrameKey]childSpec{}
	t.frameArgs = map[*metadata.CallArgument]bool{}
	t.argInstanceIDs = map[string]bool{}
	meta := t.meta
	var entrypointKeys []string
	t.funcFieldImpls, entrypointKeys = buildFuncFieldDispatch(meta, t.entrypointPatterns)
	t.addEntrypointRoots(entrypointKeys)

	for i := range meta.CallGraph {
		meta.Guard().Check()
		callee := &meta.CallGraph[i].Callee
		site := calleeSiteKey(getString(meta, callee.Position), getString(meta, callee.Name))
		if k := strings.TrimPrefix(callee.ID(), "*"); !slices.Contains(t.calleeKeyAt[site], k) {
			t.calleeKeyAt[site] = append(t.calleeKeyAt[site], k)
		}
		for _, arg := range meta.CallGraph[i].Args {
			if arg == nil {
				continue
			}
			if id := arg.ID(); id != "" {
				t.argInstanceIDs[strings.TrimPrefix(id, "*")] = true
			}
		}
	}

	// Edges grouped by the receiver variable they're invoked on. Keyed by
	// (varName, exact caller BaseID): the caller's full identity — package,
	// receiver type, name — so `q := r.URL.Query()` in ten same-named
	// methods (assetsHandler.list, catalogHandler.list, …) stays ten
	// separate groups. A bare-name key collides them, piling every group's
	// edges under one arbitrary producer and claiming them away from the
	// other nine.
	edgesByRecvVar := map[string][]*metadata.CallGraphEdge{}
	// Registrations a function literal makes on a variable of the function around
	// it (issue #1061).
	var captured []*metadata.CallGraphEdge
	recvEdgeKey := func(varName string, caller *metadata.Call) string {
		return varName + "\x00" + caller.BaseID()
	}
	cp := t.contextProvider()
	for i := range meta.CallGraph {
		meta.Guard().Check()
		edge := &meta.CallGraph[i]
		if edge.ChainParent != nil {
			parentKey := strings.TrimPrefix(edge.ChainParent.Callee.ID(), "*")
			t.chainChildren[parentKey] = append(t.chainChildren[parentKey], edge)
		}
		if edge.CalleeVarName != "" {
			// A call on a plain copy of a variable is a call on that
			// variable (`local := admin; local.Use(auth)`), so it is grouped,
			// claimed and bound with the variable's own calls (issue #718).
			k := recvEdgeKey(cp.identAlias(edge, edge.CalleeVarName), &edge.Caller)
			edgesByRecvVar[k] = append(edgesByRecvVar[k], edge)
			if edge.Capture != nil {
				captured = append(captured, edge)
			}
		}
	}

	// Assignment links: variable <- producing call, in a total order so the
	// receiverChildren lists and assignIndex winners are independent of the
	// source map's iteration order (see sortedAssignmentRelationships).
	rels := sortedAssignmentRelationships(meta)
	// The call a variable holds is the LAST of its chain, and the chain is
	// listed beneath its first call (chainChildren), where the registrations
	// made on the variable hang beneath it. Neither it nor the links between it
	// and the first call are also calls of the function's own, or calls on the
	// chain's root variable: listed that way too, they hung a second copy of
	// those registrations beneath no prefix and no verb, found as a bare route
	// with the POST default. The first call stays where it is.
	for _, rel := range slices.Concat(rels, meta.GetWriteLinks()) {
		for link, up := rel.Edge, t.chainParentOf(rel.Edge); up != nil; link, up = up, t.chainParentOf(up) {
			t.claimed[link] = true
			if link.CalleeVarName != "" {
				k := recvEdgeKey(cp.identAlias(link, link.CalleeVarName), &link.Caller)
				if i := slices.Index(edgesByRecvVar[k], link); i >= 0 {
					edgesByRecvVar[k] = slices.Delete(slices.Clone(edgesByRecvVar[k]), i, i+1)
				}
			}
		}
	}
	producerByVar := map[recvKey]string{}
	res := &returnResolver{
		t:             t,
		producerByVar: producerByVar,
		relsByVar:     map[recvKey][]*metadata.AssignmentLink{},
		localRels:     map[string][]*metadata.AssignmentLink{},
		claimedBy:     map[*metadata.CallGraphEdge]*metadata.AssignmentLink{},
		boundTo:       map[string]map[*metadata.CallGraphEdge]paramBind{},
		moves:         map[*metadata.CallGraphEdge]int{},
		params:        map[string]paramMemo{},
		memo:          map[returnMemoKey]returnMemo{},
		visiting:      map[returnMemoKey]bool{},
	}
	var claims []receiverClaim
	// The writes of each variable, by recvEdgeKey, each paired with its own call
	// (#1053). Read only for a variable routing code uses; every other variable
	// keeps the pairing below, which is the one every other consumer reads.
	writes := map[string][]*metadata.AssignmentLink{}
	for _, rel := range meta.GetWriteLinks() {
		if getString(meta, rel.Assignment.Func) == getString(meta, rel.Edge.Caller.Name) {
			local := recvEdgeKey(getString(meta, rel.Assignment.VariableName), &rel.Edge.Caller)
			writes[local] = append(writes[local], rel)
		}
	}
	t.joinCaptured(captured, edgesByRecvVar, writes, recvEdgeKey)
	t.addCopyWrites(writes, recvEdgeKey)
	reused := t.reusedRouteVars(writes, recvEdgeKey)
	for _, rel := range rels {
		producerKey := strings.TrimPrefix(rel.Edge.Callee.ID(), "*")
		// Bare-name key: consumed by TraceVariableOrigin-driven lookups
		// (param bindings, option-arg step-through), which only have bare
		// function names.
		vk := recvKey{
			name: getString(meta, rel.Assignment.VariableName),
			pkg:  getString(meta, rel.Assignment.Pkg),
			fn:   getString(meta, rel.Assignment.Func),
		}
		producerByVar[vk] = producerKey
		res.relsByVar[vk] = append(res.relsByVar[vk], rel)
		// Claim receiver calls only when the assignment lives in the producing
		// edge's caller. Callee-body assignments can leak through AssignmentMap;
		// matching them by variable name would steal unrelated caller-scope edges.
		if getString(meta, rel.Assignment.Func) != getString(meta, rel.Edge.Caller.Name) {
			continue
		}
		local := recvEdgeKey(vk.name, &rel.Edge.Caller)
		if reused[local] != nil {
			continue // its writes are claimed below, each by its own call
		}
		res.localRels[local] = append(res.localRels[local], rel)
		edges := edgesByRecvVar[local]
		if len(edges) == 0 {
			continue
		}
		claims = append(claims, receiverClaim{rel: rel, edges: edges, local: local})
		for _, edge := range edges {
			if prev, seen := res.claimedBy[edge]; seen && prev != rel {
				res.claimedBy[edge] = nil // reassigned variable: no single parent
				continue
			}
			res.claimedBy[edge] = rel
		}
	}
	// A variable written with more than one group is one group at a time: each
	// write claims the calls on it, and each call belongs to the group that
	// reaches it (#1053).
	for _, local := range slices.Sorted(maps.Keys(reused)) {
		for _, rel := range reused[local] {
			res.localRels[local] = append(res.localRels[local], rel)
			if edges := edgesByRecvVar[local]; len(edges) > 0 {
				claims = append(claims, receiverClaim{rel: rel, edges: edges, local: local})
				for _, edge := range edges {
					if prev, seen := res.claimedBy[edge]; !seen || prev != rel {
						res.claimedBy[edge] = nil // narrowReusedGroups settles it
					}
				}
			}
		}
	}
	claims = t.narrowReusedGroups(res, claims, reused, recvEdgeKey)
	// A package-level variable is one variable whichever function reads it, so
	// its reads are claimed by its assignment in another scope (issue #582).
	pkgClaims, framed, framer := t.packageVarClaims(rels, res.claimedBy)
	for _, c := range pkgClaims {
		claims = append(claims, c)
		for _, edge := range c.edges {
			res.claimedBy[edge] = c.rel
		}
	}

	// Param bindings: a value passed into a function parameter (UserRoutes(g)
	// with func UserRoutes(rg *gin.RouterGroup)) makes the callee's calls on
	// that parameter belong to the value's producer — so a group's routes
	// registered in a helper still hang (prefixed) under the Group call. This
	// is what the eager build wires through variableNodes/ParamArgMap.
	//
	// Resolved before the receiver claims are applied, because following a
	// returned value through a helper needs to know which of the helper's calls
	// a call site's binding moved (returnResolver.parentPath); applied after,
	// so the receiverChildren lists keep their order.
	var paramClaims, unresolved []paramClaim
	for i := range meta.CallGraph {
		meta.Guard().Check()
		edge := &meta.CallGraph[i]
		if len(edge.ParamArgMap) == 0 {
			continue
		}
		params := make([]string, 0, len(edge.ParamArgMap))
		for param := range edge.ParamArgMap {
			params = append(params, param)
		}
		sort.Strings(params)
		for _, param := range params {
			arg := edge.ParamArgMap[param]
			// The callee's calls on this param have Caller == the callee, so
			// the exact-caller key is (param, callee BaseID).
			paramEdges := edgesByRecvVar[recvEdgeKey(param, &edge.Callee)]
			if len(paramEdges) == 0 {
				continue
			}
			site := strings.TrimPrefix(edge.Callee.ID(), "*")
			// The caller's own parameter holds what each of ITS invocations
			// passed, so it has no producer of its own to bind to: tracing it
			// answers with the first call site for all of them (issue #636).
			if res.forwards(arg, edge) {
				unresolved = append(unresolved, paramClaim{bind: paramBind{arg: arg, edge: edge, param: param}, site: site, edges: paramEdges, forwarded: true})
				continue
			}
			// A variable that may hold one of several groups binds the helper's
			// calls to each (#1071). The first one alone is what res reads the
			// binding as: a group the helper returns has one place.
			if rels := t.argWritesOf(arg, edge); rels[0] != nil {
				for i, rel := range rels {
					b := paramBind{arg: arg, edge: edge, param: param, key: producerKeyOf(rel), write: rel}
					paramClaims = append(paramClaims, paramClaim{bind: b, site: site, edges: paramEdges})
					if i == 0 {
						res.bind(site, b, paramEdges)
					}
				}
				continue
			}
			producerKey, ok := t.argProducerKey(arg, edge, producerByVar)
			if !ok {
				// Resolved once the bindings that can be are known: a value a
				// helper returned may still have a producer (issue #633).
				unresolved = append(unresolved, paramClaim{bind: paramBind{arg: arg, edge: edge, param: param}, site: site, edges: paramEdges})
				continue
			}
			b := paramBind{arg: arg, edge: edge, param: param, key: producerKey}
			paramClaims = append(paramClaims, paramClaim{bind: b, site: site, edges: paramEdges})
			res.bind(site, b, paramEdges)
		}
	}
	paramClaims = append(paramClaims, res.resolvePending(unresolved)...)
	// Which call sites hang the calls they move beneath frames of their own
	// is decided now, for the returned values placed next (issue #756); the
	// frames are hung with the bindings below.
	paramPlaces := t.planMoved(res, paramClaims)

	// A variable a helper returned belongs under the node that produced the
	// returned value, not under the helper's call (issue #633) — under that
	// node's copy in each invocation of the variable's function, when the
	// function's own scope places it nowhere (issue #702).
	for _, c := range claims {
		for _, edge := range c.edges {
			t.claimed[edge] = true
		}
		if places, ok := res.places(c.rel.Edge, c.rel.Assignment.ReturnIndex, 0); ok {
			for _, place := range places {
				t.bindReturned(place, c.edges)
			}
			continue
		}
		producerKey := producerKeyOf(c.rel)
		t.receiverChildren[producerKey] = append(t.receiverChildren[producerKey], c.edges...)
	}
	// Reads of a package variable that read their own invocation too hang
	// beneath the producer inside a frame per call site (issue #685).
	for _, c := range framed {
		place, ok := res.returned(c.rel.Edge, c.rel.Assignment.ReturnIndex, noInvocation, 0)
		if !ok {
			place = returnPlace{key: producerKeyOf(c.rel)}
		}
		framer.hang(c.rel, c.fn, c.edges, place)
	}
	t.bindChainedReturns(res)

	// assignIndex: the eager tree's assignmentIndex, byte-for-byte key
	// composition (NewTrackerTree lines building akey, including the
	// selector-Lhs container override). Last write wins over the same sorted
	// order the eager build uses, so ambiguous keys pick the same winner.
	t.assignIndex = map[assignmentKey]string{}
	t.assignSlot = map[assignmentKey]int{}
	t.producerArgs = map[string][]string{}
	t.storedProducers = map[assignmentKey][]string{}
	stored := t.newStoredArgs(rels)
	t.producerLink = map[string]*metadata.AssignmentLink{}
	t.producerSlot = map[producerVar]int{}
	for _, rel := range t.argWrite {
		t.producerLink[producerKeyOf(rel)] = rel
	}
	for _, rel := range rels {
		akey := assignmentKey{
			Name:      getString(meta, rel.Assignment.VariableName),
			Pkg:       getString(meta, rel.Assignment.Pkg),
			Type:      getString(meta, rel.Assignment.ConcreteType),
			Container: getString(meta, rel.Assignment.Func),
		}
		if rel.Assignment.Lhs.GetKind() == metadata.KindSelector &&
			rel.Assignment.Lhs.X != nil && rel.Assignment.Lhs.X.Type != -1 {
			akey.Container = getString(meta, rel.Assignment.Lhs.X.Type)
		}
		producerID := strings.TrimPrefix(rel.Edge.Callee.ID(), "*")
		t.assignIndex[akey] = producerID
		if rel.Assignment.Tuple {
			t.assignSlot[akey] = rel.Assignment.ReturnIndex
		} else {
			delete(t.assignSlot, akey) // last write wins, as for assignIndex
		}
		if ids, ok := stored.producers(rel); ok {
			t.storedProducers[akey] = ids
		} else {
			delete(t.storedProducers, akey)
		}

		// Step-through for option/builder producers: the values the producing
		// call was given (WithCartRouter(cartRest.CartAPIs(app)) stores
		// CartAPIs' result, not WithCartRouter's).
		edge := rel.Edge
		t.producerLink[producerID] = rel
		t.producerSlot[producerVar{producerID, getString(meta, rel.Assignment.VariableName)}] = rel.Assignment.ReturnIndex
		// Every link of a chain was given values: `lib.New(h).Build()` holds h,
		// which its first call took.
		for link := edge; link != nil; link = link.ChainParent {
			t.producerArgs[producerID] = appendArgProducers(t.producerArgs[producerID], link.Args,
				recvKey{pkg: getString(meta, edge.Caller.Pkg), fn: getString(meta, edge.Caller.Name)}, stored.held)
		}
	}

	t.noteVarMoved(paramClaims, paramPlaces)

	hanger := &forwardHanger{t: t, attaches: map[*forwardParam][]forwardAttach{}, hung: map[hungKey]bool{}}
	for i, c := range paramClaims {
		if c.forward != nil {
			t.hangForwarded(hanger, c)
			continue
		}
		place := paramPlaces[i]
		// A helper that returns a value may hand back one its calls produced
		// (issue #633): that placement is read from the producer's direct
		// children, so a frame in between would hide the producing call.
		if len(place.path) == 0 && t.framesBinding(c.bind.edge) {
			if frame, ok := t.bindingFrame(c.bind.edge, c.bind.arg); ok {
				t.bindingFrames[place.key] = append(t.bindingFrames[place.key], frame)
				// One frame hangs under each group the argument may hold; it
				// lists the helper's calls once.
				if c.bind.write == nil || len(t.paramEdgesAt[frame.arg]) == 0 {
					t.paramEdgesAt[frame.arg] = append(t.paramEdgesAt[frame.arg], c.edges...)
				}
				t.notePackageVarFrame(frame.arg, c.bind, c.edges)
			} else {
				t.bindReturned(place, c.edges)
			}
		} else {
			t.bindReturned(place, c.edges)
		}
		t.noteMoved(c.bind.edge, c.bind.arg, place, c.edges)
		t.markBound(c.site, c.edges)
	}
	t.placeCapturedParams()
}

// appendArgProducers appends to ids the producers of the values a producing
// call was given: a local's producers (held, asked in the caller scope, whose
// name field is ignored) and a nested call's own callee — and then, through that
// call's arguments, the values IT was given.
//
// The descent follows the expression's own nesting, never a callee. It is what
// lets a value wrapped twice reach the router it holds: in
// `h := logMW(http.StripPrefix("/api", api))` the stored value is api, two calls
// in, and stopping one level down left h with StripPrefix's producer only, so
// api's routes never hung under the mount of h (issue #734).
func appendArgProducers(ids []string, args []*metadata.CallArgument, scope recvKey, held func(recvKey) []string) []string {
	for _, arg := range args {
		if arg == nil {
			continue
		}
		switch arg.GetKind() {
		case metadata.KindIdent:
			ids = append(ids, held(recvKey{name: arg.GetName(), pkg: scope.pkg, fn: scope.fn})...)
		case metadata.KindCall:
			if arg.Edge != nil {
				ids = append(ids, strings.TrimPrefix(arg.Edge.Callee.ID(), "*"))
			} else if arg.Fun != nil {
				fun := arg.Fun
				if fun.GetKind() == metadata.KindSelector && fun.Sel != nil {
					fun = fun.Sel
				}
				if name, fpkg := fun.GetName(), fun.GetPkg(); name != "" && fpkg != "" {
					ids = append(ids, fpkg+"."+name)
				}
			}
			ids = appendArgProducers(ids, arg.Args, scope, held)
		}
	}
	return ids
}

// markBound records that the call site moved edges out of its helper's body
// (see boundAt).
func (t *LazyTree) markBound(site string, edges []*metadata.CallGraphEdge) {
	bound := t.boundAt[site]
	if bound == nil {
		bound = map[*metadata.CallGraphEdge]bool{}
		t.boundAt[site] = bound
	}
	for _, pe := range edges {
		bound[pe] = true
	}
}

// bindingFrame builds the argument child that stands for `edge`'s binding of
// `bound` — the same identity buildPlan gives that argument under the call
// itself, so both copies share one plan (see bindingFrames).
//
// Only an IDENT argument gets a frame. A call argument (`reg(v1.Group("/x"))`)
// is its own producer: its node key is the producer key, so a frame under the
// producer would be the producer again and the cycle guard would drop it — and
// with it every registration the helper makes. Those keep the plain
// receiver-children binding. So does an argument the call's own Args do not
// list exactly once, since a frame built from a copy would be an identity no
// plan reaches.
//
// A selector naming a package-level variable (`reg(server.API, path, h)`) is
// framed as its bare form `reg(API, path, h)` is: it is the same value, and
// without a frame the helper's path and handler parameters had no binding
// beneath the producer, so the route kept its prefix and lost its handler.
func (t *LazyTree) bindingFrame(edge *metadata.CallGraphEdge, bound metadata.CallArgument) (childSpec, bool) {
	switch bound.GetKind() {
	case metadata.KindIdent:
	case metadata.KindSelector:
		if t.packageVarArgRel(bound, edge) == nil {
			return childSpec{}, false
		}
	default:
		return childSpec{}, false
	}
	id := bound.ID()
	if id == "" {
		return childSpec{}, false
	}
	var arg *metadata.CallArgument
	for i, a := range edge.Args {
		if i >= t.limits.MaxArgsPerFunction {
			break
		}
		if a == nil || a.ID() != id {
			continue
		}
		if arg != nil {
			return childSpec{}, false
		}
		arg = a
	}
	// The same exclusions buildPlan applies to argument children, so a frame is
	// never an argument the call itself would not have listed.
	if arg == nil || arg.GetName() == "nil" ||
		edge.Caller.ID() == metadata.StripToBase(id) || edge.Callee.ID() == id {
		return childSpec{}, false
	}
	key := strings.TrimPrefix(id, "*")
	return childSpec{
		key:     key,
		keyID:   t.internKey(key),
		arg:     arg,
		argEdge: edge,
		argType: classifyArgument(arg),
	}, true
}

// NewLazyTree builds the root layer (main functions, like the eager tree)
// and nothing else.
// LazyTreeOption configures an optional tree capability. Options keep the
// constructor's existing two-argument form working for every caller that does
// not need them (notably the test suite).
type LazyTreeOption func(*LazyTree)

// WithHandlerInterfaceMethods supplies the framework's handler-interface methods
// so a handler passed as a value expands into its body (issue #204).
func WithHandlerInterfaceMethods(methods []string) LazyTreeOption {
	return func(t *LazyTree) { t.handlerMethods = methods }
}

// WithEntrypoints declares the func-typed fields whose stored functions a library
// dispatcher invokes, plus the predicate that decides whether an entrypoint's
// subtree reaches a route registration (issue #220). Without it the tree keeps
// its main-only roots.
func WithEntrypoints(patterns []EntrypointPattern, routeMatch func(*metadata.CallGraphEdge) bool, logger metadata.VerboseLogger) LazyTreeOption {
	return func(t *LazyTree) {
		t.entrypointPatterns = patterns
		t.routeMatch = routeMatch
		t.logger = logger
	}
}

// WithTerminalRouteMatcher supplies the predicate that decides which node opens a
// per-route budget scope: a single route registration, never a mount or group
// (issue #264). Without it no scope is opened and expansion is bounded only by
// MaxNodesPerTree, as it was before.
func WithTerminalRouteMatcher(match func(*metadata.CallGraphEdge) bool) LazyTreeOption {
	return func(t *LazyTree) { t.terminalRouteMatch = match }
}

// WithResponseCallMatcher supplies the predicate that marks a call as one a
// response pattern is looking for. Those calls are what the document is FOR, so
// the instance cap spares them (issue #224); everything else is bounded as
// before.
func WithResponseCallMatcher(match func(*metadata.CallGraphEdge) bool) LazyTreeOption {
	return func(t *LazyTree) { t.responseCallMatch = match }
}

// SetEdgeMatcher supplies the predicate deciding whether an edge is one some
// matcher family accepts, enabling the barren-subtree prune. Set by the
// extractor before it walks, because the matcher families are its own; the tree
// is constructed earlier and expands nothing until walked, so installing it here
// is not late.
func (t *LazyTree) SetEdgeMatcher(match func(*metadata.CallGraphEdge) bool) {
	if t == nil {
		return
	}
	t.edgeMatches = match
	t.reach, t.reachBuilt, t.reachAdd = nil, false, nil
	t.argCutMatters, t.reachCut = nil, nil
}

// SetMountPrefix supplies the predicate deciding whether a call mounts or groups
// routes under a prefix of its own, which tells a group that is another path
// from one that only adds middleware (see outermost). Installed by the
// extractor before it walks, as SetEdgeMatcher is.
func (t *LazyTree) SetMountPrefix(match func(*metadata.CallGraphEdge) bool) {
	if t != nil {
		t.mountPrefix = match
	}
}

// SetScopesCallback supplies the predicate deciding whether a call runs the
// function it is handed on a router it makes (see reachKnown). Installed by the
// extractor before it walks, as SetMountPrefix is.
func (t *LazyTree) SetScopesCallback(match func(*metadata.CallGraphEdge) bool) {
	if t != nil {
		t.scopesCallback = match
	}
}

// addEntrypointRoots appends a root per qualifying entrypoint. Called from
// buildRelations (which every expansion path already goes through) rather than
// from the constructor, because the candidate set comes out of the same walk that
// builds the func-field index.
func (t *LazyTree) addEntrypointRoots(candidates []string) {
	if len(candidates) == 0 || t.routeMatch == nil {
		return
	}
	existing := make(map[string]bool, len(t.roots))
	for _, r := range t.roots {
		existing[metadata.StripToBase(r.GetKey())] = true
	}
	rooted, stats := entrypointRoots(t.meta, candidates, t.routeMatch, t.logger)
	t.entrypointStats = stats
	for _, key := range rooted {
		if existing[key] {
			continue
		}
		existing[key] = true
		t.roots = append(t.roots, &LazyNode{tree: t, key: t.internKey(key)})
	}
}

// CallNode is the node of a call that no root need lead to, below the function
// that makes it.
func (t *LazyTree) CallNode(edge *metadata.CallGraphEdge) TrackerNodeInterface {
	t.buildRelations()
	caller := &LazyNode{tree: t, key: t.internKey(metadata.StripToBase(edge.Caller.ID()))}
	key := strings.TrimPrefix(edge.Callee.ID(), "*")
	id := t.internKey(key)
	// The prune knows what is below the roots, and this call need not be: what
	// it leads to, its handler, would be taken as holding nothing to read.
	if t.edgeMatches != nil {
		t.buildReachIndex()
		t.reachAdd(childSpec{key: key, keyID: id, edge: edge})
	}
	return &LazyNode{tree: t, key: id, edge: edge, parent: caller}
}

// ownBudget runs read with nothing spent of the copy limits: what it reads is a
// call the walk had already read for another route, and what was spent there
// must not starve this one. The walk's counts are as they were afterwards.
func (t *LazyTree) ownBudget(read func()) {
	count, countVar := t.instanceCount, t.instanceCountVar
	t.instanceCount, t.instanceCountVar = map[int32]map[int32]int{}, map[int32]map[int32]int{}
	defer func() { t.instanceCount, t.instanceCountVar = count, countVar }()
	read()
}

func NewLazyTree(meta *metadata.Metadata, limits metadata.TrackerLimits, opts ...LazyTreeOption) *LazyTree {
	t := &LazyTree{
		meta:        meta,
		limits:      limits,
		calleeEdges: make(map[string][]*metadata.CallGraphEdge),
	}
	for _, opt := range opts {
		opt(t)
	}
	seen := map[string]bool{}
	for _, edge := range meta.CallGraphRoots() {
		meta.Guard().Check()
		callerID := edge.Caller.ID()
		if getString(meta, edge.Caller.Name) != metadata.MainFunc || seen[callerID] {
			continue
		}
		seen[callerID] = true
		t.roots = append(t.roots, &LazyNode{tree: t, key: t.internKey(strings.TrimPrefix(callerID, "*"))})
	}
	// A package's init functions run before main and nothing calls them, so
	// nothing below main reaches the routes they register — the plugin shape,
	// where main only blank-imports the package (issue #580). After the mains,
	// so the routes main registers keep their walk order.
	//
	// A package may declare several init functions; metadata records each
	// under its own identity (`init`, `init#1`, …), so each is its own root.
	for _, edge := range meta.CallGraphRoots() {
		meta.Guard().Check()
		callerID := edge.Caller.ID()
		if !isPackageInit(meta, edge.Caller) || seen[callerID] {
			continue
		}
		seen[callerID] = true
		t.roots = append(t.roots, &LazyNode{tree: t, key: t.internKey(strings.TrimPrefix(callerID, "*"))})
	}
	return t
}

// isPackageInit reports whether a call's caller is a package init function: an
// init with no receiver (a method may be named init and is called like any
// other).
func isPackageInit(meta *metadata.Metadata, c metadata.Call) bool {
	return metadata.IsPackageInit(getString(meta, c.Name)) && getString(meta, c.RecvType) == ""
}

// edgesFor returns (and memoizes) the expansion edge list for a function base
// key: callee edges from meta.Callers with the eager tree's skip rules
// (self-calls, "nil", callees already present as arguments).
func (t *LazyTree) edgesFor(baseKey string) []*metadata.CallGraphEdge {
	if edges, ok := t.calleeEdges[baseKey]; ok {
		return edges
	}
	t.buildRelations()
	var out []*metadata.CallGraphEdge
	for _, edge := range t.meta.Callers[baseKey] {
		if t.claimed[edge] {
			continue // owned by its producer (see receiverChildren)
		}
		calleeID := edge.Callee.ID()
		if calleeID == edge.Caller.ID() || getString(t.meta, edge.Callee.Name) == "nil" {
			continue
		}
		if t.argInstanceIDs[strings.TrimPrefix(calleeID, "*")] {
			continue // this exact call site is represented as an argument node
		}
		out = append(out, edge)
	}
	out = append(out, t.capturedUnder[baseKey]...)
	t.calleeEdges[baseKey] = out
	return out
}

// GetRoots implements TrackerTreeInterface.
//
// buildRelations runs here, not just on first expansion: entrypoint roots
// (issue #220) come out of the same walk that builds the func-field index, and
// the extractor asks for roots BEFORE it expands anything. Deferring left the
// extra roots invisible — the tree had them, nobody ever saw them. The call is
// memoized, so this only moves work that every expansion path pays anyway.
// ExpansionStats reports how far expansion got, and whether it stopped early.
func (t *LazyTree) ExpansionStats() ExpansionStats {
	t.buildRelations()
	return ExpansionStats{
		NodesBuilt:          t.nodesBuilt,
		NodesMaterialized:   t.nodesMaterialized,
		Limit:               t.limits.MaxNodesPerTree,
		Truncated:           t.truncated,
		InstanceTruncations: t.instanceTruncations,
		InstanceLimit:       t.instanceFirstLimit,
		InstanceFirstScope:  t.instanceFirstScope,
		InstanceFirstKey:    t.instanceFirstKey,
		ChildLimit:          t.limits.MaxChildrenPerNode,
		ChildLimitCount:     len(t.childLimitKeys),
		ChildLimitNames:     t.childLimitNames(5),
		ArgLimit:            t.limits.MaxArgsPerFunction,
		ArgLimitCount:       len(t.argLimitKeys),
		ArgLimitNames:       t.argLimitNames(5),
		RouteTruncations:    t.routeTruncations,
		RouteLimit:          t.routeBudget(),
		RouteFirstTruncated: t.routeFirstTruncated,
		RoutesScoped:        max(len(t.routeScopeNodes)-1, 0),

		RouteTruncatedKeys: t.scopeKeysWhere(t.routeScopeCut),
	}
}

// TruncatedScopes returns the route scope ids the per-route node budget cut
// short.
//
// Only that budget. The instance cap fires in nearly every scope by design —
// bounding a diamond is its job — so the scopes it touched are not a signal;
// what it COSTS is measured on the document instead (thinOperations, #296).
func (t *LazyTree) TruncatedScopes() []int32 {
	return scopeIDsWhere(t.routeScopeCut)
}

// ScopeRegistration names a route scope, for a report that has nothing better.
func (t *LazyTree) ScopeRegistration(id int32) string {
	if id <= 0 || int(id) >= len(t.routeScopeKeys) {
		return ""
	}
	return t.routeScopeKeys[id]
}

// scopeIDsWhere lists the marked scopes in id order — the order the walk opened
// them, stable for a given tree without sorting.
func scopeIDsWhere(mark []bool) []int32 {
	var out []int32
	for id := 1; id < len(mark); id++ {
		if mark[id] {
			out = append(out, int32(id))
		}
	}
	return out
}

// scopeKeysWhere returns the registration key of every route scope the mark is
// set for, in scope-id order — which is the order the walk opened them, and is
// therefore stable for a given tree without sorting (golden rule #1).
//
// Scope 0 is the wiring walk rather than a registration, and is never included.
func (t *LazyTree) scopeKeysWhere(mark []bool) []string {
	var out []string
	for id := 1; id < len(t.routeScopeKeys) && id < len(mark); id++ {
		if mark[id] {
			out = append(out, t.routeScopeKeys[id])
		}
	}
	return out
}

// EntrypointStats reports what the entrypoint gate decided during this tree's
// build. Zero when the project declares no entrypoints.
func (t *LazyTree) EntrypointStats() EntrypointStats {
	t.buildRelations() // the gate runs there; asking first would report zeros
	return t.entrypointStats
}

func (t *LazyTree) GetRoots() []TrackerNodeInterface {
	if t == nil {
		return nil
	}
	t.buildRelations()
	return t.roots
}

// GetMetadata implements TrackerTreeInterface.
func (t *LazyTree) GetMetadata() *metadata.Metadata { return t.meta }

// LazyNode implements TrackerNodeInterface. Identity is (content, parent):
// node objects are per-path, so Parent is always the actual expansion parent.
// FIELD ORDER: the pointer-shaped fields come first and the two bools sit
// together at the end, so they share one padding word instead of each rounding
// the struct up on its own. That is worth stating because the natural grouping
// — argType with isArgument, expanded with children — costs 8 bytes per node,
// and nodes are the single most numerous allocation in a large run (they are
// slab-allocated in newNode for the same reason). See
// `go vet -vettool=$(which fieldalignment)`.
type LazyNode struct {
	tree   *LazyTree
	key    int32
	parent *LazyNode

	edge *metadata.CallGraphEdge
	arg  *metadata.CallArgument

	children []TrackerNodeInterface // nil = not yet expanded

	// routeScope identifies which budget this node's expansion is charged to:
	// the id of the nearest route-registration ancestor, or 0 for the wiring
	// walk above every registration (issue #264).
	//
	// Computed once, at creation, by inheriting the parent's — walking up to
	// find it per expansion would be O(depth) work on every child, which goes
	// quadratic over deep graphs and is the shape that shows up in profiles as
	// GC dominance rather than as the guilty frame.
	//
	// int32, and the flags below it pack into the same word: a real service
	// materialises millions of these (7.1M on a 163-route service), so the
	// struct's SIZE is a first-order cost — expansion is memory-bound on
	// writing the slabs, not on any computation it does.
	routeScope int32

	argType    ArgumentType
	isArgument bool
	expanded   bool

	// viaVar marks a node reached through a function variable (issue #999):
	// inherited, like routeScope, and in the same word, so it costs nothing.
	viaVar bool
}

// GetKey implements TrackerNodeInterface.
func (n *LazyNode) GetKey() string { return n.tree.keyString(n.key) }

// GetParent implements TrackerNodeInterface.
func (n *LazyNode) GetParent() TrackerNodeInterface {
	if n.parent == nil {
		return nil
	}
	return n.parent
}

// GetEdge implements TrackerNodeInterface.
func (n *LazyNode) GetEdge() *metadata.CallGraphEdge { return n.edge }

// GetArgument implements TrackerNodeInterface.
func (n *LazyNode) GetArgument() *metadata.CallArgument { return n.arg }

// GetTypeParamMap implements TrackerNodeInterface: bindings from this node's
// edge/argument merged with its ancestors', nearest binding winning.
// The memo lives on the tree rather than in a field of the node: only generic
// call sites ever ask for it, and a field costs 8 bytes on every one of the
// millions of nodes a real service materialises.
func (n *LazyNode) GetTypeParamMap() map[string]string {
	n.tree.meta.Guard().Check()
	if cached, ok := n.tree.typeParams[n]; ok {
		return cached
	}
	out, read := map[string]string{}, givens{}
	for cur := n; cur != nil; cur = cur.parent {
		if cur.edge != nil {
			for k, v := range cur.edge.TypeParamMap {
				if _, ok := out[k]; !ok {
					out[k] = read.at(v, cur, n.tree.meta)
				}
			}
		}
		if cur.arg != nil {
			for k, v := range cur.arg.TypeParams() {
				if _, ok := out[k]; !ok {
					out[k] = read.at(v, cur, n.tree.meta)
				}
			}
		}
	}
	// One that is not known hides the same name further out, and is not there.
	maps.DeleteFunc(out, func(_, given string) bool { return given == "" })
	if n.tree.typeParams == nil {
		n.tree.typeParams = map[*LazyNode]map[string]string{}
	}
	n.tree.typeParams[n] = out
	return out
}

// onPath reports whether key is already an ancestor of n (cycle guard: the
// per-path state a lazy unfolding needs, in contrast to a global seen-set).
// instanceScope identifies the counting scope for the instance budget: the
// key of the nearest argument-node ancestor (the handler/value subtree this
// node belongs to), or "" at wiring level. Each scope gets its own copy
// allowance, so shared helpers trace per route while intra-handler diamonds
// stay bounded.
func (n *LazyNode) instanceScope() int32 {
	for cur := n; cur != nil; cur = cur.parent {
		if cur.isArgument {
			return cur.key
		}
	}
	// -1 is the wiring-level scope: no argument ancestor. Distinct from every
	// handle, since those start at 0.
	return -1
}

// passOf is one recursive call below one handler, or below one call written in
// it that keeps its own copy.
type passOf struct {
	call  int32
	below *LazyNode
}

// passScope is the node under which one copy of the recursive pass spec serves:
// the handler, or a call written in it that keeps its own copy (see keepsCopy).
func (n *LazyNode) passScope(spec *metadata.CallGraphEdge) *LazyNode {
	var written *LazyNode // the call written in the handler, above n
	edge := spec
	cur := n
	for ; cur != nil && !cur.isArgument; cur = cur.parent {
		written, edge = cur, cur.GetEdge()
	}
	if edge == nil || n.tree.keepsCopy == nil || !n.tree.keepsCopy(edge) {
		return cur
	}
	if written == nil {
		return n
	}
	return written
}

func (n *LazyNode) onPath(key int32) bool {
	for cur := n; cur != nil; cur = cur.parent {
		if cur.key == key {
			return true
		}
	}
	return false
}

// GetChildren implements TrackerNodeInterface, expanding on first access:
// argument nodes for the node's own edge, then callee nodes from the
// memoized edge list, generics-filtered like the eager tree.
// childSpec is one planned child of a node: either an argument child (arg
// set) or a callee child (arg nil). Specs carry everything needed to
// materialize a LazyNode except the parent, which is per-path.
// FIELD ORDER: pointers first, then the int and the bool together at the end —
// a plan holds one of these per child of every expanded node.
type childSpec struct {
	// argument child
	arg     *metadata.CallArgument
	argEdge *metadata.CallGraphEdge

	// callee child
	edge *metadata.CallGraphEdge

	key string
	// keyID is key's handle, interned once when the plan is built and
	// memoized with it, so materializing a node copies an int32 rather than
	// re-interning per copy.
	keyID int32

	argType ArgumentType
	// chainParented children are listed under this node but parented at the
	// call-site scope (processChainRelationships' rule), so chained-call
	// arguments trace through the enclosing call's ParamArgMap.
	chainParented bool
	// viaVariable children are the calls of a function the node's call names
	// only through a variable (`pf := setup; pf(g)`). The call binds none of that
	// function's parameters, so they are followed below a route only.
	viaVariable bool
}

// planKey is a node's content identity — everything except its parent. Two
// per-path copies of the same call (same key, edge, argument) share one
// expansion plan; relevant generic bindings are embedded in the instance key
// itself ("fn[T=User]@pos"), so binding-distinct instances get distinct plans.
//
// FIELD ORDER: the two pointers lead, so the GC's pointer-scan prefix ends
// before the scalar tail rather than spanning the whole struct.
type planKey struct {
	edge  *metadata.CallGraphEdge
	arg   *metadata.CallArgument
	key   int32
	isArg bool
}

// boundSpec substitutes an argument that is a forwarded PARAMETER with the
// value the caller bound to it, so the child carries something expandable.
//
// A handler passed down a wrapper — `Combo.Get(h)` reaching
// `mux.HandleFunc(path, h)` — is the parameter `h` at the registration, and a
// parameter has no body: the argument child expands to nothing, so the route
// documents no responses, no request body and no summary. The concrete handler
// is never *called* anywhere either, only passed, so nothing else pulls it into
// the tree (issue #466).
//
// It cannot live in buildPlan: plans are memoized per content identity and
// built before the node is attached, so the parent — and therefore the binding
// — is not available there. That is the documented split, not an accident.
//
// Narrow on purpose. The substitution only happens when the bound value has
// calls of its own, which is the whole point (a body to expand) and keeps the
// hot path from re-keying every forwarded string and int in the graph.
//
// An argument handed to the registration that opens a route is followed
// further, through every call that forwarded it (handedSpec).
func (n *LazyNode) boundSpec(spec childSpec) childSpec {
	if spec.arg == nil || spec.argEdge == nil || n.parent == nil {
		return spec
	}
	if param := passedName(spec.arg); param != nil && n.handsToRoute(spec) {
		return n.handedSpec(spec, param)
	}
	if spec.arg.GetKind() != metadata.KindIdent {
		return spec
	}
	inv := n.parent.edge
	if inv == nil || len(inv.ParamArgMap) == 0 {
		return spec
	}
	// The frame has to be an invocation OF the function whose body writes this
	// argument. `n.parent` usually is — an argument of this node's own call —
	// but not always: an argument node holding a nested call plans the NESTED
	// call's arguments (buildPlan's ownerEdge), and a chain-parented child is
	// re-parented at the call-site scope, so the parent frame can belong to
	// another function entirely. Taking it on trust would bind from a function
	// that merely shares a parameter NAME, and would disagree with
	// boundSpecVariants — which enumerates the edges into spec.argEdge.Caller —
	// so the identity built here would be one the prune index never saw and the
	// child would be dropped anyway. Declining is the honest branch: the
	// argument stays as written.
	if inv.Callee.BaseID() != spec.argEdge.Caller.BaseID() {
		return spec
	}
	name := spec.arg.GetName()
	if name == "" {
		return spec
	}
	if _, ok := inv.ParamArgMap[name]; !ok {
		return spec
	}
	sub, ok := n.tree.substituteBound(spec, inv, name)
	if !ok || n.tree.closureBound(spec.argEdge, spec.arg) {
		return spec
	}
	return sub
}

// closureBound reports whether the name an argument passes holds a closure
// assigned in the calling function itself (closureAssignedTo), memoized per
// argument. Such a name is not the parameter of the same name — an inner
// block's `p := func…` shadows it — so substituting the caller's binding would
// walk another handler's body; the argument stays as written and expands the
// literal instead (closureValueKey). resolveHandlerArg applies the same rule, so
// the handler named and the body walked agree (issue #615).
//
// Consulted only after a substitution has been found, so the dominance query
// runs for the few function-valued arguments that bind to a body, once per call
// site. The prune's index (boundSpecVariants) still lists the substitution: an
// extra identity there is one the expansion never asks about, which costs
// nothing, while a missing one is what drops a child.
func (t *LazyTree) closureBound(call *metadata.CallGraphEdge, arg *metadata.CallArgument) bool {
	if v, ok := t.closureBoundArgs[arg]; ok {
		return v
	}
	v := closureAssignedTo(t.contextProvider(), call, arg) != nil
	if t.closureBoundArgs == nil {
		t.closureBoundArgs = map[*metadata.CallArgument]bool{}
	}
	t.closureBoundArgs[arg] = v
	return v
}

// substituteBound rewrites spec to carry `bound` instead of the parameter it
// forwards, or reports false when there is nothing to gain.
//
// One rule, two callers, deliberately: the per-path substitution in boundSpec
// and the enumeration the prune's index needs (boundSpecVariants). If they
// disagreed, the index would answer for an identity the expansion never builds
// — or, as it did before this was shared, the expansion would build one the
// index has never heard of and the prune would drop it.
func (t *LazyTree) substituteBound(spec childSpec, inv *metadata.CallGraphEdge, name string) (childSpec, bool) {
	boundArg := t.internBoundArg(inv, name)
	if boundArg == nil || spec.arg == nil || boundArg.GetName() == spec.arg.GetName() {
		return spec, false
	}
	return t.substituteWith(spec, boundArg)
}

// substituteWith is substituteBound's rule for a value already in hand: spec
// carries boundArg instead, when that gains a body to expand. The spread
// elements of a forwarded chain (spreadElementsFor) take it too, so they are held
// to the same function-valued, has-calls test as a single bound parameter.
func (t *LazyTree) substituteWith(spec childSpec, boundArg *metadata.CallArgument) (childSpec, bool) {
	if boundArg == nil || spec.arg == nil {
		return spec, false
	}
	// Only a FUNCTION-valued argument. This is what the substitution is for — a
	// handler forwarded through a wrapper — and on gitea it is the difference
	// between 446,034 substitutions and 49,544: 60% of the rest are plain
	// `string` parameters, then `[]any` and `[]byte`. Those cannot open a route
	// the walk could not already see, and marking their identities reachable
	// un-prunes subtrees the barren-subtree prune exists to drop, which cost
	// +81% node materialisation for one extra response body (issue #466).
	//
	// A call to a handler factory (`list()`) has a function's value too, but its
	// type is a name this cannot look up; asked for a registration's argument.
	factory := t.routeArg(spec.arg) && t.returnsClosure(boundArg)
	if !factory && !t.funcValued(spec.arg) && !t.funcValued(boundArg) {
		return spec, false
	}
	key := strings.TrimPrefix(boundArg.ID(), "*")
	if key == "" || key == spec.key {
		return spec, false
	}
	if !t.hasBody(key, factory) {
		return spec, false // nothing to expand: leave the argument as written
	}
	spec.arg = boundArg
	spec.key = key
	spec.keyID = t.internKey(key)
	spec.argType = classifyArgument(boundArg)
	return spec, true
}

// funcValued reports whether an argument's type is a function.
//
// Two forms, because both occur: a literal signature ("func(w
// net/http.ResponseWriter, r *net/http.Request)"), and a NAMED type whose
// underlying is one — `net/http.HandlerFunc`. A named type records its
// underlying in Target, so the check is a fact lookup rather than a guess about
// the name. Both are consulted for the parameter AND the bound value, since a
// stdlib named type may not be in metadata at all while the value bound to it
// still renders as a signature.
func (t *LazyTree) funcValued(arg *metadata.CallArgument) bool {
	if arg == nil {
		return false
	}
	ts := arg.GetType()
	if ts == "" {
		return false
	}
	// Memoized by type string. The uncached version parsed a type and walked
	// metadata for every candidate, and substituteBound runs per child per
	// materialised node — putting an allocating parse on the expansion hot path
	// took the spec-mapping stage from 2m38 to 7m45 on gitea. Distinct type
	// strings are a few thousand; nodes are millions.
	if v, ok := t.funcTypes[ts]; ok {
		return v
	}
	v := strings.HasPrefix(ts, "func(")
	if !v {
		if core := typemodel.Parse(ts).Core(); core != nil && core.Name != "" {
			if typ := typeByName(core.Pkg, core.Name, t.meta); typ != nil {
				v = strings.HasPrefix(getStringFromPool(t.meta, typ.Target), "func(")
			}
		}
	}
	if t.funcTypes == nil {
		t.funcTypes = map[string]bool{}
	}
	t.funcTypes[ts] = v
	return v
}

// internBoundArg returns ONE pointer per (invocation, parameter) for the value
// bound there.
//
// This is not an optimisation. A spec's identity compares its argument by
// POINTER (specIdentity), and `bound := edge.ParamArgMap[name]` copies — map
// values are not addressable — so building the argument twice yields two
// identities for one value. The prune's index would then enumerate one and the
// expansion would materialise the other, the reach lookup would miss, and the
// child would be pruned exactly as if it had never been enumerated. That is the
// shape that made the first attempt at this look correct and change nothing.
func (t *LazyTree) internBoundArg(inv *metadata.CallGraphEdge, name string) *metadata.CallArgument {
	if inv == nil {
		return nil
	}
	if t.boundArgs == nil {
		t.boundArgs = map[boundArgKey]*metadata.CallArgument{}
	}
	bk := boundArgKey{edge: inv, name: name}
	if arg, ok := t.boundArgs[bk]; ok {
		return arg
	}
	bound, ok := inv.ParamArgMap[name]
	if !ok {
		t.boundArgs[bk] = nil
		return nil
	}
	arg := handlerArgValue(&bound)
	// A local holding a closure is bound by NAME, and its own key has no calls,
	// so substituteBound would decline it and the handler's body would never
	// reach the route (issue #610). The binding call is made in the scope that
	// assigned the local, so that is where it resolves.
	if lit := closureAssignedTo(t.contextProvider(), inv, arg); lit != nil {
		arg = lit
	}
	t.boundArgs[bk] = arg
	return arg
}

// boundArgKey identifies a binding: which call, which parameter.
type boundArgKey struct {
	edge *metadata.CallGraphEdge
	name string
}

// boundSpecVariants lists every substitution this argument could take across
// the call sites of the function whose body writes it.
//
// The prune's reach index is built from PLANS, and a substituted child is an
// identity no plan lists — so without enumerating them here, canReachMatch
// answers with the zero value (false) and the barren-subtree prune skips every
// handler that arrived through a wrapper, which is exactly what it did
// (issue #466).
//
// Enumerating all bindings rather than one is what makes this sound at index
// time: the index is over content identities, not paths, and any of these
// bindings can be the one a given path carries.
func (t *LazyTree) boundSpecVariants(spec childSpec) []childSpec {
	if spec.arg == nil || spec.argEdge == nil {
		return nil
	}
	// A spread chain is replaced by its elements where they are known, and
	// keeps the parameter substitution below where they are not — so both are
	// identities the expansion can build.
	var out []childSpec
	if spec.arg == spreadArgOf(spec.argEdge) {
		out = t.spreadSpecVariants(spec)
	}
	handed := t.routeArg(spec.arg)
	param := spec.arg
	if handed {
		param = passedName(param)
	}
	if param == nil || param.GetKind() != metadata.KindIdent {
		return out
	}
	name := param.GetName()
	if name == "" {
		return out
	}
	// The argument is written in the body of the function that makes this call,
	// so its bindings are on the edges INTO that function.
	enclosing := spec.argEdge.Caller.BaseID()
	if enclosing == "" {
		return out
	}
	// Deduplicated on the FULL identity, not the key: two call sites binding
	// values that render the same ID still intern to different pointers, and
	// specIdentity compares the argument by pointer — so keying on the key
	// alone would drop a variant the expansion can build, which is precisely
	// the miss this index exists to prevent.
	seen := map[planKey]bool{}
	add := func(sub childSpec, ok bool) {
		if !ok {
			return
		}
		id := specIdentity(sub)
		if seen[id] {
			return
		}
		seen[id] = true
		out = append(out, sub)
	}
	if param == spec.arg {
		for _, in := range t.meta.Callees[enclosing] {
			if _, ok := in.ParamArgMap[name]; ok {
				add(t.substituteBound(spec, in, name))
			}
		}
	}
	if handed {
		passed, own := t.passedInFront(spec, param)
		if own != nil {
			t.markRouteArg(own)
			add(t.substituteWith(spec, own))
		}
		if passed == nil {
			return out
		}
		for _, value := range t.handedValues(paramKey{fn: enclosing, name: passed.GetName()}) {
			t.markRouteArg(value)
			add(t.substituteWith(spec, value))
		}
	}
	return out
}

// GetChildren implements TrackerNodeInterface, expanding on first access.
// The expansion PLAN (which children exist, structurally) is memoized per
// content identity; only the per-path guards — cycle check, per-scope
// instance caps, node budget — and node allocation run per copy.
func (n *LazyNode) GetChildren() []TrackerNodeInterface {
	if n.expanded {
		return n.children
	}
	if run := n.tree.meta.Guard(); run.Stopped() {
		run.Abort("calls under " + n.tree.keyString(n.key))
	}
	// Two budgets, and which one applies depends on where this node sits. Above
	// every route registration the WIRING budget bounds the walk that finds them;
	// below one, that route's own allowance bounds its detail. Splitting them is
	// what makes truncation local instead of total (issue #264).
	if n.routeScope == 0 && n.tree.budgetExhausted() {
		n.tree.truncated = true
		if !n.tree.budgetWarned {
			n.tree.budgetWarned = true
			fmt.Fprintf(os.Stderr,
				"Warning: MaxNodesPerTree limit (%d) reached, truncating the walk that finds routes (first at %s)\n",
				n.tree.limits.MaxNodesPerTree, n.tree.keyString(n.key))
		}
		return nil // budget spent: further expansion yields leaves (cheap unwind)
	}
	if n.tree.routeBudgetExhausted(n.routeScope, n.viaVar) {
		n.tree.noteRouteTruncation(n.routeScope)
		return nil // this route is documented in less detail; the others are not affected
	}
	n.expanded = true

	// A registration opens its own scope, so everything it pulls in is charged
	// to that route. Resolved once here rather than per child.
	childScope := n.tree.scopeOf(n)

	scope := n.instanceScope()
	scopeCounts := countsIn(&n.tree.instanceCount, scope)
	plan := n.tree.planFor(n)
	if len(n.tree.argCutMatters) > 0 {
		n.tree.noteArgLimit(n.argOwnerEdge())
	}
	// Per-path too: edges bound beneath this copy of a returned producer only
	// when its ancestry is the invocation that returned it (issue #633).
	if extra := n.returnBoundSpecs(); len(extra) > 0 {
		plan = append(plan[:len(plan):len(plan)], extra...)
	}
	if extra := n.forwardedSpecs(); len(extra) > 0 {
		plan = append(plan[:len(plan):len(plan)], extra...)
	}
	// A chain spread into this call stands for its elements, bound by the call
	// that reached this frame — so the slice is replaced by them (issue #612).
	// They are appended last, and from spreadFrom on the plan holds values
	// already resolved in their own scope (spreadElementValue): an element
	// passed by the caller names the CALLER's variable, so binding it again
	// against this frame's parameters would swap in whatever a parameter of
	// the same name holds.
	var spread *metadata.CallArgument
	spreadFrom := len(plan)
	if extra := n.spreadSpecs(); len(extra) > 0 {
		spread = spreadArgOf(n.edge)
		plan = append(plan[:len(plan):len(plan)], extra...)
	}
	// The children slice is GROWN, not sized from the plan. Nearly every child a
	// plan lists is refused before it is built — by the barren-subtree prune,
	// the cycle guard, the per-scope instance cap — so sizing by len(plan)
	// reserved room for children that never arrive.
	//
	// Measured on gitea: 15,662,493 expansions reserved 143,364,946 slots and
	// used 15,684,231 of them, wasting 89%. 7,020,413 of those expansions keep
	// NO children at all, and each was reserving a slice for a whole plan.
	// Leaving it nil means they allocate nothing; append sizes the rest to what
	// they actually hold, and 91% of expansions hold two children or fewer.
	childCount, varCount := 0, 0
	framed := n.packageVarFramedHere()
	for i, spec := range plan {
		if spread != nil && spec.arg == spread && spec.argEdge == n.edge {
			continue
		}
		if spec.viaVariable && childScope == 0 && n.tree.terminalRouteMatch != nil {
			// Wiring: a route registered here on a router parameter would lose
			// the router's prefix, `/x` for `/pf/x`. Left out instead (golden
			// rule 7). A handler's body registers nothing, and is followed.
			// A tree that is only drawn is given no matcher and has no routes
			// to tell a handler by: it shows every call.
			continue
		}
		if spec.arg == nil && framed[spec.edge] {
			continue // listed beneath the variable's producer instead
		}
		// Per-path, because the plan cannot know it: a value forwarded through
		// this function's PARAMETER is bound by the call that reached it, and
		// that binding lives on this node's parent frame. Substituted here, so
		// the cycle guard, the prune and the instance caps all judge the child
		// that will actually be built (issue #466).
		if i < spreadFrom {
			spec = n.boundSpec(spec)
		}
		// Decided here, acted on once the child is known to be wanted: a function
		// with 600 calls that cannot reach a pattern has lost nothing (issue #1204).
		count := &childCount
		if n.countsAsVariable(spec) {
			count = &varCount
		}
		capped := spec.arg == nil && *count >= n.tree.limits.MaxChildrenPerNode
		if n.onPath(spec.keyID) {
			continue // cycle: this call is already on the current path
		}
		matches := n.tree.canReachMatch(spec)
		// A child built only so that a cut call below it can be reported adds
		// nothing to the document, and must take no other child's place.
		reportOnly := !matches && n.tree.canReachCut(spec)
		if !matches && !reportOnly {
			// Nothing below this child can match any pattern, on any path, so
			// the whole subtree would be built only to be walked and discarded
			// (issue #318). Skipped rather than built-and-ignored: it is 97.6%
			// of the nodes on a real service.
			continue
		}
		counts, viaVar := scopeCounts, n.viaVar || spec.arg == nil && spec.edge != nil && spec.edge.ThroughVariable
		if viaVar {
			counts = countsIn(&n.tree.instanceCountVar, scope)
		}
		// A link of a chain is listed by the function it is written in, and
		// again by each link before it: one statement, built once per link, and
		// each copy used up the route's share of the calls it ends in (issue
		// #1297). Where nothing is wired, the function's own listing is enough.
		if spec.arg == nil && spec.chainParented && scope != -1 && n.tree.wiresNothing != nil &&
			!n.tree.claimed[spec.edge] && !n.tree.argInstanceIDs[spec.key] && n.tree.wiresNothing(spec.edge) {
			continue
		}
		budget := n.tree.instanceBudget()
		if n.tree.isResponseCall(spec) {
			budget = n.tree.responseInstanceBudget()
		}
		// A recursive pass that reads the same under every call that leads to
		// it: one copy says everything, and the others would use up the
		// route's share of the calls it ends in (issue #1297). Nothing is lost,
		// so nothing is reported.
		repeat := spec.arg == nil && scope != -1 && n.tree.samePass != nil && n.tree.samePass(spec.edge)
		pass := passOf{spec.keyID, nil}
		if repeat {
			if pass.below = n.passScope(spec.edge); n.tree.passesRead[pass] {
				continue
			}
		}
		if counts[spec.keyID] >= budget {
			n.tree.watch(spec.edge, watchedCut)
			// Diamond inside this scope: stop materializing further copies.
			// Reusing an existing instance instead would make the tree cyclic
			// (consumers of a memoized subtree could reach themselves), so the
			// bound is a skip — the role the eager per-ID recursion cap plays.
			if !capped && !reportOnly {
				n.tree.noteInstanceTruncation(scope, childScope, spec.key, budget)
			}
			continue
		}
		if capped && !reportOnly {
			// Below a route, what is left out is mostly a detail that the calls
			// before it gave already: 600 writes are one response. Routes can be
			// registered there too: net/http's Handle is a route, and the
			// sub-router it mounts is built below it.
			n.noteChildLimit(spec.edge, childScope != 0)
			continue
		}
		child := n.tree.newNode()
		child.tree = n.tree
		child.key = spec.keyID
		child.parent = n
		child.edge = spec.edge
		n.tree.watch(spec.edge, watchedBuilt)
		child.routeScope = childScope
		child.viaVar = viaVar
		if spec.arg != nil {
			child.edge = spec.argEdge
			child.arg = spec.arg
			child.argType = spec.argType
			child.isArgument = true
		} else {
			if spec.chainParented && n.parent != nil {
				child.parent = n.parent
			}
			if !reportOnly {
				*count++
			}
		}
		counts[spec.keyID]++
		if repeat {
			if n.tree.passesRead == nil {
				n.tree.passesRead = map[passOf]bool{}
			}
			n.tree.passesRead[pass] = true
		}
		// Two different quantities, deliberately kept apart (issue #247).
		//
		// nodesMaterialized is the WORK: one node per path a call is reached along,
		// which is what costs time and memory. nodesBuilt is what the budget
		// bounds — distinct callee keys — and the two differ by more than an order
		// of magnitude: a 246-route service builds 208,394 nodes across 20,198
		// keys.
		//
		// The budget stays on keys because switching it to nodes, though truthful,
		// starves route discovery: a global budget is spent depth-first on whatever
		// is expanded first, and on gitea that is modules/setting and modules/log.
		// Measured, gitea documents 900 paths at a raised KEY budget and 1 path at
		// a node budget of fifteen million. The unit is the real problem and it is
		// #224; what this counter can honestly do meanwhile is report the work
		// instead of hiding it.
		n.tree.nodesMaterialized++
		if childScope > 0 && viaVar {
			if n.tree.routeScopeVarNodes == nil {
				n.tree.routeScopeVarNodes = map[int32]int{}
			}
			n.tree.routeScopeVarNodes[childScope]++
		} else if childScope > 0 && int(childScope) < len(n.tree.routeScopeNodes) {
			n.tree.routeScopeNodes[childScope]++
		}
		n.tree.countKey(spec.key, childScope)
		n.children = append(n.children, child)
	}
	return n.children
}

// nodeSlabChunk is how many nodes are carved at once. Large enough that the
// allocation is rare, small enough that a tree which stops early has not
// reserved much it will never use.
const nodeSlabChunk = 4096

// newNode returns a zeroed node from the current slab, carving a new one when
// the current is spent. The returned pointer is stable: a slab is never grown in
// place (append would copy and invalidate every pointer already handed out), it
// is replaced.
func (t *LazyTree) newNode() *LazyNode {
	if len(t.nodeSlab) == 0 {
		t.nodeSlab = make([]LazyNode, nodeSlabChunk)
	}
	node := &t.nodeSlab[0]
	t.nodeSlab = t.nodeSlab[1:]
	return node
}

// internKey returns the handle for a node key, assigning one on first sight.
func (t *LazyTree) internKey(s string) int32 {
	if id, ok := t.keyIDs[s]; ok {
		return id
	}
	if t.keyIDs == nil {
		t.keyIDs = map[string]int32{}
	}
	id := int32(len(t.keyStrings))
	t.keyStrings = append(t.keyStrings, s)
	t.keyIDs[s] = id
	return id
}

// keyString resolves a handle back to the key it stands for. The zero handle is
// a real key (the first interned), so an unset key is not representable here —
// every node is given one at construction.
func (t *LazyTree) keyString(id int32) string {
	if id < 0 || int(id) >= len(t.keyStrings) {
		return ""
	}
	return t.keyStrings[id]
}

// planFor returns (building on first use) the memoized expansion plan for
// the node's content identity.
func (t *LazyTree) planFor(n *LazyNode) []childSpec {
	pk := planKey{key: n.key, edge: n.edge, arg: n.arg, isArg: n.isArgument}
	if plan, ok := t.plans[pk]; ok {
		return plan
	}
	plan := t.buildPlan(n)
	if t.plans == nil {
		t.plans = map[planKey][]childSpec{}
	}
	t.plans[pk] = plan
	return plan
}

// argOwnerEdge is the call whose arguments are this node's argument children;
// buildPlan says which one that is.
func (n *LazyNode) argOwnerEdge() *metadata.CallGraphEdge {
	if !n.isArgument {
		return n.edge
	}
	if n.argType == ArgTypeFunctionCall && n.arg != nil {
		return n.arg.Edge
	}
	return nil
}

// argSpec is the child an argument of a call expands to; ok is false for one
// that is never a child.
func (t *LazyTree) argSpec(ownerEdge *metadata.CallGraphEdge, arg *metadata.CallArgument) (childSpec, bool) {
	argID := arg.ID()
	if argID == "" || arg.GetName() == "nil" ||
		ownerEdge.Caller.ID() == metadata.StripToBase(argID) || ownerEdge.Callee.ID() == argID {
		return childSpec{}, false
	}
	argType := classifyArgument(arg)
	argEdge := ownerEdge
	if argType == ArgTypeFunctionCall && arg.Edge != nil {
		argEdge = arg.Edge
	}
	argKey := strings.TrimPrefix(argID, "*")
	return childSpec{
		key:     argKey,
		keyID:   t.internKey(argKey),
		arg:     arg,
		argEdge: argEdge,
		argType: argType,
	}, true
}

// recordCutArgs keeps what a call passes past MaxArgsPerFunction, for
// buildReachIndex to judge. A plan is built once per identity, and a call can
// have more than one.
func (t *LazyTree) recordCutArgs(edge *metadata.CallGraphEdge, args []*metadata.CallArgument) {
	if _, ok := t.cutArgs[edge]; ok {
		return
	}
	specs := make([]childSpec, 0, len(args))
	for _, arg := range args {
		if spec, ok := t.argSpec(edge, arg); ok {
			specs = append(specs, spec)
		}
	}
	if t.cutArgs == nil {
		t.cutArgs = map[*metadata.CallGraphEdge][]childSpec{}
	}
	t.cutArgs[edge] = specs
	t.cutArgEdges = append(t.cutArgEdges, edge)
}

// buildPlan computes a node's structural children: argument specs for the
// call that produced it, then callee specs from the function's own calls and
// every query-time relation (implementer fan-out, method-value and producer
// resolution, chains, receiver claims). Nothing here may depend on the
// node's parent — per-path concerns live in GetChildren.
func (t *LazyTree) buildPlan(n *LazyNode) []childSpec {
	t.buildRelations()
	if n.isArgument && t.frameArgs[n.arg] {
		return nil // an invocation frame: its children are per path (forwardedSpecs)
	}
	meta := t.meta
	var plan []childSpec

	// Argument children. For a call node, the arguments of the call that
	// produced it (n.edge.Args); for an argument node, only the argument's
	// OWN edge (a function-call argument's nested call) — never the parent
	// edge it carries for context, or a literal argument would re-expand its
	// parent's args and reproduce itself forever.
	if ownerEdge := n.argOwnerEdge(); ownerEdge != nil {
		read := min(len(ownerEdge.Args), max(t.limits.MaxArgsPerFunction, 0))
		for _, arg := range ownerEdge.Args[:read] {
			if spec, ok := t.argSpec(ownerEdge, arg); ok {
				plan = append(plan, spec)
			}
		}
		if read < len(ownerEdge.Args) {
			t.recordCutArgs(ownerEdge, ownerEdge.Args[read:])
		}
	}

	// Callee children: the function's own calls, then relation-derived ones.
	// calleeStart marks where they begin, so orderTowardRoutes can reorder them
	// without disturbing the argument children ahead of them (issue #264).
	calleeStart := len(plan)
	added := map[string]bool{}
	appendCalleeOpts := func(edge *metadata.CallGraphEdge, chainParented, genericFilter bool) {
		calleeID := strings.TrimPrefix(edge.Callee.ID(), "*")
		if added[calleeID] {
			return
		}
		// Same generics-instance filter as the eager tree's direct-callee
		// loop: skip instantiations whose type arguments aren't bound in
		// this node's context. ParentFunctions (closure-body) edges skip the
		// filter — as in the eager build — because a generic factory's
		// closure calls carry SYMBOLIC bindings (DecodeJSON[TData=TRequest])
		// that resolve through the ancestor chain, not concrete ones.
		//
		// A call that is given type arguments of its own is kept as written, and
		// its copies for the instances of its caller are not: what `dec[T=T]` gives
		// under `body[T=Item]` is read off the call that led here (givens). The
		// filter would skip it, and all that is behind it (issue #1150).
		if genericFilter {
			if edge.InstanceOf != nil && len(edge.InstanceOf.TypeParamMap) > 0 {
				return
			}
			if edge.InstanceOf != nil || len(edge.TypeParamMap) == 0 {
				calleeTypes := t.genericTypesOf(calleeID)
				if len(calleeTypes) > 0 && !metadata.IsSubset(t.genericTypesOf(t.keyString(n.key)), calleeTypes) {
					return
				}
			}
		}
		added[calleeID] = true
		plan = append(plan, childSpec{key: calleeID, keyID: t.internKey(calleeID), edge: edge, chainParented: chainParented})
	}
	appendCallee := func(edge *metadata.CallGraphEdge, chainParented bool) {
		appendCalleeOpts(edge, chainParented, true)
	}
	// A helper's calls on a parameter that THIS call site bound to a producer
	// hang under that producer instead (see boundAt); every other call site of
	// the helper keeps them.
	boundHere := t.boundAt[t.keyString(n.key)]
	expandBound := func(key string, bound map[*metadata.CallGraphEdge]bool) {
		edges := t.edgesFor(key)
		for _, edge := range edges {
			if bound[edge] {
				continue
			}
			appendCallee(edge, false)
		}
		// No direct calls: follow into func literals defined in the function
		// (a factory's returned closure) via ParentFunctions, mirroring the
		// eager build's closure attachment (which applies no generics filter).
		if len(edges) == 0 {
			for _, edge := range meta.ParentFunctions[key] {
				appendCalleeOpts(edge, false, false)
			}
		}
	}
	expandKey := func(key string) { expandBound(key, boundHere) }
	callEdge := n.edge
	if n.isArgument && n.arg != nil && n.arg.GetKind() == metadata.KindCall {
		callEdge = n.arg.Edge
	}
	if callEdge != nil && callEdge.CalleeVariable {
		if targetKey := t.calleeVariableTargetKey(callEdge); targetKey != "" {
			from := len(plan)
			expandKey(targetKey)
			// `create := create` names the function it holds, and binds it.
			if targetKey != metadata.StripToBase(callEdge.Callee.ID()) {
				for i := range plan[from:] {
					plan[from+i].viaVariable = true
				}
			}
		}
	} else if !n.isArgument || !namesVariable(n.arg) {
		expandKey(metadata.StripToBase(t.keyString(n.key)))
	}
	// Interface-method callee (module.RegisterRoutes(...) where module is an
	// interface): fan out into the concrete implementers' method bodies —
	// the eager build's ImplementedBy attachment. Without this, dispatch on
	// an interface value (e.g. captured by a functional-options closure) is
	// a dead end, since the interface method itself has no body.
	if n.edge != nil {
		calleeRecv := strings.TrimPrefix(getString(meta, n.edge.Callee.RecvType), "*")
		if calleeRecv != "" {
			calleePkg := getString(meta, n.edge.Callee.Pkg)
			calleeName := getString(meta, n.edge.Callee.Name)
			for _, implKey := range t.implementerKeys(calleePkg, calleeRecv, calleeName) {
				expandKey(implKey)
			}
		}
		// Func-typed field callee (c.Action() on a cli.Command): the field is a
		// dispatch point just like an interface method, and the functions
		// recorded for it are the bodies to follow (issue #143). Without this,
		// the whole registration subtree behind a CLI dispatcher is unreachable.
		for _, fnKey := range t.funcFieldImpls.keysFor(meta, n.edge) {
			expandKey(fnKey)
		}
	}
	// Method-value handler (g.GET("/", h.GetUsers)): the argument is a
	// selector whose body lives under the method's own base ID
	// (pkg.recvType.name), not under the argument's key — resolve it so the
	// handler body (responses, params) is reachable from the route node.
	for _, methodKey := range n.methodBaseKeys() {
		expandKey(methodKey)
	}
	// Function a constructor returns by name (`func newShow() http.HandlerFunc {
	// return show }`): the constructor's body does not lead to it (issue #1148).
	if n.isArgument && n.arg != nil && n.arg.GetKind() == metadata.KindCall && n.arg.Edge != nil {
		if !n.arg.Edge.CalleeVariable || t.calleeVariableTargetKey(n.arg.Edge) == metadata.StripToBase(n.arg.Edge.Callee.ID()) {
			for _, key := range t.returnedFunctionKeys(&n.arg.Edge.Callee, 0) {
				expandKey(key)
			}
		}
	}
	// Converted function (`http.HandlerFunc(getItem)`): the conversion names a
	// TYPE, which has no body, so without this the function it converts is a dead
	// end — its parameters, request body and responses never reach the route.
	// Invisible on a direct registration, where the route's own argument node
	// carries the function; it bites when the conversion sits inside another call,
	// which is exactly the middleware shape `mw(http.HandlerFunc(h))` (issue #364).
	for _, key := range n.convertedValueKeys() {
		expandKey(key)
	}
	// Handler *value* (r.Method(GET, "/health", deps.Health) / mux.Handle("/x", h)):
	// the argument names no method at all, so the framework's handler-interface
	// method supplies it — otherwise the handler body is unreachable (issue #204).
	for _, methodKey := range n.handlerValueKeys() {
		expandKey(methodKey)
	}
	// Closure held in a local (`h := func(…){…}; r.GET("/x", h)`): the ident's
	// own key has no calls, the literal's does — the same key an inline
	// literal argument expands (issue #610).
	if key := n.closureValueKey(); key != "" {
		expandKey(key)
	}
	// Variable/field argument (router.Mount("/cart", r.cartRouter) or
	// Mount("/x", subRouter)): the producer subtree — the registrations
	// claimed under the router that was stored into the variable/field —
	// becomes this argument's children, so the mount prefix applies to them.
	//
	// A helper's binding argument is itself a frame (see bindingFrames): it
	// carries its own helper's registrations, and listing every other call
	// site's frame under it would nest the frames into one another.
	ownFrame := n.isArgument && (len(t.paramEdgesAt[n.arg]) > 0 || len(t.forwardSpecs[n.arg]) > 0)
	var frames []childSpec
	producers := n.argProducerIDs()
	if ownFrame && n.edge != nil && t.argWritesOf(*n.arg, n.edge)[0] != nil {
		// The frame hangs under each group the variable may hold, and lists what
		// belongs to all of them: the calls of one would land under the others.
		producers = nil
	}
	for i, producerID := range producers {
		if edges := t.receiverChildren[producerID]; len(edges) > 0 {
			keyID, interned := t.keyIDs[producerID]
			for _, edge := range edges {
				if interned && t.framedApart(edge, keyID) {
					continue
				}
				appendCallee(edge, false)
			}
		}
		// Only the variable's own producer, which comes first: the rest are the
		// values that producer was given, and `pkgH = drop(w)` registers what
		// drop returns, not w.
		if i == 0 {
			if edge := n.externalProducerEdge(producerID); edge != nil {
				appendCallee(edge, false)
			}
			if rel := t.producerLink[producerID]; n.arg != nil && rel != nil && rel.Edge != nil &&
				producedByOwnWrite(meta, rel) && n.producerMayReach(rel) {
				slot := rel.Assignment.ReturnIndex
				if at, known := t.producerSlot[producerVar{producerID, n.arg.GetName()}]; known {
					slot = at // `first, second := pair()`: one call, two variables
				}
				for _, key := range t.returnedFunctionKeys(&rel.Edge.Callee, slot) {
					expandKey(key)
				}
			}
		}
		if !ownFrame {
			frames = append(frames, t.bindingFrames[producerID]...)
		}
		// The producer's body as its call node lists it: the calls that
		// call site's bindings moved under the producers they were passed
		// hang there, with that invocation's arguments, not here, where no
		// invocation binds them. `gc := dirAt(gt, "/c"); reg(gc)` beside a
		// second dirAt call listed dirAt's moved Group under reg's argument,
		// reading `at` from neither call (issue #760).
		expandBound(metadata.StripToBase(producerID), t.boundAt[producerID])
	}
	if n.isArgument {
		for _, edge := range t.paramEdgesAt[n.arg] {
			appendCallee(edge, false)
		}
	}
	// Chain children are listed under this node (so matchers see
	// `.Methods("GET")` on the route call, or `.Use(mw)` on a group) but
	// parented at the call-site scope — processChainRelationships' rule.
	for _, edge := range t.chainChildren[t.keyString(n.key)] {
		appendCallee(edge, true)
	}
	// A copy every call site moving it framed apart stands for none of them
	// (see noteMoved): the frames below carry it instead.
	for _, edge := range t.receiverChildren[t.keyString(n.key)] {
		if t.framedApart(edge, n.key) {
			continue
		}
		appendCallee(edge, false)
	}
	frames = append(frames, t.bindingFrames[t.keyString(n.key)]...)

	// Spend the budget on routing code first — see orderTowardRoutes.
	t.orderTowardRoutes(plan, calleeStart)
	// Frames are argument children and join them at the front, where
	// orderTowardRoutes leaves arguments: each leads to a registration by
	// construction, and the reach set, keyed by callee, would not know it.
	return slices.Insert(plan, calleeStart, frames...)
}

// namesVariable reports whether arg names a local or a parameter. Its key is
// `pkg.name` like a declared function's, so expanding it read the body of a
// function that only shares the name (issue #874). What the variable holds is
// reached through its producers and bindings.
func namesVariable(arg *metadata.CallArgument) bool {
	return arg != nil && arg.GetKind() == metadata.KindIdent && (arg.Local || arg.Param)
}

// methodBaseKeys resolves a method-referencing argument to the base ID(s) of
// the method it points at, so expansion can follow into its body:
//
//   - method value:   g.GET("/", h.GetUsers)   — the arg IS a selector;
//   - handler factory: g.POST("/x", h.Create()) — the arg is a CALL whose Fun
//     is a selector; the body lives in the closure the method returns, which
//     the ParentFunctions fallback in expandKey then reaches.
//
// Interface receivers fan out to their recorded implementers in either form.
func (n *LazyNode) methodBaseKeys() []string {
	arg := n.arg
	if !n.isArgument || arg == nil {
		return nil
	}
	if arg.GetKind() == metadata.KindCall && arg.Fun != nil && arg.Fun.GetKind() == metadata.KindSelector {
		arg = arg.Fun
	}
	pkg, recv, selName := selectedMethod(arg)
	if selName == "" {
		return nil
	}
	keys := []string{pkg + "." + metadata.DeclaredReceiver(recv) + "." + selName}
	// Interface receiver: fan out to every implementer's method, mirroring
	// the eager build's ImplementedBy attachment.
	keys = append(keys, n.tree.implementerKeys(pkg, recv, selName)...)
	return keys
}

// selectedMethod returns the method a selector names on a value — its package,
// its receiver type without the pointer, and its name — or an empty name when
// arg is no such selector (`pkg.Func` has no receiver).
func selectedMethod(arg *metadata.CallArgument) (pkg, recv, name string) {
	if arg.GetKind() != metadata.KindSelector || arg.Sel == nil {
		return "", "", ""
	}
	pkg, name = arg.Sel.GetPkg(), arg.Sel.GetName()
	if name == "" || pkg == "" {
		return "", "", ""
	}
	if arg.ReceiverType != nil {
		recv = arg.ReceiverType.GetName()
	} else if arg.X != nil && arg.X.Type != -1 {
		recv = arg.X.GetType()
	}
	recv = strings.TrimPrefix(recv, "*")
	recv = strings.TrimPrefix(recv, pkg+".")
	recv = strings.TrimPrefix(recv, "*")
	if recv == "" {
		return "", "", ""
	}
	return pkg, recv, name
}

// convertedValueKeys resolves a type-conversion argument to the base ID of what
// it converts, when that is something with a body to expand.
//
// `http.HandlerFunc(getItem)` is a conversion: its own key names the TYPE, and a
// type has no calls, so expansion stops there. What the tracker should follow is
// getItem. Only an ident, a selector or a function literal is unwrapped — the
// same shapes handlerArgValue peels for the route's identity — and the key is
// used exactly like any other: a conversion of a non-function (`[]byte(payload)`)
// yields a key with no edges, so it expands to nothing rather than to something
// wrong.
func (n *LazyNode) convertedValueKeys() []string {
	if !n.isArgument || n.arg == nil || n.arg.GetKind() != metadata.KindTypeConversion || len(n.arg.Args) != 1 {
		return nil
	}
	inner := n.arg.Args[0]
	if inner == nil {
		return nil
	}
	switch inner.GetKind() {
	case metadata.KindIdent, metadata.KindSelector, metadata.KindFuncLit:
	default:
		return nil
	}
	if namesVariable(inner) {
		return nil
	}
	id := strings.TrimPrefix(inner.ID(), "*")
	if id == "" {
		return nil
	}
	return []string{metadata.StripToBase(id)}
}

// handlerValueKeys resolves an argument that is a handler *value* — a variable
// or struct field holding something the framework invokes through an interface
// method — to the base ID(s) of that method's body (issue #204).
//
// This is the shape methodBaseKeys cannot serve: `r.Method(GET, "/health",
// deps.Health)` and `mux.Handle("/x", h)` name no method anywhere in the
// registration, so there is no selector to resolve. The method name comes from
// the framework config (FrameworkConfig.HandlerInterfaceMethods), never from a
// hardcoded "ServeHTTP" — frameworks whose handlers are func types declare none
// and get no keys.
//
// Resolution is honest in both directions: a concrete type contributes a key
// only for a handler method it actually declares, and an interface-typed value
// is narrowed to the values it may hold at the call (handlerValueMethodKeys).
// Where those are not known it fans out to its recorded implementers (the same
// ImplementedBy index the method-call paths use): an implementer's body may
// register routes nothing else reaches, and the extractor, which knows the
// path, decides which of the bodies a route documents (handlerSelection). A
// value whose type declares no configured handler method yields nothing.
func (n *LazyNode) handlerValueKeys() []string {
	if !n.isArgument || n.arg == nil || len(n.tree.handlerMethods) == 0 {
		return nil
	}
	_, reaches := handlerValueMethodKeys(n.tree.meta, n.tree.contextProvider(), n.tree.handlerMethods, n.edge, nil, n.arg)
	return reaches
}

// closureValueKey resolves an ident argument that holds a function literal to
// the literal's base ID, whose calls are the closure body. closureAssignedTo
// decides, so the body walked here is the one the route is attributed to.
//
// Keyed on the argument's KIND, not its classification: an ident of func type
// classifies as ArgTypeFunctionCall, the class an inline literal has too.
//
// A conversion of the ident (`http.HandlerFunc(h)`) is looked through, as
// convertedValueKeys does for a named function: the conversion's own key names
// a type and the ident's names a variable, and neither has a body (CodeRabbit
// review on PR #616). The route identity already peels it (handlerArgValue).
// calleeVariableTargetKey resolves a call through a local variable or parameter
// (CalleeVariable) when the variable's dominating assignment at the call site
// pins down a single declared function (e.g. create := create; create(w, r)).
// Unknown targets (map lookups, parameters, branched writes) return "" so a
// same-named package function is not expanded by accident.
func (t *LazyTree) calleeVariableTargetKey(edge *metadata.CallGraphEdge) string {
	if edge == nil || !edge.CalleeVariable {
		return ""
	}
	name := getString(t.meta, edge.Callee.Name)
	val, _ := localAt(t.contextProvider(), edge, name, callPoint(edge))
	if val == nil {
		return ""
	}
	if val.GetKind() == metadata.KindIdent && !namesVariable(val) {
		return metadata.StripToBase(strings.TrimPrefix(val.ID(), "*"))
	}
	return ""
}

func (n *LazyNode) closureValueKey() string {
	if !n.isArgument || n.arg == nil {
		return ""
	}
	arg := n.arg
	if arg.GetKind() == metadata.KindTypeConversion && len(arg.Args) == 1 && arg.Args[0] != nil {
		arg = arg.Args[0]
	}
	if arg.GetKind() != metadata.KindIdent {
		return ""
	}
	lit := closureAssignedTo(n.tree.contextProvider(), n.edge, arg)
	if lit == nil {
		return ""
	}
	return metadata.StripToBase(strings.TrimPrefix(lit.ID(), "*"))
}

// contextProvider returns the tree's provider for the spec layer's assignment
// lookups, building it on first use.
func (t *LazyTree) contextProvider() *ContextProviderImpl {
	if t.cp == nil {
		t.cp = NewContextProvider(t.meta)
	}
	return t.cp
}

// argProducerIDs resolves a variable or struct-field argument to the callee
// IDs that produced its value, using the eager processArguments' exact key
// composition (CallArgToString + TraceVariableOrigin + assignmentKey with
// the parent-type container for selectors). This is what lets a mounted
// router arrive through `r.Mount("/cart", r.cartRouter)` (field, functional
// options) or `r.Mount("/x", subRouter)` (plain variable).
func (n *LazyNode) argProducerIDs() []string {
	if ids := n.scopeArgProducerIDs(); ids != nil {
		return ids
	}
	return n.packageVarArgProducerIDs()
}

// externalProducerEdge returns the call that produced a route registration's
// variable argument when that call is to a function outside the analysed
// packages, and nil otherwise.
//
// `h := websocket.New(echo); app.Get("/ws", h)` resolves h to its producer, but
// what the producer contributes is its body and the calls claimed under it, and
// a library function has neither. The call itself is still a fact a matcher
// reads (fiber's websocket.New is an upgrade), and the inline
// `app.Get("/ws", websocket.New(echo))` has it as the argument's own node, so
// without it the variable form documented a plain route (issue #895). A
// producer in the module needs nothing more: its body already is the subtree.
//
// Only an argument of a registration, like the handlers handed down to one
// (routeArg): every other variable whose producer is a library call — a
// database handle, a parsed query value — would otherwise repeat that call
// beneath each use.
func (n *LazyNode) externalProducerEdge(producerID string) *metadata.CallGraphEdge {
	if !n.isArgument || !n.tree.routeArg(n.arg) {
		return nil
	}
	rel := n.tree.producerLink[producerID]
	if rel == nil || rel.Edge == nil {
		return nil
	}
	if _, analysed := n.tree.meta.Packages[getString(n.tree.meta, rel.Edge.Callee.Pkg)]; analysed {
		return nil
	}
	if !producedByOwnWrite(n.tree.meta, rel) || !n.producerMayReach(rel) {
		return nil
	}
	// The call that made the value is a whole chain, listed beneath its first
	// call: `lib.New(h).Build()` holds the handler New was given.
	if root := n.tree.chainRoot(rel.Edge, n.tree.meta.Callers[rel.Edge.Caller.BaseID()]); root != nil {
		return root
	}
	return rel.Edge
}

// producedByOwnWrite reports whether rel's call is written in rel's own
// assignment. A link can pair a variable's last write with a call of an earlier
// one: in `h := http.TimeoutHandler(…); h = http.HandlerFunc(two)` the
// conversion is no call, so the link holds the second write and TimeoutHandler,
// and that the second write reaches the route says nothing about the call.
func producedByOwnWrite(meta *metadata.Metadata, rel *metadata.AssignmentLink) bool {
	if rel.Assignment == nil {
		return false
	}
	return callsInWrites([]*metadata.AssignmentLink{rel})[getString(meta, rel.Edge.Position)] == rel
}

// producerMayReach reports whether rel's write can be the argument's value at
// the registration. Where the write and the registration share a function, the
// write must certainly reach it: `h := websocket.New(echo); h = listItems;
// app.Get("/x", h)` registers listItems, and the assignment index, which keeps
// only calls, still names websocket.New for h. A write in another function (a
// package variable set in init) is not placed against the registration.
func (n *LazyNode) producerMayReach(rel *metadata.AssignmentLink) bool {
	meta := n.tree.meta
	if n.edge == nil || n.arg.GetKind() != metadata.KindIdent ||
		getString(meta, rel.Edge.Caller.Name) != getString(meta, n.edge.Caller.Name) ||
		getString(meta, rel.Edge.Caller.Pkg) != getString(meta, n.edge.Caller.Pkg) {
		return true
	}
	rels := []*metadata.AssignmentLink{rel}
	flow := n.tree.contextProvider().controlFlow()
	return len(reachingLinks(meta, flow, n.edge, n.arg.GetName(), rels, callsInWrites(rels))) == 1
}

// scopeArgProducerIDs is argProducerIDs through the assignment index, keyed by
// the enclosing function or the selector's container type.
func (n *LazyNode) scopeArgProducerIDs() []string {
	if n.isArgument && n.arg != nil && n.edge != nil && n.arg.GetKind() == metadata.KindIdent {
		if rel := n.tree.argWrite[argSite{n.edge, n.arg.GetName()}]; rel != nil {
			return n.tree.withArgProducers(producerKeyOf(rel))
		}
	}
	akey, ok := n.scopeArgKey()
	if !ok {
		return nil
	}
	return n.tree.producersFor(akey)
}

// argReturnSlot is the result index the argument's value takes from the call
// that produced it, and whether that call yields several values: (1, true)
// for `s` in `_, s := Second()`, (0, false) for a single-result producer or an
// argument with none.
func (n *LazyNode) argReturnSlot() (int, bool) {
	akey, ok := n.scopeArgKey()
	if !ok {
		return 0, false
	}
	slot, tuple := n.tree.assignSlot[akey]
	return slot, tuple
}

// scopeArgKey returns the assignment-index key a variable or field argument
// resolves through, and false when the index holds none for it.
func (n *LazyNode) scopeArgKey() (assignmentKey, bool) {
	arg := n.arg
	if !n.isArgument || arg == nil || n.edge == nil {
		return assignmentKey{}, false
	}
	meta := n.tree.meta
	callerName := getString(meta, n.edge.Caller.Name)
	callerPkg := getString(meta, n.edge.Caller.Pkg)
	indexed := func(akey assignmentKey) (assignmentKey, bool) {
		_, ok := n.tree.assignIndex[akey]
		return akey, ok
	}

	switch {
	case n.argType == ArgTypeSelector && arg.X != nil:
		varName := metadata.CallArgToString(arg)
		baseVar, originPkg, _ := n.tree.traceOrigin(varName, callerName, callerPkg)
		parentType := arg.X.GetType()
		// Nested selector (obj.field.sub): the base variable's type wins —
		// same rule as the eager selector branch.
		if arg.X.GetKind() == metadata.KindSelector && arg.X.X != nil && arg.X.Sel != nil &&
			arg.X.Sel.GetKind() == metadata.KindIdent {
			parentType = arg.X.X.GetType()
		}
		akey := assignmentKey{Name: baseVar, Pkg: originPkg, Type: arg.GetType(), Container: callerName}
		if parentType != "" {
			akey.Container = parentType
		}
		return indexed(akey)

	case n.argType == ArgTypeVariable:
		varName := metadata.CallArgToString(arg)
		originVar, originPkg, _ := n.tree.traceOrigin(varName, callerName, callerPkg)
		if akey, ok := indexed(assignmentKey{
			Name: originVar, Pkg: originPkg, Type: arg.GetType(), Container: callerName,
		}); ok || (originVar == varName && originPkg == callerPkg) {
			return akey, ok
		}
		// The trace followed the variable INTO the function that produced it
		// (`api := APIRoutes()` traces to APIRoutes' own `m`), whose name no
		// longer belongs to this scope, so the lookup above found nothing. The
		// name alone does not say the trace stayed here: a factory in another
		// package may return a local of the same name (`api :=
		// routes.APIRoutes()` tracing to routes' own `api`), so only the same
		// name in the caller's own package means there is nothing to fall back
		// to. The
		// variable's own assignment here is still its producer — the same call
		// the inline form `Mount("/x", APIRoutes())` expands — and without it
		// a router assigned first and mounted second lost its prefix (#611).
		return indexed(assignmentKey{
			Name: varName, Pkg: callerPkg, Type: arg.GetType(), Container: callerName,
		})
	}
	return assignmentKey{}, false
}

// producersFor resolves an assignment key to its producer plus, when the
// producer is an option/builder call, the producers of that call's own
// arguments (the actually-stored values).
func (t *LazyTree) producersFor(akey assignmentKey) []string {
	producer, ok := t.assignIndex[akey]
	if !ok {
		return nil
	}
	if stored, ok := t.storedProducers[akey]; ok {
		return t.withArgProducers(stored...)
	}
	return t.withArgProducers(producer)
}

// withArgProducers returns producers followed by the producers of the values they
// were given, transitively. appendArgProducers already descends a call nested
// in the producing expression; a local in it stops at that local's own
// producer, whose arguments are recorded under it in turn, so they are
// followed here: `stripped := http.StripPrefix("/api", api); h :=
// logMW(stripped)` stores api two producers down, exactly where the inline
// `logMW(http.StripPrefix("/api", api))` stores it (issue #734). The direct
// arguments come first, as recorded; a producer met again further down — a
// local wrapped through itself — is not followed twice.
func (t *LazyTree) withArgProducers(producers ...string) []string {
	out := append([]string{}, producers...)
	for _, p := range producers {
		out = append(out, t.producerArgs[p]...)
	}
	if len(out) == len(producers) {
		return out
	}
	seen := make(map[string]bool, len(out))
	for _, p := range out {
		seen[p] = true
	}
	for i := len(producers); i < len(out); i++ {
		for _, p := range t.producerArgs[out[i]] {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

// implementerKeys returns "implPkg.ImplType.method" for every recorded
// implementer when (pkg, recv) names an interface type; nil otherwise.
func (t *LazyTree) implementerKeys(pkg, recv, method string) []string {
	return implementerKeysOf(t.meta, pkg, recv, method)
}

// implementerKeysOf is implementerKeys for callers holding only the metadata:
// the extractor asks it whether an interface call dispatches into a frame.
func implementerKeysOf(meta *metadata.Metadata, pkg, recv, method string) []string {
	p, ok := meta.Packages[pkg]
	if !ok {
		return nil
	}
	fileNames := make([]string, 0, len(p.Files))
	for name := range p.Files {
		fileNames = append(fileNames, name)
	}
	sort.Strings(fileNames)
	var out []string
	for _, name := range fileNames {
		typ, ok := p.Files[name].Types[recv]
		if !ok || getString(meta, typ.Kind) != "interface" {
			continue
		}
		for _, implIdx := range typ.ImplementedBy {
			impl := getString(meta, implIdx) // "import/path.Type"
			if impl != "" {
				out = append(out, impl+"."+method)
			}
		}
	}
	return out
}

// isResponseCall reports whether a child is a call a response pattern is
// looking for.
func (t *LazyTree) isResponseCall(spec childSpec) bool {
	return t.responseCallMatch != nil && spec.edge != nil && t.responseCallMatch(spec.edge)
}

// responseInstanceBudget is the cap in force for a call a response pattern is
// looking for: its own number, not the general one.
func (t *LazyTree) responseInstanceBudget() int {
	if t.limits.MaxResponseInstancesPerKey > 0 {
		return t.limits.MaxResponseInstancesPerKey
	}
	return DefaultMaxResponseInstancesPerKey
}

// DefaultMaxResponseInstancesPerKey bounds copies of a call a RESPONSE pattern
// is looking for, separately from the general cap above.
//
// One number was doing two jobs (issue #224). The general cap exists to bound
// call diamonds, where every extra copy buys nothing, and it cannot tell such a
// diamond from the one path that carries a route's response type: both are
// copies of the same callee key inside one scope. So on a service whose
// handlers reach a shared `respond(w, code, v)` helper along many paths, the
// copies that resolved a body were simply the ones that arrived after the
// budget ran out — 363 of 503 operations lost their 2xx body at a cap of 10 —
// and the only remedy was raising the number until it happened to be enough.
// That is what "no project can know it is safe" means: what pushed a route over
// the line was how many OTHER routes shared its helper.
//
// Splitting the two makes the general number stop deciding. Measured on that
// service, every one of its 433 bodies is documented at a general cap of 5, 10
// or 25, where a cap of 10 previously documented 70.
//
// 100, and NOT unbounded. Exempting these calls from the cap entirely recovered
// the same bodies and then took gitea's mapping stage from two minutes to over
// thirty: a response call reached along millions of paths is still a diamond,
// and the per-route node budget is far too loose to be the only bound (golden
// rule #6). A second bounded budget keeps both properties.
//
// The two numbers are independent on purpose. Because bodies no longer depend
// on the general cap, that one can be LOWERED to bound diamonds harder: gitea
// documents 940 paths in 1m40 at a general cap of 25, against 930 in 2m05 at
// the uniform 100 it used to run — ten more paths for twenty per cent less
// time, because the work saved on diamonds is spent finding routes instead.
const DefaultMaxResponseInstancesPerKey = 100

// scopeLabel renders an instance scope for the truncation report: which
// argument subtree ran out, and under which route it was reached.
//
// The route is worth the extra words. The argument key alone cannot separate a
// diamond the cap is bounding correctly from a route being starved, and reading
// that report is how the shape behind #224 was finally identified — the scopes
// that ran out were business-logic argument nodes deep inside ONE route, not
// the group closure the issue first blamed.
func (t *LazyTree) scopeLabel(scope, route int32) string {
	arg := scopeLabelText(t.keyString(scope))
	if route > 0 && int(route) < len(t.routeScopeKeys) {
		if key := t.routeScopeKeys[route]; key != "" {
			return arg + " under route " + key
		}
	}
	return arg
}

// watchedCall says what became of the calls at one position.
type watchedCall uint8

const (
	watchedBuilt watchedCall = 1 << iota // one was expanded
	watchedCut                           // a copy limit dropped one
)

// watchCalls starts recording what becomes of the calls at these positions. A
// route that was read for another one is worth reading again only if its own
// calls were cut, or never expanded.
func (t *LazyTree) watchCalls(positions []string) {
	t.watched = make(map[int]watchedCall, len(positions))
	for _, at := range positions {
		t.watched[t.meta.StringPool.Get(at)] = 0
	}
}

func (t *LazyTree) watch(edge *metadata.CallGraphEdge, what watchedCall) {
	if edge == nil || t.watched == nil {
		return
	}
	if have, ok := t.watched[edge.Position]; ok {
		t.watched[edge.Position] = have | what
	}
}

// seen is what became of the calls at a position.
func (t *LazyTree) seen(at string) watchedCall {
	return t.watched[t.meta.StringPool.Get(at)]
}
