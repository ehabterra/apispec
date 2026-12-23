package main

import (
	"encoding/json"
	"net/http"
)

// ZeroBounds exercises zero-valued bounds (issue #929): `minimum: 0`,
// `maximum: 0` and `minLength`/`maxLength: 0` are real constraints and must
// reach the document, as are `minItems`/`maxItems: 0` on a list (issue #969). An
// unsigned kind states its lower bound of 0, and a field with no declared bound
// carries none.
type ZeroBounds struct {
	Qty   int    `json:"qty" validate:"min=0,max=0"`
	Count uint   `json:"count"`
	Code  string `json:"code" validate:"min=0,max=0"`
	Plain int    `json:"plain"`
	Label string `json:"label"`

	Retired []string `json:"retired" validate:"max=0"`
	Exact   []string `json:"exact" validate:"len=0"`
	Each    []string `json:"each" validate:"min=0,dive,max=0"`
	Nothing [0]int   `json:"nothing"`
	List    []string `json:"list"`
}

func create(w http.ResponseWriter, r *http.Request) {
	var zb ZeroBounds
	_ = json.NewDecoder(r.Body).Decode(&zb)
	_ = json.NewEncoder(w).Encode(zb)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /bounds", create)
	_ = http.ListenAndServe(":8080", mux)
}
