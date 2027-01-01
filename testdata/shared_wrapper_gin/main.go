// Package main registers routes of one wrapper, some from a function that is
// called by its name and some from a function taken out of a list, which only
// the router model finds (issue #1319).
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type Item struct {
	Name string `json:"name"`
}

type Order struct {
	ID int `json:"id"`
}

type Problem struct {
	Detail string `json:"detail"`
}

type Router struct{ engine *gin.Engine }

func wrapped(h gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) { h(c) }
}

// Get registers a handler for reads.
func (r *Router) Get(pattern string, h gin.HandlerFunc) {
	next := wrapped(h)
	r.engine.GET(pattern, next)
}

// getFirst returns the first item.
func getFirst(c *gin.Context) {
	_ = c.Query("first_key")
	c.JSON(http.StatusOK, Item{})
}

// getSecond takes the second order.
func getSecond(c *gin.Context) {
	_ = c.Query("second_key")
	c.JSON(http.StatusAccepted, Order{})
}

// getThird refuses the third.
func getThird(c *gin.Context) {
	_ = c.Query("third_key")
	c.JSON(http.StatusConflict, Problem{})
}

// getDeepFirst is registered through a helper.
func getDeepFirst(c *gin.Context) {
	_ = c.Query("deep_first")
	c.JSON(http.StatusCreated, Item{})
}

// getDeepSecond is too.
func getDeepSecond(c *gin.Context) {
	_ = c.Query("deep_second")
	c.JSON(http.StatusNotFound, Problem{})
}

// deeper registers through a second function, so the call that names the
// handler is two calls above the registration.
func deeper(m *Router, pattern string, h gin.HandlerFunc) {
	m.Get(pattern, h)
}

func walked(m *Router) {
	m.Get("/walked", getFirst)
	deeper(m, "/walked-deep", getDeepFirst)
}

func register(m *Router) {
	m.Get("/second", getSecond)
	m.Get("/third", getThird)
	deeper(m, "/deep", getDeepSecond)
}

func none(m *Router) {}

func main() {
	mux := gin.New()
	walked(&Router{mux})
	for _, reg := range []func(*Router){register, none} {
		reg(&Router{mux})
	}
	mux.Run(":8080")
}
