// Package main holds responders whose body argument is a binary expression
// (issue #661).
//
// `http.Error(w, "bad path "+r.URL.Path, 400)` is the commonest net/http
// error shape, and its body is a string exactly as much as `"nope"` is. The
// expression's type is a fact go/types already has; a binary body that carried
// none documented its status with no content at all.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
)

const prefix = "/api"

// plain is the literal shape the concatenation must match.
func plain(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "nope", http.StatusNotFound)
}

// built is the issue's shape: a literal joined to a selector into the request.
func built(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "bad path "+r.URL.Path, http.StatusBadRequest)
}

// nested parenthesises the right operand: the outer and inner sums are both
// strings.
func nested(w http.ResponseWriter, r *http.Request) {
	x := r.URL.Query().Get("x")
	http.Error(w, "a: "+(x+"b"), http.StatusConflict)
}

// wrapped parenthesises the whole sum: the argument is the parenthesis, and
// its type is the sum's.
func wrapped(w http.ResponseWriter, r *http.Request) {
	http.Error(w, ("bad path " + r.URL.Path), http.StatusGone)
}

// formatted is the Sprintf body beside them, already a string through the
// call's return type.
func formatted(w http.ResponseWriter, r *http.Request) {
	http.Error(w, fmt.Sprintf("bad %s", r.URL.Path), http.StatusUnprocessableEntity)
}

// compared encodes a comparison: the body is a bool, not the string operands
// it compares.
func compared(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(r.URL.Path == "/x")
}

// wrappedCompared parenthesises a comparison: still a bool, not a string.
func wrappedCompared(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode((r.URL.Path == "/x"))
}

// summed encodes integer arithmetic: the body is an int.
func summed(w http.ResponseWriter, r *http.Request) {
	n := len(r.URL.Path)
	_ = json.NewEncoder(w).Encode(n * 2)
}

// quotedNumber encodes a string that happens to spell a number: JSON writes
// "123", a string, whatever its contents.
func quotedNumber(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode("123")
}

// wrappedQuotedNumber parenthesises the same string: still a string.
func wrappedQuotedNumber(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(("123"))
}

// bareNumber encodes an untyped integer constant: the number itself.
func bareNumber(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode((123))
}

// hexNumber encodes an integer written in hex: JSON writes 16, a number.
func hexNumber(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode((0x10))
}

// separatedNumber encodes an integer with digit separators: still an integer.
func separatedNumber(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(1_000)
}

// separatedFraction is the negative case: separators do not make a float an
// integer.
func separatedFraction(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(1_000.5)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /plain", plain)
	mux.HandleFunc("GET /built", built)
	mux.HandleFunc("GET /nested", nested)
	mux.HandleFunc("GET /wrapped", wrapped)
	mux.HandleFunc("GET /formatted", formatted)
	mux.HandleFunc("GET /compared", compared)
	mux.HandleFunc("GET /wrapped-compared", wrappedCompared)
	mux.HandleFunc("GET /summed", summed)
	mux.HandleFunc("GET /quoted-number", quotedNumber)
	mux.HandleFunc("GET /wrapped-quoted-number", wrappedQuotedNumber)
	mux.HandleFunc("GET /bare-number", bareNumber)
	mux.HandleFunc("GET /hex-number", hexNumber)
	mux.HandleFunc("GET /separated-number", separatedNumber)
	mux.HandleFunc("GET /separated-fraction", separatedFraction)
	// Registration paths composed with +: the path must not change now that the
	// sum carries a type.
	mux.HandleFunc("GET "+prefix+"/x", plain)
	mux.HandleFunc("GET /api"+"/y", plain)
	_ = http.ListenAndServe(":8080", mux)
}
