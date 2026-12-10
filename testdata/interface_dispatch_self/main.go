// A method that re-enters itself through an interface it implements: the
// interface call is the entry of the inner invocation, so a parameter read in
// that invocation resolves to the interface call's argument, not to the
// outer direct call's.
package main

import (
	"encoding/json"
	"net/http"
)

type Item struct {
	ID string `json:"id"`
}

type Responder interface {
	Respond(w http.ResponseWriter, status int, again bool)
}

// Chain is the only Responder, so the interface call below dispatches back
// into Chain.Respond itself.
type Chain struct {
	next Responder
}

func (c Chain) Respond(w http.ResponseWriter, status int, again bool) {
	if again {
		c.next.Respond(w, http.StatusAccepted, false)
		return
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Item{})
}

// Relay re-enters through a helper between the two invocations.
type Relay struct {
	next Hop
}

type Hop interface {
	Send(w http.ResponseWriter, code int, again bool)
}

func (r Relay) Send(w http.ResponseWriter, code int, again bool) {
	if again {
		forward(r.next, w)
		return
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(Item{})
}

func forward(h Hop, w http.ResponseWriter) {
	h.Send(w, http.StatusNonAuthoritativeInfo, false)
}

// Pointer is Relay's shape on a pointer receiver.
type Pointer struct {
	next Sender
}

type Sender interface {
	Push(w http.ResponseWriter, code int, again bool)
}

func (p *Pointer) Push(w http.ResponseWriter, code int, again bool) {
	if again {
		push(p.next, w)
		return
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(Item{})
}

func push(s Sender, w http.ResponseWriter) {
	s.Push(w, http.StatusResetContent, false)
}

func direct(w http.ResponseWriter, _ *http.Request) {
	Chain{}.Respond(w, http.StatusCreated, true)
}

func viaHelper(w http.ResponseWriter, _ *http.Request) {
	Relay{}.Send(w, http.StatusCreated, true)
}

func viaPointer(w http.ResponseWriter, _ *http.Request) {
	(&Pointer{}).Push(w, http.StatusCreated, true)
}

func main() {
	http.HandleFunc("GET /direct", direct)
	http.HandleFunc("GET /via-helper", viaHelper)
	http.HandleFunc("GET /via-pointer", viaPointer)
	_ = http.ListenAndServe(":8080", nil)
}
