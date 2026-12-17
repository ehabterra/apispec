// Package main registers http.Handler variables and parameters that share
// their name with another variable of the same function — most often the
// parameter of a middleware written in place (issue #814). What the one holds
// says nothing about the other.
package main

import (
	"encoding/json"
	"net/http"
	"os"
)

// Cat is cats's body.
type Cat struct {
	Lives int `json:"lives"`
}

// Dog is dogs's body.
type Dog struct {
	Tricks []string `json:"tricks"`
}

// Never is the body of a handler no route is given.
type Never struct {
	Nope bool `json:"nope"`
}

type cats struct{}

func (cats) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Cat{Lives: 9})
}

type dogs struct{}

func (dogs) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Dog{})
}

type never struct{}

func (never) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Never{})
}

var _ http.Handler = never{}

// guard is a wrapper with an answer, and a header it reads, of its own.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Auth") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// alt picks the handler at run time.
func alt() bool { return os.Getenv("ALT") != "" }

// register is the usual inline middleware: its parameter takes the name of the
// handler it is given.
func register(mux *http.ServeMux, pattern string, h http.Handler) {
	auth := func(h http.Handler) http.Handler { return guard(h) }
	mux.Handle(pattern+"/in", auth(h))
	mux.Handle(pattern, h)
}

// registerOnce has one caller.
func registerOnce(mux *http.ServeMux, h http.Handler) {
	auth := func(h http.Handler) http.Handler { return guard(h) }
	mux.Handle("GET /once", auth(h))
}

// registerWrites's closure writes its own h, not the parameter.
func registerWrites(mux *http.ServeMux, pattern string, h http.Handler) {
	auth := func(h http.Handler) http.Handler {
		h = guard(h)
		return h
	}
	mux.Handle(pattern+"/in", auth(h))
	mux.Handle(pattern, h)
}

// registerBeside registers its parameter beside a loop over others.
func registerBeside(mux *http.ServeMux, pattern string, h http.Handler, rest ...http.Handler) {
	for _, h := range rest {
		mux.Handle("GET /rest", h)
	}
	mux.Handle(pattern, h)
}

type server struct{ mux *http.ServeMux }

func (s server) register(pattern string, h http.Handler) {
	auth := func(h http.Handler) http.Handler { return guard(h) }
	s.mux.Handle(pattern+"/in", auth(h))
	s.mux.Handle(pattern, h)
}

// registerLocal assigns its local on a branch.
func (s server) registerLocal() {
	var h http.Handler = cats{}
	if alt() {
		h = dogs{}
	}
	auth := func(h http.Handler) http.Handler { return guard(h) }
	s.mux.Handle("GET /local", auth(h))
}

// registerBlocks gives each block an h of its own, each assigned twice.
func registerBlocks(mux *http.ServeMux) {
	{
		var h http.Handler = cats{}
		if alt() {
			h = guard(h)
		}
		mux.Handle("GET /block", h)
	}
	{
		var h http.Handler = dogs{}
		if alt() {
			h = guard(h)
		}
		mux.Handle("GET /block2", h)
	}
}

// registerPassed registers what its closure is passed, whichever handler the
// local of the same name holds.
func registerPassed(mux *http.ServeMux) {
	var h http.Handler = cats{}
	func(h http.Handler) { mux.Handle("GET /passed", h) }(dogs{})
	mux.Handle("GET /passed/local", h)
}

func main() {
	mux := http.NewServeMux()
	register(mux, "GET /cats", cats{})
	register(mux, "GET /dogs", dogs{})
	registerOnce(mux, cats{})
	registerWrites(mux, "GET /writes", cats{})
	registerWrites(mux, "GET /writes2", dogs{})
	registerBeside(mux, "GET /beside", cats{})
	registerBeside(mux, "GET /beside2", dogs{}, cats{})
	srv := server{mux: mux}
	srv.register("GET /method", cats{})
	srv.register("GET /method2", dogs{})
	srv.registerLocal()
	registerBlocks(mux)
	registerPassed(mux)
	_ = http.ListenAndServe(":8080", mux)
}
