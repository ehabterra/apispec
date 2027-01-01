// Package main is the echo v5 fixture: handlers take *echo.Context, which is a
// struct in v5 where it was an interface in v4.
package main

import (
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"github.com/ehabterra/apispec/testdata/echo_v5/handlers"
)

func main() {
	e := echo.New()
	e.Use(middleware.Recover())

	e.GET("/health", handlers.Health("ok"))
	e.GET("/raw", handlers.Raw)
	e.GET("/fail", handlers.Fail)
	e.GET("/download", handlers.Download)
	e.GET("/defaults/:id", handlers.Defaults)
	e.GET("/typed", handlers.Typed)
	e.POST("/typed", handlers.TypedForm)
	e.POST("/upload", handlers.Upload)
	e.Static("/assets", "public")

	api := e.Group("/api")
	api.GET("/items", handlers.List)
	api.POST("/items", handlers.Create)
	api.GET("/items/:id", handlers.Get)

	admin := api.Group("/admin", middleware.KeyAuth(func(c *echo.Context, key string, src middleware.ExtractorSource) (bool, error) {
		return key == "secret", nil
	}))
	admin.PUT("/items/:id", handlers.Update)
	admin.POST("/import", handlers.Import)
	admin.DELETE("/items/:id", handlers.Delete)

	_ = e.Start(":8080")
}
