// Package main uses two dependencies that share a package name and type names.
// What is learned about one of those types must not describe the other
// (issue #976).
package main

import (
	"encoding/json"
	"net/http"

	bv1 "example.net/b/v1"
	av1 "example.org/a/v1"
)

// UsesB is the only struct naming either Items, and it names b's.
type UsesB struct {
	X bv1.Items `json:"x"`
}

// UsesBothIDs names both packages' ID as fields.
type UsesBothIDs struct {
	A av1.ID `json:"a"`
	B bv1.ID `json:"b"`
}

func getA(w http.ResponseWriter, r *http.Request) {
	var v av1.Items
	_ = json.NewEncoder(w).Encode(v)
}

func getB(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(UsesB{})
}

func getIDs(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(UsesBothIDs{})
}

func main() {
	http.HandleFunc("/a", getA)
	http.HandleFunc("/b", getB)
	http.HandleFunc("/ids", getIDs)
	_ = http.ListenAndServe(":8080", nil)
}
