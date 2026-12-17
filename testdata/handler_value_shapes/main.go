// Fixture for issue #783: every shape of a handler *value* — composite
// literal, value variable, address-of literal, pointer variable, and a
// cross-package literal — must reach its ServeHTTP body, on net/http's
// ServeMux and on httprouter alike. Before the fix only the pointer variable
// did; the rest documented `default` alone.
//
// Issue #793 adds INTERFACE-typed values (the /miface… routes): narrowed to
// the implementer an assignment or binding pins, never the one that sorts
// first. Where several may serve, their responses compose member by member:
// every body, every media type, every header (the both/extra/xmlDoc handlers).
//
// Issue #814: such a route documents exactly the implementers its value may
// hold, and none when that cannot be known. never implements http.Handler and
// is assigned nowhere, so nothing of it may appear on any route.
package main

import (
	"encoding/json"
	"encoding/xml"
	"net/http"
	"os"

	"github.com/ehabterra/apispec/testdata/handler_value_shapes/handlers"
	"github.com/julienschmidt/httprouter"
)

type Out struct {
	OK bool `json:"ok"`
}

// Decoy is what the negative routes would document if resolution guessed.
type Decoy struct {
	Wrong bool `json:"wrong"`
}

// health serves through a value receiver: both health{} and &health{} are
// http.Handlers.
type health struct{}

// ServeHTTP reports health through a value receiver.
func (health) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Out{OK: true})
}

// phealth serves through a pointer receiver: only *phealth is an
// http.Handler.
type phealth struct{}

// ServeHTTP reports health through a pointer receiver.
func (*phealth) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Out{OK: true})
}

// healthAlias and phealthAlias name the same types under another name: a
// literal of the alias must serve through the target's methods.
type healthAlias = health

type phealthAlias = phealth

// Issue #794: a VARIABLE of an alias type serves through the target's methods
// just as a literal of it does. The alias may name another alias, a pointer
// type, an interface, or a type of another package.
type aliasChain = healthAlias

type ptrAlias = *phealth

type handlerAlias = http.Handler

type pingAlias = handlers.Ping

// defHealth is a DEFINED type over health, not an alias of it: it has health's
// fields but none of its methods, and serves through its own ServeHTTP. Read
// as an alias, it would document health's Out.
type defHealth health

// ServeHTTP answers through defHealth's own value receiver.
func (defHealth) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Alt{Alt: true})
}

// recvAlias declares its ServeHTTP through the alias receiver: the method is
// recvTarget's too, but metadata files it under recvAlias, the name the
// receiver spells.
type recvTarget struct{}

type recvAlias = recvTarget

// RecvBody is the body recvAlias's ServeHTTP encodes.
type RecvBody struct {
	Recv bool `json:"recv"`
}

// ServeHTTP is declared through the alias receiver.
func (recvAlias) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(RecvBody{Recv: true})
}

// serveOnly is an http.Handler only through its embedded interface: it
// declares Serve, not ServeHTTP, so nothing it declares serves the route and
// Serve's body must not be documented for it.
type serveOnly struct {
	http.Handler
}

func (serveOnly) Serve(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Decoy{Wrong: true})
}

// quiet declares ServeHTTP with no doc comment: its literal has nothing to
// summarise (issue #792).
type quiet struct{}

func (quiet) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Out{OK: true})
}

// Alt is the body of a second http.Handler, so a route whose interface value
// may hold either health or other shows whether both bodies are documented.
type Alt struct {
	Alt bool `json:"alt"`
}

type other struct{}

// ServeHTTP answers through a value receiver.
func (other) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Alt{Alt: true})
}

// Both and Extra are the second bodies of two handlers that each already
// compose two under an explicit 200, sharing Out: alternatives of the two are
// Out, Both and Extra, whichever one's members are looked at first.
type Both struct {
	Both bool `json:"both"`
}

type Extra struct {
	Extra bool `json:"extra"`
}

// XMLDoc is sent as XML only, beside every other handler's JSON.
type XMLDoc struct {
	ID string `xml:"id"`
}

type both struct{}

// ServeHTTP answers Out or Both under one explicit 200.
func (both) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Mode", "both")
	w.WriteHeader(http.StatusOK)
	if r.URL.Query().Get("full") != "" {
		_ = json.NewEncoder(w).Encode(Out{OK: true})
		return
	}
	_ = json.NewEncoder(w).Encode(Both{Both: true})
}

type extra struct{}

