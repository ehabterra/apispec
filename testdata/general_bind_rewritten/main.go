// A handler that rewrites the request's method runs the arm of the new verb
// (issue #1120).
package main

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

type Query struct {
	Name string `query:"name" json:"name"`
}

func rewritten(c echo.Context) error {
	c.Request().Method = http.MethodDelete
	if c.Request().Method == http.MethodDelete {
		var q Query
		if err := c.Bind(&q); err != nil {
			return err
		}
		return c.JSON(http.StatusOK, q)
	}
	return c.NoContent(http.StatusNoContent)
}

func main() {
	e := echo.New()
	e.GET("/rewritten", rewritten)
	_ = e.Start(":1")
}
