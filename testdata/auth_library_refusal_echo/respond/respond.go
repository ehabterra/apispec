// Package respond stands for a third-party response helper: the analysed project
// only sees calls to it.
package respond

import (
	"github.com/labstack/echo/v4"
)

func Fail(c echo.Context, status int, msg string) error { return c.String(status, msg) }

// Note records a status and writes nothing.
func Note(status int, msg string) {}
