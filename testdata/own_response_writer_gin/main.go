// Package main wraps gin's writer in a type of its own that records the status
// and forwards WriteHeader, and answers through it (#657). The status is the
// call on the wrapper, at the frame the body is written in; a wrapper that
// forwards a code of its own making claims none, and one that writes into a
// buffer is no response.
package main

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Item struct {
	ID int `json:"id"`
}

type APIError struct {
	Message string `json:"message"`
}

type rw struct {
	gin.ResponseWriter
	status int
}

func (r *rw) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// remap forwards a code of its own making.
type remap struct{ gin.ResponseWriter }

func (m *remap) WriteHeader(code int) {
	if code >= 500 {
		code = http.StatusBadGateway
	}
	m.ResponseWriter.WriteHeader(code)
}

// buffered satisfies the writer and keeps everything.
type buffered struct {
	gin.ResponseWriter
	body bytes.Buffer
	code int
}

func (b *buffered) WriteHeader(code int)        { b.code = code }
func (b *buffered) Write(p []byte) (int, error) { return b.body.Write(p) }

type ctx struct {
	W *rw
	C *gin.Context
}

func (c *ctx) JSON(status int, v any) {
	c.W.Header().Set("Content-Type", "application/json")
	c.W.WriteHeader(status)
	_ = json.NewEncoder(c.W).Encode(v)
}

func create(c *gin.Context) {
	x := &ctx{W: &rw{ResponseWriter: c.Writer}, C: c}
	if c.Query("x") != "" {
		x.JSON(http.StatusNotFound, APIError{"missing"})
		return
	}
	x.JSON(http.StatusCreated, Item{})
}

func inline(c *gin.Context) {
	w := &rw{ResponseWriter: c.Writer}
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(Item{ID: 1})
}

func remapped(c *gin.Context) {
	w := &remap{c.Writer}
	w.WriteHeader(http.StatusInternalServerError)
	_ = json.NewEncoder(w).Encode(APIError{"down"})
}

func recorded(c *gin.Context) {
	b := &buffered{}
	b.WriteHeader(http.StatusTeapot)
	_ = json.NewEncoder(b).Encode(Item{ID: 2})
	c.Status(http.StatusNoContent)
}

func main() {
	r := gin.New()
	r.POST("/create", create)
	r.POST("/inline", inline)
	r.POST("/remap", remapped)
	r.POST("/recorder", recorded)
	_ = r.Run()
}
