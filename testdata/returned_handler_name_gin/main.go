// Package main uses gin handlers and middleware that a constructor returns by
// name (#1148).
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func show(c *gin.Context) {
	_ = c.Query("show")
	c.Status(http.StatusAccepted)
}

func limited(c *gin.Context) {
	if c.GetHeader("X-Client") == "" {
		c.AbortWithStatus(http.StatusTooManyRequests)
	}
}

func newShow() gin.HandlerFunc    { return show }
func newLimited() gin.HandlerFunc { return limited }

func main() {
	r := gin.New()
	r.GET("/handler", newShow())
	r.GET("/middleware", newLimited(), show)
	mw := newLimited()
	r.GET("/variable", mw, newShow())
	r.GET("/plain", show)
	_ = r.Run()
}
