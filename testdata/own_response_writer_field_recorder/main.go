// Package main writes a body into a recorder held in a struct field, or
// returned by a call, typed as http.ResponseWriter. Typed as the writer is not
// being the response: the recorder's bytes are never sent, so only the handler's
// own writes are documented.
package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
)

type Item struct{ ID int }
type Err struct{ Msg string }

type app struct{ out http.ResponseWriter }

func discard() http.ResponseWriter { return httptest.NewRecorder() }

func enc(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }

func field(w http.ResponseWriter, r *http.Request) {
	a := app{out: httptest.NewRecorder()}
	_ = json.NewEncoder(a.out).Encode(Err{})
	w.WriteHeader(202)
	enc(w, Item{})
}

func fieldHelper(w http.ResponseWriter, r *http.Request) {
	a := app{out: httptest.NewRecorder()}
	enc(a.out, Err{})
	w.WriteHeader(202)
	enc(w, Item{})
}

func call(w http.ResponseWriter, r *http.Request) {
	enc(discard(), Err{})
	_ = json.NewEncoder(discard()).Encode(Err{})
	w.WriteHeader(202)
	enc(w, Item{})
}

func main() {
	m := http.NewServeMux()
	m.HandleFunc("GET /field", field)
	m.HandleFunc("GET /fieldhelper", fieldHelper)
	m.HandleFunc("GET /call", call)
	_ = http.ListenAndServe(":1", m)
}
