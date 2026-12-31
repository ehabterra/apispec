// Package main registers routes from function literals on a plain copy of a
// group (`v1 := api`). The copy stands for the group, so every route keeps its
// prefix, as the same code written outside a literal does.
package main

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

func h(c *gin.Context) { c.JSON(http.StatusOK, gin.H{}) }

func main() {
	root := gin.New()
	api := root.Group("/api")
	v1 := api

	func() {
		v1.GET("/direct", h)
	}()

	func() {
		v1.Group("/chain").GET("/x", h)
	}()

	func() {
		g := v1.Group("/var")
		g.GET("/x", h)
	}()

	func() {
		var g *gin.RouterGroup
		if os.Getenv("MODE") == "a" {
			g = v1.Group("/a")
		} else {
			g = v1.Group("/b")
		}
		g.GET("/x", h)
	}()

	stored := func() {
		v1.GET("/stored", h)
	}
	stored()

	_ = root.Run(":8080")
}
