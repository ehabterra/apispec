// Routes that name several verbs in one gorilla/mux Methods call (issue #870).
package main

import (
	"encoding/json"
	"net/http"
	"os"

	"github.com/gorilla/mux"
)

type In struct {
	Name string `json:"name"`
}

type Item struct {
	ID int `json:"id"`
}

func save(w http.ResponseWriter, r *http.Request) {
	var in In
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode(Item{ID: len(in.Name)})
}

// split answers each verb in an arm of its own.
func split(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(Item{})
	case http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	}
}

// register forwards the verbs it is given.
func register(r *mux.Router, path string, verbs ...string) {
	r.HandleFunc(path, save).Methods(verbs...)
}

// registerList does the same with a slice.
func registerList(r *mux.Router, path string, verbs []string) {
	r.HandleFunc(path, save).Methods(verbs...)
}

// registerPair takes two verbs by name.
func registerPair(r *mux.Router, path, first, second string) {
	r.HandleFunc(path, save).Methods(first, second)
}

func main() {
	r := mux.NewRouter()
	r.HandleFunc("/two", save).Methods("DELETE", "PUT")
	r.HandleFunc("/constants", save).Methods(http.MethodPost, http.MethodPut, http.MethodPatch)
	r.Methods("GET", "POST").Path("/first").HandlerFunc(save)
	r.Path("/middle").Methods("PUT", "PATCH").HandlerFunc(save)
	r.HandleFunc("/named", save).Methods("GET", "HEAD").Name("named")
	r.HandleFunc("/repeated", save).Methods("PUT", "put")
	r.HandleFunc("/split", split).Methods("GET", "DELETE")
	r.HandleFunc("/one", save).Methods("PATCH")

	verbs := []string{"PUT", "DELETE"}
	r.HandleFunc("/spread", save).Methods(verbs...)
	r.HandleFunc("/literal", save).Methods([]string{"GET", "PUT"}...)

	// Only the verb that can be read is documented.
	r.HandleFunc("/partly", save).Methods("PUT", os.Getenv("VERB"))

	api := r.PathPrefix("/api").Subrouter()
	api.HandleFunc("/sub", save).Methods("POST", "PUT")

	register(r, "/helper", "PUT", "PATCH")
	registerList(r, "/helper-list", []string{"POST", "PATCH"})
	registerPair(r, "/helper-pair", "GET", "DELETE")
	_ = http.ListenAndServe(":8080", r)
}
