// Package main reads a middleware variable where a route is registered, in the
// shapes where which variable the name stands for is the whole question: a
// parameter named like a package function, a method's `var` with an initial
// value, a same-named variable in an inner block, and a copy of another value.
package main

import (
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

// jwtAuth2 is a second JWT middleware.
func jwtAuth2() gin.HandlerFunc {
	return func(c *gin.Context) {
		_, _ = jwt.Parse(c.Query("token"), func(t *jwt.Token) (interface{}, error) {
			return nil, nil
		})
		c.Next()
	}
}

// jwtFunc is a plain middleware function that validates a JWT.
func jwtFunc(c *gin.Context) {
	_, _ = jwt.Parse(c.GetHeader("Authorization"), func(t *jwt.Token) (interface{}, error) {
		return nil, nil
	})
}

func rateLimit() gin.HandlerFunc { return func(c *gin.Context) { c.Next() } }

func health(c *gin.Context) { c.String(200, "ok") }

type server struct{ auth bool }

// A method's var with an initial value is a write like a function's.
func (s *server) method(r *gin.Engine) {
	var mw = jwtAuth()
	if s.auth {
		mw = rateLimit()
	}
	r.GET("/method-var", mw, health)
}

func (s *server) methodSingle(r *gin.Engine) {
	var mw = jwtAuth()
	r.GET("/method-single", mw, health)
}

func plain(r *gin.Engine, on bool) {
	var mw = jwtAuth()
	if on {
		mw = rateLimit()
	}
	r.GET("/func-var", mw, health)
}

// Writes to an inner variable of the same name are not the outer one's.
func shadow(r *gin.Engine, on bool) {
	mw := jwtAuth()
	if on {
		mw := rateLimit()
		mw = rateLimit()
		_ = mw
	}
	r.GET("/shadow", mw, health)
}

// The write read is a copy of a value the facts cannot read.
func copied(r *gin.Engine) {
	other := jwtAuth()
	mw := other
	r.GET("/copy", mw, health)
	mw = rateLimit()
	r.GET("/copy-after", mw, health)
}

// A parameter named like a package function is not that function.
func param(r *gin.Engine, jwtFunc gin.HandlerFunc) {
	mw := jwtFunc
	r.GET("/param", mw, health)
}

// A parameter nothing writes to, named like a package function, holds what the
// caller passed.
func paramDirect(r *gin.Engine, jwtAuth gin.HandlerFunc) {
	r.GET("/param-direct", jwtAuth, health)
}

// Two values that document the same alternatives.
func sameAlternatives(r *gin.Engine, on bool) {
	mw := jwtAuth()
	if on {
		mw = jwtAuth2()
	}
	r.GET("/same-alternatives", mw, health)
}

// `var mw T` in an inner block declares another variable: the write below it is
// that one's, and the outer route keeps its guard.
func varUnsetShadow(r *gin.Engine, on bool) {
	mw := jwtAuth()
	if on {
		var mw gin.HandlerFunc
		mw = rateLimit()
		_ = mw
	}
	r.GET("/var-unset-shadow", mw, health)
}

func (s *server) methodVarUnsetShadow(r *gin.Engine, on bool) {
	mw := jwtAuth()
	if on {
		var mw gin.HandlerFunc
		mw = rateLimit()
		_ = mw
	}
	r.GET("/method-var-unset-shadow", mw, health)
}

// A range variable that shadows the outer one holds an element: reading it is
// no value, and the outer route keeps its guard.
func rangeShadow(r *gin.Engine) {
	mw := jwtAuth()
	r.GET("/range-outer", mw, health)
	for _, mw := range []gin.HandlerFunc{rateLimit()} {
		r.GET("/range-inner", mw, health)
	}
}

// A func literal in a variable is a known value, written in this package.
func literal(r *gin.Engine) {
	mw := func(c *gin.Context) { jwtFunc(c) }
	r.GET("/literal", mw, health)
}

// An inner `var mw T` is nil where it is read unless a write says otherwise, so
// the outer value does not reach the read, and a nil guard is not one value.
func innerVarNil(r *gin.Engine, x, y bool) {
	mw := jwtAuth()
	if x {
		var mw gin.HandlerFunc
		if y {
			mw = jwtAuth()
		}
		r.GET("/inner-var", mw, health)
	}
	r.GET("/inner-var-outer", mw, health)
}

func main() {
	r := gin.New()
	on := os.Getenv("ON") != ""
	(&server{auth: on}).method(r)
	(&server{}).methodSingle(r)
	plain(r, on)
	shadow(r, on)
	copied(r)
	param(r, rateLimit())
	sameAlternatives(r, on)
	(&server{}).methodVarUnsetShadow(r, on)
	varUnsetShadow(r, on)
	rangeShadow(r)
	paramDirect(r, rateLimit())
	innerVarNil(r, on, on)
	literal(r)
	r.GET("/ref", jwtFunc, health)
	_ = r.Run(":8080")
}
