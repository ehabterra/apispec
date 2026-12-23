// Package main writes values of versioned packages' types in place: the
// component is named for the package's full path, whatever form the value takes.
package main

import (
	"encoding/json"
	"github.com/gofrs/uuid/v5"
	"net/http"

	"example.org/ext/foo.v4"
	"example.org/ext/lib/v2"
	"other.net/bbb/v2"
)

func send(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }

func generic[V any](w http.ResponseWriter, v V) { _ = json.NewEncoder(w).Encode(v) }

func value(w http.ResponseWriter, r *http.Request)   { send(w, lib.T{}) }
func pointer(w http.ResponseWriter, r *http.Request) { send(w, &lib.T{}) }
func slice(w http.ResponseWriter, r *http.Request)   { send(w, []lib.T{{}}) }
func mapped(w http.ResponseWriter, r *http.Request)  { send(w, map[string]lib.T{}) }
func convert(w http.ResponseWriter, r *http.Request) { send(w, lib.Num(1)) }
func helper(w http.ResponseWriter, r *http.Request)  { generic(w, lib.T{}) }
func dotted(w http.ResponseWriter, r *http.Request)  { send(w, foo.Doc{}) }
func dottedVar(w http.ResponseWriter, r *http.Request) {
	var v foo.Doc
	send(w, v)
}
func numVar(w http.ResponseWriter, r *http.Request) {
	var n lib.Num
	send(w, n)
}
func id(w http.ResponseWriter, r *http.Request)     { send(w, uuid.UUID{}) }
func idList(w http.ResponseWriter, r *http.Request) { send(w, []uuid.UUID{{}}) }
func idVar(w http.ResponseWriter, r *http.Request) {
	var u uuid.UUID
	send(w, u)
}
func otherT(w http.ResponseWriter, r *http.Request) { send(w, bbb.T{}) }
func otherVar(w http.ResponseWriter, r *http.Request) {
	var v bbb.T
	send(w, v)
}
func variable(w http.ResponseWriter, r *http.Request) {
	var v lib.T
	send(w, v)
}

// Selected from a versioned package, a function, a constant and a package
// variable are not types and keep their rendering.
func label(w http.ResponseWriter, r *http.Request)   { send(w, lib.Label()) }
func version(w http.ResponseWriter, r *http.Request) { send(w, lib.Version) }
func def(w http.ResponseWriter, r *http.Request)     { send(w, lib.Default) }

func main() {
	http.HandleFunc("GET /value", value)
	http.HandleFunc("GET /pointer", pointer)
	http.HandleFunc("GET /slice", slice)
	http.HandleFunc("GET /map", mapped)
	http.HandleFunc("GET /convert", convert)
	http.HandleFunc("GET /helper", helper)
	http.HandleFunc("GET /dotted", dotted)
	http.HandleFunc("GET /variable", variable)
	http.HandleFunc("GET /other", otherT)
	http.HandleFunc("GET /other-var", otherVar)
	http.HandleFunc("GET /num-var", numVar)
	http.HandleFunc("GET /uuid", id)
	http.HandleFunc("GET /uuid-list", idList)
	http.HandleFunc("GET /uuid-var", idVar)
	http.HandleFunc("GET /dotted-var", dottedVar)
	http.HandleFunc("GET /label", label)
	http.HandleFunc("GET /version", version)
	http.HandleFunc("GET /default", def)
	_ = http.ListenAndServe(":8080", nil)
}
