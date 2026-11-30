// Fixture: fiber groups held in package-level variables, set up by one
// function and registered on by another (issue #582).
//
//	/api/same     RegisterLocal, another file of package server, reads API
//	/api/cross    routes.Register reads server.API across packages
//	/ambig        Ambig is assigned two different groups: no prefix
package main

import (
	"github.com/ehabterra/apispec/testdata/package_var_group_fiber/routes"
	"github.com/ehabterra/apispec/testdata/package_var_group_fiber/server"
)

func main() {
	server.Setup()
	server.SetupA()
	server.SetupB()

	server.RegisterLocal()
	routes.Register()

	_ = server.Engine.Listen(":8080")
}
