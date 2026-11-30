// Package routes registers on a group package server owns.
package routes

import "github.com/ehabterra/apispec/testdata/package_var_group_fiber/server"

func Register() { server.API.Get("/cross", server.OK) }
