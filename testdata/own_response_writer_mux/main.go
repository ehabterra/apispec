// Package main answers through a ResponseWriter type of its own that records the
// status and forwards WriteHeader (#657): the status is the call on the wrapper,
// at the frame the body is written in. A type that writes into a buffer is no
// response.
package main

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/gorilla/mux"
)

type Item struct {
	ID int `json:"id"`
}

type APIError struct {
	Message string `json:"message"`
}

// rw records the status and forwards it.
type rw struct {
	http.ResponseWriter
	status int
}

func (r *rw) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// buffered satisfies http.ResponseWriter and keeps everything it is given.
type buffered struct {
	http.ResponseWriter
	body bytes.Buffer
	code int
}

func (b *buffered) WriteHeader(code int)        { b.code = code }
func (b *buffered) Write(p []byte) (int, error) { return b.body.Write(p) }

type ctx struct {
	W *rw
	R *http.Request
}

func (c *ctx) JSON(status int, v any) {
	c.W.Header().Set("Content-Type", "application/json")
	c.W.WriteHeader(status)
	_ = json.NewEncoder(c.W).Encode(v)
}

func create(w http.ResponseWriter, r *http.Request) {
	x := &ctx{W: &rw{ResponseWriter: w}, R: r}
	if r.URL.Query().Get("x") != "" {
		x.JSON(http.StatusNotFound, APIError{"missing"})
		return
	}
	x.JSON(http.StatusCreated, Item{})
}

func inline(w http.ResponseWriter, r *http.Request) {
	out := &rw{ResponseWriter: w}
	out.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(out).Encode(Item{ID: 1})
}

func recorded(w http.ResponseWriter, r *http.Request) {
	b := &buffered{}
	b.WriteHeader(http.StatusTeapot)
	_ = json.NewEncoder(b).Encode(Item{ID: 2})
	w.WriteHeader(http.StatusNoContent)
}

func main() {
	r := mux.NewRouter()
	r.HandleFunc("/create", create).Methods("POST")
	r.HandleFunc("/inline", inline).Methods("POST")
	r.HandleFunc("/recorder", recorded).Methods("POST")
	_ = http.ListenAndServe(":8080", r)
}
