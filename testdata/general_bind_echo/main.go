// Package main binds with echo's Bind, which reads the query string on a GET,
// HEAD or DELETE (issue #1120).
package main

import (
	"encoding/json"
	"net/http"

	"github.com/labstack/echo/v4"
)

type Q struct {
	Page int `query:"page" json:"page"`
}

type Payload struct {
	Name string `json:"name"`
}

func shared(c echo.Context) error {
	var q Q
	if err := c.Bind(&q); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, q.Page)
}

// decode reads the body itself, whatever the verb.
func decode(c echo.Context) error {
	var p Payload
	if err := json.NewDecoder(c.Request().Body).Decode(&p); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, p.Name)
}

func main() {
	e := echo.New()
	e.GET("/shared", shared)
	e.POST("/shared", shared)
	e.DELETE("/shared", shared)
	e.Match([]string{"GET", "POST"}, "/match", shared)
	e.GET("/decode", decode)
	e.Logger.Fatal(e.Start(":8080"))
}
