package main

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

func ok(c *gin.Context)     { c.JSON(200, gin.H{"a": 1}) }
func auth() gin.HandlerFunc { return gin.BasicAuth(gin.Accounts{"a": "b"}) }

var on = os.Getenv("ON") != ""

func h1(g gin.IRouter) { g.GET("/h1", ok) }
func h2(g gin.IRouter) { g.GET("/h2", ok) }
func h3(g gin.IRouter) { g.GET("/h3", ok) }
func h4(g gin.IRouter) { g.GET("/h4", ok) }
func h5(g gin.IRouter) { g.GET("/h5", ok) }

// stale: serves /x1 /h1, or /new/x1 /new/h1
func stale(e *gin.Engine) {
	var pub gin.IRouter = e.Group("/old")
	pub = e
	g := pub
	if on {
		g = e.Group("/new")
	}
	g.GET("/x1", ok)
	h1(g)
}

func pair(e *gin.Engine) (gin.IRouter, gin.IRouter) { return e.Group("/first"), e.Group("/second") }

// slot: serves /second/h2 or /repl/h2
func slot(e *gin.Engine) {
	_, pub := pair(e)
	g := pub
	if on {
		g = e.Group("/repl")
	}
	g.GET("/x2", ok)
	h2(g)
}

// groupMW: every path guarded
func groupMW(e *gin.Engine) {
	var base gin.IRouter = e.Group("", auth())
	g := base
	if on {
		g = base.Group("/priv")
	}
	g.GET("/x3", ok)
	h3(g)
}

// unrelated: /x4 /h4 guarded, /base/x4 /base/h4 open
func unrelated(e *gin.Engine) {
	a := e.Group("")
	a.Use(auth())
	var g gin.IRouter = a
	if on {
		g = e.Group("/base")
	}
	g.GET("/x4", ok)
	h4(g)
}

// viaVar: the guarded group is made from another group held in a variable;
// every path guarded.
func viaVar(e *gin.Engine) {
	root := e.Group("/root")
	base := root.Group("", auth())
	g := base
	if on {
		g = base.Group("/priv")
	}
	g.GET("/x5", ok)
	h5(g)
}

func main() {
	e := gin.New()
	stale(e)
	slot(e)
	groupMW(e)
	unrelated(e)
	viaVar(e)
	_ = http.ListenAndServe(":0", e)
}
