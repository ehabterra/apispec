package main

import (
	"auth-middleware-params-gin/auth"

	"github.com/gin-gonic/gin"
)

func health(c *gin.Context) { c.String(200, "ok") }

func setup(r *gin.Engine, guard gin.HandlerFunc) {
	r.GET("/param-route", guard, health)
	g := r.Group("/g")
	g.Use(guard)
	g.GET("/param-use", health)
}

type server struct{ guard gin.HandlerFunc }

func (s *server) routes(r *gin.Engine, mw gin.HandlerFunc) {
	r.GET("/method-param", mw, health)
	r.GET("/field", s.guard, health)
}

// A parameter nothing writes to, spelled like a function whose body reads a
// credential: the function's body is no evidence about what the caller passed.
func jwtGuard() gin.HandlerFunc {
	return func(c *gin.Context) { _ = c.GetHeader("Authorization"); c.Next() }
}

func paramNamedLikeFunc(r *gin.Engine, jwtGuard gin.HandlerFunc) {
	r.GET("/param-direct", jwtGuard, health)
}

func main() {
	r := gin.New()
	setup(r, auth.Bearer())
	(&server{guard: auth.Bearer()}).routes(r, auth.Bearer())
	paramNamedLikeFunc(r, auth.Bearer())
	r.GET("/direct", auth.Bearer(), health)
}
