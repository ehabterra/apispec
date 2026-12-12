// Package main sets response headers from net/http handlers (issue #363).
//
// Documented:
//
//	GET  /items         X-Total-Count and Link under 200
//	POST /items         X-Request-Id under 400, 429 and 201 (set ahead of
//	                    every branch); Retry-After under 429 only (set on its
//	                    arm); Location under 201 only
//	GET  /search        X-Total-Count, set by a helper the handler calls first
//	GET  /named         Link, its value a named constant decoded as Go reads it
//
// Not documented:
//
//	a header whose name is decided at runtime
//	w.Header().Get — a read
//	Content-Type — a media type, never a header
//	X-Outbound on a request the handler builds
//	X-Only on a handler that writes nothing: it gains no response
//	X-Late, set after WriteHeader put the headers on the wire — whether or
//	not the status it wrote can be read
//	a header named by a package variable that is reassigned at runtime
//	X-Maybe, set by a helper only on one of its paths
package main

import (
	"encoding/json"
	"net/http"
	"os"
	"strconv"
)

type Item struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Error struct {
	Message string `json:"message"`
}

func list(w http.ResponseWriter, r *http.Request) {
	items := []Item{{ID: 1, Name: "a"}}
	w.Header().Set("X-Total-Count", strconv.Itoa(len(items)))
	w.Header().Set("Link", `</items?page=2>; rel="next"`)
	_ = json.NewEncoder(w).Encode(items)
}

func create(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Request-Id", "req-1")
	var in Item
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(Error{Message: err.Error()})
		return
	}
	if in.Name == "" {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	w.Header().Set("Location", "/items/1")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(in)
}

func setTotal(w http.ResponseWriter, n int) {
	w.Header().Set("X-Total-Count", strconv.Itoa(n))
}

func maybeTag(w http.ResponseWriter, n int) {
	if n > 0 {
		w.Header().Set("X-Maybe", "1")
	}
}

func search(w http.ResponseWriter, r *http.Request) {
	items := []Item{{ID: 1, Name: "a"}}
	setTotal(w, len(items))
	maybeTag(w, len(items))
	_ = json.NewEncoder(w).Encode(items)
}

func negatives(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(r.Method+"-Echo", "1")
	_ = w.Header().Get("X-Read")
	w.Header().Set("Content-Type", "application/json")
	out, _ := http.NewRequest(http.MethodGet, "https://upstream.example.test/v1", nil)
	out.Header.Set("X-Outbound", "1")
	_ = out
	_ = json.NewEncoder(w).Encode(Item{})
}

func headerOnly(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Only", "1")
}

func late(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusAccepted)
	w.Header().Set("X-Late", "1")
	_ = json.NewEncoder(w).Encode(Item{})
}

// lateRuntime commits the headers under a status only known at runtime.
func lateRuntime(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(statusFor(r))
	w.Header().Set("X-Late", "1")
	_ = json.NewEncoder(w).Encode(Item{})
}

func statusFor(r *http.Request) int {
	n, _ := strconv.Atoi(r.URL.Query().Get("status"))
	return n
}

const nextLink = "</items?page=2>; rel=\"next\""

func named(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Link", nextLink)
	_ = json.NewEncoder(w).Encode([]Item{})
}

// headerName starts as X-Initial, but the header main sets is whatever the
// environment names.
var headerName = "X-Initial"

func mutable(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(headerName, "1")
	_ = json.NewEncoder(w).Encode(Item{})
}

func main() {
	headerName = os.Getenv("HEADER_NAME")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /items", list)
	mux.HandleFunc("POST /items", create)
	mux.HandleFunc("GET /search", search)
	mux.HandleFunc("GET /negatives", negatives)
	mux.HandleFunc("GET /header-only", headerOnly)
	mux.HandleFunc("GET /late", late)
	mux.HandleFunc("GET /late-runtime", lateRuntime)
	mux.HandleFunc("GET /named", named)
	mux.HandleFunc("GET /mutable", mutable)
	_ = http.ListenAndServe(":8080", mux)
}
