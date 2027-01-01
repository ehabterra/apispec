// Package main mounts routers under an echo instance through http.StripPrefix,
// the way echo's own Any serves another handler for every verb.
package main

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

func list(c echo.Context) error                    { return c.JSON(http.StatusOK, []string{}) }
func plain(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }
func registerItems(e *echo.Echo)                   { e.GET("/items", list) }

func users() *echo.Echo {
	e := echo.New()
	e.GET("/users", list)
	return e
}

func filled() *echo.Echo {
	e := echo.New()
	register := registerItems
	register(e)
	return e
}

func main() {
	root := echo.New()

	root.Any("/inline/*", echo.WrapHandler(http.StripPrefix("/inline", users())))

	items := filled()
	root.Any("/var/*", echo.WrapHandler(http.StripPrefix("/var", items)))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /plain", plain)
	root.Any("/std/*", echo.WrapHandler(http.StripPrefix("/std", mux)))

	api := root.Group("/api")
	api.Any("/v1/*", echo.WrapHandler(http.StripPrefix("/api/v1", users())))

	root.Any("/files/*", echo.WrapHandler(http.StripPrefix("/files", http.FileServer(http.Dir(".")))))

	_ = root.Start(":8080")
}
