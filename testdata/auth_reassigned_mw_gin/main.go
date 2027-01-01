// Package main reassigns a middleware variable between route registrations.
// The middleware a route has is the one the variable holds WHERE the route is
// registered, not the last value written anywhere in the function.
package main

import (
	"auth-reassigned-mw-gin/noop"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// jwtAuth validates a JWT.
func jwtAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		_, _ = jwt.Parse(c.GetHeader("Authorization"), func(t *jwt.Token) (interface{}, error) {
			return nil, nil
		})
		c.Next()
	}
}

// jwtAuth2 is a second JWT middleware, to give a variable two values that
// document the same security.
func jwtAuth2() gin.HandlerFunc {
	return func(c *gin.Context) {
		_, _ = jwt.Parse(c.Query("token"), func(t *jwt.Token) (interface{}, error) {
			return nil, nil
		})
		c.Next()
	}
}

// jwtFunc is a plain middleware function, not a constructor.
func jwtFunc(c *gin.Context) {
	_, _ = jwt.Parse(c.GetHeader("Authorization"), func(t *jwt.Token) (interface{}, error) {
		return nil, nil
	})
	c.Next()
}

func rateLimit() gin.HandlerFunc { return func(c *gin.Context) { c.Next() } }

func otherLimit() gin.HandlerFunc { return func(c *gin.Context) { c.Next() } }

func h(c *gin.Context) { c.String(200, "ok") }

// Config switches behaviour at run time.
type Config struct{ Auth bool }

// set may write through the address it is given.
func set(mw *gin.HandlerFunc) { *mw = rateLimit() }

// API registers through a method.
type API struct{}

func (a *API) routes(r *gin.Engine) {
	mw := jwtAuth()
	r.GET("/m/protected", mw, h)
	mw = rateLimit()
	r.GET("/m/open", mw, h)
}

func perRoute(r *gin.Engine) {
	mw := jwtAuth()
	r.GET("/protected", mw, h)
	mw = rateLimit()
	r.GET("/open", mw, h)

	mw2 := rateLimit()
	r.GET("/open2", mw2, h)
	mw2 = jwtAuth()
	r.GET("/late-protected", mw2, h)
}

func useScope(r *gin.Engine) {
	mw := jwtAuth()
	a := r.Group("/use1")
	a.Use(mw)
	a.GET("/x", h)
	mw = rateLimit()
	b := r.Group("/use2")
	b.Use(mw)
	b.GET("/x", h)
}

func groupScope(r *gin.Engine) {
	mw := jwtAuth()
	a := r.Group("/grp1", mw)
	a.GET("/x", h)
	mw = rateLimit()
	b := r.Group("/grp2", mw)
	b.GET("/x", h)
}

func earlyReturn(r *gin.Engine, cfg Config) {
	mw := rateLimit()
	if cfg.Auth {
		mw = jwtAuth()
		r.GET("/in", mw, h)
		return
	}
	r.GET("/after", mw, h)
}

func shadowed(r *gin.Engine) {
	mw := jwtAuth()
	r.GET("/outer", mw, h)
	{
		mw := rateLimit()
		r.GET("/inner", mw, h)
	}
}

func declaredOnly(r *gin.Engine, cfg Config) {
	var mw gin.HandlerFunc
	if cfg.Auth {
		mw = jwtAuth()
	}
	r.GET("/declared", mw, h)
}

func sameSecurity(r *gin.Engine, cfg Config) {
	mw := jwtAuth()
	if cfg.Auth {
		mw = jwtAuth2()
	}
	r.GET("/same", mw, h)
}

func plainFunc(r *gin.Engine) {
	mw := jwtFunc
	r.GET("/plain", mw, h)
}

func branchNoElse(r *gin.Engine, cfg Config) {
	mw := rateLimit()
	if cfg.Auth {
		mw = jwtAuth()
	}
	r.GET("/u/if", mw, h)
}

func branchElse(r *gin.Engine, cfg Config) {
	var mw gin.HandlerFunc
	if cfg.Auth {
		mw = jwtAuth()
	} else {
		mw = rateLimit()
	}
	r.GET("/u/else", mw, h)
}

func inLoop(r *gin.Engine, n int) {
	mw := jwtAuth()
	for i := 0; i < n; i++ {
		r.GET("/u/loop", mw, h)
		mw = rateLimit()
	}
}

func reassignedParam(r *gin.Engine, mw gin.HandlerFunc, cfg Config) {
	if cfg.Auth {
		mw = jwtAuth()
	}
	r.GET("/u/param", mw, h)
}

func addressTaken(r *gin.Engine) {
	mw := jwtAuth()
	set(&mw)
	r.GET("/u/addr", mw, h)
}

// gmw is declared outside the function: what it held before the branch is not
// known here.
var gmw = rateLimit()

// gset is written unconditionally before its read, which settles it.
var gset gin.HandlerFunc

func packageVarBranch(r *gin.Engine, cfg Config) {
	if cfg.Auth {
		gmw = jwtAuth()
	}
	r.GET("/u/global", gmw, h)
}

func packageVarSet(r *gin.Engine) {
	gset = jwtAuth()
	r.GET("/global-set", gset, h)
}

