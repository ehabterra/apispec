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

package routermodel

import (
	"go/types"
	"regexp"
)

// Action is what a framework call does to the router it is made on. The set is
// closed on purpose: a framework is described by picking from it, never by code.
type Action int

const (
	// Same hands back the router it was called on.
	Same Action = iota
	// New makes a router with no parent.
	New
	// Register adds a route.
	Register
	// Group makes a child router: a prefix, middleware, or both.
	Group
	// Mount puts another router below a path.
	Mount
	// Use adds middleware.
	Use
	// Narrow restricts the verbs of a route that is being built.
	Narrow
	// Serve starts a server on the router.
	Serve
	// Prefix returns the router's own path as a string.
	Prefix
)

// VerbSource says where a registration's verb is written.
type VerbSource int

const (
	// VerbAny is a call that serves every verb.
	VerbAny VerbSource = iota
	// VerbName takes the verb from the method's name (GET, Get).
	VerbName
	// VerbArg takes it from an argument, a string or a list of strings.
	VerbArg
	// VerbPattern takes it from the front of the path ("GET /users"), if there.
	VerbPattern
)

// Scope says which routes a router's middleware applies to.
type Scope int

const (
	// Snapshot covers what is registered or derived after the call.
	Snapshot Scope = iota
	// Late covers every route of the router, whenever it was registered.
	Late
	// ByPath covers every later route of the whole app below the router's path.
	ByPath
)

// None marks an argument a call does not have.
const None = -1

// Call describes one framework method, or a package function when On is "".
// Argument numbers do not count the receiver.
type Call struct {
	On    string // a key of Framework.Types, or "" for a package function
	Names string // regular expression over the whole name
	Do    Action

	Path       int    // argument holding the path, or None
	PathSuffix string // added to the path (gin's Static serves path + "/*filepath")
	Verb       VerbSource
	VerbArg    int
	Verbs      []string // fixed verbs, for a call that names none (Static: GET)

	Handler   int  // argument holding the handler, or the first of a chain; None
	LastIsOne bool // the handler is the last argument of the chain, the rest is middleware
	MW        int  // first middleware argument, or None
	Uses      bool // the handlers also run before the later routes at the same path
	Callback  int  // function argument run with the new router, or None
	Target    int  // Mount: argument holding the mounted router
	Strips    bool // Mount: the mounted router sees the path without the prefix

	// Returns names the kind of value the call hands back: "" for the receiver
	// (or nothing), otherwise a key of Framework.Types.
	Returns string
	// OptionalPath marks a call whose first argument may be a path or already the
	// next argument (fiber's Use).
	OptionalPath bool
	// Open marks a path that also takes everything below it (mux's PathPrefix).
	Open bool
}

// Framework describes one router library as data.
type Framework struct {
	Name string
	// Package matches the import path.
	Package string
	// Types gives each router type name its kind. A call is looked up by kind.
	Types map[string]string
	// Scopes gives a kind's middleware rule; Snapshot when missing.
	Scopes map[string]Scope
	Join   JoinRule
	// Shares marks a library whose routers share what is left of the path (chi): a
	// router that is the handler of a route sees the path below the router that
	// route is on, and a mounted router's "/" also answers without the slash.
	Shares bool
	Calls  []Call

	pkg   *regexp.Regexp
	names []*regexp.Regexp
}

const verbNames = `GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS|CONNECT|TRACE`
const verbTitles = `Get|Post|Put|Patch|Delete|Head|Options|Connect|Trace`

// Frameworks is the table. Adding a router library means adding a row here.
func Frameworks() []*Framework {
	fws := []*Framework{ginTable(), chiTable(), muxTable(), echoTable(), fiberTable(), httpTable(), httprouterTable()}
	for _, fw := range fws {
		fw.pkg = regexp.MustCompile(`^(?:` + fw.Package + `)$`)
		for _, c := range fw.Calls {
			fw.names = append(fw.names, regexp.MustCompile(`^(?:`+c.Names+`)$`))
		}
	}
	return fws
}

