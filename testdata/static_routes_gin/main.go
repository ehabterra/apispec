// Package main registers gin's static-file routes: a directory tree served
// under a prefix (Static, StaticFS), a single file at a fixed path
// (StaticFile, StaticFileFS), each directly and under a group, plus a handler
// that sends a file through the context, which is a response and no route.
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func ping(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "pong"}) }

// download sends a file from its handler: c.File is a response, not a route.
func download(c *gin.Context) { c.File("./files/report.pdf") }

func main() {
	r := gin.Default()

	r.GET("/ping", ping)
	r.GET("/download", download)

	r.Static("/assets", "./assets")
	r.StaticFile("/favicon.ico", "./resources/favicon.ico")
	r.StaticFS("/docs", gin.Dir("./docs", false))
	// A trailing slash on the prefix must not double up before the wildcard.
	r.Static("/media/", "./media")
	r.StaticFileFS("/manifest.json", "manifest.json", http.Dir("./web"))

	// The path given via a variable.
	uploads := "/uploads"
	r.Static(uploads, "./uploads")

	v1 := r.Group("/v1")
	v1.Static("/assets", "./assets")
	v1.StaticFile("/favicon.ico", "./resources/favicon.ico")
	v1.StaticFS("/docs", http.Dir("./docs"))

	// The group created inline in the receiver.
	r.Group("/v2").Static("/assets", "./assets")

	_ = r.Run(":8080")
}
