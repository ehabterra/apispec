// Package main reads headers a proxy sets, through a helper shared by several
// handlers (the shape of gitea's getRequestScheme), beside headers that are the
// API's own. The proxy ones are left out of the parameters by default
// (framework.ignoredHeaders); the rest are documented.
package main

import (
	"github.com/gin-gonic/gin"
)

// requestScheme is read by every handler that builds an absolute URL.
func requestScheme(c *gin.Context) string {
	if proto := c.GetHeader("X-Forwarded-Proto"); proto != "" {
		return proto
	}
	if ssl := c.GetHeader("X-Forwarded-Ssl"); ssl == "on" {
		return "https"
	}
	if s := c.GetHeader("x-url-scheme"); s != "" {
		return s
	}
	if c.GetHeader("Front-End-Https") == "on" {
		return "https"
	}
	return "http"
}

func self(c *gin.Context) {
	_ = requestScheme(c)
	_ = c.GetHeader("X-Real-IP")
	_ = c.GetHeader("X-Request-Id")
	_ = c.GetHeader("X-Tenant-Trace")
	c.String(200, "ok")
}

func plain(c *gin.Context) {
	_ = c.GetHeader("X-Request-Id")
	c.String(200, "ok")
}

func main() {
	r := gin.New()
	r.GET("/self", self)
	r.GET("/plain", plain)
	_ = r.Run()
}