func ginTable() *Framework {
	return &Framework{
		Name:    "gin",
		Package: `github\.com/gin-gonic/gin`,
		Types:   map[string]string{"Engine": "router", "RouterGroup": "router", "IRouter": "router", "IRoutes": "router"},
		Join:    JoinClean,
		Calls: []Call{
			{Names: `New|Default`, Do: New, Returns: "router"},
			{On: "router", Names: verbNames, Do: Register, Verb: VerbName, Handler: 1, LastIsOne: true, MW: None},
			{On: "router", Names: `Any`, Do: Register, Handler: 1, LastIsOne: true, MW: None},
			{On: "router", Names: `Handle|Match`, Do: Register, Verb: VerbArg, Path: 1, Handler: 2, LastIsOne: true, MW: None},
			{On: "router", Names: `Static|StaticFS`, Do: Register, Verbs: []string{"GET", "HEAD"}, PathSuffix: "/*filepath", Handler: None, MW: None},
			{On: "router", Names: `StaticFile|StaticFileFS`, Do: Register, Verbs: []string{"GET", "HEAD"}, Handler: None, MW: None},
			{On: "router", Names: `Group`, Do: Group, MW: 1, Callback: None, Returns: "router"},
			{On: "router", Names: `Use`, Do: Use, Path: None, MW: 0},
			{On: "router", Names: `BasePath`, Do: Prefix},
			{On: "router", Names: `Run|RunTLS|RunUnix|RunListener|RunFd|RunQUIC`, Do: Serve},
		},
	}
}

func chiTable() *Framework {
	return &Framework{
		Name:    "chi",
		Package: `github\.com/go-chi/chi(?:/v\d+)?`,
		Types:   map[string]string{"Mux": "router", "Router": "router"},
		Shares:  true,
		Calls: []Call{
			{Names: `NewRouter|NewMux`, Do: New, Returns: "router"},
			{On: "router", Names: verbTitles, Do: Register, Verb: VerbName, Handler: 1, MW: None},
			{On: "router", Names: `Handle|HandleFunc`, Do: Register, Verb: VerbPattern, Handler: 1, MW: None},
			{On: "router", Names: `Method|MethodFunc`, Do: Register, Verb: VerbArg, Path: 1, Handler: 2, MW: None},
			{On: "router", Names: `With`, Do: Group, Path: None, MW: 0, Callback: None, Returns: "router"},
			{On: "router", Names: `Group`, Do: Group, Path: None, MW: None, Callback: 0, Returns: "router"},
			{On: "router", Names: `Route`, Do: Group, MW: None, Callback: 1, Returns: "router"},
			{On: "router", Names: `Mount`, Do: Mount, Target: 1, Strips: true},
			{On: "router", Names: `Use`, Do: Use, Path: None, MW: 0},
		},
	}
}

func muxTable() *Framework {
	return &Framework{
		Name:    "mux",
		Package: `github\.com/gorilla/mux`,
		Types:   map[string]string{"Router": "router", "Route": "route"},
		Scopes:  map[string]Scope{"router": Late},
		Calls: []Call{
			{Names: `NewRouter`, Do: New, Returns: "router"},
			{On: "router", Names: `Handle|HandleFunc`, Do: Register, Handler: 1, MW: None, Returns: "route"},
			{On: "router", Names: `Path`, Do: Group, MW: None, Callback: None, Returns: "route"},
			{On: "router", Names: `PathPrefix`, Do: Group, MW: None, Callback: None, Returns: "route", Open: true},
			{On: "router", Names: `Methods`, Do: Narrow, VerbArg: 0, Returns: "route"},
			{On: "router", Names: `NewRoute|Host|Headers|HeadersRegexp|Queries|Schemes|Name|MatcherFunc|BuildVarsFunc`, Do: Group, Path: None, MW: None, Callback: None, Returns: "route"},
			{On: "router", Names: `Use`, Do: Use, Path: None, MW: 0},
			{On: "route", Names: `Path`, Do: Group, MW: None, Callback: None, Returns: "route"},
			{On: "route", Names: `PathPrefix`, Do: Group, MW: None, Callback: None, Returns: "route", Open: true},
			{On: "route", Names: `Subrouter`, Do: Group, Path: None, MW: None, Callback: None, Returns: "router"},
			{On: "route", Names: `Methods`, Do: Narrow, VerbArg: 0},
			{On: "route", Names: `Handler|HandlerFunc`, Do: Register, Path: None, Handler: 0, MW: None},
		},
	}
}

