// Package main sets the Content-Type in the arms of a switch or an if, and
// writes once after them (issue #1323): the response goes out under one of the
// declared types.
package main

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"log"
	"net/http"
)

type Item struct{ Name string }

// send is a shared responder: each arm prepares its own bytes.
func send(w http.ResponseWriter, r *http.Request, v Item) {
	var out []byte
	switch r.URL.Query().Get("f") {
	case "json":
		w.Header().Set("Content-Type", "application/json")
		out, _ = json.Marshal(v)
	case "jsonp":
		if r.URL.Query().Get("callback") == "" {
			w.Header().Set("Content-Type", "application/json")
			out, _ = json.Marshal(v)
		} else {
			w.Header().Set("Content-Type", "application/javascript")
			out, _ = json.Marshal(v)
		}
	default:
		w.Header().Set("Content-Type", "application/xml")
		out, _ = xml.Marshal(v)
	}
	w.Write(out)
}

// sendBroken has a `break` to the end of its own switch: the arm is left early,
// and what it set before that is sent.
func sendBroken(w http.ResponseWriter, r *http.Request, v Item) {
	var out []byte
	switch r.URL.Query().Get("f") {
	case "json":
		w.Header().Set("Content-Type", "application/json")
		out, _ = json.Marshal(v)
	case "jsonp":
		if r.URL.Query().Get("callback") == "" {
			w.Header().Set("Content-Type", "application/json")
			out, _ = json.Marshal(v)
			break
		}
		w.Header().Set("Content-Type", "application/javascript")
		out, _ = json.Marshal(v)
	default:
		w.Header().Set("Content-Type", "application/xml")
		out, _ = xml.Marshal(v)
	}
	w.Write(out)
}

func item(w http.ResponseWriter, r *http.Request)  { send(w, r, Item{}) }
func other(w http.ResponseWriter, r *http.Request) { send(w, r, Item{}) }
func broke(w http.ResponseWriter, r *http.Request) { sendBroken(w, r, Item{}) }

func arms(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("f") == "json" {
		w.Header().Set("Content-Type", "application/json")
	} else {
		w.Header().Set("Content-Type", "application/xml")
	}
	w.Write([]byte(`x`))
}

// status is sent with the status written after the switch, and with no other.
func status(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("f") {
	case "csv":
		w.Header().Set("Content-Type", "text/csv")
	default:
		w.Header().Set("Content-Type", "application/xml")
	}
	w.WriteHeader(http.StatusCreated)
	w.Write([]byte("x"))
}

// encoder sends one document under either type.
func encoder(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("f") {
	case "json":
		w.Header().Set("Content-Type", "application/json")
	default:
		w.Header().Set("Content-Type", "application/javascript")
	}
	json.NewEncoder(w).Encode(Item{})
}

// noDefault sends one of the two, or what the server makes of the bytes.
func noDefault(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("f") {
	case "json":
		w.Header().Set("Content-Type", "application/json")
	case "xml":
		w.Header().Set("Content-Type", "application/xml")
	}
	w.Write([]byte("x"))
}

// kept sends the earlier type when no arm replaces it.
func kept(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	if r.URL.Query().Get("f") == "json" {
		w.Header().Set("Content-Type", "application/json")
	}
	w.Write([]byte("x"))
}

// replaced never sends the earlier type: every arm sets another.
func replaced(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	switch r.URL.Query().Get("f") {
	case "json":
		w.Header().Set("Content-Type", "application/json")
	default:
		w.Header().Set("Content-Type", "application/xml")
	}
	w.Write([]byte("x"))
}

// overridden sends only what is set after the switch.
func overridden(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("f") {
	case "json":
		w.Header().Set("Content-Type", "application/json")
	default:
		w.Header().Set("Content-Type", "application/xml")
	}
	w.Header().Set("Content-Type", "text/markdown")
	w.Write([]byte("x"))
}

// ownWrite has an arm that answers itself.
func ownWrite(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("f") {
	case "json":
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		w.Write([]byte("x"))
		return
	case "xml":
		w.Header().Set("Content-Type", "application/xml")
	default:
		w.Header().Set("Content-Type", "text/csv")
	}
	w.Write([]byte("x"))
}

// The case that falls through does not send its type: the next one replaces it.
func falls(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("f") {
	case "json":
		w.Header().Set("Content-Type", "application/json")
		fallthrough
	default:
		w.Header().Set("Content-Type", "application/xml")
	}
	w.Write([]byte("x"))
}

// A break ahead of the fallthrough keeps the type.
func fallsUnless(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("f") {
	case "json":
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("raw") != "" {
			break
		}
		fallthrough
	default:
		w.Header().Set("Content-Type", "application/xml")
	}
	w.Write([]byte("x"))
}

// A case that only falls through sets nothing of its own.
func fallsEmpty(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("f") {
	case "j":
		fallthrough
	case "k":
		w.Header().Set("Content-Type", "application/json")
	default:
		w.Header().Set("Content-Type", "application/xml")
	}
	w.Write([]byte("x"))
}

