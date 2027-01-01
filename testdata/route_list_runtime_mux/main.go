package main

import (
	"encoding/json"
	"net/http"
	"os"

	"github.com/gorilla/mux"
)

type route struct{ Pattern string }

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }

func add(r *mux.Router, p string) { r.HandleFunc(p, h).Methods("GET") }

func main() {
	root := mux.NewRouter()
	r := root.PathPrefix("/api").Subrouter()
	b, _ := os.ReadFile("c.json")
	var rs []route
	_ = json.Unmarshal(b, &rs)
	for _, x := range rs {
		add(r, x.Pattern)
	}
	add(r, "/{Pattern}") // known, though it looks like an entry of the list
	_ = http.ListenAndServe(":8080", root)
}
