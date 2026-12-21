// Fixture for issue #914: with schema.nullableWhenNil on, a response BODY
// whose value can be a nil slice/map/pointer is written as `null` and must be
// documented as admitting null. A body whose origin is a literal, make, new,
// &T{} or unknown (a call result) stays plain.
package main

import (
	"encoding/json"
	"net/http"
)

type Item struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func fetch() []Item { return []Item{{ID: 1}} }

// --- widened ---

func listNil(w http.ResponseWriter, r *http.Request) {
	var items []Item
	_ = json.NewEncoder(w).Encode(items)
}

func listAppend(w http.ResponseWriter, r *http.Request) {
	var items []Item
	for _, it := range fetch() {
		items = append(items, it)
	}
	_ = json.NewEncoder(w).Encode(items)
}

func mapNil(w http.ResponseWriter, r *http.Request) {
	var m map[string]Item
	_ = json.NewEncoder(w).Encode(m)
}

func ptrNil(w http.ResponseWriter, r *http.Request) {
	var p *Item
	_ = json.NewEncoder(w).Encode(p)
}

func explicitNil(w http.ResponseWriter, r *http.Request) {
	items := []Item{}
	if r.URL.Query().Get("empty") != "" {
		items = nil
	}
	_ = json.NewEncoder(w).Encode(items)
}

// Through a helper: the body is the helper's parameter, followed to the
// handler's own variable.
func writeJSON(w http.ResponseWriter, v any) {
	_ = json.NewEncoder(w).Encode(v)
}

func listViaHelper(w http.ResponseWriter, r *http.Request) {
	var items []Item
	writeJSON(w, items)
}

type handlers struct{}

// A method handler: its writes are recorded on the method, not a function.
func (handlers) list(w http.ResponseWriter, r *http.Request) {
	var items []Item
	_ = json.NewEncoder(w).Encode(items)
}

// --- not widened ---

// Overwritten by a call result: of unknown nil-ness.
func listReassigned(w http.ResponseWriter, r *http.Request) {
	var items []Item
	items = fetch()
	_ = json.NewEncoder(w).Encode(items)
}

// Filled through its address, which is no assignment.
func listAddressed(w http.ResponseWriter, r *http.Request) {
	var items []Item
	_ = json.NewDecoder(r.Body).Decode(&items)
	_ = json.NewEncoder(w).Encode(items)
}

func listLiteral(w http.ResponseWriter, r *http.Request) {
	items := []Item{}
	_ = json.NewEncoder(w).Encode(items)
}

func listMake(w http.ResponseWriter, r *http.Request) {
	items := make([]Item, 0)
	_ = json.NewEncoder(w).Encode(items)
}

func listMakeAppend(w http.ResponseWriter, r *http.Request) {
	items := make([]Item, 0)
	for _, it := range fetch() {
		items = append(items, it)
	}
	_ = json.NewEncoder(w).Encode(items)
}

func listFetched(w http.ResponseWriter, r *http.Request) {
	items := fetch()
	_ = json.NewEncoder(w).Encode(items)
}

func ptrLiteral(w http.ResponseWriter, r *http.Request) {
	p := &Item{}
	_ = json.NewEncoder(w).Encode(p)
}

func structBody(w http.ResponseWriter, r *http.Request) {
	var it Item
	_ = json.NewEncoder(w).Encode(it)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /list-nil", listNil)
	mux.HandleFunc("GET /list-append", listAppend)
	mux.HandleFunc("GET /map-nil", mapNil)
	mux.HandleFunc("GET /ptr-nil", ptrNil)
	mux.HandleFunc("GET /explicit-nil", explicitNil)
	mux.HandleFunc("GET /list-literal", listLiteral)
	mux.HandleFunc("GET /list-make", listMake)
	mux.HandleFunc("GET /list-make-append", listMakeAppend)
	mux.HandleFunc("GET /list-fetched", listFetched)
	mux.HandleFunc("GET /ptr-literal", ptrLiteral)
	mux.HandleFunc("GET /struct", structBody)
	mux.HandleFunc("GET /list-helper", listViaHelper)
	mux.HandleFunc("GET /list-method", handlers{}.list)
	mux.HandleFunc("GET /list-reassigned", listReassigned)
	mux.HandleFunc("GET /list-addressed", listAddressed)
	mux.HandleFunc("GET /list-closure", func(w http.ResponseWriter, r *http.Request) {
		var items []Item
		_ = json.NewEncoder(w).Encode(items)
	})
	_ = http.ListenAndServe(":8080", mux)
}