func paramAddressed(r *gin.Engine, mw gin.HandlerFunc) {
	mw = jwtAuth()
	set(&mw)
	r.GET("/u/paramaddr", mw, h)
}

// The first read sees the incoming value, the second the write.
func paramReadFirst(r *gin.Engine, mw gin.HandlerFunc) {
	r.GET("/u/paramread", mw, h)
	mw = jwtAuth()
	r.GET("/paramread-after", mw, h)
}

func jumps(r *gin.Engine) {
	i := 0
	mw := rateLimit()
again:
	r.GET("/u/goto", mw, h)
	mw = jwtAuth()
	i++
	if i < 2 {
		goto again
	}
}

// m2 may hold a copy of a middleware the facts cannot read.
func copied(r *gin.Engine, cfg Config) {
	a := jwtAuth()
	m2 := a
	if cfg.Auth {
		m2 = rateLimit()
	}
	r.GET("/u/copy", m2, h)
}

// The candidates sit in different packages, so a rule on the registering
// package can tell them apart without saying which one the variable holds.
func crossPackage(r *gin.Engine, cfg Config) {
	mw := noop.MW()
	if cfg.Auth {
		mw = jwtAuth()
	}
	r.GET("/u/cross", mw, h)
}

func nonAuthBranch(r *gin.Engine, cfg Config) {
	mw := rateLimit()
	if cfg.Auth {
		mw = otherLimit()
	}
	r.GET("/neg", mw, h)
}

// A route registered inside a function literal reads the variable of the
// function around it.
func inClosure(r *gin.Engine) {
	mw := jwtAuth()
	func() { r.GET("/closure-jwt", mw, h) }()
	open := rateLimit()
	func() { r.GET("/closure-open", open, h) }()
}

// The literal's own parameter holds what its caller passes, not the
// declaration's parameter it is spelled like: undecided, and reported.
func sameParam(r *gin.Engine, mw gin.HandlerFunc) {
	mw = jwtAuth()
	func(mw gin.HandlerFunc) { r.GET("/both-open", mw, h) }(rateLimit())
	r.GET("/both-outer-jwt", mw, h)
	func() { r.GET("/both-closure-jwt", mw, h) }()
}

// Nothing shadows the parameter, so the write settles it in the closure too.
func plainParam(r *gin.Engine, mw gin.HandlerFunc) {
	mw = jwtAuth()
	func() { r.GET("/param-set-jwt", mw, h) }()
}

// A literal's parameter named like a package function holds what its caller
// passes; the function's body says nothing about it.
func litParamNamed(r *gin.Engine) {
	func(jwtAuth gin.HandlerFunc) { r.GET("/lit-param-named", jwtAuth, h) }(rateLimit())
}

// The literal's parameter shadows a parameter nothing writes: there is no write
// to settle, so both reads keep what a mapping on the package gives them.
func shadowedUnwritten(r *gin.Engine, mw gin.HandlerFunc) {
	func(mw gin.HandlerFunc) { r.GET("/shadowed-unwritten", mw, h) }(rateLimit())
	r.GET("/outer-unwritten", mw, h)
}

// The literal's own `mw` is known, and the outer one written after the literal
// is another variable: neither reaches the other's read.
func innerKnown(r *gin.Engine) {
	mw := rateLimit()
	func() {
		mw := jwtAuth()
		r.GET("/inner-known", mw, h)
	}()
	mw = rateLimit()
	r.GET("/outer-after", mw, h)
}

// mwx reads a credential; a variable spelled like it holds a literal that does
// not, and must not take its security.
func mwx(c *gin.Context) {
	_, _ = jwt.Parse(c.GetHeader("Authorization"), func(t *jwt.Token) (interface{}, error) { return nil, nil })
}

func literals(r *gin.Engine, flag bool) {
	mwx := func(c *gin.Context) { c.Next() }
	if flag {
		mwx = func(c *gin.Context) { c.Next() }
	}
	r.GET("/lit-open", mwx, h)
}

func literalOne(r *gin.Engine) {
	mwx := func(c *gin.Context) { c.Next() }
	r.GET("/lit-one-open", mwx, h)
}

func main() {
	r := gin.New()
	cfg := Config{Auth: os.Getenv("AUTH") != ""}
	(&API{}).routes(r)
	perRoute(r)
	useScope(r)
	groupScope(r)
	earlyReturn(r, cfg)
	shadowed(r)
	declaredOnly(r, cfg)
	sameSecurity(r, cfg)
	plainFunc(r)
	branchNoElse(r, cfg)
	branchElse(r, cfg)
	inLoop(r, 2)
	reassignedParam(r, rateLimit(), cfg)
	addressTaken(r)
	nonAuthBranch(r, cfg)
	crossPackage(r, cfg)
	inClosure(r)
	innerKnown(r)
	literals(r, cfg.Auth)
	literalOne(r)
	litParamNamed(r)
	shadowedUnwritten(r, rateLimit())
	sameParam(r, rateLimit())
	plainParam(r, rateLimit())
	packageVarBranch(r, cfg)
	packageVarSet(r)
	paramAddressed(r, rateLimit())
	paramReadFirst(r, jwtAuth())
	jumps(r)
	copied(r, cfg)
	_ = r.Run(":8080")
}
