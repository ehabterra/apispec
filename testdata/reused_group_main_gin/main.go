// Package main reassigns a group variable inside the branches of main, the
// entry function, which nothing calls (#1116, #1117). The prefixes of the arms
// are alternatives and are never put together in one path: a write is a group of
// its own, whichever function holds it.
package main

import (
	"os"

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

func main() {
	r := gin.New()
	on := os.Getenv("A") != ""
	two := os.Getenv("B") != ""

	// if / else: each arm is a group of its own.
	g := r.Group("/ie")
	if on {
		g = g.Group("/v2")
	} else {
		g = g.Group("/v1")
	}
	g.GET("/x", h)

	// else-if chain with a final else.
	e := r.Group("/ei")
	if on {
		e = e.Group("/1")
	} else if two {
		e = e.Group("/2")
	} else {
		e = e.Group("/3")
	}
	e.GET("/x", h)

	// switch with a default.
	s := r.Group("/sw")
	switch os.Getenv("M") {
	case "1":
		s = s.Group("/one")
	default:
		s = s.Group("/def")
	}
	s.GET("/x", h)

	// A plain if: the group made from the old one is documented, the old one is
	// not yet (#1112); no path may be invented.
	p := r.Group("/pi")
	if on {
		p = p.Group("/admin")
	}
	p.GET("/x", h)

	// An arm that returns leaves the other as the only way on.
	q := r.Group("/ret")
	if two {
		return
	} else {
		q = q.Group("/1")
	}
	q.GET("/x", h)

	// Two blocks that each declare a variable of the same name (#1117).
	{
		b := r.Group("/b1")
		if on {
			b = b.Group("/a")
		} else {
			b = b.Group("/b")
		}
		b.GET("/x", h)
	}
	{
		b := r.Group("/b2")
		if on {
			b = b.Group("/c")
		} else {
			b = b.Group("/d")
		}
		b.GET("/y", h)
	}
	// The same two blocks with a plain if each.
	{
		b := r.Group("/b3")
		if on {
			b = b.Group("/admin")
		}
		b.GET("/x", h)
	}
	{
		b := r.Group("/b4")
		if on {
			b = b.Group("/staff")
		}
		b.GET("/y", h)
	}

	// One arm adds a guard, the other does not: only its routes are guarded.
	a := r.Group("/sec")
	if on {
		a = a.Group("/open")
	} else {
		a = a.Group("/guarded", jwtAuth())
	}
	a.GET("/x", h)

	_ = r.Run()
}
