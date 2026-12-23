package main

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
)

// show returns an error for a bad id and page (issue #911).
func show(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid id")
	}
	page, err := strconv.Atoi(c.QueryParam("page"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]int{"id": id, "page": page})
}

// loose answers 200 to a bad id, so the id is any text.
func loose(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusOK, map[string]int{})
	}
	return c.JSON(http.StatusOK, map[string]int{"id": id})
}

func main() {
	e := echo.New()
	e.GET("/items/:id", show)
	e.GET("/loose/:id", loose)
	_ = e.Start(":8080")
}
