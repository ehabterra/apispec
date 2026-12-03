// Package main mounts gorilla/mux sub-routers through handler-to-handler
// middleware on either side of http.StripPrefix (issue #734):
// `PathPrefix(p).Handler(logMW(http.StripPrefix(p, sub)))` serves sub's routes
// under p exactly as the bare stripped mount does.
package main

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gorilla/mux"
)

type Item struct {
	ID string `json:"id"`
}

func logMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

func usersHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "users"})
}

func itemsHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "items"})
}

func localHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "local"})
}

func timeoutHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "timeout"})
}

func plainHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "plain"})
}

func main() {
	r := mux.NewRouter()

	// Middleware outside the strip wrapper: served at /api/users.
	api := mux.NewRouter()
	api.HandleFunc("/users", usersHandler).Methods("GET")
	r.PathPrefix("/api").Handler(logMW(http.StripPrefix("/api", api)))

	// Middleware inside the strip wrapper: served at /in/items.
	in := mux.NewRouter()
	in.HandleFunc("/items", itemsHandler).Methods("GET")
	r.PathPrefix("/in").Handler(http.StripPrefix("/in", logMW(in)))

	// The wrapped mount held in a local first: served at /lh/l.
	lh := mux.NewRouter()
	lh.HandleFunc("/l", localHandler).Methods("GET")
	h := logMW(http.StripPrefix("/lh", lh))
	r.PathPrefix("/lh").Handler(h)

	// A middleware taking more than the handler: served at /to/t.
	to := mux.NewRouter()
	to.HandleFunc("/t", timeoutHandler).Methods("GET")
	r.PathPrefix("/to").Handler(http.TimeoutHandler(http.StripPrefix("/to", to), time.Second, "timeout"))

	// Unstripped: mux hands plain the full path, so its /p is served at /p,
	// never at /plain/p.
	plain := mux.NewRouter()
	plain.HandleFunc("/p", plainHandler).Methods("GET")
	r.PathPrefix("/plain").Handler(logMW(plain))

	// A stripped FileServer behind a middleware is no router mount.
	r.PathPrefix("/static/").Handler(logMW(http.StripPrefix("/static/", http.FileServer(http.Dir(".")))))

	_ = http.ListenAndServe(":8080", r)
}