var early, jsonFormat bool

var a, b = []byte("a"), []byte("b")

// earlyWrite sends csv and returns, or goes on to send json or xml.
func earlyWrite(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	if early {
		w.Write(a)
		return
	}
	if jsonFormat {
		w.Header().Set("Content-Type", "application/json")
	} else {
		w.Header().Set("Content-Type", "application/xml")
	}
	w.Write(b)
}

// The same, with the later types under 201.
func earlyWrite201(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	if early {
		w.Write(a)
		return
	}
	if jsonFormat {
		w.Header().Set("Content-Type", "application/json")
	} else {
		w.Header().Set("Content-Type", "application/xml")
	}
	w.WriteHeader(201)
	w.Write(b)
}

// earlyReturn sends csv with an empty 200.
func earlyReturn(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	if early {
		return
	}
	if jsonFormat {
		w.Header().Set("Content-Type", "application/json")
	} else {
		w.Header().Set("Content-Type", "application/xml")
	}
	w.WriteHeader(201)
	w.Write(b)
}

// noExit never sends csv.
func noExit(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	if jsonFormat {
		w.Header().Set("Content-Type", "application/json")
	} else {
		w.Header().Set("Content-Type", "application/xml")
	}
	w.WriteHeader(201)
	w.Write(b)
}

// A break that skips the setter keeps the earlier type: the switch is left as
// it was read before.
func breaks(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	switch r.URL.Query().Get("f") {
	case "json":
		if early {
			break
		}
		w.Header().Set("Content-Type", "application/json")
	default:
		w.Header().Set("Content-Type", "application/xml")
	}
	w.Write([]byte("x"))
}

// A goto goes past a setter: the function is not read arm by arm.
func jumped(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	switch r.FormValue("f") {
	case "json":
		if early {
			goto send
		}
		w.Header().Set("Content-Type", "application/json")
	default:
		w.Header().Set("Content-Type", "application/xml")
	}
send:
	w.Write(b)
}

// A type set after a write is not sent: what is sniffed or set stays as read.
func late(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("prefix"))
	if jsonFormat {
		w.Header().Set("Content-Type", "application/json")
	} else {
		w.Header().Set("Content-Type", "application/xml")
	}
	w.Write([]byte("suffix"))
}

// An arm that answers itself keeps its type.
func ownType(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	if early {
		w.Header().Set("Content-Type", "application/pdf")
		w.Write(a)
		return
	}
	if jsonFormat {
		w.Header().Set("Content-Type", "application/json")
	} else {
		w.Header().Set("Content-Type", "text/csv")
	}
	w.Write(b)
}

// The switch is in a loop that may not run: the earlier type stays possible.
func inLoop(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	for range r.URL.Query()["f"] {
		if jsonFormat {
			w.Header().Set("Content-Type", "application/json")
		} else {
			w.Header().Set("Content-Type", "application/xml")
		}
	}
	w.Write(b)
}

// Envelope is the document respond marshals.
type Envelope struct {
	OK    bool
	Items []Item
}

// respond picks the type in a switch, one arm of which leaves early with a
// `break` under a nested `if`, and writes once: after an error return and after
// the status.
func respond(w http.ResponseWriter, r *http.Request, payload *Envelope, status int) {
	var out []byte
	var err error
	switch r.URL.Query().Get("f") {
	case "json":
		w.Header().Set("Content-Type", "application/json")
		out, err = json.Marshal(payload)
	case "jsonp":
		callback := r.URL.Query().Get("callback")
		if !validName(callback) {
			w.Header().Set("Content-Type", "application/json")
			out, err = json.Marshal(Envelope{})
			break
		}
		w.Header().Set("Content-Type", "application/javascript")
		out, err = json.Marshal(payload)
		out = fmt.Appendf(nil, "%s(%s)", callback, out)
	default:
		w.Header().Set("Content-Type", "application/xml")
		out, err = xml.Marshal(payload)
	}
	if err != nil {
		respondError(w, r)
		return
	}
	if status != 0 {
		w.WriteHeader(status)
	}
	if _, err := w.Write(out); err != nil {
		log.Print(err)
	}
}

func validName(s string) bool { return s != "" }

func respondError(w http.ResponseWriter, r *http.Request) {
	respond(w, r, &Envelope{}, http.StatusTooManyRequests)
}

func envelope(w http.ResponseWriter, r *http.Request) { respond(w, r, &Envelope{OK: true}, 0) }

// breakFirst leaves the arm before anything is set in it.
func breakFirst(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("f") {
	case "json":
		if early {
			break
		}
		w.Header().Set("Content-Type", "application/json")
	default:
		w.Header().Set("Content-Type", "application/xml")
	}
	w.Write(b)
}

