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

func bind(c echo.Context, v any) error {
	return c.Bind(v)
}

func wrapped(c echo.Context) error {
	var q Q
	if err := bind(c, &q); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, q.Page)
}

type Login struct {
	Email string `query:"email" json:"email"`
}

// login only binds after the GET has returned. A DELETE gets there too, and
// echo reads the query on one.
func login(c echo.Context) error {
	if c.Request().Method == http.MethodGet {
		return c.String(http.StatusOK, "page")
	}
	var in Login
	if err := c.Bind(&in); err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, in.Email)
}

// items binds something else in each arm.
func items(c echo.Context) error {
	switch c.Request().Method {
	case http.MethodPost:
		var in Login
		if err := c.Bind(&in); err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, in.Email)
	case http.MethodGet:
		var f Q
		if err := c.Bind(&f); err != nil {
			return err
		}
		return c.JSON(http.StatusOK, f.Page)
	}
	return nil
}

func main() {
	e := echo.New()
	g := e.Group("/group")
	g.GET("/shared", shared)
	g.Add("GET", "/added", shared)
	e.GET("/wrapped", wrapped)
	e.POST("/wrapped", wrapped)
	e.GET("/login", login)
	e.POST("/login", login)
	e.DELETE("/login", login)
	e.Any("/items", items)
	e.GET("/shared", shared)
	e.POST("/shared", shared)
	e.DELETE("/shared", shared)
	e.Match([]string{"GET", "POST"}, "/match", shared)
	e.GET("/decode", decode)
	e.Logger.Fatal(e.Start(":8080"))
}
