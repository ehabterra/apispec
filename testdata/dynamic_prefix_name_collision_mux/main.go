// Issue #687 on gorilla/mux: unresolved PathPrefix subrouter.
package main

import (
	"net/http"

	"github.com/gorilla/mux"
)

type Config struct{ base string }

func (c *Config) BaseUri(res string) string { return c.base + res }

func h(w http.ResponseWriter, r *http.Request) {}

// registerVerb takes the verb as a parameter: the head cannot resolve it, so
// the continuation must still document the route.
func registerVerb(r *mux.Router, method string) {
	r.Methods(method).Path("/paramverb").HandlerFunc(h)
}

func main() {
	r := mux.NewRouter()
	conf := &Config{}

	a := r.PathPrefix(conf.BaseUri("/a")).Subrouter()
	a.HandleFunc("/item/{path}", h).Methods("GET")

	e := r.PathPrefix("/e/{path}").Subrouter()
	e.HandleFunc(conf.BaseUri("/x"), h).Methods("GET")

	f := r.PathPrefix(conf.BaseUri("/f")).Subrouter()
	f2 := f.PathPrefix("/{path}").Subrouter()
	f2.HandleFunc("/y", h).Methods("GET")

	// Receiver-style Path(): resolved at entry.
	g := r.PathPrefix(conf.BaseUri("/g")).Subrouter()
	g.Path("/{path}").HandlerFunc(h).Methods("GET")

	// Late-resolved Path(): the verb comes first, so the route enters with an
	// empty path and its own {path} resolves after the prefix was joined.
	k := r.PathPrefix(conf.BaseUri("/k")).Subrouter()
	k.Methods("DELETE").Path("/{path}").HandlerFunc(h)

	m := r.PathPrefix(conf.BaseUri("/m")).Subrouter()
	m.Methods("POST").Path("/zz/{path}").HandlerFunc(h)

	// Verb-first chains (#691) on a resolved prefix and on the root router: the
	// verb call heads the chain, and nothing is documented but its own route.
	n := r.PathPrefix("/n").Subrouter()
	n.Methods("PUT").Path("/x").HandlerFunc(h)
	r.Methods("PATCH").Path("/root").HandlerFunc(h)

	// No Path() at all: no path of its own, so nothing to document.
	r.Methods("GET").HandlerFunc(h)

	registerVerb(r, "GET")

	_ = http.ListenAndServe(":8080", r)
}
