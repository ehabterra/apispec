// Struct fields of fixed-size arrays. The array was documented as one element
// when the element is a named scalar, and as an unknown type where a struct used
// the same array type a second time. The enum of an element inside two containers
// was put on the inner container.
package main

import (
	"encoding/hex"
	"encoding/json"
	"net/http"
)

type Status string

const (
	On  Status = "on"
	Off Status = "off"
)

type Octet uint8

const Zero Octet = 0

// encoding/json writes [32]byte as an array of numbers, and the text of a type
// that has MarshalText.
type (
	Hash [32]byte
	Hex  [16]byte
	// Digest does not get methods from Hash, but it has its own.
	Digest Hash
	// Bare gets no methods from Digest, so it is numbers again.
	Bare Digest
	// Code is written by MarshalJSON, whose result is not known.
	Code [4]byte
)

func (c Code) MarshalJSON() ([]byte, error) {
	return []byte(`"` + hex.EncodeToString(c[:]) + `"`), nil
}

func (d Digest) MarshalText() ([]byte, error) { return hex.AppendEncode(nil, d[:]), nil }

func (h Hex) MarshalText() ([]byte, error) { return hex.AppendEncode(nil, h[:]), nil }

type User struct {
	Name string `json:"name"`
}

type Scalars struct {
	Direct  [2]Status            `json:"direct"`
	Pointer *[2]Status           `json:"pointer"`
	ByName  map[string][2]Status `json:"by_name"`
	Rows    [][2]Status          `json:"rows"`
	Slice   []Status             `json:"slice"`
	Grid    [][]Status           `json:"grid"`
	Groups  map[string][]Status  `json:"groups"`
	Raw     [2][]Octet           `json:"raw"`
	Sum     [3]byte              `json:"sum"`
	Hash    Hash                 `json:"hash"`
	Hex     Hex                  `json:"hex"`
	Digest  Digest               `json:"digest"`
	Digests []Digest             `json:"digests"`
	Bare    Bare                 `json:"bare"`
	Code    Code                 `json:"code"`
}

type Structs struct {
	Direct  [2]User            `json:"direct"`
	Pointer *[2]User           `json:"pointer"`
	ByName  map[string][2]User `json:"by_name"`
	Rows    [][2]User          `json:"rows"`
}

func scalars(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Scalars{}) }

func structs(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Structs{}) }

func main() {
	http.HandleFunc("GET /scalars", scalars)
	http.HandleFunc("GET /structs", structs)
	http.ListenAndServe(":8080", nil)
}