// breakOut leaves the loop around the switch: read as before.
func breakOut(w http.ResponseWriter, r *http.Request) {
loop:
	for range r.URL.Query()["f"] {
		switch r.URL.Query().Get("f") {
		case "json":
			if early {
				w.Header().Set("Content-Type", "application/yaml")
				break loop
			}
			w.Header().Set("Content-Type", "application/json")
		default:
			w.Header().Set("Content-Type", "application/xml")
		}
	}
	w.Write(b)
}

// breakNamed leaves its own switch by name, from a loop in the arm.
func breakNamed(w http.ResponseWriter, r *http.Request) {
types:
	switch r.URL.Query().Get("f") {
	case "json":
		for range r.URL.Query()["f"] {
			if early {
				w.Header().Set("Content-Type", "application/yaml")
				break types
			}
		}
		w.Header().Set("Content-Type", "application/json")
	default:
		w.Header().Set("Content-Type", "application/xml")
	}
	w.Write(b)
}

// breakInner leaves a switch or a select inside the arm, and breakSelect too.
func breakInner(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("f") {
	case "json":
		w.Header().Set("Content-Type", "application/yaml")
		switch {
		case jsonFormat:
			if early {
				break
			}
			w.Header().Set("Content-Type", "application/json")
		}
	default:
		w.Header().Set("Content-Type", "application/xml")
	}
	w.Write(b)
}

func breakSelect(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("f") {
	case "json":
		w.Header().Set("Content-Type", "application/yaml")
		select {
		case <-r.Context().Done():
			if early {
				break
			}
			w.Header().Set("Content-Type", "application/json")
		}
	default:
		w.Header().Set("Content-Type", "application/xml")
	}
	w.Write(b)
}

// breakWritten has sent before it leaves.
func breakWritten(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("f") {
	case "json":
		if early {
			w.Header().Set("Content-Type", "application/yaml")
			w.Write(a)
			break
		}
		w.Header().Set("Content-Type", "application/json")
	default:
		w.Header().Set("Content-Type", "application/xml")
	}
	w.Write(b)
}

// replacedInArm always replaces what its `if` set, so that is never sent.
func replacedInArm(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("f") {
	case "csv":
		if early {
			w.Header().Set("Content-Type", "application/json")
		}
		w.Header().Set("Content-Type", "text/csv")
	default:
		w.Header().Set("Content-Type", "application/xml")
	}
	w.Write(b)
}

// The same past a `break` that leaves ahead of the `if`.
func replacedPastBreak(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("f") {
	case "csv":
		if early {
			break
		}
		if jsonFormat {
			w.Header().Set("Content-Type", "application/json")
		}
		w.Header().Set("Content-Type", "text/csv")
	default:
		w.Header().Set("Content-Type", "application/xml")
	}
	w.Write(b)
}

// jumpedStatus writes a status and no body past a switch a `goto` leaves: the
// types before it are read as they were.
func jumpedStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	if early {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	switch r.URL.Query().Get("f") {
	case "json":
		if jsonFormat {
			goto send
		}
		w.Header().Set("Content-Type", "application/json")
	default:
		w.Header().Set("Content-Type", "application/xml")
	}
send:
	w.WriteHeader(http.StatusCreated)
}

func main() {
	http.HandleFunc("GET /item", item)
	http.HandleFunc("GET /other", other)
	http.HandleFunc("GET /item-break", broke)
	http.HandleFunc("GET /arms", arms)
	http.HandleFunc("GET /status", status)
	http.HandleFunc("GET /encoder", encoder)
	http.HandleFunc("GET /no-default", noDefault)
	http.HandleFunc("GET /kept", kept)
	http.HandleFunc("GET /replaced", replaced)
	http.HandleFunc("GET /overridden", overridden)
	http.HandleFunc("GET /own-write", ownWrite)
	http.HandleFunc("GET /falls", falls)
	http.HandleFunc("GET /falls-unless", fallsUnless)
	http.HandleFunc("GET /falls-empty", fallsEmpty)
	http.HandleFunc("GET /early-write", earlyWrite)
	http.HandleFunc("GET /early-write-201", earlyWrite201)
	http.HandleFunc("GET /early-return", earlyReturn)
	http.HandleFunc("GET /no-exit", noExit)
	http.HandleFunc("GET /breaks", breaks)
	http.HandleFunc("GET /jump", jumped)
	http.HandleFunc("GET /jump-status", jumpedStatus)
	http.HandleFunc("GET /late", late)
	http.HandleFunc("GET /pdf", ownType)
	http.HandleFunc("GET /in-loop", inLoop)
	http.HandleFunc("GET /replaced-in-arm", replacedInArm)
	http.HandleFunc("GET /replaced-past-break", replacedPastBreak)
	http.HandleFunc("GET /envelope", envelope)
	http.HandleFunc("GET /break-first", breakFirst)
	http.HandleFunc("GET /break-out", breakOut)
	http.HandleFunc("GET /break-named", breakNamed)
	http.HandleFunc("GET /break-inner", breakInner)
	http.HandleFunc("GET /break-select", breakSelect)
	http.HandleFunc("GET /break-written", breakWritten)
	http.ListenAndServe(":8080", nil)
}
