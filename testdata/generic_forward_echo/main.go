package main

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

// first reads the parameter its own type parameter asks for.
func first[T any](c *echo.Context, name string) T {
	v, _ := echo.PathParam[T](c, name)
	return v
}

// second reaches the accessor through a helper, under another name.
func second[U any](c *echo.Context, name string) U { return first[U](c, name) }

// pair swaps its parameters on the way in.
func pair[A, B any](c *echo.Context) (A, B) {
	return first[A](c, "a"), first[B](c, "b")
}
func swapped[X, Y any](c *echo.Context) (Y, X) { b, a := pair[Y, X](c); return b, a }

// keep reads through the same helper at two types: they must not mix.
func keepInt(c *echo.Context) error {
	_ = second[int](c, "n")
	return c.NoContent(http.StatusNoContent)
}
func keepBool(c *echo.Context) error {
	_ = second[bool](c, "flag")
	return c.NoContent(http.StatusNoContent)
}
func direct(c *echo.Context) error {
	_, _ = echo.PathParam[int](c, "n")
	return c.NoContent(http.StatusNoContent)
}
func twoParams(c *echo.Context) error {
	_, _ = swapped[int, bool](c)
	return c.NoContent(http.StatusNoContent)
}

func main() {
	e := echo.New()
	e.GET("/direct/:n", direct)
	e.GET("/int/:n", keepInt)
	e.GET("/bool/:flag", keepBool)
	e.GET("/pair/:a/:b", twoParams)
	_ = e.Start(":1")
}
