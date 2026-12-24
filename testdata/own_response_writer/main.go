// Package main sends its responses through a ResponseWriter type of its own, as
// logging and metrics middleware does: a type that satisfies http.ResponseWriter,
// records the status and forwards WriteHeader to the writer it wraps (#657).
//
// The status is written by the project's own WriteHeader, one function above the
// forwarded call to the real writer, so the call that names the status and the
// body written beside it are in one function and pair. Seen only at the inner
// call, the status was in another function than the body and lost its pairing:
// a 201 with its body came out as an empty 201 and a 200 holding the body.
//
// Cases, each its own route:
//   - struct field, interface field, embedded in the context, made in the
//     handler, made in a wrapper (the routes /struct, /iface, /embedded,
//     /inline, /wrapped), where the forward records and sends the code or only
//     the first of them;
//   - /remap, whose WriteHeader sends a code it computes: the status is not
//     the one given, so none is claimed;
//   - /recorder, a type that satisfies the interface and writes nowhere (a
//     buffer): nothing written to it is the response (#841, #846).
package main

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type Item struct {
	ID int `json:"id"`
}

type APIError struct {
	Message string `json:"message"`
}

// rw records the status and forwards it, once.
type rw struct {
	http.ResponseWriter
	status int
}

func (r *rw) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
		r.ResponseWriter.WriteHeader(code)
	}
}

// RW is the interface the project's handlers hold the writer as.
type RW interface {
	http.ResponseWriter
	WrittenStatus() int
}

func (r *rw) WrittenStatus() int { return r.status }

// always records and forwards every call.
type always struct {
	http.ResponseWriter
	status int
}

func (a *always) WriteHeader(code int) {
	a.status = code
	a.ResponseWriter.WriteHeader(code)
}

// remap sends a code of its own making: what is given is not what goes out.
type remap struct{ http.ResponseWriter }

func (m *remap) WriteHeader(code int) {
	if code >= 500 {
		code = http.StatusBadGateway
	}
	m.ResponseWriter.WriteHeader(code)
}

// recorder satisfies http.ResponseWriter and writes into a buffer.
type recorder struct {
	hdr  http.Header
	code int
	body bytes.Buffer
}

func (r *recorder) Header() http.Header         { return r.hdr }
func (r *recorder) WriteHeader(code int)        { r.code = code }
func (r *recorder) Write(b []byte) (int, error) { return r.body.Write(b) }

// Base answers through the struct type.
type Base struct {
	Resp *rw
	Req  *http.Request
}

func (b *Base) JSON(status int, v any) {
	b.Resp.Header().Set("Content-Type", "application/json")
	b.Resp.WriteHeader(status)
	_ = json.NewEncoder(b.Resp).Encode(v)
}

type Ctx struct{ *Base }

func (c *Ctx) APIError(status int, msg string) { c.JSON(status, APIError{msg}) }

// IBase answers through the interface type.
type IBase struct {
	Resp RW
	Req  *http.Request
}

func (b *IBase) JSON(status int, v any) {
	b.Resp.Header().Set("Content-Type", "application/json")
	b.Resp.WriteHeader(status)
	_ = json.NewEncoder(b.Resp).Encode(v)
}

type ICtx struct{ *IBase }

func (c *ICtx) APIError(status int, msg string) { c.JSON(status, APIError{msg}) }

func structCreate(c *Ctx) {
	if c.Req.URL.Query().Get("x") != "" {
		c.APIError(http.StatusNotFound, "missing")
		return
	}
	c.JSON(http.StatusCreated, Item{})
}

func ifaceCreate(c *ICtx) {
	if c.Req.URL.Query().Get("x") != "" {
		c.APIError(http.StatusNotFound, "missing")
		return
	}
	c.JSON(http.StatusCreated, Item{})
}

func wrapStruct(f func(*Ctx)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f(&Ctx{&Base{Resp: &rw{ResponseWriter: w}, Req: r}})
	}
}

func wrapIface(f func(*ICtx)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f(&ICtx{&IBase{Resp: &rw{ResponseWriter: w}, Req: r}})
	}
}

// embedded: the context is the writer.
type EmbCtx struct {
	*always
	Req *http.Request
}

func embedded(w http.ResponseWriter, r *http.Request) {
	c := &EmbCtx{always: &always{ResponseWriter: w}, Req: r}
	c.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(c).Encode(Item{})
}

// inline: the handler makes the writer itself.
func inline(w http.ResponseWriter, r *http.Request) {
	out := &always{ResponseWriter: w}
	out.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(out).Encode(Item{ID: 1})
}

// remapped: the code sent is not the code given, so no status is claimed.
func remapped(w http.ResponseWriter, r *http.Request) {
	out := &remap{w}
	out.WriteHeader(http.StatusInternalServerError)
	_ = json.NewEncoder(out).Encode(APIError{"down"})
}

// recorded writes to a recorder; the response is the 204.
func recorded(w http.ResponseWriter, r *http.Request) {
	rec := &recorder{hdr: http.Header{}}
	rec.WriteHeader(http.StatusTeapot)
	_ = json.NewEncoder(rec).Encode(Item{ID: 2})
	w.WriteHeader(http.StatusNoContent)
}

func main() {
	r := chi.NewRouter()
	r.Post("/struct", wrapStruct(structCreate))
	r.Post("/iface", wrapIface(ifaceCreate))
	r.Post("/embedded", embedded)
	r.Post("/inline", inline)
	r.Post("/remap", remapped)
	r.Post("/recorder", recorded)
	_ = http.ListenAndServe(":8080", r)
}
