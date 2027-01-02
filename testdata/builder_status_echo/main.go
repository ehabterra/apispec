// Package main keeps an echo response in a builder (issue #1297): the status is
// a field, and echo's own calls send it.
package main

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

type reply struct {
	c      echo.Context
	status int
}

type item struct {
	Name string `json:"name"`
}

func newReply(c echo.Context) *reply { return &reply{c: c, status: http.StatusOK} }

func (r *reply) with(code int) *reply {
	r.status = code
	return r
}

func (r *reply) empty() error { return r.c.NoContent(r.status) }

func (r *reply) answer(v item) error { return r.c.JSON(r.status, v) }

func main() {
	e := echo.New()
	e.POST("/items", func(c echo.Context) error { return newReply(c).with(http.StatusCreated).answer(item{}) })
	e.GET("/items", func(c echo.Context) error { return newReply(c).answer(item{}) })
	e.DELETE("/items", func(c echo.Context) error { return newReply(c).with(http.StatusNoContent).empty() })
	e.Start(":8080")
}
