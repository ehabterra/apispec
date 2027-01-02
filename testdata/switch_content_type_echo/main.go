// Package main sets the Content-Type in the arms of a switch and then writes a
// status: the types go out under that status, and under no other (issue #1323).
package main

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

func send(c echo.Context) error {
	switch c.QueryParam("f") {
	case "csv":
		c.Response().Header().Set("Content-Type", "text/csv")
	default:
		c.Response().Header().Set("Content-Type", "application/xml")
	}
	c.Response().WriteHeader(http.StatusCreated)
	_, err := c.Response().Write([]byte("x"))
	return err
}

func main() {
	e := echo.New()
	e.GET("/status", send)
	e.Start(":8080")
}
