// A status that a helper converts on its way to WriteHeader. A conversion to an
// integer type that holds every value keeps the status; one that may cut it off
// does not (issue #1295).
package main

import (
	"encoding/json"
	"net/http"
)

type Code int

type Wide int64

type Short uint16

type User struct {
	Name string `json:"name"`
}

type Fault struct {
	Status Code
}

func newFault(status Code) Fault { return Fault{Status: status} }

func send(w http.ResponseWriter, code Code, v any) {
	w.WriteHeader(int(code))
	_ = json.NewEncoder(w).Encode(v)
}

func write(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func relay(w http.ResponseWriter, code Code, v any) { write(w, int(code), v) }

func short(w http.ResponseWriter, code Short) { w.WriteHeader(int(code)) }

// An int8 does not hold 201, and an int64 does not fit in an int everywhere.
func cut(w http.ResponseWriter, code int) { w.WriteHeader(int(int8(code))) }

func wide(w http.ResponseWriter, code Wide) { w.WriteHeader(int(code)) }

func fail(w http.ResponseWriter, f Fault) { w.WriteHeader(int(f.Status)) }

// What these send is not what they are given.
func rewritten(w http.ResponseWriter, code Code) {
	code = refuse(code)
	w.WriteHeader(int(code))
}

func relayRewritten(w http.ResponseWriter, code Code) {
	code = refuse(code)
	relay(w, code, User{})
}

func refuse(Code) Code { return 400 }

// A parameter and a local named like a constant hold their own value.
const shade = 200

func shadowed(w http.ResponseWriter, shade Code) { w.WriteHeader(int(shade)) }

func shadowedLocal(w http.ResponseWriter) {
	shade := Code(203)
	w.WriteHeader(int(shade))
}

func main() {
	http.HandleFunc("GET /created", func(w http.ResponseWriter, r *http.Request) { send(w, 201, User{}) })
	http.HandleFunc("GET /relayed", func(w http.ResponseWriter, r *http.Request) { relay(w, 202, User{}) })
	http.HandleFunc("GET /short", func(w http.ResponseWriter, r *http.Request) { short(w, 203) })
	http.HandleFunc("GET /named", func(w http.ResponseWriter, r *http.Request) {
		write(w, int(Code(http.StatusConflict)), User{})
	})
	http.HandleFunc("GET /branch", func(w http.ResponseWriter, r *http.Request) {
		code := Code(http.StatusOK)
		if r.URL.Query().Get("new") != "" {
			code = http.StatusCreated
		}
		w.WriteHeader(int(code))
	})
	http.HandleFunc("GET /cut", func(w http.ResponseWriter, r *http.Request) { cut(w, 201) })
	http.HandleFunc("GET /wide", func(w http.ResponseWriter, r *http.Request) { wide(w, 201) })
	http.HandleFunc("GET /fail", func(w http.ResponseWriter, r *http.Request) {
		f := newFault(409)
		fail(w, f)
	})
	http.HandleFunc("GET /rewritten", func(w http.ResponseWriter, r *http.Request) { rewritten(w, 201) })
	http.HandleFunc("GET /rewritten/relayed", func(w http.ResponseWriter, r *http.Request) { relayRewritten(w, 201) })
	http.HandleFunc("GET /computed", func(w http.ResponseWriter, r *http.Request) {
		code := int(refuse(201))
		w.WriteHeader(code)
	})
	http.HandleFunc("GET /shadowed", func(w http.ResponseWriter, r *http.Request) { shadowed(w, 201) })
	http.HandleFunc("GET /shadowed/local", func(w http.ResponseWriter, r *http.Request) { shadowedLocal(w) })
	_ = shade
	_ = http.ListenAndServe(":8080", nil)
}
