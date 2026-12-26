// Package main guards gin routes with middleware written as function literals
// (#997).
package main

import (
	"log"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func parse(token string) error {
	_, err := jwt.Parse(token, func(*jwt.Token) (any, error) { return []byte("k"), nil })
	return err
}

func check(c *gin.Context) {
	if parse(c.GetHeader("Authorization")) != nil {
		c.AbortWithStatus(401)
	}
}

func h(c *gin.Context) {}

func guard() gin.HandlerFunc {
	return func(c *gin.Context) { check(c) }
}

func inline(r *gin.Engine) {
	r.GET("/inline", func(c *gin.Context) { check(c) }, h)
	r.GET("/inline-conv", gin.HandlerFunc(func(c *gin.Context) { check(c) }), h)
	r.GET("/inline-nested", func(c *gin.Context) {
		run := func() { check(c) }
		run()
	}, h)
	r.GET("/inline-log", func(c *gin.Context) { log.Print(c.FullPath()) }, h)
	r.GET("/inline-header", func(c *gin.Context) {
		if c.Request.Header.Get("Authorization") == "" {
			c.AbortWithStatus(401)
		}
	}, h)
	r.GET("/inline-sibling", h)
}

func variable(r *gin.Engine) {
	mw := func(c *gin.Context) { check(c) }
	r.GET("/variable", mw, h)
	quiet := func(c *gin.Context) { log.Print(c.FullPath()) }
	r.GET("/variable-log", quiet, h)
}

func returned(r *gin.Engine) {
	mw := guard()
	r.GET("/returned", mw, h)
	r.GET("/returned-call", guard(), h)
}

func use(r *gin.Engine) {
	g := r.Group("/use")
	g.Use(func(c *gin.Context) { check(c) })
	g.GET("/x", h)
	o := r.Group("/use-log")
	o.Use(func(c *gin.Context) { log.Print(c.FullPath()) })
	o.GET("/x", h)
}

func group(r *gin.Engine) {
	g := r.Group("/group", func(c *gin.Context) { check(c) })
	g.GET("/x", h)
}

func listed(r *gin.Engine) {
	g := r.Group("/listed")
	for _, m := range []gin.HandlerFunc{func(c *gin.Context) { check(c) }} {
		g.Use(m)
	}
	g.GET("/x", h)
}

type Auth struct{}

func (Auth) Verify(c *gin.Context) { c.Next() }

type Guest struct{}

func (Guest) Allow(c *gin.Context) { c.Next() }

func record(c *gin.Context) { stamp(c) }

func stamp(c *gin.Context) { c.Set("seen", true) }

func nested(r *gin.Engine) {
	r.GET("/inline-helper", func(c *gin.Context) { record(c) }, h)
}

func receiver(r *gin.Engine) {
	var a Auth
	verified := func(c *gin.Context) { a.Verify(c) }
	r.GET("/recv-variable", verified, h)
	r.GET("/recv-inline", func(c *gin.Context) { a.Verify(c) }, h)
	r.GET("/recv-named", screen, h)
	var o Guest
	g := r.Group("/guest", check)
	g.GET("/inline", func(c *gin.Context) { o.Allow(c) }, h)
	allowed := func(c *gin.Context) { o.Allow(c) }
	g.GET("/variable", allowed, h)
	g.GET("/named", greet, h)
}

func screen(c *gin.Context) {
	var a Auth
	a.Verify(c)
}

func greet(c *gin.Context) {
	var o Guest
	o.Allow(c)
}

type server struct{}

func (server) routes(r *gin.Engine) {
	r.GET("/method", func(c *gin.Context) { check(c) }, h)
}

func main() {
	r := gin.New()
	inline(r)
	variable(r)
	returned(r)
	use(r)
	group(r)
	listed(r)
	nested(r)
	receiver(r)
	server{}.routes(r)
	_ = r.Run()
}
