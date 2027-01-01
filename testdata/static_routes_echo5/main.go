// Package main serves files with echo v5, where Static, StaticFS and the File
// of a group take middleware too. In v4 they do not.
package main

import (
	"os"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

func validate(_ *echo.Context, user, pass string) (bool, error) {
	return user == "admin" && pass == "secret", nil
}

func main() {
	e := echo.New()
	guards := []echo.MiddlewareFunc{middleware.BasicAuth(validate)}

	e.Static("/direct", "./a", middleware.BasicAuth(validate))
	e.Static("/listed", "./a", guards...)
	e.StaticFS("/fs", os.DirFS("./a"), guards...)
	e.File("/file.txt", "./a.txt", guards...)
	e.Static("/open", "./a")

	g := e.Group("/g")
	g.Static("/listed", "./a", guards...)
	g.File("/file.txt", "./a.txt", middleware.BasicAuth(validate))
	g.File("/open.txt", "./a.txt")

	_ = e.Start(":8080")
}