// ServeHTTP answers Out or Extra under one explicit 200, with a header of its
// own and a different value for the one both also sets.
func (extra) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Mode", "extra")
	w.Header().Set("X-Extra", "1")
	w.WriteHeader(http.StatusOK)
	if r.URL.Query().Get("full") != "" {
		_ = json.NewEncoder(w).Encode(Out{OK: true})
		return
	}
	_ = json.NewEncoder(w).Encode(Extra{Extra: true})
}

type xmlDoc struct{}

// ServeHTTP answers XML.
func (xmlDoc) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/xml")
	_ = xml.NewEncoder(w).Encode(XMLDoc{ID: "1"})
}

// jsonText and xmlText answer 202 with a bare string, one as JSON and one as
// XML: alternatives of the two keep both media types, scalar bodies being as
// resolved as named ones.
type jsonText struct{}

// ServeHTTP answers a JSON string.
func (jsonText) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode("accepted")
}

type xmlText struct{}

// ServeHTTP answers an XML string.
func (xmlText) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusAccepted)
	_ = xml.NewEncoder(w).Encode("accepted")
}

// jsonLabels and jsonNote answer 203, one with a map of string labels and one
// with a bare string: alternatives of the two keep both bodies, a typed map
// being as resolved as a scalar.
type jsonLabels struct{}

// ServeHTTP answers a JSON map of labels.
func (jsonLabels) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNonAuthoritativeInfo)
	_ = json.NewEncoder(w).Encode(labelsOf(r))
}

// labelsOf builds the labels jsonLabels answers: a map no literal at the
// encode site describes.
func labelsOf(r *http.Request) map[string]string {
	return map[string]string{"path": r.URL.Path}
}

type jsonNote struct{}

// ServeHTTP answers a JSON string.
func (jsonNote) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNonAuthoritativeInfo)
	_ = json.NewEncoder(w).Encode("note")
}

// Never is never's body, NeverIn the one it decodes.
type Never struct {
	Never bool `json:"never"`
}

type NeverIn struct {
	Never string `json:"never"`
}

// never is an http.Handler no value ever holds. It reads a query parameter, a
// header and a request body, which must stay off the routes as its response
// does.
type never struct{}

// ServeHTTP would serve never.
func (never) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("neverq")
	_ = r.Header.Get("X-Never")
	var in NeverIn
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "never", http.StatusTeapot)
		return
	}
	_ = json.NewEncoder(w).Encode(Never{Never: true})
}

// asker and quietAsker differ in what they read: the route that may hold
// either documents both queries, the one that holds neither none.
type asker struct{}

// ServeHTTP reads a query parameter.
func (asker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("askq")
	_ = json.NewEncoder(w).Encode(Out{OK: true})
}

// PostIn is the body poster decodes.
type PostIn struct {
	Name string `json:"name"`
}

type poster struct{}

// ServeHTTP decodes a request body.
func (poster) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var in PostIn
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode(Out{OK: true})
}

// replaceHandler writes through the pointer it is handed: no assignment to the
// caller's local records it.
func replaceHandler(h *http.Handler) {
	*h = other{}
}

// registerOverwrite replaces the handler it was passed before registering
// it: the route serves other, whatever the caller passed.
func registerOverwrite(mux *http.ServeMux, pattern string, h http.Handler) {
	h = other{}
	mux.Handle(pattern, h)
}

// registerReplaced hands out its parameter's address before registering it:
// what the caller passed is not what it registers.
func registerReplaced(mux *http.ServeMux, pattern string, h http.Handler) {
	replaceHandler(&h)
	mux.Handle(pattern, h)
}

// registerVia does the same one function above the registration, then
// forwards the parameter.
func registerVia(mux *http.ServeMux, pattern string, h http.Handler) {
	replaceHandler(&h)
	registerIface(mux, pattern, h)
}

type server struct {
	h http.Handler
}

// registerIface receives the handler as an interface-typed parameter: each
// invocation serves the implementer it passes, and one passes a value no
// assignment pins (pick's result).
func registerIface(mux *http.ServeMux, pattern string, h http.Handler) {
	mux.Handle(pattern, h)
}

// pick returns one of two implementers, decided at run time.
func pick() http.Handler {
	if os.Getenv("ALT") == "" {
		return health{}
	}
	return other{}
}

// pickLocal returns a local one of two branches assigns.
func pickLocal() http.Handler {
	var h http.Handler
	if os.Getenv("ALT") == "" {
		h = health{}
	} else {
		h = other{}
	}
	return h
}

// pickNamed returns through a named result a deferred closure replaces: the
// return statement is not the last word.
func pickNamed() (h http.Handler) {
	defer func() { h = other{} }()
	return health{}
}

