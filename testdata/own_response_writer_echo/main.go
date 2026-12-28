// Package main wraps echo's Response in a type of its own that records the
// status and forwards WriteHeader, and answers through it (#657). The status is
// the call on the wrapper, at the frame the body is written in; a wrapper that
// forwards a code of its own making claims none, and one that writes into a
// buffer is no response.
package main

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/labstack/echo/v4"
)

type Item struct {
	ID int `json:"id"`
}

type APIError struct {
	Message string `json:"message"`
}

type rw struct {
	*echo.Response
	status int
}

func (r *rw) WriteHeader(code int) {
	r.status = code
	r.Response.WriteHeader(code)
}

// remap forwards a code of its own making.
type remap struct{ *echo.Response }

func (m *remap) WriteHeader(code int) {
	if code >= 500 {
		code = http.StatusBadGateway
	}
	m.Response.WriteHeader(code)
}

// buffered satisfies the writer and keeps everything.
type buffered struct {
	*echo.Response
	body bytes.Buffer
	code int
}

func (b *buffered) WriteHeader(code int)        { b.code = code }
func (b *buffered) Write(p []byte) (int, error) { return b.body.Write(p) }

type ctx struct {
	W *rw
	C echo.Context
}

func (c *ctx) JSON(status int, v any) {
	c.W.Header().Set("Content-Type", "application/json")
	c.W.WriteHeader(status)
	_ = json.NewEncoder(c.W).Encode(v)
}

func create(c echo.Context) error {
	x := &ctx{W: &rw{Response: c.Response()}, C: c}
	if c.QueryParam("x") != "" {
		x.JSON(http.StatusNotFound, APIError{"missing"})
		return nil
	}
	x.JSON(http.StatusCreated, Item{})
	return nil
}

func inline(c echo.Context) error {
	w := &rw{Response: c.Response()}
	w.WriteHeader(http.StatusAccepted)
	return json.NewEncoder(w).Encode(Item{ID: 1})
}

func remapped(c echo.Context) error {
	w := &remap{c.Response()}
	w.WriteHeader(http.StatusInternalServerError)
	return json.NewEncoder(w).Encode(APIError{"down"})
}

func recorded(c echo.Context) error {
	b := &buffered{}
	b.WriteHeader(http.StatusTeapot)
	_ = json.NewEncoder(b).Encode(Item{ID: 2})
	return c.NoContent(http.StatusNoContent)
}

func main() {
	e := echo.New()
	e.POST("/create", create)
	e.POST("/inline", inline)
	e.POST("/remap", remapped)
	e.POST("/recorder", recorded)
	_ = e.Start(":8080")
}
