package main

import (
	"os"

	"github.com/gin-gonic/gin"
)

func ok(c *gin.Context) {}

// Not known before the program runs.
var (
	on     = os.Getenv("ON") != ""
	third  = os.Getenv("THIRD") != ""
	fourth = os.Getenv("FOURTH") != ""
)

func helper(g gin.IRouter) {
	g.GET("/helped", ok)
}

func apiHelper(g gin.IRouter) {
	g.GET("/api-helped", ok)
}

func main() {
	e := gin.New()
	e.GET("/health", ok)

	// A group copied from another and replaced under an if.
	pub := e.Group("/pub")
	g := pub
	if on {
		g = pub.Group("/priv")
	}
	g.GET("/x", ok)
	helper(g)

	// The engine itself held in a router variable.
	var api gin.IRouter = e
	if on {
		api = e.Group("/base")
	}
	api.GET("/direct", ok)
	apiHelper(api)
	sub := api.Group("/sub")
	sub.GET("/inner", ok)

	// An unconditional replacement is one path.
	u := pub
	u = pub.Group("/only")
	u.GET("/x", ok)

	// A replacement that is always taken is one path.
	t := pub
	if true {
		t = pub.Group("/taken")
	}
	t.GET("/tx", ok)

	// Two independent ifs: every combination is served.
	two := pub
	if third {
		two = two.Group("/a")
	}
	if fourth {
		two = two.Group("/b")
	}
	two.GET("/c", ok)

	_ = e.Run()
}
