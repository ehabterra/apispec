// Package main registers echo's static-file routes: a directory tree served
// under a prefix (Static, StaticFS), a single file at a fixed path (File,
// FileFS), each directly and under a group, plus a handler that sends a file
// through the context, which is a response and no route.
package main

import (
	"net/http"
	"os"

	"github.com/labstack/echo/v4"
)

func ping(c echo.Context) error { return c.String(http.StatusOK, "pong") }

// download sends a file from its handler: c.File is a response, not a route.
func download(c echo.Context) error { return c.File("./files/report.pdf") }

func main() {
	e := echo.New()

	e.GET("/ping", ping)
	e.GET("/download", download)

	e.Static("/static", "./static")
	e.File("/robots.txt", "./public/robots.txt")
	e.StaticFS("/docs", os.DirFS("./docs"))
	e.FileFS("/manifest.json", "manifest.json", os.DirFS("./web"))

	// The path given via a variable.
	uploads := "/uploads"
	e.Static(uploads, "./uploads")

	v1 := e.Group("/v1")
	v1.Static("/static", "./static")
	v1.File("/robots.txt", "./public/robots.txt")

	// The group created inline in the receiver.
	e.Group("/v2").File("/robots.txt", "./public/robots.txt")

	_ = e.Start(":8080")
}
