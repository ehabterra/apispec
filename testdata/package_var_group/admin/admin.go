// Package admin has a package var named API of its own.
package admin

import (
	"github.com/ehabterra/apispec/testdata/package_var_group/server"
	"github.com/gin-gonic/gin"
)

var API *gin.RouterGroup

func Setup() { API = server.Engine.Group("/admin") }

func Register() { API.GET("/dash", server.OK) }
