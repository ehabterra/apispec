// Package handlers registers routes on a group it is handed, as a service
// splits its API across packages.
package handlers

import "github.com/gin-gonic/gin"

func GetAlbum(router *gin.RouterGroup) {
	router.GET("/albums/:uid", func(c *gin.Context) { c.String(200, "ok") })
}
