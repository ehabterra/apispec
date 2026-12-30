package main

import (
	"encoding/json"
	"net/http"
)

type Row []string

type Counts map[string]int

type Grid []Row

type Item struct {
	Title string `json:"title"`
}

// Req puts validator rules after `dive` on elements that are themselves of a
// named list or map type (issue #992). The limits belong to the field: the
// component of the element's type is shared with fields that set none.
type Req struct {
	Plain    [][]string        `json:"plain" validate:"dive,max=3"`
	Rows     []Row             `json:"rows" validate:"dive,max=3"`
	Maps     []Counts          `json:"maps" validate:"dive,max=3"`
	Pointers []*Row            `json:"pointers" validate:"dive,min=1"`
	Values   map[string]Row    `json:"values" validate:"max=9,dive,len=2"`
	Counted  map[string]Counts `json:"counted" validate:"dive,gte=1,lte=4"`
	Deep     []Row             `json:"deep" validate:"max=8,dive,max=3,dive,min=2"`
	Nested   [][]Row           `json:"nested" validate:"dive,max=5,dive,max=6"`
	Named    Grid              `json:"named" validate:"max=7,dive,max=4"`

	Free     []Row  `json:"free"`
	Required []Row  `json:"required" validate:"dive,required"`
	Items    []Item `json:"items" validate:"dive,max=3"`
}

func create(w http.ResponseWriter, r *http.Request) {
	var req Req
	_ = json.NewDecoder(r.Body).Decode(&req)
	_ = json.NewEncoder(w).Encode(req)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /reqs", create)
	_ = http.ListenAndServe(":8080", mux)
}
