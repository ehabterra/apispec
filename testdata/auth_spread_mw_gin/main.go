// Package main spreads lists into Use and into a route, and pins what is
// documented today: a spread list is not read, so it is neither applied nor
// reported (reading spread lists is #797), and nothing here fails --strict. The
// one result that is read is a list a call returns, which keeps the result of
// the call: its identity, mappings by name or package, and look-through.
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
	g.Use(std...) // @std
	g.GET("/x", h)
	r.GET("/std-sibling", h)
}

func appended(r *gin.Engine) {
	std := []gin.HandlerFunc{gin.Logger()}
	if os.Getenv("X") != "" {
		std = append(std, gin.Recovery())
	}
	g := r.Group("/app")
	g.Use(std...) // @app
	g.GET("/x", h)
	r.GET("/app-sibling", h)
}

func perRoute(r *gin.Engine) {
	chain := []gin.HandlerFunc{gin.Logger(), h}
	r.GET("/chain", chain...)
}

func router(r *gin.Engine, mws ...gin.HandlerFunc) {
	g := r.Group("/par")
	g.Use(mws...) // @par
	g.GET("/x", h)
}

// A guard in a written list that is spread is not applied: open and quiet until
// #797 reads it.
func guarded(r *gin.Engine) {
	std := []gin.HandlerFunc{gin.Logger(), auth.Bearer()}
	g := r.Group("/jwt")
	g.Use(std...) // @jwt
	g.GET("/x", h)
	r.GET("/jwt-sibling", h)
}

func protected() []gin.HandlerFunc { return []gin.HandlerFunc{auth.Bearer()} }
func plumbing(in ...gin.HandlerFunc) []gin.HandlerFunc {
	out := []gin.HandlerFunc{}
	out = append(out, in...)
	return out
}
func pair() ([]gin.HandlerFunc, gin.HandlerFunc) { return []gin.HandlerFunc{auth.Log()}, h }

// A list a call returns keeps the call's result: guarded by what protected
// holds, quiet from plain plumbing and from a tuple result.
func fromGuard(r *gin.Engine) {
	l := protected()
	g := r.Group("/from-guard")
	g.Use(l...) // @from-guard
	g.GET("/x", h)
}

func fromPlumbing(r *gin.Engine) {
	l := plumbing(auth.Log())
	g := r.Group("/from-plumbing")
	g.Use(l...) // @from-plumbing
	g.GET("/x", h)
}

func fromTuple(r *gin.Engine) {
	l, _ := pair()
	g := r.Group("/from-tuple")
	g.Use(l...) // @from-tuple
	g.GET("/x", h)
}

func main() {
	r := gin.New()
	plainList(r)
	appended(r)
	perRoute(r)
	router(r, gin.Logger())
	guarded(r)
	fromGuard(r)
	fromPlumbing(r)
	fromTuple(r)
	_ = r.Run()
}