// same returns what it is given.
func same(h http.Handler) http.Handler {
	return h
}

// logging wraps a handler in a func, as middleware does: what serves is the
// func, which calls next.
func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

// guard is a wrapper with an answer, and a header it reads, of its own.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Auth") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// guard hands its argument on to the function that wraps it.
func (s server) guard(next http.Handler) http.Handler {
	return guard(next)
}

// gate wraps a handler in a struct: an http.Handler with a body of its own.
type gate struct{ next http.Handler }

// ServeHTTP refuses, or passes the request on.
func (g gate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Gate") == "" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	g.next.ServeHTTP(w, r)
}

func newGate(next http.Handler) http.Handler { return gate{next: next} }

// registerGuarded wraps its parameter in place before registering it.
func registerGuarded(mux *http.ServeMux, pattern string, h http.Handler) {
	h = guard(h)
	mux.Handle(pattern, h)
}

// withHandler passes h to f.
func withHandler(h http.Handler, f func(http.Handler)) { f(h) }

// registerShadowed gives closures a parameter named as the local around them:
// each route serves what the closure is passed, never the local's health.
func registerShadowed(mux *http.ServeMux) {
	var h http.Handler = health{}
	func(h http.Handler) { mux.Handle("GET /mifaceshadow", h) }(other{})
	withHandler(other{}, func(h http.Handler) { mux.Handle("GET /mifaceshadowwith", h) })
	mux.Handle("GET /mifaceshadowed", h)
}

// registerWrapped registers wrapped handlers, each held in a variable first
// and beside the same call written in the registration: the two document the
// same.
func (s server) registerWrapped(mux *http.ServeMux) {
	alt := os.Getenv("ALT") != ""

	mux.Handle("GET /mguardhealth", guard(health{}))
	mux.Handle("GET /mguardother", guard(other{}))
	held := guard(other{})
	mux.Handle("GET /mguardheld", held)
	var again http.Handler = health{}
	again = guard(again)
	mux.Handle("GET /mguardagain", again)
	registerGuarded(mux, "GET /mguardparam", health{})
	registerGuarded(mux, "GET /mguardparam2", other{})
	var maybe http.Handler = other{}
	if alt {
		maybe = guard(maybe)
	}
	mux.Handle("GET /mguardmaybe", maybe)
	var repeated http.Handler = other{}
	for range 2 {
		repeated = guard(repeated)
	}
	mux.Handle("GET /mguardloop", repeated)

	// The wrapper hands its parameter on.
	mux.Handle("GET /mguardmethod", s.guard(other{}))
	viaMethod := s.guard(other{})
	mux.Handle("GET /mguardmethodheld", viaMethod)

	mux.Handle("GET /mgate", newGate(other{}))
	gated := newGate(other{})
	mux.Handle("GET /mgateheld", gated)

	// The wrapper is outside the module: what it is given serves.
	mux.Handle("GET /mstrip", http.StripPrefix("/mstrip", other{}))
	stripped := http.StripPrefix("/mstripheld", other{})
	mux.Handle("GET /mstripheld", stripped)

	var posted http.Handler = poster{}
	posted = guard(posted)
	mux.Handle("POST /mguardpost", posted)

	// health, or a wrapped handler nothing is known of: guard's own answer is
	// all that is certain.
	var unsure http.Handler = health{}
	if alt {
		unsure = guard(s.h)
	}
	mux.Handle("GET /mguardunsure", unsure)
}

// registerDefault falls back to health when it is passed nothing: the route
// serves the caller's handler or health.
func registerDefault(mux *http.ServeMux, pattern string, h http.Handler) {
	if h == nil {
		h = health{}
	}
	mux.Handle(pattern, h)
}

// registerKept, registerHeld and registerSent register a local whose address
// leaves the function some other way than as a call's argument.
func registerKept(mux *http.ServeMux) *http.Handler {
	var h http.Handler = health{}
	mux.Handle("GET /mifaceretaddr", h)
	return &h
}

type holder struct{ h *http.Handler }

func registerHeld(mux *http.ServeMux, hs []holder) {
	var h http.Handler = health{}
	hs[0] = holder{h: &h}
	mux.Handle("GET /mifacelitaddr", h)
}

func registerSent(mux *http.ServeMux, ch chan *http.Handler) {
	var h http.Handler = health{}
	ch <- &h
	mux.Handle("GET /mifacechanaddr", h)
}

