// Package main covers the OpenAPI format of every Go numeric kind (issue #915):
// each integer and float names its width, so a client generator does not
// default an int64 ID to a 32-bit int.
package main

import (
	"encoding/json"
	"net/http"
)

// ID is a named numeric type; it documents the format of its underlying kind.
type ID int64

// Cents is a second named numeric type, used as a field by value.
type Cents int64

// Big holds one field of every numeric kind, plus the shapes that wrap one.
type Big struct {
	Int     int     `json:"int"`
	Int8    int8    `json:"int8"`
	Int16   int16   `json:"int16"`
	Int32   int32   `json:"int32"`
	Int64   int64   `json:"int64"`
	Rune    rune    `json:"rune"`
	Uint    uint    `json:"uint"`
	Uint8   uint8   `json:"uint8"`
	Uint16  uint16  `json:"uint16"`
	Uint32  uint32  `json:"uint32"`
	Uint64  uint64  `json:"uint64"`
	Byte    byte    `json:"byte"`
	Float32 float32 `json:"float32"`
	Float64 float64 `json:"float64"`

	Ptr     *int64             `json:"ptr"`
	IDs     []int64            `json:"ids"`
	Weights map[string]float32 `json:"weights"`
	Raw     []byte             `json:"raw"`
	Named   ID                 `json:"named"`
	Price   Cents              `json:"price"`
	Name    string             `json:"name"`
	Email   string             `json:"email" validate:"email"`
}

func big(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Big{})
}

// count answers with a bare int64: the top-level body carries the format too.
func count(w http.ResponseWriter, r *http.Request) {
	var n int64 = 42
	_ = json.NewEncoder(w).Encode(n)
}

// ratios answers with a top-level slice of float64.
func ratios(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode([]float64{0.5})
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /big", big)
	mux.HandleFunc("GET /count", count)
	mux.HandleFunc("GET /ratios", ratios)
	_ = http.ListenAndServe(":8080", mux)
}
