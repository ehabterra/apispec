package main

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
)

// show insists on a numeric id, read straight from the map (issue #911).
func show(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode(id)
}

// child reads one variable as a number and the other as text.
func child(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.ParseInt(vars["id"], 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode([]any{id, vars["name"]})
}

// twice reads the id as a number and then as text.
func twice(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	if _, err := strconv.Atoi(vars["id"]); err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode(vars["id"])
}

func nameOf(r *http.Request) string { return mux.Vars(r)["id"] }

// helped parses the id, and also hands the request to a helper that reads it.
func helped(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode([]any{id, nameOf(r)})
}

type items struct{}

// get is show as a method.
func (items) get(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode(id)
}

type notes struct{}

// get shares its name with the other, and takes any id.
func (*notes) get(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	_ = json.NewEncoder(w).Encode(vars["id"])
}

func main() {
	r := mux.NewRouter()
	r.HandleFunc("/items/{id}", show).Methods("GET")
	r.HandleFunc("/items/{id}/children/{name}", child).Methods("GET")
	r.HandleFunc("/twice/{id}", twice).Methods("GET")
	r.HandleFunc("/helped/{id}", helped).Methods("GET")
	r.HandleFunc("/method/{id}", items{}.get).Methods("GET")
	r.HandleFunc("/pointer/{id}", (&notes{}).get).Methods("GET")
	_ = http.ListenAndServe(":8080", r)
}
