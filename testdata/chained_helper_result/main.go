package main

import (
	"net/http"

	"github.com/ehabterra/apispec/testdata/chained_helper_result/codec"
)

type Manifest struct {
	Name string `json:"name"`
}

// Router registers a handler passed as `any`, so the handler is reached through
// the wrapper's argument frames.
type Router struct{ mux *http.ServeMux }

func (r *Router) Get(pattern string, h ...any) {
	hf := toHandler(h)
	r.mux.HandleFunc("GET "+pattern, hf)
}

func toHandler(h []any) http.HandlerFunc {
	return h[len(h)-1].(func(http.ResponseWriter, *http.Request))
}

// routedInline encodes on the helper's result inline: Encode is a statement of
// this handler, under the Content-Type it declares.
func routedInline(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json")
	_ = codec.NewEncoder(w).Encode(Manifest{Name: "inline"})
}

// routedAssigned is the same with the encoder held in a variable.
func routedAssigned(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json")
	enc := codec.NewEncoder(w)
	_ = enc.Encode(Manifest{Name: "assigned"})
}

// routedUndeclared declares nothing: the encoder writes no Content-Type, so
// the body goes out as JSON.
func routedUndeclared(w http.ResponseWriter, r *http.Request) {
	_ = codec.NewEncoder(w).Encode(Manifest{Name: "undeclared"})
}

// send encodes in a frame of its own, under whatever its caller declared.
func send(w http.ResponseWriter, v any) {
	_ = codec.NewEncoder(w).Encode(v)
}

func routedHelper(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json")
	send(w, Manifest{Name: "helper"})
}

// plainInline is registered directly.
func plainInline(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json")
	_ = codec.NewEncoder(w).Encode(Manifest{Name: "plain"})
}

func main() {
	mux := http.NewServeMux()
	r := &Router{mux: mux}
	r.Get("/routed-inline", routedInline)
	r.Get("/routed-assigned", routedAssigned)
	r.Get("/routed-undeclared", routedUndeclared)
	r.Get("/routed-helper", routedHelper)
	mux.HandleFunc("GET /plain-inline", plainInline)
	_ = http.ListenAndServe(":8080", mux)
}
