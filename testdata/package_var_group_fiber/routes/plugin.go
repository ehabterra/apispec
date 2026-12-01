package routes

import (
	"github.com/gofiber/fiber/v2"

	"github.com/ehabterra/apispec/testdata/package_var_group_fiber/server"
)

// Plugin registers the path and handler its caller hands it on server's
// group: each call site binds them differently.
func Plugin(path string, h fiber.Handler) { server.API.Get(path, h) }

func RegisterPlugins() {
	Plugin("/p1", server.OK)
	Plugin("/p2", server.OK)
}
