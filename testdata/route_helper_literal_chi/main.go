// Package main registers chi routes through function literals that capture a
// router and take the path and the handler.
package main

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type User struct {
	Name string `json:"name"`
}

type Order struct {
	ID int `json:"id"`
}

func users(w http.ResponseWriter, r *http.Request)  { json.NewEncoder(w).Encode([]User{}) }
func orders(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Order{}) }

func auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// routes is mounted twice: each mount has its own copies of the routes.
func routes(m chi.Router) {
	reg := func(path string, h http.HandlerFunc) { m.Get(path, h) }
	reg("/users", users)
	reg("/orders", orders)
}

// two registers on one of its routers only; the login check is on the other.
func two(admin, pub chi.Router) {
	admin.Use(auth)
	reg := func(path string, h http.HandlerFunc) { pub.Get(path, h) }
	reg("/users", users)
	reg("/orders", orders)
	admin.Get("/stats", orders)
}

func main() {
	r := chi.NewRouter()

	// On the root router.
	handle := func(method, path string, h http.HandlerFunc) { r.Method(method, path, h) }
	get := func(path string, h http.HandlerFunc) { handle("GET", path, h) }
	post := func(path string, h http.HandlerFunc) { handle("POST", path, h) }
	get("/users", users)
	post("/orders", orders)

	// On a router with a login check, mounted under a prefix.
	secure := chi.NewRouter()
	secure.Use(auth)
	private := func(path string, h http.HandlerFunc) { secure.Get(path, h) }
	private("/users", users)
	private("/orders", orders)
	r.Mount("/secure", secure)

	admin, pub := chi.NewRouter(), chi.NewRouter()
	two(admin, pub)
	r.Mount("/admin", admin)
	r.Mount("/pub", pub)

	r.Route("/v1", routes)
	r.Route("/v2", func(q chi.Router) { routes(q) })

	// The helper makes a router of its own for each call.
	module := func(path string, h http.HandlerFunc) {
		q := chi.NewRouter()
		q.Get("/list", h)
		r.Mount(path, q)
	}
	module("/m1", users)
	module("/m2", orders)

	// The router name is another variable at this call; the helper keeps its own.
	{
		r := "shadow"
		_ = r
		get("/shadowed", orders)
	}

	_ = http.ListenAndServe(":8080", r)
}
