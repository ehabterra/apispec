// Package main registers routes of one wrapper, some from a function that is
// called by its name and some from a function taken out of a list, which only
// the router model finds (issue #1319).
package main

import (
	"net/http"

	"github.com/labstack/echo/v4"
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

type Router struct{ e *echo.Echo }

func wrapped(h echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error { return h(c) }
}

// Get registers a handler for reads.
func (r *Router) Get(pattern string, h echo.HandlerFunc) {
	next := wrapped(h)
	r.e.GET(pattern, next)
}

// getFirst returns the first item.
func getFirst(c echo.Context) error {
	_ = c.QueryParam("first_key")
	return c.JSON(http.StatusOK, Item{})
}

// getSecond takes the second order.
func getSecond(c echo.Context) error {
	_ = c.QueryParam("second_key")
	return c.JSON(http.StatusAccepted, Order{})
}

// getThird refuses the third.
func getThird(c echo.Context) error {
	_ = c.QueryParam("third_key")
	return c.JSON(http.StatusConflict, Problem{})
}

// getDeepFirst is registered through a helper.
func getDeepFirst(c echo.Context) error {
	_ = c.QueryParam("deep_first")
	return c.JSON(http.StatusCreated, Item{})
}

// getDeepSecond is too.
func getDeepSecond(c echo.Context) error {
	_ = c.QueryParam("deep_second")
	return c.JSON(http.StatusNotFound, Problem{})
}

// deeper registers through a second function, so the call that names the
// handler is two calls above the registration.
func deeper(m *Router, pattern string, h echo.HandlerFunc) {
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
	mux := echo.New()
	walked(&Router{mux})
	for _, reg := range []func(*Router){register, none} {
		reg(&Router{mux})
	}
	mux.Start(":8080")
}
