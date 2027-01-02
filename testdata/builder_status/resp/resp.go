// Package resp collects a response in a struct and sends it at the end.
package resp

import "net/http"

// Builder collects one response.
type Builder struct {
	w      http.ResponseWriter
	r      *http.Request
	status int
	sent   bool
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

// Write sends the response.
func (b *Builder) Write() {
	b.writeHeaders()
}

func (b *Builder) writeHeaders() {
	b.w.WriteHeader(b.status)
}

// Cached answers 304 to a request that has the tag, and lets the caller build
// the response to another.
func (b *Builder) Cached(tag string, build func(*Builder)) {
	b.w.Header().Set("ETag", tag)
	if b.r.Header.Get("If-None-Match") == tag {
		b.status = http.StatusNotModified
		b.Write()
	} else {
		build(b)
	}
}

// Text is a helper of another package than the handlers.
func Text(w http.ResponseWriter, r *http.Request, body string) {
	New(w, r).WithHeader("Content-Type", "text/plain").Write()
}

// NoContent sends 204.
func NoContent(w http.ResponseWriter, r *http.Request) {
	New(w, r).WithStatus(http.StatusNoContent).Write()
}

// Fail sends the status it is given.
func Fail(w http.ResponseWriter, r *http.Request, code int) {
	New(w, r).WithStatus(code).Write()
}
