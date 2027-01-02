// Package main renders every error page through one helper that sets text/html
// unless a Content-Type is already set, then writes the status it was given.
// The page goes with that status, and never with the 200 that only sends JSON.
package main

import (
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
)

var page = template.Must(template.New("page").Parse("<p>"))

// Renderer is what a handler renders its pages through.
type Renderer interface {
	HTML(w io.Writer, status int) error
}

type pages struct{}

type Context struct {
	Resp   http.ResponseWriter
	Render Renderer
}

func (pages) HTML(w io.Writer, status int) error {
	if rw, ok := w.(http.ResponseWriter); ok {
		if rw.Header().Get("Content-Type") == "" {
			rw.Header().Set("Content-Type", "text/html; charset=utf-8")
		}
		rw.WriteHeader(status)
	}
	return page.Execute(w, nil)
}

func (c *Context) HTML(status int) {
	if err := c.Render.HTML(c.Resp, status); err != nil {
		c.ServerError(err)
	}
}

func (c *Context) ServerError(err error) { c.HTML(http.StatusInternalServerError) }

func (c *Context) NotFound() { c.HTML(http.StatusNotFound) }

func (c *Context) JSON(status int, content any) {
	c.Resp.Header().Set("Content-Type", "application/json")
	c.Resp.WriteHeader(status)
	if err := json.NewEncoder(c.Resp).Encode(content); err != nil {
		c.ServerError(err)
	}
}

func reset(w http.ResponseWriter, r *http.Request) {
	c := &Context{Resp: w, Render: pages{}}
	if r.URL.Query().Get("token") == "" {
		c.ServerError(errors.New("no token"))
		return
	}
	if r.URL.Query().Get("runner") == "" {
		c.NotFound()
		return
	}
	c.JSON(http.StatusOK, map[string]string{"redirect": "/"})
}

func main() {
	router := chi.NewRouter()
	router.Post("/reset", reset)
	http.ListenAndServe(":8080", router)
}
