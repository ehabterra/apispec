// Package main names response headers by package variables that a
// package-level function literal reassigns (issue #801), or main writes
// through a range assignment (issue #821).
//
// A literal assigned to a package variable has no function record of its own,
// yet its body writes package state just as a function's does: a variable it
// reassigns starts as its initializer and ends as whatever the literal stores.
//
// Documented:
//
//	GET /shadowed  X-Shadow-Initial: the literal writes a local of the same
//	               name, never the package variable
//	GET /steady    X-Steady: written nowhere
//
// Not documented:
//
//	GET /mutable   the name a `var setup = func() {…}` reads from the
//	               environment
//	GET /nested    the name a literal inside a slice initializer stores
//	GET /deep      the name a literal nested in another, inside a map of
//	               structs, stores
package main

import (
	"encoding/json"
	"net/http"
	"os"
)

type Item struct {
	ID int `json:"id"`
}

var headerName = "X-Initial"

var setup = func() {
	headerName = os.Getenv("HEADER_NAME")
}

var shadowName = "X-Shadow-Initial"

var shadowSetup = func() {
	shadowName := "X-Local"
	_ = shadowName
}

var nestedName = "X-Nested-Initial"

var hooks = []func(){
	func() { nestedName = os.Getenv("NESTED_HEADER") },
}

var deepName = "X-Deep-Initial"

var registry = map[string]struct{ run func() }{
	"deep": {run: func() {
		inner := func() { deepName = os.Getenv("DEEP_HEADER") }
		inner()
	}},
}

var steadyName = "X-Steady"
var rangeKeyName = "X-Range-Key-Initial"
var rangeValueName = "X-Range-Value-Initial"
var rangeShadowName = "X-Range-Shadow-Initial"

func mutable(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(headerName, "1")
	_ = json.NewEncoder(w).Encode(Item{})
}

func shadowed(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(shadowName, "1")
	_ = json.NewEncoder(w).Encode(Item{})
}

func nested(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(nestedName, "1")
	_ = json.NewEncoder(w).Encode(Item{})
}

func deep(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(deepName, "1")
	_ = json.NewEncoder(w).Encode(Item{})
}

func steady(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(steadyName, "1")
	_ = json.NewEncoder(w).Encode(Item{})
}

func rangeKey(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(rangeKeyName, "1")
	_ = json.NewEncoder(w).Encode(Item{})
}
func rangeValue(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(rangeValueName, "1")
	_ = json.NewEncoder(w).Encode(Item{})
}
func rangeShadow(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(rangeShadowName, "1")
	_ = json.NewEncoder(w).Encode(Item{})
}

func main() {
	for rangeKeyName = range map[string]int{"X-Key": 1} {
	}
	for _, rangeValueName = range []string{"X-Value"} {
	}
	for rangeShadowName := range map[string]int{"X-Local": 1} {
		_ = rangeShadowName
	}

	setup()
	shadowSetup()
	for _, hook := range hooks {
		hook()
	}
	registry["deep"].run()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /range-key", rangeKey)
	mux.HandleFunc("GET /range-value", rangeValue)
	mux.HandleFunc("GET /range-shadow", rangeShadow)
	mux.HandleFunc("GET /mutable", mutable)
	mux.HandleFunc("GET /shadowed", shadowed)
	mux.HandleFunc("GET /nested", nested)
	mux.HandleFunc("GET /deep", deep)
	mux.HandleFunc("GET /steady", steady)
	_ = http.ListenAndServe(":8080", mux)
}
