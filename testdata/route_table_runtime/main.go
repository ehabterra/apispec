// Fixture: a route table that is read from a file when the program starts, so
// neither the verbs nor the paths of its routes are in the source. That
// registration is reported; the ones beside it are documented.
package main

import (
	"encoding/json"
	"net/http"
	"os"
)

type User struct {
	ID string `json:"id"`
}

type route struct{ Method, Path string }

func health(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }

func user(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(User{}) }

func main() {
	var table []route
	if data, err := os.ReadFile("routes.json"); err == nil {
		_ = json.Unmarshal(data, &table)
	}
	mux := http.NewServeMux()
	for _, rt := range table {
		mux.HandleFunc(rt.Method+" "+rt.Path, user)
	}
	mux.HandleFunc("GET /health", health)
	mux.HandleFunc("GET /users", user)
	_ = http.ListenAndServe(":8080", mux)
}
