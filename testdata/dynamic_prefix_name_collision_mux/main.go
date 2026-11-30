// Issue #687 on gorilla/mux: unresolved PathPrefix subrouter.
package main

import (
	"net/http"

	"github.com/gorilla/mux"
)

type Config struct{ base string }

func (c *Config) BaseUri(res string) string { return c.base + res }

func h(w http.ResponseWriter, r *http.Request) {}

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

	// Chain-style registration: the route's own path resolves after the prefix
	// has been joined.
	g := r.PathPrefix(conf.BaseUri("/g")).Subrouter()
	g.Path("/{path}").HandlerFunc(h).Methods("GET")

	_ = http.ListenAndServe(":8080", r)
}
