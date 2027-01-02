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

// shadowed writes a variable of its own under the parameter's name.
func shadowed(w http.ResponseWriter, code int, v User) {
	if code := len(v.Name); code == 0 {
		code = 200
		_ = code
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// stepped moves the code before the condition reads it.
func stepped(w http.ResponseWriter, code int, v any) {
	code++
	if code == 202 {
		code = 200
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func reset(code *int) { *code = 0 }

// aliased changes the code through its address.
func aliased(w http.ResponseWriter, code int, v any) {
	reset(&code)
	if code == 0 {
		code = 200
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// looped writes it again on the second turn.
func looped(w http.ResponseWriter, code int, v any) {
	for range 2 {
		if code == 201 {
			code = 202
		}
		if code == 200 {
			code = 201
		}
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// twice writes two values in one arm.
func twice(w http.ResponseWriter, code int, v any) {
	if code == 0 {
		code = 200
		code = 203
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// either replaces the code in every arm.
func either(w http.ResponseWriter, code int, v any) {
	if debug {
		code = 200
	} else {
		code = 203
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// inside returns from a literal, which does not end the helper.
func inside(w http.ResponseWriter, code int, v any) {
	func() {
		code = 203
		return
	}()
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
	http.HandleFunc("GET /shadowed", func(w http.ResponseWriter, r *http.Request) { shadowed(w, 201, User{}) })
	http.HandleFunc("GET /stepped", func(w http.ResponseWriter, r *http.Request) { stepped(w, 201, User{}) })
	http.HandleFunc("GET /aliased", func(w http.ResponseWriter, r *http.Request) { aliased(w, 201, User{}) })
	http.HandleFunc("GET /looped", func(w http.ResponseWriter, r *http.Request) { looped(w, 200, User{}) })
	http.HandleFunc("GET /twice", func(w http.ResponseWriter, r *http.Request) { twice(w, 0, User{}) })
	http.HandleFunc("GET /either", func(w http.ResponseWriter, r *http.Request) { either(w, 202, User{}) })
	http.HandleFunc("GET /inside", func(w http.ResponseWriter, r *http.Request) { inside(w, 201, User{}) })
	_ = http.ListenAndServe(":8080", nil)
}
