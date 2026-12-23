// Package main reads a middleware variable around a clause that declares a
// variable of the same name: a range clause, a type switch, a select case and
// an if initializer. After the statement the name is the outer variable again;
// inside it, it is the clause's own, which holds something else.
package main

import (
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

func rateLimit() gin.HandlerFunc { return func(c *gin.Context) { c.Next() } }

func health(c *gin.Context) { c.String(200, "ok") }

func rangeValue(r *gin.Engine) {
	mw := jwtAuth()
	for _, mw := range []gin.HandlerFunc{rateLimit()} {
		r.GET("/rv-in", mw, health)
	}
	r.GET("/rv-after", mw, health)
}

// No outer value to name as a candidate: only the range clause says what the
// variable holds.
func rangeOnly(r *gin.Engine) {
	for _, mw := range []gin.HandlerFunc{rateLimit()} {
		r.GET("/ro-in", mw, health)
	}
}

// The list is written in the clause and holds a guard among the others.
func rangeList(r *gin.Engine) {
	for _, m := range []gin.HandlerFunc{rateLimit(), jwtAuth()} {
		r.GET("/rl-guard", m, health)
	}
}

// A keyed element holds its value like a plain one.
func rangeKeyed(r *gin.Engine) {
	for _, m := range []gin.HandlerFunc{rateLimit(), 1: jwtAuth()} {
		r.GET("/rl-keyed", m, health)
	}
}

func rangeIndex(r *gin.Engine) {
	mw := jwtAuth()
	for i, mw := range []gin.HandlerFunc{rateLimit()} {
		_ = i
		r.GET("/ri-in", mw, health)
	}
	r.GET("/ri-after", mw, health)
}

func rangeKey(r *gin.Engine, set map[string]bool) {
	mw := jwtAuth()
	for mw := range set {
		_ = mw
	}
	r.GET("/rk-after", mw, health)
}

func rangeInt(r *gin.Engine) {
	mw := jwtAuth()
	for mw := range 3 {
		_ = mw
	}
	r.GET("/rn-after", mw, health)
}

func rangeChan(r *gin.Engine, ch chan gin.HandlerFunc) {
	mw := jwtAuth()
	for mw := range ch {
		r.GET("/rc-in", mw, health)
	}
	r.GET("/rc-after", mw, health)
}

// A range clause with `=` writes the outer variable: it holds the element after
// each pass, and the guard when there was none.
func rangeAssign(r *gin.Engine) {
	mw := jwtAuth()
	for _, mw = range []gin.HandlerFunc{rateLimit()} {
		r.GET("/re-in", mw, health)
	}
	r.GET("/re-after", mw, health)
}

func typeSwitch(r *gin.Engine, x any) {
	mw := jwtAuth()
	switch mw := x.(type) {
	case gin.HandlerFunc:
		r.GET("/ts-in", mw, health)
	}
	r.GET("/ts-after", mw, health)
}

func selectCase(r *gin.Engine, ch chan gin.HandlerFunc) {
	mw := jwtAuth()
	select {
	case mw := <-ch:
		r.GET("/sel-in", mw, health)
	default:
	}
	r.GET("/sel-after", mw, health)
}

func ifInit(r *gin.Engine) {
	mw := jwtAuth()
	if mw := rateLimit(); mw != nil {
		r.GET("/if-in", mw, health)
	}
	r.GET("/if-after", mw, health)
}

// A closure in the range header writes the outer variable, which the range
// variable does not shadow there: after the loop it holds rateLimit() (#1007).
func rangeHeader(r *gin.Engine) {
	mw := jwtAuth()
	for _, mw := range func() []gin.HandlerFunc { mw = rateLimit(); return nil }() {
		_ = mw
	}
	r.GET("/rh-after", mw, health)
}

func main() {
	r := gin.New()
	rangeValue(r)
	rangeOnly(r)
	rangeHeader(r)
	rangeList(r)
	rangeKeyed(r)
	rangeIndex(r)
	rangeKey(r, nil)
	rangeInt(r)
	rangeChan(r, nil)
	rangeAssign(r)
	typeSwitch(r, nil)
	selectCase(r, nil)
	ifInit(r)
	_ = r.Run()
}
