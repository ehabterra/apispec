// Fixture for issue #783: every shape of a handler *value* — composite
// literal, value variable, address-of literal, pointer variable, and a
// cross-package literal — must reach its ServeHTTP body, on net/http's
// ServeMux and on httprouter alike. Before the fix only the pointer variable
// did; the rest documented `default` alone.
//
// Issue #793 adds INTERFACE-typed values (the /miface… routes): narrowed to
// the implementer an assignment or binding pins, every implementer's body
// otherwise — never the one that sorts first.
package main

import (
	"encoding/json"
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

// serveOnly is an http.Handler only through its embedded interface: it
// declares Serve, not ServeHTTP, so nothing it declares serves the route and
// Serve's body must not be documented for it.
type serveOnly struct {
	http.Handler
}

func (serveOnly) Serve(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Decoy{Wrong: true})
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

	_ = http.ListenAndServe(":8080", mux)
}
