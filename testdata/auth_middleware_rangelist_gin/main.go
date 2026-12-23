// Package main ranges over middleware lists with nothing that guards: the
// variable holds an element, which is not an authentication finding.
package main

import "github.com/gin-gonic/gin"

func logger() gin.HandlerFunc { return func(c *gin.Context) { c.Next() } }
func cors() gin.HandlerFunc   { return func(c *gin.Context) { c.Next() } }

func health(c *gin.Context) { c.String(200, "ok") }

// The list is written in the range clause, and holds no guard.
func written(r *gin.Engine) {
	for _, m := range []gin.HandlerFunc{logger(), cors()} {
		r.GET("/written", m, health)
	}
}

// A list the clause does not show: nothing says what an element is.
func held(r *gin.Engine, list []gin.HandlerFunc) {
	for _, m := range list {
		r.GET("/held", m, health)
	}
}

func main() {
	r := gin.New()
	written(r)
	held(r, nil)
	_ = r.Run()
}
