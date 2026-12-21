// Fixture: struct fields carrying the json ",string" option are documented as
// strings when encoding/json quotes them (issue #912), and keep their own type
// when the option does not apply (double pointers, slices, self-marshaling
// types).
package main

import (
	"encoding/json"
	"net/http"
)

type ID int64
type Count ID
type AliasID = int64
type PtrID = *ID

type JSONInt int

func (j JSONInt) MarshalJSON() ([]byte, error) { return []byte("1"), nil }

type JSONUint8Int int

func (j JSONUint8Int) MarshalJSON() ([]uint8, error) { return []uint8("1"), nil }

// CountOverMarshal defines a new type over JSONInt. Defined types do not
// inherit methods from their target, so encoding/json quotes it.
type CountOverMarshal JSONInt

// CountWithMarshal defines a new type over ID with its own MarshalJSON method,
// so encoding/json does not quote it.
type CountWithMarshal ID

func (c CountWithMarshal) MarshalJSON() ([]byte, error) { return []byte("1"), nil }

type TextInt int

func (t TextInt) MarshalText() ([]byte, error) { return []byte("x"), nil }

type PtrTextInt int

func (t *PtrTextInt) MarshalText() ([]byte, error) { return []byte("x"), nil }

type Big struct {
	ID               int64            `json:"id"`
	Str              int64            `json:"str,string"`
	Float            float64          `json:"float,string"`
	Bool             bool             `json:"bool,string"`
	Ptr              *int             `json:"ptr,string"`
	PtrPtr           **int            `json:"ptrptr,string"`
	Named            ID               `json:"named,string"`
	Count            Count            `json:"count,string"`
	CountOverMarshal CountOverMarshal `json:"count_over_marshal,string"`
	CountWithMarshal CountWithMarshal `json:"count_with_marshal,string"`
	Alias            AliasID          `json:"alias,string"`
	PtrAlias         PtrID            `json:"ptralias,string"`
	PtrPtrAlias      *PtrID           `json:"ptrptralias,string"`
	Marshal          JSONInt          `json:"marshal,string"`
	MarshalUint8     JSONUint8Int     `json:"marshal_uint8,string"`
	Text             TextInt          `json:"text,string"`
	PtrText          *PtrTextInt      `json:"ptrtext,string"`
	Slice            []int            `json:"slice,string"`
	NoName           int              `json:",string"`
	Omit             int              `json:"omit,omitempty,string"`
	Inner            struct {
		N int `json:"n,string"`
	} `json:"inner"`
}

type Outer struct {
	Big
}

func big(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Big{})
}

func outer(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Outer{})
}

func anon(w http.ResponseWriter, r *http.Request) {
	var v struct {
		N     int `json:"n,string"`
		Named ID  `json:"named,string"`
		Plain int `json:"plain"`
	}
	_ = json.NewEncoder(w).Encode(v)
}

func decode(w http.ResponseWriter, r *http.Request) {
	var v Big
	_ = json.NewDecoder(r.Body).Decode(&v)
	w.WriteHeader(http.StatusNoContent)
}

func main() {
	http.HandleFunc("GET /big", big)
	http.HandleFunc("GET /outer", outer)
	http.HandleFunc("GET /anon", anon)
	http.HandleFunc("POST /decode", decode)
	_ = http.ListenAndServe(":8080", nil)
}
