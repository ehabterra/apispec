// Package noop holds a middleware that guards nothing, in another package than
// the code that registers routes with it.
package noop

import "github.com/gin-gonic/gin"

// MW passes every request on.
func MW() gin.HandlerFunc { return func(c *gin.Context) { c.Next() } }
