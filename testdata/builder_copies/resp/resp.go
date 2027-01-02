// Package resp collects a response in a struct and sends it at the end.
package resp

import "net/http"

// Builder collects one response.
type Builder struct {
	w      http.ResponseWriter
	r      *http.Request
	status int
}

// New starts a response with 200.
func New(w http.ResponseWriter, r *http.Request) *Builder {
	return &Builder{w: w, r: r, status: http.StatusOK}
}

// WithStatus replaces the status.
func (b *Builder) WithStatus(code int) *Builder {
	b.status = code
	return b
}

// WithHeader adds a header.
func (b *Builder) WithHeader(key, value string) *Builder {
	b.w.Header().Set(key, value)
	return b
}

// Write sends the response, and refuses a client that does not accept it. The
// refusal is sent through Write again: a recursion.
func (b *Builder) Write() {
	if b.r.Header.Get("Accept") == "none" && b.status != http.StatusNotAcceptable {
		notAcceptable(b.w, b.r)
		return
	}
	b.w.WriteHeader(b.status)
}

func notAcceptable(w http.ResponseWriter, r *http.Request) {
	New(w, r).WithStatus(http.StatusNotAcceptable).Write()
}

// Fail sends an error status.
func Fail(w http.ResponseWriter, r *http.Request, code int) {
	New(w, r).WithStatus(code).WithHeader("X-A", "1").WithHeader("X-B", "2").Write()
}

// NoContent sends 204.
func NoContent(w http.ResponseWriter, r *http.Request) {
	New(w, r).WithStatus(http.StatusNoContent).Write()
}