// routes registers from a method, whose var declarations metadata does not
// file with its assignments: health is a value of h all the same.
func (s server) routes(mux *http.ServeMux) {
	var h http.Handler = health{}
	if os.Getenv("ALT") != "" {
		h = other{}
	}
	mux.Handle("GET /mifacemethodvar", h)
	mux.Handle("GET /mifacemethodpick", s.pick())
}

// pick is a method callee.
func (s server) pick() http.Handler {
	if os.Getenv("ALT") == "" {
		return health{}
	}
	return &phealth{}
}

// source hands out handlers through an interface.
type source interface{ pick() http.Handler }

// pkgHandler is a package-level value any function may replace.
var pkgHandler http.Handler = health{}

func main() {
	router := httprouter.New()
	mux := http.NewServeMux()
	h := health{}
	p := &phealth{}
	a := healthAlias{}

	router.Handler(http.MethodGet, "/lit", health{})
	router.Handler(http.MethodGet, "/var", h)
	router.Handler(http.MethodGet, "/ptrlit", &phealth{})
	router.Handler(http.MethodGet, "/ptrvar", p)
	router.Handler(http.MethodGet, "/pkglit", handlers.Ping{})
	router.Handler(http.MethodGet, "/pkgptrlit", &handlers.PPing{})
	router.Handler(http.MethodGet, "/aliaslit", healthAlias{})
	router.Handler(http.MethodGet, "/aliasvar", a)
	router.Handler(http.MethodGet, "/aliasptrlit", &phealthAlias{})
	router.Handler(http.MethodGet, "/serveonly", serveOnly{Handler: http.NotFoundHandler()})

	mux.Handle("GET /mlit", health{})
	mux.Handle("GET /mvar", h)
	mux.Handle("GET /mptrlit", &phealth{})
	mux.Handle("GET /mptrvar", p)
	mux.Handle("GET /mpkglit", handlers.Ping{})
	mux.Handle("GET /mpkgptrlit", &handlers.PPing{})
	mux.Handle("GET /maliaslit", healthAlias{})
	mux.Handle("GET /maliasvar", a)
	mux.Handle("GET /maliasptrlit", &phealthAlias{})
	mux.Handle("GET /mserveonly", serveOnly{Handler: http.NotFoundHandler()})

	// Issue #792: a literal's summary comes from its type's ServeHTTP doc
	// comment; one with no doc comment, and a func literal, have none.
	mux.Handle("GET /mquietlit", quiet{})
	mux.HandleFunc("GET /mfunclit", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Out{OK: true})
	})

	// A variable of the alias a method is declared through serves it. Reached
	// through the target's name — a variable of recvTarget, or a literal,
	// whose recorded type is the target — it is not found yet.
	ra := recvAlias{}
	mux.Handle("GET /mrecvaliasvar", ra)
	rt := recvTarget{}
	mux.Handle("GET /mrecvtargetvar", rt)
	mux.Handle("GET /mrecvaliaslit", recvAlias{})
	chain := aliasChain{}
	mux.Handle("GET /maliaschain", chain)
	var pa ptrAlias = &phealth{}
	mux.Handle("GET /maliasptrvar", pa)
	pingVar := pingAlias{}
	mux.Handle("GET /maliaspkgvar", pingVar)
	def := defHealth{}
	mux.Handle("GET /mdefvar", def)

	// An alias of http.Handler is the interface: pinned by its one
	// assignment like /miface, every candidate when a branch picks.
	var aliasIface handlerAlias = health{}
	mux.Handle("GET /maliasiface", aliasIface)
	var aliasIface2 handlerAlias
	if os.Getenv("ALT") == "" {
		aliasIface2 = health{}
	} else {
		aliasIface2 = other{}
	}
	mux.Handle("GET /maliasiface2", aliasIface2)

	// An INTERFACE-typed value names no concrete type, but the one assignment
	// that reaches the registration does: it serves health's ServeHTTP alone,
	// not every recorded http.Handler implementer (issue #793).
	var iface http.Handler = health{}
	mux.Handle("GET /miface", iface)

	// Two implementers reach this registration, one per branch: neither alone
	// is the handler.
	var iface2 http.Handler
	if os.Getenv("ALT") == "" {
		iface2 = health{}
	} else {
		iface2 = other{}
	}
	mux.Handle("GET /miface2", iface2)

	registerIface(mux, "GET /mifaceparam", health{})
	registerIface(mux, "GET /mifaceparam2", other{})
	registerIface(mux, "GET /mifacepick", pick())

	// A call's result is what the callee returns; what a field holds is not
	// followed, so nothing is known to serve.
	mux.Handle("GET /mifacepickdirect", pick())
	srv := server{h: pick()}
	mux.Handle("GET /mifacefield", srv.h)

	// Assigned health, but its address is handed out: what it holds at the
	// registration is not what the assignment says.
	var aliased http.Handler = health{}
	replaceHandler(&aliased)
	mux.Handle("GET /mifacealias", aliased)

	var pointed http.Handler = health{}
	pp := &pointed
	*pp = other{}
	mux.Handle("GET /mifaceptr", pointed)

	registerOverwrite(mux, "GET /mifacewrite", health{})

	// The helper hands out its parameter's address, directly or above a
	// forwarding call: the caller's health is not pinned.
	registerReplaced(mux, "GET /mifaceparamaddr", health{})
	registerVia(mux, "GET /mifaceviaaddr", health{})

	// Every implementer the composition checks need, each really assigned.
	var many http.Handler
	switch os.Getenv("KIND") {
	case "health":
		many = health{}
	case "other":
		many = other{}
	case "ping":
		many = handlers.Ping{}
	case "both":
		many = both{}
	case "extra":
		many = extra{}
	case "xml":
		many = xmlDoc{}
	case "jsontext":
		many = jsonText{}
	case "xmltext":
		many = xmlText{}
	case "labels":
		many = jsonLabels{}
	default:
		many = jsonNote{}
	}
	mux.Handle("GET /mifacemany", many)

	// Callees of every form: another package's, one returning a local, one
	// returning its argument, one a deferred closure overrides, one reached
	// through an interface, and a func value.
	mux.Handle("GET /mifacecross", handlers.Pick(os.Getenv("ALT") == ""))
	crossed := handlers.Pick(os.Getenv("ALT") == "")
	mux.Handle("GET /mifacecrossvar", crossed)
	mux.Handle("GET /mifacepicklocal", pickLocal())
	mux.Handle("GET /mifacesame", same(iface2))
	mux.Handle("GET /mifacepicknamed", pickNamed())
	var src source = srv
	mux.Handle("GET /mifacedispatch", src.pick())
	pickFunc := func() http.Handler { return health{} }
	mux.Handle("GET /mifacefunc", pickFunc())

	// A closure writes the local: other may serve as well as health.
	var closed http.Handler = health{}
	swap := func() { closed = other{} }
	swap()
	mux.Handle("GET /mifaceclosure", closed)

	// One local registered twice: each route serves what it held then.
	var reused http.Handler = health{}
	mux.Handle("GET /mifacereuse", reused)
	reused = other{}
	mux.Handle("GET /mifacereuse2", reused)

	// Below the call, but the loop brings the write back.
	var looped http.Handler = health{}
	for _, p := range []string{"a", "b"} {
		mux.Handle("GET /mifaceloop/"+p, looped)
		looped = other{}
	}

	// A range variable: the elements are not followed.
	for _, ranged := range []http.Handler{health{}, other{}} {
		mux.Handle("GET /mifacerange", ranged)
	}

	// A conversion to the interface is the value it converts; a value copied
	// from another local is what that one may hold.
	converted := http.Handler(health{})
	copied := iface2
	if os.Getenv("COPY") != "" {
		copied = converted
	}
	mux.Handle("GET /mifacecopy", copied)

	// health or a func: one of the two bodies cannot be read.
	var half http.Handler = health{}
	if os.Getenv("ALT") != "" {
		half = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	}
	mux.Handle("GET /mifacehalf", half)

	// asker's query belongs to the routes that may hold it.
	var asked http.Handler = other{}
	if os.Getenv("ASK") != "" {
		asked = asker{}
	}
	mux.Handle("GET /mifaceask", asked)

	registerDefault(mux, "GET /mifacedefault", other{})
	_ = registerKept(mux)
	registerHeld(mux, make([]holder, 1))
	registerSent(mux, make(chan *http.Handler, 1))
	srv.routes(mux)
	srv.registerWrapped(mux)
	registerShadowed(mux)
	mux.Handle("GET /mifacepkgvar", pkgHandler)
	mux.Handle("GET /mifacewrapped", logging(iface2))
	mux.Handle("GET /mifacewrappedlit", logging(health{}))

	// The request body of a wrapped handler is the route's, whether the
	// wrapper is given the value itself or a variable that may hold it.
	var posting http.Handler = health{}
	if os.Getenv("POST") != "" {
		posting = poster{}
	}
	mux.Handle("POST /mpostlit", poster{})
	mux.Handle("POST /mpostwrapped", logging(poster{}))
	mux.Handle("POST /mpostwrappedvar", logging(posting))

	_ = http.ListenAndServe(":8080", mux)
}
