// Package main copies a middleware parameter to a local in functions that call
// themselves or each other, behind helpers that pass their own parameter on, where
// the local may hold one of two parameters, and where the parameter's name is
// another variable's or was assigned another value (#1060).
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

// self, ping and pong pass their own parameter on, not the copy.
func self(r *gin.Engine, p gin.HandlerFunc, n int) {
	mw := p
	r.GET("/self", mw, ok)
	if n > 0 {
		self(r, p, n-1)
	}
}

func ping(r *gin.Engine, p gin.HandlerFunc, n int) {
	mw := p
	r.GET("/ping", mw, ok)
	if n > 0 {
		pong(r, p, n-1)
	}
}

func pong(r *gin.Engine, p gin.HandlerFunc, n int) {
	mw := p
	r.GET("/pong", mw, ok)
	if n > 0 {
		ping(r, p, n-1)
	}
}

// outer hands its parameter down two calls, one of them in a literal.
func inner(r *gin.Engine, p gin.HandlerFunc) {
	mw := p
	r.GET("/forwarded", mw, ok)
}

func middle(r *gin.Engine, q gin.HandlerFunc) { func() { inner(r, q) }() }

func outer(r *gin.Engine, s gin.HandlerFunc) { middle(r, s) }

// own is given the literal's parameter, not the one of literal by that name.
func own(r *gin.Engine, p gin.HandlerFunc) {
	mw := p
	r.GET("/own", mw, ok)
}

func literal(r *gin.Engine, p gin.HandlerFunc) {
	func(p gin.HandlerFunc) { own(r, p) }(newLimited())
	r.GET("/literal", p, ok)
}

// shadowed copies a local that has the parameter's name, and assigned copies the
// parameter after it was given another value.
func shadowed(r *gin.Engine, p gin.HandlerFunc) {
	if os.Getenv("LIMIT") != "" {
		p := newLimited()
		mw := p
		r.GET("/shadowed", mw, ok)
	}
	if os.Getenv("LIMIT") == "" {
		var p gin.HandlerFunc = newLimited()
		mw := p
		r.GET("/declared", mw, ok)
	}
	r.GET("/unshadowed", p, ok)
}

func assigned(r *gin.Engine, p gin.HandlerFunc) {
	p = newLimited()
	mw := p
	r.GET("/assigned", mw, ok)
}

// replaced copies the parameter where it may hold either of two values.
func replaced(r *gin.Engine, p gin.HandlerFunc) {
	p = newLimited()
	if os.Getenv("LIMIT") == "" {
		p = newLocked()
	}
	mw := p
	r.GET("/replaced", mw, ok)
}

// redeclared copies the parameter below a block that declares another p.
func redeclared(r *gin.Engine, p gin.HandlerFunc) {
	p = newLimited()
	if os.Getenv("LIMIT") == "" {
		p := newLocked()
		r.GET("/redeclared/inner", p, ok)
	}
	mw := p
	r.GET("/redeclared", mw, ok)
}

func newLocked() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("X-Lock") == "" {
			c.AbortWithStatus(http.StatusLocked)
		}
	}
}

func newLimited() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("X-Client") == "" {
			c.AbortWithStatus(http.StatusTooManyRequests)
		}
	}
}

func main() {
	r := gin.New()
	recursive(r, tenant, 2)
	either(r, tenant, limited)
	rewritten(r, tenant, limited)
	self(r, tenant, 1)
	ping(r, tenant, 1)
	outer(r, tenant)
	literal(r, tenant)
	shadowed(r, tenant)
	assigned(r, tenant)
	replaced(r, tenant)
	redeclared(r, tenant)
	_ = r.Run()
}
