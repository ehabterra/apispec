// Fixture: a struct field whose type has no schema mapping must not serialize
// as a null property.
//
// `Err error` is the shape that surfaced it (gitea's ErrPushRejected). metadata
// classifies `error` as primitive, so the mapper skipped the $ref branch for
// it, found no case for it either, and returned a nil schema — which was stored
// as `properties: {Err: null}`. That is not a vaguer description than `{}`, it
// is an invalid document: ReDoc dereferences every property and dies with
// "Cannot read properties of null (reading '$ref')".
//
// `error` keeps its object schema. The complex fields get the empty schema
// because encoding/json refuses to marshal them.
package main

import (
	"encoding/json"
	"net/http"
)

// PushFailure mirrors the shape from the wild: an error field beside ordinary
// ones, all exported and all serialized.
type PushFailure struct {
	Message string `json:"message"`
	StdOut  string `json:"stdout"`
	Err     error  `json:"err"`
}

// Sample carries the other types metadata calls primitive but cannot map,
// including inside a slice and a map: the fallback has to apply where the
// schema is BUILT, or a container stores the nil as `items: null` /
// `additionalProperties: null` one level up.
type Sample struct {
	Name     string                `json:"name"`
	Ratio    complex128            `json:"ratio"`
	Smaller  complex64             `json:"smaller"`
	Series   []complex64           `json:"series"`
	ByName   map[string]complex128 `json:"by_name"`
	Optional *complex64            `json:"optional"`
}

// Box holds arbitrary JSON values, including scalars and arrays (#913).
type Box struct {
	Value any                    `json:"value"`
	Meta  map[string]any         `json:"meta"`
	Other interface{}            `json:"other"`
	Attrs map[string]interface{} `json:"attrs"`
}

func box(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Box{})
}

func stats(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"count": 2, "names": []string{"a", "b"}}
	_ = json.NewEncoder(w).Encode(out)
}

func failure(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(PushFailure{Message: "rejected"})
}

func sample(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Sample{Name: "s"})
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /failure", failure)
	mux.HandleFunc("GET /sample", sample)
	mux.HandleFunc("GET /box", box)
	mux.HandleFunc("GET /stats", stats)
	http.ListenAndServe(":8080", mux)
}
