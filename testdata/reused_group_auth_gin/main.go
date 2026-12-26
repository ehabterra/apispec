// Package main reuses one group variable for a guarded group and an open one.
// Group-level middleware belongs to the group that holds it where it is
// applied, so a route is guarded only when ITS group was: documenting the
// guarded group's routes as open, or the open group's as guarded, is a
// security error either way.
package main

import (
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func jwtAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		_, _ = jwt.Parse(c.GetHeader("Authorization"), func(t *jwt.Token) (interface{}, error) {
			return nil, nil
		})
		c.Next()
	}
}

func h(c *gin.Context) { c.String(200, "ok") }

// guardedFirst guards the group the variable holds first.
func guardedFirst(r *gin.Engine) {
	g := r.Group("/guarded")
	g.Use(jwtAuth())
	g.GET("/a", h)
	g = r.Group("/open")
	g.GET("/b", h)
}

// guardedLast guards the group the variable holds last.
func guardedLast(r *gin.Engine) {
	g := r.Group("/open2")
	g.GET("/c", h)
	g = r.Group("/guarded2")
	g.Use(jwtAuth())
	g.GET("/d", h)
}

// guardedIf adds the guard on a condition, twice over. The first adds no prefix, so
// the route hangs under the guarded group once, not beside it; the second does,
// so the route is documented at both paths. Each has the guard, as it has for a
// conditional Use.
func guardedIf(r *gin.Engine, on bool) {
	g := r.Group("/cond")
	if on {
		g = g.Group("", jwtAuth())
	}
	if on {
		g = g.Group("/in", jwtAuth())
	}
	g.GET("/e", h)
}

// guardedNested may move the route to a guarded group inside the open one: it is
// documented under both, and only the guarded one takes the guard (#1071).
func guardedNested(r *gin.Engine, on bool) {
	g := r.Group("/member")
	if on {
		g = g.Group("/admin", jwtAuth())
	}
	g.GET("/f", h)
}

func routes(g *gin.RouterGroup) { g.GET("/users", h) }

func files(g *gin.RouterGroup) *gin.RouterGroup { return g.Group("/files") }

// guardedHelper hands the variable to a helper that registers on it and to one
// that returns a group made from it. The open group's route takes no guard from
// the group inside it.
func guardedHelper(r *gin.Engine, on bool) {
	g := r.Group("/team")
	if on {
		g = g.Group("/private", jwtAuth())
	}
	routes(g)
	f := files(g)
	f.GET("/list", h)
}

func main() {
	r := gin.New()
	guardedFirst(r)
	guardedLast(r)
	guardedIf(r, true)
	guardedNested(r, true)
	guardedHelper(r, true)
	_ = r.Run()
}
