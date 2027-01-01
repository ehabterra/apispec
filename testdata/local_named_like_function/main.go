// Handler variables that share a name with a function of the package (issue
// #874). A variable is what it holds, whatever it is called.
package main

import (
	"encoding/json"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
)

type In struct {
	Name string `json:"name"`
}

type Item struct {
	ID int `json:"id"`
}

type Other struct {
	Text string `json:"text"`
}

// create stores an item.
func create(w http.ResponseWriter, r *http.Request) {
	var in In
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "bad", http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode(Item{})
}

func other(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(Other{}) }

// both answers two verbs.
func both(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(Item{})
	case http.MethodPut:
		w.WriteHeader(http.StatusAccepted)
	}
}

// logged wraps a handler.
func logged(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r) }
}

var handlers = map[string]http.HandlerFunc{"o": other}

type api struct{ h http.HandlerFunc }

// parameter is handed a handler under the function's name.
func parameter(r chi.Router, create http.HandlerFunc) {
	r.Post("/parameter", create)
}

// unknownParameter is handed one that is only known at run time.
func unknownParameter(r chi.Router, create http.HandlerFunc) {
	r.Post("/unknown-parameter", create)
}

func locals(r chi.Router, a api) {
	{
		create := handlers[os.Getenv("H")]
		r.Post("/map", create)
	}
	{
		create := a.h
		r.Post("/field", create)
	}
	{
		create := other
		r.Post("/function", create)
	}
	{
		create := func(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(Other{}) }
		r.Post("/literal", create)
	}
	{
		var create http.HandlerFunc
		if os.Getenv("H") != "" {
			create = other
		}
		r.Post("/declared", create)
	}
	{
		create := handlers["o"]
		r.Post("/wrapped", logged(create))
	}
}

// renamed is locals under names no function has: both document the same.
func renamed(r chi.Router, a api) {
	{
		held := handlers[os.Getenv("H")]
		r.Post("/renamed/map", held)
	}
	{
		held := a.h
		r.Post("/renamed/field", held)
	}
	{
		held := other
		r.Post("/renamed/function", held)
	}
	{
		held := func(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(Other{}) }
		r.Post("/renamed/literal", held)
	}
	{
		var held http.HandlerFunc
		if os.Getenv("H") != "" {
			held = other
		}
		r.Post("/renamed/declared", held)
	}
	{
		held := handlers["o"]
		r.Post("/renamed/wrapped", logged(held))
	}
}

func main() {
	r := chi.NewRouter()
	r.Post("/real", create)
	r.Post("/real-wrapped", logged(create))

	// The variable of this name is declared after the function is used, and
	// holds the function itself.
	r.Post("/before", create)
	create := create
	r.Post("/itself", create)
	same := create
	r.Post("/renamed/itself", same)

	chosen := handlers[os.Getenv("H")]
	r.Post("/general", chosen)
	r.Post("/general-wrapped", logged(chosen))
	{
		both := handlers[os.Getenv("H")]
		r.HandleFunc("/dispatch", both)
		r.HandleFunc("/renamed/dispatch", chosen)
	}
	parameter(r, other)
	unknownParameter(r, chosen)
	locals(r, api{h: other})
	renamed(r, api{h: other})
	_ = http.ListenAndServe(":8080", r)
}
