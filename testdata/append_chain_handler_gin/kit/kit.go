// Package kit holds a registrar the main package calls from outside.
package kit

import "github.com/gin-gonic/gin"

// Ping answers with no body.
func Ping(c *gin.Context) { c.Status(204) }

// Swap puts auth in the place of the first handler.
func Swap(hs []gin.HandlerFunc) { hs[0] = auth }

// Count only looks at them.
func Count(hs []gin.HandlerFunc) int { return len(hs) }

func auth(c *gin.Context) { c.Next() }

type Kit struct{ E *gin.Engine }

// Add registers one route behind the caller's middleware.
func (k *Kit) Add(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := append(ms, h)
	k.E.POST(p, hs...)
}

// AddBoth is Add for two verbs.
func (k *Kit) AddBoth(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := append(ms, h)
	k.E.POST(p, hs...)
	k.E.PUT(p, hs...)
}

// Add is the same as a plain function.
func Add(e *gin.Engine, p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
	hs := append(ms, h)
	e.POST(p, hs...)
}
