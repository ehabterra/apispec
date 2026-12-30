// Fixture: a project's own router type that registers with a chained call,
// `r.mux.With().Method(verb, pattern, h)`. That chain is inside the router, so
// it is the same route again and not the next one of a statement (issue #871).
package main

import (
	"encoding/json"
	"net/http"

	"router-wrapper-chained-chi/web"
)

type Item struct {
	ID string `json:"id"`
}

func list(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode([]Item{{ID: "1"}})
}

func main() {
	m := web.New()
	m.Get("/top", list)
	m.Group("/items", func() {
		m.Get("/list", list)
		m.Methods("GET,POST", "/both", list)
	})
	_ = http.ListenAndServe(":8080", m)
}
