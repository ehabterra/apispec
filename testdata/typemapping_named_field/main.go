// Package main reproduces issue #930: a typeMapping for a named type with a
// basic underlying kind has no effect on a struct field, because the field's
// type is resolved to its underlying kind before the mapping is consulted.
package main

import (
	"encoding/json"
	"net/http"

	"example.com/tm/money"
)

// Count is a local named numeric type with no mapping; it must still document
// as its underlying kind.
type Count uint

type Order struct {
	Ptr    *money.Cents `json:"ptr"`
	Price  money.Cents  `json:"price" validate:"min=5"`
	Local  money.Cents  `json:"local"`
	Choice money.Cents  `json:"choice" validate:"oneof=0 1"`
	Plain  Count        `json:"plain"`
}

func create(w http.ResponseWriter, r *http.Request) {
	var o Order
	_ = json.NewDecoder(r.Body).Decode(&o)
	_ = json.NewEncoder(w).Encode(o)
}

func main() {
	http.HandleFunc("POST /orders", create)
	_ = http.ListenAndServe(":8080", nil)
}
