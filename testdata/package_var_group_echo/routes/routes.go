// Package routes registers on a group package server owns.
package routes

import "github.com/ehabterra/apispec/testdata/package_var_group_echo/server"

func Register() { server.API.GET("/cross", server.OK) }
