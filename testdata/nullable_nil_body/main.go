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

// Parenthesised, the argument is the same variable.
func listParen(w http.ResponseWriter, r *http.Request) {
	var items []Item
	_ = json.NewEncoder(w).Encode((items))
}

// Initialised to nil in a method, whose metadata keeps no record of a var
// initialiser.
func (handlers) listNilInit(w http.ResponseWriter, r *http.Request) {
	var items []Item = nil
	_ = json.NewEncoder(w).Encode(items)
}

// A function and a method share a name; each body is judged by its own writes.
func show(w http.ResponseWriter, r *http.Request) {
	var items []Item
	_ = json.NewEncoder(w).Encode(items)
}

// Two writes of one type under one status: the empty arm sends [] and the
// other null, so the status admits null.
func mergeSameType(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("empty") != "" {
		found := []Item{}
		_ = json.NewEncoder(w).Encode(found)
		return
	}
	var none []Item
	_ = json.NewEncoder(w).Encode(none)
}

// --- not widened ---

func (handlers) show(w http.ResponseWriter, r *http.Request) {
	items := []Item{}
	_ = json.NewEncoder(w).Encode(items)
}

// The range variable shadows the nil one; what is written is the element.
func listRangeShadow(w http.ResponseWriter, r *http.Request) {
	var items []Item
	_ = items
	for _, items := range [][]Item{{}} {
		_ = json.NewEncoder(w).Encode(items)
	}
}

// Initialised to nil, then filled through its address.
func listNilInitAddressed(w http.ResponseWriter, r *http.Request) {
	var items []Item = nil
	p := &items
	*p = fetch()
	_ = json.NewEncoder(w).Encode(items)
}

// Two route closures in one method each declare items, one with a value. The
// record cannot tell the declarations apart, so neither is widened.
func (handlers) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /method-closure-fetched", func(w http.ResponseWriter, r *http.Request) {
		var items = fetch()
		_ = json.NewEncoder(w).Encode(items)
	})
	mux.HandleFunc("GET /method-closure-nil", func(w http.ResponseWriter, r *http.Request) {
		var items []Item
		_ = json.NewEncoder(w).Encode(items)
	})
}

// A false len comparison proves the slice non-nil, and the if sets a literal
// in the other arm, so no path reaches the encode holding nil.
func listLenZero(w http.ResponseWriter, r *http.Request) {
	var items []Item
	if len(items) == 0 {
		items = []Item{}
	}
	_ = json.NewEncoder(w).Encode(items)
}

// A false disjunction proves both sides false, so items is non-nil after the
// if; the true arm sets a literal.
func listNilOrOther(w http.ResponseWriter, r *http.Request) {
	var items []Item
	if items == nil || r.URL.Query().Get("empty") != "" {
		items = []Item{}
	}
	_ = json.NewEncoder(w).Encode(items)
}

// The nil write comes after the encode and cannot reach it (issue #949).
func listWrittenAfter(w http.ResponseWriter, r *http.Request) {
	tags := fetch()
	_ = json.NewEncoder(w).Encode(tags)
	tags = nil
	_ = tags
}

// The nil write is late in a loop body, so it reaches the next iteration's
// encode.
func listNilNextIteration(w http.ResponseWriter, r *http.Request) {
	items := []Item{}
	for i := 0; i < 2; i++ {
		_ = json.NewEncoder(w).Encode(items)
		items = nil
	}
}

// The arm that sets nil returns before the encode, so it cannot reach it.
func listNilThenReturn(w http.ResponseWriter, r *http.Request) {
	items := []Item{}
	if r.URL.Query().Get("empty") != "" {
		items = nil
		return
	}
	_ = json.NewEncoder(w).Encode(items)
}

// One arm replaces the unset value by a call result; the other keeps nil.
func listMaybeFetched(w http.ResponseWriter, r *http.Request) {
	var items []Item
	if r.URL.Query().Get("b") != "" {
		items = fetch()
	}
	_ = json.NewEncoder(w).Encode(items)
}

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
	mux.HandleFunc("GET /list-written-after", listWrittenAfter)
	mux.HandleFunc("GET /list-len-zero", listLenZero)
	mux.HandleFunc("GET /list-nil-or-other", listNilOrOther)
	mux.HandleFunc("GET /list-nil-next-iteration", listNilNextIteration)
	mux.HandleFunc("GET /list-nil-then-return", listNilThenReturn)
	mux.HandleFunc("GET /list-maybe-fetched", listMaybeFetched)
	mux.HandleFunc("GET /list-addressed", listAddressed)
	mux.HandleFunc("GET /list-paren", listParen)
	mux.HandleFunc("GET /list-nil-init", handlers{}.listNilInit)
	mux.HandleFunc("GET /show-func", show)
	mux.HandleFunc("GET /show-method", handlers{}.show)
	mux.HandleFunc("GET /merge-same-type", mergeSameType)
	mux.HandleFunc("GET /list-range-shadow", listRangeShadow)
	mux.HandleFunc("GET /list-nil-init-addressed", listNilInitAddressed)
	handlers{}.register(mux)
	mux.HandleFunc("GET /list-closure", func(w http.ResponseWriter, r *http.Request) {
		var items []Item
		_ = json.NewEncoder(w).Encode(items)
	})
	_ = http.ListenAndServe(":8080", mux)
}
