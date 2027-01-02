// A generic helper whose only work is calling the function it is handed. What
// that function reads and writes belongs to the route, whatever form it is
// handed over in (issue #1320).
package main

import (
	"encoding/json"
	"net/http"
)

type Closure struct {
	A string `json:"a"`
}
type Named struct {
	B string `json:"b"`
}
type Method struct {
	C string `json:"c"`
}
type Variable struct {
	D string `json:"d"`
}
type Tx struct {
	E string `json:"e"`
}
type Forwarded struct {
	F string `json:"f"`
}

func run[T any](w http.ResponseWriter, r *http.Request, f func(http.ResponseWriter, *http.Request)) {
	f(w, r)
}

func withTx[T any](f func() error) error { return f() }

// forward hands on a function it was given.
func forward[T any](w http.ResponseWriter, r *http.Request, f func(http.ResponseWriter, *http.Request)) {
	run[T](w, r, f)
}

// once only builds something: nothing behind it belongs to a route.
func once[T any](build func() T) T { return build() }

type conn struct{ name string }

func open() *conn { return &conn{name: "db"} }

func db() *conn { return once[*conn](open) }

func named(w http.ResponseWriter, r *http.Request) {
	var v Named
	_ = json.NewDecoder(r.Body).Decode(&v)
	_ = json.NewEncoder(w).Encode(v)
}

// The handlers are generic themselves, so the helpers they call are given type
// arguments their caller does not have.
type Held struct {
	G string `json:"g"`
}
type Relayed struct {
	H string `json:"h"`
}
type Typed struct {
	I string `json:"i"`
}

type server struct{}

func (server) method(w http.ResponseWriter, r *http.Request) {
	var v Method
	_ = json.NewDecoder(r.Body).Decode(&v)
	_ = json.NewEncoder(w).Encode(v)
}

func closureRoute[R any](w http.ResponseWriter, r *http.Request) {
	_ = once[*conn](func() *conn { return &conn{} })
	run[Closure](w, r, func(w http.ResponseWriter, r *http.Request) {
		var v Closure
		_ = json.NewDecoder(r.Body).Decode(&v)
		_ = json.NewEncoder(w).Encode(v)
	})
}

func namedRoute[R any](w http.ResponseWriter, r *http.Request) {
	_ = db()
	run[Named](w, r, named)
}

func methodRoute[R any](w http.ResponseWriter, r *http.Request) {
	_ = db()
	run[Method](w, r, (server{}).method)
}

func variableRoute[R any](w http.ResponseWriter, r *http.Request) {
	_ = db()
	f := func(w http.ResponseWriter, r *http.Request) {
		var v Variable
		_ = json.NewDecoder(r.Body).Decode(&v)
		_ = json.NewEncoder(w).Encode(v)
	}
	run[Variable](w, r, f)
}

func forwardedRoute[R any](w http.ResponseWriter, r *http.Request) {
	_ = db()
	forward[Forwarded](w, r, func(w http.ResponseWriter, r *http.Request) {
		var v Forwarded
		_ = json.NewDecoder(r.Body).Decode(&v)
		_ = json.NewEncoder(w).Encode(v)
	})
}

func txRoute[R any](w http.ResponseWriter, r *http.Request) {
	_ = db()
	var v Tx
	_ = withTx[Tx](func() error { return json.NewDecoder(r.Body).Decode(&v) })
	w.WriteHeader(http.StatusAccepted)
}

func held(w http.ResponseWriter, r *http.Request) {
	var v Held
	_ = json.NewDecoder(r.Body).Decode(&v)
}

func heldRoute[R any](w http.ResponseWriter, r *http.Request) {
	_ = db()
	f := held
	run[Held](w, r, f)
}

// relay hands on a function parameter under a type argument of its own.
func relay[R any](w http.ResponseWriter, r *http.Request, f func(http.ResponseWriter, *http.Request)) {
	run[Relayed](w, r, f)
}

func relayTyped[R any](w http.ResponseWriter, r *http.Request, f http.HandlerFunc) {
	run[Typed](w, r, f)
}

func relayedRoute[R any](w http.ResponseWriter, r *http.Request) {
	relay[R](w, r, func(w http.ResponseWriter, r *http.Request) {
		var v Relayed
		_ = json.NewDecoder(r.Body).Decode(&v)
	})
}

func typedRoute[R any](w http.ResponseWriter, r *http.Request) {
	relayTyped[R](w, r, func(w http.ResponseWriter, r *http.Request) {
		var v Typed
		_ = json.NewDecoder(r.Body).Decode(&v)
	})
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /closure", func(w http.ResponseWriter, r *http.Request) { closureRoute[int](w, r) })
	mux.HandleFunc("POST /named", func(w http.ResponseWriter, r *http.Request) { namedRoute[int](w, r) })
	mux.HandleFunc("POST /method", func(w http.ResponseWriter, r *http.Request) { methodRoute[int](w, r) })
	mux.HandleFunc("POST /variable", func(w http.ResponseWriter, r *http.Request) { variableRoute[int](w, r) })
	mux.HandleFunc("POST /forwarded", func(w http.ResponseWriter, r *http.Request) { forwardedRoute[int](w, r) })
	mux.HandleFunc("POST /tx", func(w http.ResponseWriter, r *http.Request) { txRoute[int](w, r) })
	mux.HandleFunc("POST /held", func(w http.ResponseWriter, r *http.Request) { heldRoute[int](w, r) })
	mux.HandleFunc("POST /relayed", func(w http.ResponseWriter, r *http.Request) { relayedRoute[int](w, r) })
	mux.HandleFunc("POST /typed", func(w http.ResponseWriter, r *http.Request) { typedRoute[int](w, r) })
	_ = http.ListenAndServe(":0", mux)
}
