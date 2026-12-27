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

// area is a sub-router that carries what its handlers need.
type area struct {
	*mux.Router
	name string
}

func newArea(name string) *area {
	a := &area{Router: mux.NewRouter(), name: name}
	a.HandleFunc("/area/item", item).Methods("GET")
	return a
}

// hidden returns a router as a plain handler.
func hidden() http.Handler {
	sub := http.NewServeMux()
	sub.HandleFunc("GET /item", item)
	return sub
}

// front serves its routes through a router it keeps in a field.
type front struct{ routes *mux.Router }

func (f *front) ServeHTTP(w http.ResponseWriter, r *http.Request) { f.routes.ServeHTTP(w, r) }

func newFront() *front {
	f := &front{routes: mux.NewRouter()}
	f.routes.HandleFunc("/front/item", item).Methods("GET")
	return f
}

func again() *mux.Router {
	sub := mux.NewRouter()
	sub.HandleFunc("/plain/again", item).Methods("GET")
	return sub
}

// serve is given handlers and routers alike.
func serve(r *mux.Router, prefix string, h http.Handler) {
	r.PathPrefix(prefix).Handler(h).Methods("GET")
}

func handed() *mux.Router {
	sub := mux.NewRouter()
	sub.HandleFunc("/handed-router/item", item).Methods("GET")
	return sub
}

// passed calls its parameter, not the function of that name.
func passed(r *mux.Router, again func() http.Handler) {
	r.PathPrefix("/passed/").Handler(again()).Methods("GET")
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
	r.PathPrefix("/files/").Handler(http.StripPrefix("/files/", http.FileServer(http.Dir("static"))))

	held := r.PathPrefix("/held/")
	held.HandlerFunc(h).Methods("GET")
	r.PathPrefix("/outer").Path("/exact").HandlerFunc(h).Methods("GET")

	// A prefix of a subrouter, and one that only groups.
	api := r.PathPrefix("/api").Subrouter()
	api.HandleFunc("/items", item).Methods("GET")
	api.PathPrefix("/rest/").HandlerFunc(h).Methods("GET")
	api.Methods("GET").Path("/own").HandlerFunc(h)
	api.Methods("PUT").Path("/own").Handler(logged(http.HandlerFunc(item)))

	// Mounted routers are their routes, and no operation of their own.
	r.PathPrefix("/mounted").Handler(http.StripPrefix("/mounted", stripped()))
	r.PathPrefix("/plain").Handler(unstripped())
	r.PathPrefix("/plain").Path("/again").Handler(again())
	serve(r, "/handed", http.HandlerFunc(h))
	serve(r, "/handed-router", handed())
	serve(r, "/handed-area", newArea("third"))
	local := handed()
	serve(r, "/handed-local", local)
	serve(r, "/handed-strip", http.StripPrefix("/handed-strip", handed()))
	passed(r, func() http.Handler { return http.HandlerFunc(h) })

	// So is a value that embeds a router, wrapped or not.
	first := newArea("first")
	r.PathPrefix("/area").Handler(first)
	r.PathPrefix("/logged-area").Handler(logged(newArea("second")))
	r.PathPrefix("/front").Handler(newFront())
	r.PathPrefix("/hidden").Handler(http.StripPrefix("/hidden", hidden()))

	_ = http.ListenAndServe(":3000", r)
}
