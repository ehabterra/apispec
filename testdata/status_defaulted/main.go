// Package main holds helpers that replace a status they were not given: the
// replacement is sent only when the condition of its branch is met (#1294).
package main

import (
	"encoding/json"
	"net/http"
)

type User struct {
	Name string `json:"name"`
}

var debug bool

func reply(w http.ResponseWriter, code int, v any) {
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func send(w http.ResponseWriter, code int, v any) {
	if code == 0 {
		code = http.StatusOK
	}
	reply(w, code, v)
}

// sendDirect writes the header itself.
func sendDirect(w http.ResponseWriter, code int, v any) {
	if code <= 0 {
		code = 200
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// clamped applies two conditions in turn.
func clamped(w http.ResponseWriter, code int, v any) {
	if code == 0 {
		code = 502
	}
	if 500 <= code {
		code = 500
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// later replaces the code under something else, so either value may be sent.
func later(w http.ResponseWriter, code int, v any) {
	if debug {
		log()
	} else if code == 0 {
		code = 200
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func log() {}

// switched has no condition that is read, so either value may be sent.
func switched(w http.ResponseWriter, code int, v any) {
	switch {
	case debug:
		code = 202
		fallthrough
	default:
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
}

// flagged may replace whatever it was given.
func flagged(w http.ResponseWriter, code int, v any) {
	if debug {
		code = 418
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// rewritten changes the code ahead of the condition.
func rewritten(w http.ResponseWriter, code int, v any) {
	if debug {
		code = 0
	}
	if code == 0 {
		code = 200
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// always replaces the code whatever it was given.
func always(w http.ResponseWriter, code int, v any) {
	code = 203
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// returned leaves in the branch that writes, so the call below never sees it.
func returned(w http.ResponseWriter, code int, v any) {
	if debug {
		code = 418
		w.WriteHeader(code)
		return
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	http.HandleFunc("GET /created", func(w http.ResponseWriter, r *http.Request) { send(w, 201, User{}) })
	http.HandleFunc("GET /zero", func(w http.ResponseWriter, r *http.Request) { send(w, 0, User{}) })
	http.HandleFunc("GET /local", func(w http.ResponseWriter, r *http.Request) {
		code := http.StatusAccepted
		send(w, code, User{})
	})
	http.HandleFunc("GET /unknown", func(w http.ResponseWriter, r *http.Request) {
		send(w, len(r.URL.Path), User{})
	})
	http.HandleFunc("GET /direct/created", func(w http.ResponseWriter, r *http.Request) { sendDirect(w, 201, User{}) })
	http.HandleFunc("GET /direct/zero", func(w http.ResponseWriter, r *http.Request) { sendDirect(w, 0, User{}) })
	http.HandleFunc("GET /clamped/zero", func(w http.ResponseWriter, r *http.Request) { clamped(w, 0, User{}) })
	http.HandleFunc("GET /clamped/missing", func(w http.ResponseWriter, r *http.Request) { clamped(w, 404, User{}) })
	http.HandleFunc("GET /later", func(w http.ResponseWriter, r *http.Request) { later(w, 201, User{}) })
	http.HandleFunc("GET /later/zero", func(w http.ResponseWriter, r *http.Request) { later(w, 0, User{}) })
	http.HandleFunc("GET /switched", func(w http.ResponseWriter, r *http.Request) { switched(w, 201, User{}) })
	http.HandleFunc("GET /flagged", func(w http.ResponseWriter, r *http.Request) { flagged(w, 201, User{}) })
	http.HandleFunc("GET /rewritten", func(w http.ResponseWriter, r *http.Request) { rewritten(w, 201, User{}) })
	http.HandleFunc("GET /always", func(w http.ResponseWriter, r *http.Request) { always(w, 201, User{}) })
	http.HandleFunc("GET /returned", func(w http.ResponseWriter, r *http.Request) { returned(w, 201, User{}) })
	_ = http.ListenAndServe(":8080", nil)
}
