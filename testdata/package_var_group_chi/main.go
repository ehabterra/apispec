// Fixture: chi routers held in package-level variables, set up by one function
// and registered on by another (issue #582).
//
//	/api/same       RegisterLocal, another file of package server, reads API
//	/api/cross      routes.Register reads server.API across packages
//	/api/p1, /api/p2
//	                Plugin registers the path and handler each of its two call
//	                sites passes
//	/v2/routed      V2 holds the router Route returned
//	/wired/wired-same, /wired/wired-cross
//	                Wired is mounted through an in-module wrapper, mountAt
//	/loc/x          a local mounted through the same wrapper
//	/secret         Discarded is passed to discard, which replaces its
//	                parameter before an external call sees it: never /public
//	/ambig          Ambig is mounted twice, at two prefixes, and holds two
//	                routers: no prefix
package main

import (
	"net/http"

	"github.com/ehabterra/apispec/testdata/package_var_group_chi/routes"
	"github.com/ehabterra/apispec/testdata/package_var_group_chi/server"
)

func main() {
	server.Setup()
	server.SetupA()
	server.SetupB()

	server.RegisterLocal()
	routes.Register()
	routes.RegisterPlugins()

	_ = http.ListenAndServe(":8080", server.Engine)
}
