// Gorilla/mux chains in which another matcher comes before PathPrefix, and its neighbours
// (#833, #1194, #1222).
package main

import (
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
)

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }

func main() {
	r := mux.NewRouter()

	// With a subrouter.
	a := r.PathPrefix("/v1").Subrouter()
	a.HandleFunc("/a", h).Methods("GET")
	b := r.PathPrefix("/v2").Host("{host}").Subrouter()
	b.HandleFunc("/b", h).Methods("GET")
	c := r.Host("{host}").PathPrefix("/v3").Subrouter()
	c.HandleFunc("/c", h).Methods("GET")
	d := r.Schemes("http").PathPrefix("/v4").Subrouter()
	d.HandleFunc("/d", h).Methods("GET")
	e := r.NewRoute().PathPrefix("/v5").Subrouter()
	e.HandleFunc("/e", h).Methods("GET")
	f := r.StrictSlash(true).PathPrefix("/v6").Subrouter()
	f.HandleFunc("/f", h).Methods("GET")
	nested := a.Host("{host}").PathPrefix("/nested").Subrouter()
	nested.HandleFunc("/n", h).Methods("GET")
	twice := r.PathPrefix("/p").Subrouter().PathPrefix("/q").Subrouter()
	twice.HandleFunc("/g", h).Methods("GET")
	pass(r.Name("arg").PathPrefix("/arg").Subrouter())

	// With a handler on the prefix itself.
	r.Methods("GET").PathPrefix("/files/").Handler(http.HandlerFunc(h))
	r.Host("{host}").PathPrefix("/host/").Methods("GET").HandlerFunc(h)
	r.Methods("GET").Host("{host}").PathPrefix("/both/").HandlerFunc(h)
	r.Methods("GET").PathPrefix("/one").PathPrefix("/two/").HandlerFunc(h)
	r.Methods("GET").PathPrefix("/outer").Path("/exact").HandlerFunc(h)
	a.Methods("GET", "PUT").PathPrefix("/sub/").HandlerFunc(h)
	register(r, "DELETE", "/helper/")
	register(r, "PUT", "/other/")

	// Two prefixes, and a subrouter with a verb that a helper gets.
	two := r.PathPrefix("/x").PathPrefix("/y").Subrouter()
	two.HandleFunc("/s", h).Methods("GET")
	r.PathPrefix("/z").PathPrefix("/w/").HandlerFunc(h).Methods("GET")
	verb := r.PathPrefix("/verb").Methods("GET").Subrouter()
	plain(verb)

	// A parameter in such a prefix, which the handler reads or not (#1291).
	r.Methods("GET").PathPrefix("/typed/{id}/").HandlerFunc(typed)
	r.PathPrefix("/last/{id}/").Methods("GET").HandlerFunc(typed)
	r.PathPrefix("/prefix/{id}/").HandlerFunc(typed)
	r.Methods("GET").PathPrefix("/unread/{id}/").HandlerFunc(h)

	// A router as the handler has routes of its own, and is none.
	r.Methods("GET").PathPrefix("/child").Handler(child())

	_ = http.ListenAndServe(":3000", r)
}

func typed(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	w.Header().Set("X-Id", strconv.Itoa(id))
	w.WriteHeader(http.StatusNoContent)
}

func pass(r *mux.Router) { r.HandleFunc("/m", h).Methods("GET") }

func plain(r *mux.Router) { r.HandleFunc("/a", h) }

func register(r *mux.Router, verb, prefix string) {
	r.Methods(verb).PathPrefix(prefix).HandlerFunc(h)
}

func child() http.Handler {
	c := mux.NewRouter()
	c.HandleFunc("/child/c", h).Methods("GET")
	return c
}
