package main

import (
	"encoding/json"
	"net/http"
)

type Names []string

// MoreNames is a type of its own over Names.
type MoreNames Names

type Labels map[string]string

type Code string

type Item struct {
	ID int `json:"id"`
}

type Items []Item

// Req puts validator limits on fields of named slice and map types (issue
// #974). Each limit is the field's own: the named type's component is shared
// with the fields that set another limit, or none.
type Req struct {
	Plain   []string `json:"plain" validate:"max=5"`
	Named   Names    `json:"named" validate:"max=5"`
	Bounded Names    `json:"bounded" validate:"required,min=1,max=3"`
	Pointer *Names   `json:"pointer" validate:"max=4"`
	Diving  Names    `json:"diving" validate:"max=6,dive,min=2"`
	Labels  Labels   `json:"labels" validate:"max=7"`
	Items   Items    `json:"items" validate:"min=1"`
	// Documented has a comment of its own.
	Documented Names `json:"documented" validate:"len=2"`

	Free     Names `json:"free"`
	Required Names `json:"required" validate:"required"`
	Single   Item  `json:"single" validate:"required"`
	Code     Code  `json:"code" validate:"max=8"`
}

// Tree is used by itself, and names a type another body used first.
type Tree struct {
	Children Trees     `json:"children" validate:"max=5"`
	Kids     []Tree    `json:"kids"`
	Again    MoreNames `json:"again" validate:"max=9"`
	Two      *Names    `json:"two" validate:"lte=1"`
}

type Trees []Tree

func create(w http.ResponseWriter, r *http.Request) {
	var req Req
	_ = json.NewDecoder(r.Body).Decode(&req)
	_ = json.NewEncoder(w).Encode(req)
}

func grow(w http.ResponseWriter, r *http.Request) {
	var tree Tree
	_ = json.NewDecoder(r.Body).Decode(&tree)
	_ = json.NewEncoder(w).Encode(Names{})
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /req", create)
	mux.HandleFunc("POST /tree", grow)
	_ = http.ListenAndServe(":8080", mux)
}
