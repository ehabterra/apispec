package main

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

func values(c echo.Context, k string) []string {
	return c.Request().Form[k]
}

func search(c echo.Context) error {
	_ = values(c, "helper")
	_ = c.Request().Form["form"]
	_ = c.Request().URL.Query()["query"]
	_ = c.Request().PostForm["posted"]
	_ = c.Request().FormValue("accessor")
	return c.NoContent(http.StatusNoContent)
}

func submit(c echo.Context) error {
	_ = c.Request().PostForm["posted"]
	return c.NoContent(http.StatusNoContent)
}

func main() {
	e := echo.New()
	e.GET("/search", search)
	e.POST("/submit", submit)
	_ = e.Start(":8080")
}
