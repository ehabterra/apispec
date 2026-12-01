package routes

import (
	"github.com/labstack/echo/v4"

	"github.com/ehabterra/apispec/testdata/package_var_group_echo/server"
)

// Plugin registers the path and handler its caller hands it on server's
// group: each call site binds them differently.
func Plugin(path string, h echo.HandlerFunc) { server.API.GET(path, h) }

func RegisterPlugins() {
	Plugin("/p1", server.OK)
	Plugin("/p2", server.OK)
}