func echoTable() *Framework {
	return &Framework{
		Name:    "echo",
		Package: `github\.com/labstack/echo(?:/v\d+)?`,
		Types:   map[string]string{"Echo": "app", "Group": "group"},
		Scopes:  map[string]Scope{"app": Late},
		Join:    JoinText,
		Calls: concat(
			[]Call{{Names: `New|NewWithConfig`, Do: New, Returns: "app"}, {On: "app", Names: `Start|StartTLS|StartAutoTLS|StartServer|StartH2CServer`, Do: Serve}},
			onEach([]string{"app", "group"}, []Call{
				{Names: verbNames, Do: Register, Verb: VerbName, Handler: 1, MW: 2},
				{Names: `Any`, Do: Register, Handler: 1, MW: 2},
				{Names: `Add|Match`, Do: Register, Verb: VerbArg, Path: 1, Handler: 2, MW: 3},
				{Names: `Static|StaticFS`, Do: Register, Verbs: []string{"GET"}, PathSuffix: "*", Handler: None, MW: 2}, // since v5
				{Names: `File`, Do: Register, Verbs: []string{"GET"}, Handler: None, MW: 2},
				{Names: `FileFS`, Do: Register, Verbs: []string{"GET"}, Handler: None, MW: 3},
				{Names: `Group`, Do: Group, MW: 1, Callback: None, Returns: "group"},
				{Names: `Host`, Do: Group, Path: None, MW: 1, Callback: None, Returns: "group"},
				{Names: `Use|Pre`, Do: Use, Path: None, MW: 0},
			}),
		),
	}
}

func fiberTable() *Framework {
	return &Framework{
		Name:    "fiber",
		Package: `github\.com/gofiber/fiber(?:/v\d+)?`,
		Types:   map[string]string{"App": "router", "Group": "router", "Router": "router", "Register": "route", "Registering": "route"},
		Scopes:  map[string]Scope{"router": ByPath, "route": ByPath},
		Calls: concat(
			[]Call{{Names: `New`, Do: New, Returns: "router"}},
			[]Call{
				{On: "router", Names: verbTitles, Do: Register, Verb: VerbName, Handler: 1, LastIsOne: true, MW: None},
				{On: "router", Names: `All`, Do: Register, Handler: 1, LastIsOne: true, MW: None},
				{On: "router", Names: `Add`, Do: Register, Verb: VerbArg, Path: 1, Handler: 2, LastIsOne: true, MW: None},
				{On: "router", Names: `Static`, Do: Register, Verbs: []string{"GET", "HEAD"}, PathSuffix: "/*", Handler: None, MW: None},
				{On: "router", Names: `Group`, Do: Group, MW: 1, Callback: None, Returns: "router"},
				{On: "router", Names: `Route`, Do: Group, MW: None, Callback: 1, Returns: "router"},
				{On: "router", Names: `RouteChain`, Do: Group, MW: None, Callback: None, Returns: "route"},
				{On: "router", Names: `Mount`, Do: Mount, Target: 1, Strips: true},
				{On: "router", Names: `Use`, Do: Use, MW: 0, OptionalPath: true, Strips: true},
				{On: "router", Names: `Listen|ListenTLS|ListenMutualTLS|Listener`, Do: Serve},
				{On: "route", Names: verbTitles, Do: Register, Verb: VerbName, Path: None, Handler: 0, LastIsOne: true, MW: None},
				{On: "route", Names: `All`, Do: Register, Path: None, Handler: 0, LastIsOne: true, MW: None, Uses: true},
				{On: "route", Names: `Add`, Do: Register, Verb: VerbArg, Path: None, Handler: 1, LastIsOne: true, MW: None},
				{On: "route", Names: `Route|RouteChain`, Do: Group, MW: None, Callback: None, Returns: "route"},
			},
		),
	}
}

