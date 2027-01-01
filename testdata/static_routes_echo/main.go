// Package main registers echo's static-file routes: a directory tree served
// under a prefix (Static, StaticFS), a single file at a fixed path (File,
// FileFS), each directly and under a group, plus a handler that sends a file
// through the context, which is a response and no route.
package main

import (
	"net/http"
	"os"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

func ping(c echo.Context) error { return c.String(http.StatusOK, "pong") }

// download sends a file from its handler: c.File is a response, not a route.
func download(c echo.Context) error { return c.File("./files/report.pdf") }

func validate(user, pass string, _ echo.Context) (bool, error) {
	return user == "admin" && pass == "secret", nil
}

func validateKey(key string, _ echo.Context) (bool, error) { return key == "k", nil }

// assetPrefix is only known at runtime, so a path built from it is unreadable.
func assetPrefix() string { return os.Getenv("ASSET_PREFIX") }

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

	// File and FileFS take route-local middleware after their own arguments;
	// it guards that one route.
	e.File("/private.txt", "./private.txt", middleware.BasicAuth(validate))
	e.FileFS("/private.json", "private.json", os.DirFS("./web"), middleware.BasicAuth(validate))
	v1.FileFS("/keyed.json", "keyed.json", os.DirFS("./web"), middleware.KeyAuth(validateKey))

	// The same middleware from a list, whole or grown from another.
	guards := []echo.MiddlewareFunc{middleware.BasicAuth(validate)}
	e.File("/listed.txt", "./listed.txt", guards...)
	e.FileFS("/listed.json", "listed.json", os.DirFS("./web"), append([]echo.MiddlewareFunc{middleware.Logger()}, guards...)...)
	v1.FileFS("/listed.json", "listed.json", os.DirFS("./web"), guards...)
	e.File("/logged.txt", "./logged.txt", []echo.MiddlewareFunc{middleware.Logger()}...)

	// The prefix already names a parameter `filepath`, so the catch-all
	// appended after it must take another name: OpenAPI allows one parameter
	// per name and location.
	e.Static("/u/:filepath/", "./u")

	// A prefix known only at runtime leaves nothing locatable at the root: the
	// catch-all appended to it is ours, not the program's, so it is reported.
	e.Static(assetPrefix(), "./assets")
	// Under a known group the endpoint is still locatable and is kept.
	v1.Static(assetPrefix(), "./assets")

	// The group created inline in the receiver.
	e.Group("/v2").File("/robots.txt", "./public/robots.txt")

	_ = e.Start(":8080")
}
