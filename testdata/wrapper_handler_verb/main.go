// Registrations that state no verb, written directly, in a function and in a
// method (issue #873). The three document the same operations.
package main

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type Item struct {
	ID int `json:"id"`
}

func item(w http.ResponseWriter, r *http.Request)       { _ = json.NewEncoder(w).Encode(Item{}) }
func createItem(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(Item{}) }
func deleteItem(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }

// both answers two verbs.
func both(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(Item{})
	case http.MethodPut:
		w.WriteHeader(http.StatusAccepted)
	}
}

type server struct{ r chi.Router }

func (s *server) every(p string, h http.HandlerFunc) { s.r.HandleFunc(p, h) }
func (s *server) mount(p string, h http.HandlerFunc) { s.r.Handle(p, h) }

// Post states its verb by its name, whatever the handler is called.
func (s *server) Post(p string, h http.HandlerFunc) { s.r.HandleFunc(p, h) }

// add states its verb by the call it makes.
func (s *server) add(p string, h http.HandlerFunc) { s.r.Patch(p, h) }

func every(r chi.Router, p string, h http.HandlerFunc) { r.HandleFunc(p, h) }

func main() {
	r := chi.NewRouter()
	s := &server{r}

	r.HandleFunc("/direct/item", item)
	r.HandleFunc("/direct/create", createItem)
	r.HandleFunc("/direct/delete", deleteItem)
	r.HandleFunc("/direct/both", both)

	every(r, "/function/item", item)
	every(r, "/function/create", createItem)
	every(r, "/function/delete", deleteItem)
	every(r, "/function/both", both)

	s.every("/method/item", item)
	s.every("/method/create", createItem)
	s.every("/method/delete", deleteItem)
	s.every("/method/both", both)

	s.mount("/handle/item", item)
	s.mount("/handle/create", createItem)
	s.mount("/handle/delete", deleteItem)
	s.mount("/handle/both", both)

	s.Post("/named", item)
	s.add("/stated", item)
	_ = http.ListenAndServe(":8080", r)
}
