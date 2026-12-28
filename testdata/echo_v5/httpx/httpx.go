// Package httpx reads request bodies for the handlers, from another package.
package httpx

import "github.com/labstack/echo/v5"

// ReadBody binds the request body into dst; the handler never calls Bind.
func ReadBody(c *echo.Context, dst any) error {
	if err := c.Bind(dst); err != nil {
		return echo.NewHTTPError(400, "bad body")
	}
	return nil
}

// Fail answers an error the way the API does everywhere.
func Fail(c *echo.Context, status int, msg string) error {
	return c.JSON(status, map[string]string{"error": msg})
}
