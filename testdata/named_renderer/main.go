// Helpers of the project that have the name of a renderer (`JSON`, `Data`, `XML`).
// The net/http configuration takes the second argument of a call with such a name
// for the body of a 200, for helpers whose code is not read. These are read, and
// what they do wins (issue #1290).
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/ehabterra/apispec/testdata/named_renderer/render"
	"github.com/ehabterra/apispec/testdata/named_renderer/write"
)

type User struct {
	Name string `json:"name"`
}

type Problem struct {
	Detail string `json:"detail"`
}

type API struct{}

func send(w http.ResponseWriter, code int, v any) {
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// The status comes first, and is no body.
func JSON(w http.ResponseWriter, code int, v any) {
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// The same through another helper, generic or with a receiver.
func HTML[T any](w http.ResponseWriter, code int, v T)  { send(w, code, v) }
func (API) JSON(w http.ResponseWriter, code int, v any) { send(w, code, v) }

// The body comes first: right, but it is not sent with a 200.
func YAML(w http.ResponseWriter, v any, code int) { send(w, code, v) }

// The request is no body.
func XML(w http.ResponseWriter, r *http.Request, v any) { _ = json.NewEncoder(w).Encode(v) }

// The status has a type of its own.
func ProtoBuf(w http.ResponseWriter, code Code, v any) { send(w, int(code), v) }

type Code int

// What is sent is not followed through Fprintf, so the name is all there is.
func Data(w http.ResponseWriter, v any) {
	var b bytes.Buffer
	_ = json.NewEncoder(&b).Encode(v)
	fmt.Fprintf(w, "%s", b.String())
}

// A number can be a body.
func String(w http.ResponseWriter, n int) { _ = json.NewEncoder(w).Encode(n) }

// A method that passes the request on is not a helper with the request as body.
func (API) find(w http.ResponseWriter, r *http.Request, id string) {
	render.JSON(w, r, User{Name: id})
}

func mixed(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Accept") == "application/json" {
		_ = json.NewEncoder(w).Encode(User{})
		return
	}
	write.XML(w, User{})
}

func main() {
	h := http.HandleFunc
	h("GET /status-first", func(w http.ResponseWriter, r *http.Request) { JSON(w, http.StatusCreated, User{}) })
	h("GET /generic", func(w http.ResponseWriter, r *http.Request) { HTML(w, 201, User{}) })
	h("GET /method", func(w http.ResponseWriter, r *http.Request) { API{}.JSON(w, 201, User{}) })
	h("GET /body-first", func(w http.ResponseWriter, r *http.Request) { YAML(w, User{}, 201) })
	h("GET /request", func(w http.ResponseWriter, r *http.Request) { XML(w, r, User{}) })
	h("GET /converted", func(w http.ResponseWriter, r *http.Request) { ProtoBuf(w, 201, User{}) })
	h("GET /by-name", func(w http.ResponseWriter, r *http.Request) { Data(w, User{}) })
	h("GET /number", func(w http.ResponseWriter, r *http.Request) { String(w, 42) })
	h("GET /two", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Id") == "" {
			YAML(w, Problem{}, 400)
			return
		}
		YAML(w, User{}, 200)
	})
	h("GET /html", func(w http.ResponseWriter, r *http.Request) { render.HTML(w, r, "<p>"+r.URL.Path) })
	h("GET /json", func(w http.ResponseWriter, r *http.Request) { render.JSON(w, r, User{}) })
	h("GET /find", func(w http.ResponseWriter, r *http.Request) { API{}.find(w, r, "1") })
	h("GET /nothing", func(w http.ResponseWriter, r *http.Request) { render.XML(w, r) })
	h("GET /mixed", mixed)
	h("GET /xml", func(w http.ResponseWriter, r *http.Request) { write.XML(w, User{}) })
	h("GET /shadow", func(w http.ResponseWriter, r *http.Request) { write.JSON(w, User{}) })
	h("GET /text", func(w http.ResponseWriter, r *http.Request) { write.HTML(w, []byte("x")) })
	// The declaration is on the other branch and says nothing of these bytes.
	h("GET /string-and-pdf", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "" {
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte("x"))
			return
		}
		write.String(w, []byte("a"))
	})
	// The handler's own declaration does.
	h("GET /declared", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/csv")
		write.String(w, []byte("a"))
	})
	// Bytes written directly on one branch and by the named helper on the
	// other, in either order: both are sent.
	h("GET /pdf-or-named", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery == "" {
			_, _ = w.Write([]byte("%PDF-1.4"))
			return
		}
		write.String(w, []byte{1})
	})
	h("GET /named-or-html", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery == "" {
			write.String(w, []byte{1})
			return
		}
		_, _ = w.Write([]byte("<!DOCTYPE html>"))
	})
	h("GET /pdf", func(w http.ResponseWriter, r *http.Request) { write.Data(w, []byte("x")) })
	_ = http.ListenAndServe(":8080", nil)
}
