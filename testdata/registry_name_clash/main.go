// Package main uses types that share a package and type name with the
// well-known external types, next to a well-known one.
package main

import (
	"encoding/json"
	"net/http"

	"example.org/other/decimal"
	otherjson "example.org/other/json"
	"example.org/other/uuid"
	own "github.com/ehabterra/apispec/testdata/registry_name_clash/uuid"
)

// Clash holds types that are written as objects.
type Clash struct {
	ID    uuid.UUID            `json:"id"`
	IDs   []uuid.UUID          `json:"ids"`
	Own   own.UUID             `json:"own"`
	Price decimal.Decimal      `json:"price"`
	Raw   otherjson.RawMessage `json:"raw"`
	Any   json.RawMessage      `json:"any"`
}

func clash(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(Clash{}) }

func inline(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(uuid.UUID{}) }

func variable(w http.ResponseWriter, _ *http.Request) {
	var id uuid.UUID
	_ = json.NewEncoder(w).Encode(id)
}

func main() {
	http.HandleFunc("GET /clash", clash)
	http.HandleFunc("GET /inline", inline)
	http.HandleFunc("GET /variable", variable)
	_ = http.ListenAndServe(":8080", nil)
}
