// Package auth holds the middleware the routes copy, in a package of its own so
// a rule on the registering package tells a copy from its source.
package auth

import (
	jwtware "github.com/gofiber/contrib/jwt"
	"github.com/gofiber/fiber/v2"
)

// Bearer validates a JWT.
func Bearer() fiber.Handler {
	return jwtware.New(jwtware.Config{SigningKey: jwtware.SigningKey{Key: []byte("secret")}})
}

// Bearer2 validates a JWT from another place.
func Bearer2() fiber.Handler {
	return jwtware.New(jwtware.Config{SigningKey: jwtware.SigningKey{Key: []byte("secret")}, TokenLookup: "query:token"})
}

// Log holds no guard.
func Log() fiber.Handler { return func(c *fiber.Ctx) error { return c.Next() } }

// Log2 holds no guard either.
func Log2() fiber.Handler { return func(c *fiber.Ctx) error { return c.Next() } }
