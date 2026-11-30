// Package server holds the engine and the groups other packages register on.
package server

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

type Item struct {
	ID string `json:"id"`
}

func OK(c echo.Context) error { return c.JSON(http.StatusOK, Item{}) }

var (
	Engine = echo.New()
	API    *echo.Group
	Ambig  *echo.Group
)

func Setup() { API = Engine.Group("/api") }

func SetupA() { Ambig = Engine.Group("/a") }

func SetupB() { Ambig = Engine.Group("/b") }
