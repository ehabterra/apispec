// Issue #687 on gorilla/mux: unresolved PathPrefix subrouter.
package main

import (
	"net/http"
	"os"

	"github.com/gorilla/mux"
)

type Config struct{ base string }

// path names the placeholder, so it clashes with the routes' own param.
func (c *Config) path(res string) string { return c.base + res }

func h(w http.ResponseWriter, r *http.Request) {}

// registerVerb takes the verb as a parameter: the head resolves it through the
// caller's argument (#694), and the continuation adds no route of its own.
func registerVerb(r *mux.Router, method string) {
	r.Methods(method).Path("/paramverb").HandlerFunc(h)
}

func main() {
	r := mux.NewRouter()
	conf := &Config{base: os.Getenv("path")}

	a := r.PathPrefix(conf.path("/a")).Subrouter()
	a.HandleFunc("/item/{path}", h).Methods("GET")

	e := r.PathPrefix("/e/{path}").Subrouter()
	e.HandleFunc(conf.path("/x"), h).Methods("GET")

	f := r.PathPrefix(conf.path("/f")).Subrouter()
	f2 := f.PathPrefix("/{path}").Subrouter()
	f2.HandleFunc("/y", h).Methods("GET")

	// Receiver-style Path(): resolved at entry.
	g := r.PathPrefix(conf.path("/g")).Subrouter()
	g.Path("/{path}").HandlerFunc(h).Methods("GET")

	// Late-resolved Path(): the verb comes first, so the route enters with an
	// empty path and its own {path} resolves after the prefix was joined.
	k := r.PathPrefix(conf.path("/k")).Subrouter()
	k.Methods("DELETE").Path("/{path}").HandlerFunc(h)

	m := r.PathPrefix(conf.path("/m")).Subrouter()
	m.Methods("POST").Path("/zz/{path}").HandlerFunc(h)

	// Verb-first chains (#691) on a resolved prefix and on the root router: the
	// verb call heads the chain, and nothing is documented but its own route.
	n := r.PathPrefix("/n").Subrouter()
	n.Methods("PUT").Path("/x").HandlerFunc(h)
	r.Methods("PATCH").Path("/root").HandlerFunc(h)

	// No Path() at all: no path of its own, so nothing to document.
	r.Methods("GET").HandlerFunc(h)

	registerVerb(r, "GET")

	// Nested unresolved prefixes are one segment each (#690).
	c1 := r.PathPrefix(conf.path("/c")).Subrouter()
	c2 := c1.PathPrefix(conf.path("/inner")).Subrouter()
	c2.HandleFunc("/leaf", h).Methods("GET")

	g1 := r.PathPrefix(conf.path("/g")).Subrouter()
	g2 := g1.PathPrefix(conf.path("/g2")).Subrouter()
	g3 := g2.PathPrefix(conf.path("/g3")).Subrouter()
	g3.HandleFunc("/deep", h).Methods("GET")

	v1 := r.PathPrefix("/v1").Subrouter()
	v2 := v1.PathPrefix("/v1").Subrouter()
	v2.HandleFunc("/twice", h).Methods("GET")

	w1 := r.PathPrefix("/api/v1").Subrouter()
	w2 := w1.PathPrefix("/v1").Subrouter()
	w2.HandleFunc("/tail", h).Methods("GET")

	_ = http.ListenAndServe(":8080", r)
}
