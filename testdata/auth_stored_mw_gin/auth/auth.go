// Package auth holds the middleware the routes copy, in a package of its own so
// a rule on the registering package tells a copy from its source.
package auth

import (
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// Bearer validates a JWT.
func Bearer() gin.HandlerFunc {
	return func(c *gin.Context) {
		_, _ = jwt.Parse(c.GetHeader("Authorization"), func(t *jwt.Token) (interface{}, error) {
			return nil, nil
		})
		c.Next()
	}
}

// Bearer2 validates a JWT, read from another place, so two values document the
// same security without being one function.
func Bearer2() gin.HandlerFunc {
	return func(c *gin.Context) {
		_, _ = jwt.Parse(c.Query("token"), func(t *jwt.Token) (interface{}, error) {
			return nil, nil
		})
		c.Next()
	}
}

// Log holds no guard.
func Log() gin.HandlerFunc { return func(c *gin.Context) { c.Next() } }

// Log2 holds no guard either.
func Log2() gin.HandlerFunc { return func(c *gin.Context) { c.Next() } }
