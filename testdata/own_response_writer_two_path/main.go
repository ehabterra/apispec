// Package main has a writer that forwards the status on one path and sends a
// different one on the other. It is not known to send the status it was given,
// so that status is not documented, and the code it does send is the one seen.
package main

import (
	"encoding/json"
	"net/http"
)

type Item struct{ ID int }
type Err struct{ Msg string }

// drops sends small codes as given and every other as a 500.
type drops struct{ http.ResponseWriter }

func (d *drops) WriteHeader(c int) {
	if c < 400 {
		d.ResponseWriter.WriteHeader(c)
		return
	}
	d.ResponseWriter.WriteHeader(500)
}

// keeps forwards on every path.
type keeps struct {
	http.ResponseWriter
	n int
}

func (k *keeps) WriteHeader(c int) {
	if k.n == 0 {
		k.n = c
		k.ResponseWriter.WriteHeader(c)
	}
}

func drop(w http.ResponseWriter, r *http.Request) {
	x := &drops{w}
	x.WriteHeader(404)
	_ = json.NewEncoder(x).Encode(Err{})
}

func keep(w http.ResponseWriter, r *http.Request) {
	x := &keeps{ResponseWriter: w}
	x.WriteHeader(201)
	_ = json.NewEncoder(x).Encode(Item{})
}

func main() {
	m := http.NewServeMux()
	m.HandleFunc("GET /drop", drop)
	m.HandleFunc("GET /keep", keep)
	_ = http.ListenAndServe(":1", m)
}
