// Package main hands a chi router to a function held in a variable. The call
// binds no parameter of that function, so the router's prefix is not known in
// its body: its routes are left out rather than documented at the root.
package main

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type Out struct {
	ID string `json:"id"`
}

func h(w http.ResponseWriter, q *http.Request) { w.WriteHeader(204) }

func direct(g chi.Router) { g.Get("/direct", h) }
func plain(g chi.Router)  { g.Get("/plain", h) }
func nested(g chi.Router) {
	g.Route("/in", func(q chi.Router) { g.Get("/nested", h) })
}

func write(w http.ResponseWriter, id string) {
	_ = json.NewEncoder(w).Encode(Out{ID: id})
}

// get answers through a variable: the response is write's.
func get(w http.ResponseWriter, q *http.Request) {
	send := write
	send(w, "1")
}

func main() {
	r := chi.NewRouter()

	ctl := chi.NewRouter()
	r.Mount("/ctl", ctl)
	direct(ctl)

	pf := plain
	sub := chi.NewRouter()
	r.Mount("/pf", sub)
	pf(sub)

	ne := nested
	ne(sub)

	r.Get("/get", get)
	_ = http.ListenAndServe("", r)
}
