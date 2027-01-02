// Package main exercises one status write that can send several statuses,
// followed by a body: every status that can carry a body has it (issues #1041
// and #1010).
package main

import (
	"encoding/json"
	"net/http"
)

type AuthError struct {
	Reason string `json:"reason"`
}

type Conflict struct {
	ID string `json:"id"`
}

type Item struct {
	Name string `json:"name"`
}

func send(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }

// fail writes a body for two statuses of one case, and none for the rest.
func fail(w http.ResponseWriter, code int) {
	switch code {
	case 401, 403:
		w.WriteHeader(code)
		send(w, AuthError{})
	default:
		w.WriteHeader(http.StatusInternalServerError)
	}
}

func split(w http.ResponseWriter, r *http.Request) {
	fail(w, len(r.URL.Path))
}

// bare writes only the status in the multi-value case: no body for either.
func bare(w http.ResponseWriter, r *http.Request) {
	code := len(r.URL.Path)
	switch code {
	case 401, 403:
		w.WriteHeader(code)
		return
	}
	send(w, Item{})
}

// cases keeps each case's body to the statuses of that case.
func cases(w http.ResponseWriter, r *http.Request) {
	code := len(r.URL.Path)
	switch code {
	case 401:
		w.WriteHeader(code)
		send(w, AuthError{})
	case 404, 409:
		w.WriteHeader(code)
		send(w, Conflict{})
	}
}

// branched writes a status assigned on two paths (issue #1010).
func branched(w http.ResponseWriter, r *http.Request) {
	code := http.StatusUnauthorized
	if r.Method == http.MethodPost {
		code = http.StatusForbidden
	}
	w.WriteHeader(code)
	send(w, AuthError{})
}

// empty may send a 204, which never has a body.
func empty(w http.ResponseWriter, r *http.Request) {
	code := http.StatusOK
	if r.URL.Path == "" {
		code = http.StatusNoContent
	}
	w.WriteHeader(code)
	send(w, Item{})
}

type Error struct {
	Reason string `json:"reason"`
}

// Responder and Beginner are called through an interface, so the statements of
// their methods all sit at the call. Two of their writes are not two statuses of
// one write, and the body after the call goes out under the last one alone.
type Responder interface {
	Start(w http.ResponseWriter, ok bool) bool
}

type Beginner interface {
	Begin(w http.ResponseWriter, ok bool) bool
}

// Guard has one write that sends two statuses.
type Guard interface {
	Check(w http.ResponseWriter, code int) bool
}

type both struct{}

func (both) Start(w http.ResponseWriter, ok bool) bool {
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(Error{})
		return false
	}
	w.WriteHeader(http.StatusCreated)
	return true
}

type begin struct{}

func (begin) Begin(w http.ResponseWriter, ok bool) bool {
	if !ok {
		w.WriteHeader(http.StatusForbidden)
		return false
	}
	w.WriteHeader(http.StatusAccepted)
	return true
}

type guard struct{}

func (guard) Check(w http.ResponseWriter, code int) bool {
	switch code {
	case 401, 403:
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(Error{})
		return false
	}
	return true
}

type api struct {
	r Responder
	b Beginner
	g Guard
}

func (a api) dispatched(w http.ResponseWriter, r *http.Request) {
	if !a.r.Start(w, r.URL.RawQuery == "") {
		return
	}
	send(w, Item{})
}

func (a api) bareDispatched(w http.ResponseWriter, r *http.Request) {
	if !a.b.Begin(w, r.URL.RawQuery == "") {
		return
	}
	send(w, Item{})
}

func (a api) guarded(w http.ResponseWriter, r *http.Request) {
	a.g.Check(w, len(r.URL.Path))
}

func main() {
	a := api{both{}, begin{}, guard{}}
	http.HandleFunc("GET /dispatched", a.dispatched)
	http.HandleFunc("GET /bare-dispatched", a.bareDispatched)
	http.HandleFunc("GET /guarded", a.guarded)
	http.HandleFunc("GET /split", split)
	http.HandleFunc("GET /bare", bare)
	http.HandleFunc("GET /cases", cases)
	http.HandleFunc("GET /branched", branched)
	http.HandleFunc("GET /empty", empty)
	_ = http.ListenAndServe(":8080", nil)
}
