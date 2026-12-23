// Fixture for issue #948: with schema.nullableWhenNil on, a named type whose
// underlying type is nilable (a slice, map, pointer, ...) marshals a nil value
// to `null` exactly as the unnamed type does, so it must admit null too. A
// named type with its own MarshalJSON stays out, and a named basic stays plain.
package main

import (
	"encoding/json"
	"net/http"

	"nullable-named-nil/other"
)

type Reaction struct {
	Emoji string `json:"emoji"`
}

// Reactions is a named slice: a nil value is written as `null`.
type Reactions []Reaction

// TagsByName is a named map, and NotePtr a named pointer.
type TagsByName map[string]string
type NotePtr *string

// Count is a named basic type: its zero value is 0, never null.
type Count int

// CustomReactions decides its own encoding, so nothing is inferred about it.
type CustomReactions []Reaction

func (CustomReactions) MarshalJSON() ([]byte, error) { return []byte("[]"), nil }

// CustomAlias is a true alias of a type in another package: it keeps
// Custom's MarshalJSON, so a nil value is [] and never null.
type CustomAlias = other.Custom

// CustomDefined is a defined type over other.Custom: it inherits no methods,
// so its nil value is null like any other slice.
type CustomDefined other.Custom

// PlainAlias is a true alias of an ordinary named slice: nil is null.
type PlainAlias = other.Plain

type Post struct {
	Tags          []string        `json:"tags"`
	Reactions     Reactions       `json:"reactions"`
	ByName        TagsByName      `json:"byName"`
	Count         Count           `json:"count"`
	Custom        CustomReactions `json:"custom"`
	CustomAlias   CustomAlias     `json:"customAlias"`
	CustomDefined CustomDefined   `json:"customDefined"`
	PlainAlias    PlainAlias      `json:"plainAlias"`
}

func listTags(w http.ResponseWriter, r *http.Request) {
	var tags []string
	_ = json.NewEncoder(w).Encode(tags)
}

func listReactions(w http.ResponseWriter, r *http.Request) {
	var rs Reactions
	_ = json.NewEncoder(w).Encode(rs)
}

func listByName(w http.ResponseWriter, r *http.Request) {
	var m TagsByName
	_ = json.NewEncoder(w).Encode(m)
}

func listCount(w http.ResponseWriter, r *http.Request) {
	var c Count
	_ = json.NewEncoder(w).Encode(c)
}

func listCustom(w http.ResponseWriter, r *http.Request) {
	var c CustomReactions
	_ = json.NewEncoder(w).Encode(c)
}

func listCustomAlias(w http.ResponseWriter, r *http.Request) {
	var a CustomAlias
	_ = json.NewEncoder(w).Encode(a)
}

func listCustomDefined(w http.ResponseWriter, r *http.Request) {
	var d CustomDefined
	_ = json.NewEncoder(w).Encode(d)
}

func listPlainAlias(w http.ResponseWriter, r *http.Request) {
	var p PlainAlias
	_ = json.NewEncoder(w).Encode(p)
}

func getPost(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Post{})
}

type Page[T any] struct {
	Data T `json:"data"`
}

// The type parameter Page.T shadows this nilable package declaration.
type T []int

func getPage(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Page[Reaction]{})
}

func writeBare[T any](w http.ResponseWriter) {
	var v T
	_ = json.NewEncoder(w).Encode(v)
}

func getGeneric(w http.ResponseWriter, r *http.Request) {
	writeBare[Reaction](w)
}

func getNamed(w http.ResponseWriter, r *http.Request) {
	var v T
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /tags", listTags)
	mux.HandleFunc("GET /reactions", listReactions)
	mux.HandleFunc("GET /by-name", listByName)
	mux.HandleFunc("GET /count", listCount)
	mux.HandleFunc("GET /custom", listCustom)
	mux.HandleFunc("GET /custom-alias", listCustomAlias)
	mux.HandleFunc("GET /custom-defined", listCustomDefined)
	mux.HandleFunc("GET /plain-alias", listPlainAlias)
	mux.HandleFunc("GET /post", getPost)
	mux.HandleFunc("GET /page", getPage)
	mux.HandleFunc("GET /generic", getGeneric)
	mux.HandleFunc("GET /named", getNamed)
	_ = http.ListenAndServe(":8080", mux)
}