func httpTable() *Framework {
	return &Framework{
		Name:    "net/http",
		Package: `net/http`,
		Types:   map[string]string{"ServeMux": "router"},
		Calls: []Call{
			{Names: `NewServeMux`, Do: New, Returns: "router"},
			{Names: `Handle|HandleFunc`, Do: Register, Verb: VerbPattern, Handler: 1, MW: None},
			{On: "router", Names: `Handle|HandleFunc`, Do: Register, Verb: VerbPattern, Handler: 1, MW: None},
		},
	}
}

func httprouterTable() *Framework {
	return &Framework{
		Name:    "httprouter",
		Package: `github\.com/julienschmidt/httprouter`,
		Types:   map[string]string{"Router": "router"},
		Calls: []Call{
			{Names: `New`, Do: New, Returns: "router"},
			{On: "router", Names: verbNames, Do: Register, Verb: VerbName, Handler: 1, MW: None},
			{On: "router", Names: `Handle|Handler|HandlerFunc`, Do: Register, Verb: VerbArg, Path: 1, Handler: 2, MW: None},
			{On: "router", Names: `ServeFiles`, Do: Register, Verbs: []string{"GET"}, Handler: None, MW: None},
		},
	}
}

func concat(lists ...[]Call) (out []Call) {
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

func onEach(kinds []string, calls []Call) (out []Call) {
	for _, k := range kinds {
		for _, c := range calls {
			c.On = k
			out = append(out, c)
		}
	}
	return out
}

// table answers questions about the frameworks by go/types objects, so no type
// is ever recognised by its printed form.
type table struct {
	fws   []*Framework
	kinds map[*types.TypeName]typeKind
}

type typeKind struct {
	fw   *Framework
	kind string
}

func newTable() *table {
	return &table{fws: Frameworks(), kinds: map[*types.TypeName]typeKind{}}
}

func (t *table) framework(pkg *types.Package) *Framework {
	if pkg == nil {
		return nil
	}
	for _, fw := range t.fws {
		if fw.pkg.MatchString(pkg.Path()) {
			return fw
		}
	}
	return nil
}

// kindOf says which framework router type t is, looking through one pointer.
func (t *table) kindOf(typ types.Type) (typeKind, bool) {
	if typ == nil {
		return typeKind{}, false
	}
	typ = types.Unalias(typ)
	if p, ok := typ.(*types.Pointer); ok {
		typ = types.Unalias(p.Elem())
	}
	n, ok := typ.(*types.Named)
	if !ok {
		return typeKind{}, false
	}
	k, seen := t.kinds[n.Obj()]
	if !seen {
		if fw := t.framework(n.Obj().Pkg()); fw != nil {
			if kind := fw.Types[n.Obj().Name()]; kind != "" {
				k = typeKind{fw, kind}
			}
		}
		t.kinds[n.Obj()] = k
	}
	return k, k.fw != nil
}

// call finds the row for a name called on a kind ("" for a package function).
func (fw *Framework) call(kind, name string) *Call {
	for i := range fw.Calls {
		if fw.Calls[i].On == kind && fw.names[i].MatchString(name) {
			return &fw.Calls[i]
		}
	}
	return nil
}
