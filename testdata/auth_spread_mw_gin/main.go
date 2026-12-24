// Package main spreads lists of ordinary middleware into Use and into a route.
// None of it guards anything, so nothing is to be reported: a spread list is
// read, not left unreadable (#996). The last function spreads a list that does
// hold a guard.
package main

import (
	"os"

	"auth-spread-mw-gin/auth"

	"github.com/gin-gonic/gin"
)

func h(c *gin.Context) { c.String(200, "ok") }

func plainList(r *gin.Engine) {
	std := []gin.HandlerFunc{gin.Logger(), gin.Recovery()}
	g := r.Group("/std")
	g.Use(std...)
	g.GET("/x", h)
	r.GET("/std-sibling", h)
}

func appended(r *gin.Engine) {
	std := []gin.HandlerFunc{gin.Logger()}
	if os.Getenv("X") != "" {
		std = append(std, gin.Recovery())
	}
	g := r.Group("/app")
	g.Use(std...)
	g.GET("/x", h)
	r.GET("/app-sibling", h)
}

func perRoute(r *gin.Engine) {
	chain := []gin.HandlerFunc{gin.Logger(), h}
	r.GET("/chain", chain...)
}

func router(r *gin.Engine, mws ...gin.HandlerFunc) {
	g := r.Group("/par")
	g.Use(mws...)
	g.GET("/x", h)
}

func guarded(r *gin.Engine) {
	std := []gin.HandlerFunc{gin.Logger(), auth.Bearer()}
	g := r.Group("/jwt")
	g.Use(std...)
	g.GET("/x", h)
	r.GET("/jwt-sibling", h)
}

func main() {
	r := gin.New()
	plainList(r)
	appended(r)
	perRoute(r)
	router(r, gin.Logger())
	guarded(r)
	_ = r.Run()
}
