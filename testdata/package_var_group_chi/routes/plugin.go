package routes

import (
	"net/http"

	"github.com/ehabterra/apispec/testdata/package_var_group_chi/server"
)

// Plugin registers the path and handler its caller hands it on server's
// group: each call site binds them differently.
func Plugin(path string, h http.HandlerFunc) { server.API.Get(path, h) }

func RegisterPlugins() {
	Plugin("/p1", server.OK)
	Plugin("/p2", server.OK)
}
