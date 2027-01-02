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

// Once sets the status only before the response is marked: its write is not
// sure to run.
func (b *Builder) Once(code int) *Builder {
	if b.sent {
		return b
	}
	b.status = code
	return b
}

// Mark marks the response.
func (b *Builder) Mark() *Builder {
	b.sent = true
	return b
}

// Step sends the status it holds at 202, before it takes the next one.
func (b *Builder) Step(code int) *Builder {
	if code == http.StatusAccepted {
		b.w.WriteHeader(b.status)
	}
	b.status = code
	return b
}

// Send writes this builder, whatever it is handed.
func (b *Builder) Send(*Builder) { b.Write() }

// Value is a builder that is copied by every call.
type Value struct {
	w      http.ResponseWriter
	status int
}

// NewValue starts one with 200.
func NewValue(w http.ResponseWriter) Value { return Value{w: w, status: http.StatusOK} }

// WithStatus returns a copy with another status.
func (v Value) WithStatus(code int) Value {
	v.status = code
	return v
}

// Write sends it.
func (v Value) Write() { v.w.WriteHeader(v.status) }

// Inner keeps the status that Write sends.
type Inner struct {
	w      http.ResponseWriter
	status int
}

// Write sends it.
func (i *Inner) Write() { i.w.WriteHeader(i.status) }

// Outer has a field of the same name, which Write does not read.
type Outer struct {
	*Inner
	status int
}

// NewOuter sends 400, whatever the outer field says.
func NewOuter(w http.ResponseWriter) *Outer {
	return &Outer{Inner: &Inner{w: w, status: http.StatusBadRequest}, status: http.StatusCreated}
}

func (b *Builder) plain() bool { return b.w == nil }

// Encode asks the builder something before it sends.
func (b *Builder) Encode() {
	if b.plain() {
		return
	}
	b.Write()
}
