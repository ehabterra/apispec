// Package main registers gorilla/mux handlers on a path prefix (#832).
package main

import (
	"net/http"

	"github.com/gorilla/mux"
)

func h(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("q")
	w.WriteHeader(http.StatusAccepted)
}

func item(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }

func logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { next.ServeHTTP(w, r) })
}

func stripped() *mux.Router {
	sub := mux.NewRouter()
	sub.HandleFunc("/item", item).Methods("GET")
	return sub
}

func unstripped() *mux.Router {
	sub := mux.NewRouter()
	sub.HandleFunc("/plain/item", item).Methods("GET")
	return sub
}

func main() {
	r := mux.NewRouter()
	r.HandleFunc("/ok", h).Methods("GET")
	r.PathPrefix("/func/").HandlerFunc(h)
	r.PathPrefix("/get/").Methods("GET").HandlerFunc(h)
	r.PathPrefix("/last/").HandlerFunc(h).Methods("GET")
	r.PathPrefix("/handler/").Handler(http.HandlerFunc(h)).Methods("GET")
	r.PathPrefix("/wrapped/").Handler(logged(http.HandlerFunc(h))).Methods("GET")
	r.PathPrefix("/noslash").HandlerFunc(h).Methods("GET")
	r.PathPrefix("/users/{id}/").HandlerFunc(h).Methods("GET")
	r.Methods("GET").PathPrefix("/first/").HandlerFunc(h)
	r.PathPrefix("/files/").Handler(http.StripPrefix("/files/", http.FileServer(http.Dir("static"))))

	held := r.PathPrefix("/held/")
	held.HandlerFunc(h).Methods("GET")
	r.PathPrefix("/outer").Path("/exact").HandlerFunc(h).Methods("GET")

	// A prefix of a subrouter, and one that only groups.
	api := r.PathPrefix("/api").Subrouter()
	api.HandleFunc("/items", item).Methods("GET")
	api.PathPrefix("/rest/").HandlerFunc(h).Methods("GET")

	// Mounted routers are their routes, and no operation of their own.
	r.PathPrefix("/mounted").Handler(http.StripPrefix("/mounted", stripped()))
	r.PathPrefix("/plain").Handler(unstripped())

	_ = http.ListenAndServe(":3000", r)
}
