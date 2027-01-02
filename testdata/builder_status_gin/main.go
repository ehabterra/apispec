// Package main keeps a gin response in a builder (issue #1297): the status is a
// field, and gin's own calls send it.
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type reply struct {
	c      *gin.Context
	status int
}

type item struct {
	Name string `json:"name"`
}

func newReply(c *gin.Context) *reply { return &reply{c: c, status: http.StatusOK} }

func (r *reply) with(code int) *reply {
	r.status = code
	return r
}

func (r *reply) empty() { r.c.Status(r.status) }

func (r *reply) answer(v item) { r.c.JSON(r.status, v) }

func main() {
	g := gin.New()
	g.POST("/items", func(c *gin.Context) { newReply(c).with(http.StatusCreated).answer(item{}) })
	g.GET("/items", func(c *gin.Context) { newReply(c).answer(item{}) })
	g.DELETE("/items", func(c *gin.Context) { newReply(c).with(http.StatusNoContent).empty() })
	g.Run()
}
