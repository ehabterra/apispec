// Package main copies a middleware parameter to a local in a function that calls
// itself, and where the local may hold one of two parameters (#1060).
package main

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

func ok(c *gin.Context) { c.Status(http.StatusNoContent) }

func tenant(c *gin.Context) {
	if c.GetHeader("X-Tenant") == "" {
		c.AbortWithStatus(http.StatusForbidden)
	}
}

func limited(c *gin.Context) {
	if c.GetHeader("X-Client") == "" {
		c.AbortWithStatus(http.StatusTooManyRequests)
	}
}

func recursive(r *gin.Engine, p gin.HandlerFunc, n int) {
	mw := p
	if n > 0 {
		recursive(r, mw, n-1)
		return
	}
	r.GET("/recursive", mw, ok)
}

// either may hold p or q, and rewritten holds only q.
func either(r *gin.Engine, p, q gin.HandlerFunc) {
	mw := p
	if os.Getenv("LIMIT") != "" {
		mw = q
	}
	r.GET("/either", mw, ok)
}

func rewritten(r *gin.Engine, p, q gin.HandlerFunc) {
	mw := p
	mw = q
	r.GET("/rewritten", mw, ok)
}

func main() {
	r := gin.New()
	recursive(r, tenant, 2)
	either(r, tenant, limited)
	rewritten(r, tenant, limited)
	_ = r.Run()
}
