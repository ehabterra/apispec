// Package auth holds the middleware the routes copy, in a package of its own so
// a rule on the registering package tells a copy from its source.
package auth

import (
	echojwt "github.com/labstack/echo-jwt/v4"
	"github.com/labstack/echo/v4"
)

// Bearer validates a JWT.
func Bearer() echo.MiddlewareFunc { return echojwt.JWT([]byte("secret")) }

// Bearer2 validates a JWT too, from a configured place.
func Bearer2() echo.MiddlewareFunc {
	return echojwt.WithConfig(echojwt.Config{SigningKey: []byte("secret"), TokenLookup: "query:token"})
}

// Log holds no guard.
func Log() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc { return next }
}

// Log2 holds no guard either.
func Log2() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc { return next }
}
