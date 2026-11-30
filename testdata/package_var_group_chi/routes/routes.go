// Package routes registers on a router package server owns.
package routes

import "github.com/ehabterra/apispec/testdata/package_var_group_chi/server"

func Register() {
	server.API.Get("/cross", server.OK)
	server.Wired.Get("/wired-cross", server.OK)
}
