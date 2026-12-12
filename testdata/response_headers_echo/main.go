// Package main sets response headers from echo handlers (issue #363); see
// testdata/response_headers for the shapes.
package main

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
)

type Item struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Error struct {
	Message string `json:"message"`
}

func list(c echo.Context) error {
	items := []Item{{ID: 1, Name: "a"}}
	c.Response().Header().Set("X-Total-Count", strconv.Itoa(len(items)))
	c.Response().Header().Set("Link", "</items?page=2>; rel=\"next\"")
	return c.JSON(http.StatusOK, items)
}

func create(c echo.Context) error {
	c.Response().Header().Set("X-Request-Id", "req-1")
	var in Item
	if err := c.Bind(&in); err != nil {
		return c.JSON(http.StatusBadRequest, Error{Message: err.Error()})
	}
	if in.Name == "" {
		c.Response().Header().Set("Retry-After", "30")
		return c.NoContent(http.StatusTooManyRequests)
	}
	c.Response().Header().Set(c.Request().Method+"-Echo", "1")
	c.Response().Header().Set("Location", "/items/1")
	return c.JSON(http.StatusCreated, in)
}

func main() {
	e := echo.New()
	e.GET("/items", list)
	e.POST("/items", create)
	_ = e.Start(":8080")
}
