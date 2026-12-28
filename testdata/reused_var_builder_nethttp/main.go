// Fixture for #1053 (regression), net/http: variables that nothing routes on
// but that are written more than once. A query builder rebuilt step by step
// reads its parameters from the request in every step; each must stay
// documented, through nested helpers too, and so must a string builder, a
// request replaced with WithContext and a context extended with WithValue.
package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

type DB struct{}

func (d *DB) Model(v any) *DB              { return d }
func (d *DB) Where(q string, a ...any) *DB { return d }
func (d *DB) Order(q string) *DB           { return d }
func (d *DB) Find(v any) *DB               { return d }

type User struct {
	Name string `json:"name"`
}

var db = &DB{}

func byActive(r *http.Request, q *DB) *DB {
	if r.URL.Query().Get("active") != "" {
		q = q.Where("active = ?", r.URL.Query().Get("active"))
	}
	return q
}

func byName(r *http.Request, q *DB) *DB {
	q = q.Where("name = ?", r.URL.Query().Get("name"))
	q = q.Order(r.URL.Query().Get("sort"))
	return q
}

func search(r *http.Request) []User {
	var us []User
	q := db.Model(&User{})
	q = byActive(r, q)
	q = byName(r, q)
	q.Find(&us)
	return us
}

func listUsers(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(search(r))
}

func listInline(w http.ResponseWriter, r *http.Request) {
	var us []User
	q := db.Model(&User{})
	if r.URL.Query().Get("a") != "" {
		q = q.Where("a = ?", r.URL.Query().Get("a"))
	}
	q = q.Where("b = ?", r.URL.Query().Get("b"))
	q.Find(&us)
	_ = json.NewEncoder(w).Encode(us)
}

// The shape that lost its second parameter: one helper, the builder written in
// an if and again after it, the handler only forwarding the result.
func searchTwice(r *http.Request) []User {
	var us []User
	q := db.Model(&User{})
	if r.URL.Query().Get("active") != "" {
		q = q.Where("active = ?", r.URL.Query().Get("active"))
	}
	q = q.Where("name = ?", r.URL.Query().Get("name"))
	q.Find(&us)
	return us
}

func listTwice(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(searchTwice(r))
}

func listBuilder(w http.ResponseWriter, r *http.Request) {
	var sb strings.Builder
	sb.WriteString(r.URL.Query().Get("first"))
	sb = strings.Builder{}
	sb.WriteString(r.URL.Query().Get("second"))
	_, _ = w.Write([]byte(sb.String()))
}

func listContext(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ctx = context.WithValue(ctx, "trace", r.URL.Query().Get("trace"))
	ctx = context.WithValue(ctx, "tenant", r.URL.Query().Get("tenant"))
	_ = ctx
	w.WriteHeader(http.StatusNoContent)
}

func listRequest(w http.ResponseWriter, r *http.Request) {
	req := r
	req = req.WithContext(context.Background())
	req = req.WithContext(context.WithValue(req.Context(), "k", r.URL.Query().Get("k")))
	_ = req
	w.WriteHeader(http.StatusNoContent)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /users", listUsers)
	mux.HandleFunc("GET /inline", listInline)
	mux.HandleFunc("GET /twice", listTwice)
	mux.HandleFunc("GET /builder", listBuilder)
	mux.HandleFunc("GET /context", listContext)
	mux.HandleFunc("GET /request", listRequest)
	_ = http.ListenAndServe(":8080", mux)
}
