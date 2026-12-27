// Middleware that is a copy of the function's own parameter (issue #1060). Each
// route documents what the middleware passed to it reads and answers, or nothing
// where that is not followed, and never what another route's middleware does.
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// bearer reads Authorization and answers 401.
func bearer() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("Authorization") == "" {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Next()
	}
}

// tenant reads X-Tenant and answers 403.
func tenant() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("X-Tenant") == "" {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Next()
	}
}

func logger() gin.HandlerFunc {
	return func(c *gin.Context) { c.Next() }
}

func h(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) }

func paramCopy(r *gin.Engine, p gin.HandlerFunc) {
	mw := p
	r.GET("/param-copy", mw, h)
}

func paramDirect(r *gin.Engine, p gin.HandlerFunc) {
	r.GET("/param-direct", p, h)
}

func paramCopyTwice(r *gin.Engine, p gin.HandlerFunc) {
	first := p
	second := first
	r.GET("/param-copy-twice", second, h)
}

func paramCopyVar(r *gin.Engine, p gin.HandlerFunc) {
	var mw gin.HandlerFunc = p
	r.GET("/param-copy-var", mw, h)
}

// The copy is overwritten, so what runs is the logger, not the argument.
func paramCopyReassigned(r *gin.Engine, p gin.HandlerFunc) {
	mw := p
	mw = logger()
	r.GET("/param-copy-reassigned", mw, h)
}

// Two calls pass different middleware, so the copy is neither.
func twoSites(r *gin.Engine, path string, p gin.HandlerFunc) {
	mw := p
	r.GET(path, mw, h)
}

func paramCopyAuth(r *gin.Engine, p gin.HandlerFunc) {
	mw := p
	r.GET("/param-copy-auth", mw, h)
}

type api struct{ r *gin.Engine }

func (a *api) guarded(p gin.HandlerFunc) {
	mw := p
	a.r.GET("/method-copy", mw, h)
}

func paramClosure(r *gin.Engine, p gin.HandlerFunc) {
	func() {
		mw := p
		r.GET("/closure-copy", mw, h)
	}()
}

func paramCaptured(r *gin.Engine, p gin.HandlerFunc) {
	mw := p
	func() {
		r.GET("/captured-copy", mw, h)
	}()
}

func paramGroup(r *gin.Engine, p gin.HandlerFunc) {
	mw := p
	g := r.Group("/group")
	g.Use(mw)
	g.GET("/copy", h)
}

type server struct{ mw gin.HandlerFunc }

func (s *server) setup(r *gin.Engine, p gin.HandlerFunc) {
	s.mw = p
	r.GET("/field-store", s.mw, h)
}

func inner(r *gin.Engine, q gin.HandlerFunc) {
	mw := q
	r.GET("/forwarded-copy", mw, h)
}

func outer(r *gin.Engine, p gin.HandlerFunc) {
	c := p
	inner(r, c)
}

// Two calls pass the same function's result.
func sameSites(r *gin.Engine, path string, p gin.HandlerFunc) {
	mw := p
	r.GET(path, mw, h)
}

func main() {
	r := gin.New()
	paramCopy(r, logger())
	paramDirect(r, logger())
	paramCopyTwice(r, logger())
	paramCopyVar(r, logger())
	paramCopyReassigned(r, bearer())
	twoSites(r, "/site-a", logger())
	twoSites(r, "/site-b", tenant())
	sameSites(r, "/same-a", bearer())
	sameSites(r, "/same-b", bearer())
	paramCopyAuth(r, bearer())
	(&api{r: r}).guarded(logger())
	paramClosure(r, logger())
	paramCaptured(r, logger())
	paramGroup(r, logger())
	(&server{}).setup(r, logger())
	outer(r, logger())
	r.GET("/bearer", bearer(), h)
	r.GET("/tenant", tenant(), h)
	_ = r.Run()
}
