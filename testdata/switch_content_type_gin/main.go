// Package main sets the Content-Type in the arms of a switch and then writes a
// status: the types go out under that status, and under no other (issue #1323).
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func send(c *gin.Context) {
	switch c.Query("f") {
	case "csv":
		c.Header("Content-Type", "text/csv")
	default:
		c.Header("Content-Type", "application/xml")
	}
	c.Status(http.StatusCreated)
	c.Writer.Write([]byte("x"))
}

func main() {
	g := gin.New()
	g.GET("/status", send)
	g.Run()
}
