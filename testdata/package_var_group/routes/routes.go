// Package routes registers on groups other packages own.
package routes

import (
	"github.com/ehabterra/apispec/testdata/package_var_group/admin"
	"github.com/ehabterra/apispec/testdata/package_var_group/server"
	"github.com/gin-gonic/gin"
)

func Register() {
	server.API.GET("/cross", server.OK)
	admin.API.GET("/cross", server.OK)
}

func pair() (*gin.RouterGroup, *gin.RouterGroup) {
	return server.Engine.Group("/first"), server.Engine.Group("/second")
}

// SetupPair stores pair's second group in server's var, across packages.
func SetupPair() { _, server.Second = pair() }
