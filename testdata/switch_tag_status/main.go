package main

import (
	"encoding/json"
	"net/http"
)

type Body struct {
	Error string `json:"error"`
}

type Problem struct {
	Code int    `json:"code"`
	Text string `json:"text"`
}

func (p *Problem) Reset()         { p.Code = 500 }
func (p Problem) Message() string { return p.Text }

func find(r *http.Request) *Problem {
	return &Problem{Code: len(r.URL.Path) + 400}
}

func status(r *http.Request) int { return len(r.URL.Path) + 400 }

func reply(w http.ResponseWriter, code int, v any) {
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// Narrowed (issue #933): each write sends the status its case tests.

func field(w http.ResponseWriter, r *http.Request) {
	p := find(r)
	switch p.Code {
	case http.StatusTooManyRequests:
		reply(w, p.Code, p)
	case http.StatusUnauthorized:
		reply(w, p.Code, Body{Error: p.Message()})
	}
}

func several(w http.ResponseWriter, r *http.Request) {
	switch code := status(r); code {
	case http.StatusUnauthorized, http.StatusForbidden:
		http.Error(w, "no", code)
	}
}

func fallen(w http.ResponseWriter, r *http.Request) {
	code := status(r)
	switch code {
	case http.StatusNotFound:
		w.Header().Set("X-Gone", "maybe")
		fallthrough
	case http.StatusGone:
		http.Error(w, "gone", code)
	}
}

// The case beats the values the variable was given.
func assigned(w http.ResponseWriter, r *http.Request) {
	code := http.StatusConflict
	if r.URL.Query().Has("x") {
		code = http.StatusLocked
	}
	switch code {
	case http.StatusLocked:
		reply(w, code, Body{})
	}
}

// remap answers 403 for the 401 it is given.
func remap(w http.ResponseWriter, code int, v any) {
	if code == http.StatusUnauthorized {
		code = http.StatusForbidden
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// hide answers 500 whatever it is given.
func hide(w http.ResponseWriter, code int, v any) {
	code = http.StatusInternalServerError
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func remapped(w http.ResponseWriter, r *http.Request) {
	switch code := status(r); code {
	case http.StatusUnauthorized:
		remap(w, code, Body{})
	}
}

func hidden(w http.ResponseWriter, r *http.Request) {
	switch code := status(r); code {
	case http.StatusUnauthorized:
		hide(w, code, Body{})
	}
}

// narrow switches on a code it is given, and hands it on.
func narrow(w http.ResponseWriter, code int) {
	switch code {
	case http.StatusUnauthorized:
		reply(w, code, Body{})
	}
}

func narrowed(w http.ResponseWriter, r *http.Request) { narrow(w, status(r)) }

// Kept unknown: the switch does not say what is sent.

func reassigned(w http.ResponseWriter, r *http.Request) {
	code := status(r)
	switch code {
	case http.StatusUnauthorized:
		code = status(r) + 1
		reply(w, code, Body{})
	}
}

func reset(w http.ResponseWriter, r *http.Request) {
	p := find(r)
	switch p.Code {
	case http.StatusUnauthorized:
		p.Reset()
		reply(w, p.Code, Body{})
	}
}

func other(w http.ResponseWriter, r *http.Request) {
	code, sent := status(r), status(r)
	switch code {
	case http.StatusUnauthorized:
		reply(w, sent, Body{})
	}
}

func fallback(w http.ResponseWriter, r *http.Request) {
	code := status(r)
	switch code {
	case http.StatusUnauthorized:
	default:
		reply(w, code, Body{})
	}
}

func looped(w http.ResponseWriter, r *http.Request) {
	code := status(r)
	switch code {
	case http.StatusUnauthorized:
		for range 2 {
			reply(w, code, Body{})
			code = status(r) + 2
		}
	}
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /field", field)
	mux.HandleFunc("GET /several", several)
	mux.HandleFunc("GET /fallen", fallen)
	mux.HandleFunc("GET /assigned", assigned)
	mux.HandleFunc("GET /narrowed", narrowed)
	mux.HandleFunc("GET /remapped", remapped)
	mux.HandleFunc("GET /hidden", hidden)
	mux.HandleFunc("GET /reassigned", reassigned)
	mux.HandleFunc("GET /reset", reset)
	mux.HandleFunc("GET /other", other)
	mux.HandleFunc("GET /fallback", fallback)
	mux.HandleFunc("GET /looped", looped)
	_ = http.ListenAndServe(":8080", mux)
}
