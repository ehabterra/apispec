// Package routes registers on groups other packages own.
package routes

import (
	"github.com/ehabterra/apispec/testdata/package_var_group/admin"
	"github.com/ehabterra/apispec/testdata/package_var_group/server"
)

func Register() {
	server.API.GET("/cross", server.OK)
	admin.API.GET("/cross", server.OK)
}
