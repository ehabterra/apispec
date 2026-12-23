// Package main exercises parenthesised route arguments (issue #884): a
// handler, path or receiver written in parentheses documents the same route as
// the bare form.
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Item is the response body both handlers return.
type Item struct {
	ID int `json:"id"`
}

// createItem answers 201.
func createItem(c *gin.Context) {
	c.JSON(http.StatusCreated, Item{ID: 1})
}

// listItems answers 200.
func listItems(c *gin.Context) {
	c.JSON(http.StatusOK, []Item{{ID: 1}})
}

// authMW is a no-op middleware sitting in front of the handler.
func authMW(c *gin.Context) { c.Next() }

// The plain-function forms: the issue's shape and its conversion and path
// variants. (Doubly nested parentheses are simplified away by gofmt -s, so
// that shape lives in the unit tests instead.)
func register(e *gin.Engine, p string, h gin.HandlerFunc) {
	e.POST(p, (h))
}

func registerConvInner(e *gin.Engine, p string, h gin.HandlerFunc) {
	e.POST(p, gin.HandlerFunc((h)))
}

func registerParenConv(e *gin.Engine, p string, h gin.HandlerFunc) {
	e.POST(p, (gin.HandlerFunc(h)))
}

func registerParenPath(e *gin.Engine, p string, h gin.HandlerFunc) {
	e.POST((p), h)
}

func registerBothParen(e *gin.Engine, p string, h gin.HandlerFunc) {
	e.POST((p), (h))
}

// registerGroup registers a route on a group handed to it in parentheses.
func registerGroup(g *gin.RouterGroup) {
	g.GET("/r", listItems)
}

// The method form already resolved through wrapper detection; guarded here
// against regression.
type API struct{ e *gin.Engine }

func (a *API) Register(p string, h gin.HandlerFunc) {
	a.e.POST(p, (h))
}

func main() {
	e := gin.Default()

	register(e, "/x", createItem)
	register(e, "/call-paren", (listItems))
	registerConvInner(e, "/conv-inner", createItem)
	registerParenConv(e, "/paren-conv", createItem)
	registerParenPath(e, "/paren-path", createItem)
	registerBothParen(e, "/paren-both", (createItem))

	a := &API{e: e}
	a.Register("/method", createItem)

	e.POST("/direct", (createItem))
	e.POST(("/direct-path"), (listItems))
	e.GET("/mw", (authMW), (listItems))

	// Parenthesised receivers keep their group prefix.
	g := e.Group("/v1")
	(g).GET("/grouped", listItems)
	(e.Group("/v2")).GET("/inline", listItems)

	// A group passed in parentheses keeps its prefix around a helper's route:
	// created inline, and assigned first.
	registerGroup((e.Group("/grp")))
	vg := (e.Group("/v"))
	registerGroup((vg))

	_ = e.Run()
}
