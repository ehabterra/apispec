package main

import (
	"os"

	"github.com/gin-gonic/gin"
)

func ok(c *gin.Context) {}

// Not known before the program runs.
var on = os.Getenv("ON") != ""

func helped(g gin.IRouter) {
	g.GET("/helped", ok)
}

func openHelped(g gin.IRouter) {
	g.GET("/open-helped", ok)
}

func main() {
	// The engine is guarded, and so is every path a copy of it is served at.
	e := gin.New()
	e.Use(gin.BasicAuth(gin.Accounts{"user": "pass"}))
	var api gin.IRouter = e
	if on {
		api = e.Group("/base")
	}
	helped(api)
	api.GET("/direct", ok)

	// Only the replacement is guarded: the copy stays open, with a helper too.
	o := gin.New()
	pub := o.Group("/pub")
	g := pub
	if on {
		g = pub.Group("/priv", gin.BasicAuth(gin.Accounts{"user": "pass"}))
	}
	openHelped(g)
	g.GET("/x", ok)

	_ = e.Run()
	_ = o.Run()
}
