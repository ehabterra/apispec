// Package main uses auth middleware that has no securityMappings entry, in
// every wiring and credential form, next to middleware that is not auth (#1202).
package main

import (
	"time"

	"github.com/gin-gonic/gin"
)

// Context is a project type that shares its name with gin's.
type Context struct{ data map[string]string }

func (c *Context) Get(k string) string { return c.data[k] }

func h(c *gin.Context) { c.Status(200) }

// Auth: each of these must be reported.

func headerAuth(c *gin.Context) {
	if c.GetHeader("Authorization") == "" {
		c.AbortWithStatus(401)
		return
	}
	c.Next()
}

func cookieAuth(c *gin.Context) {
	if _, err := c.Cookie("session"); err != nil {
		c.Next()
	}
}

func queryAuth(c *gin.Context) {
	if c.Query("api_key") == "" {
		c.Next()
	}
}

func statusAuth(c *gin.Context) {
	if c.Param("id") == "" {
		c.AbortWithStatus(401)
	}
}

func jsonAuth(c *gin.Context) {
	if c.Param("id") == "" {
		c.AbortWithStatusJSON(401, gin.H{"error": "unauthorized"})
	}
}

func rawHeaderAuth(c *gin.Context) {
	if c.Request.Header.Get("Authorization") == "" {
		c.AbortWithStatus(401)
	}
}

func requireKey() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("X-Api-Key") == "" {
			c.AbortWithStatus(401)
		}
	}
}

func groupAuth(c *gin.Context) {
	if c.GetHeader("Authorization") == "" {
		c.AbortWithStatus(401)
	}
}

func routeAuth(c *gin.Context) {
	if c.GetHeader("Authorization") == "" {
		c.AbortWithStatus(401)
	}
}

// Mapped: has an entry in the test's securityMappings, so it is not reported.
func mappedAuth(c *gin.Context) {
	if c.GetHeader("Authorization") == "" {
		c.AbortWithStatus(401)
	}
}

// Not auth: each of these must stay quiet.

func logger(c *gin.Context) {
	start := time.Now()
	c.Next()
	_ = time.Since(start)
}

func requestID(c *gin.Context) {
	if c.GetHeader("X-Request-Id") == "" {
		c.Header("X-Request-Id", "generated")
	}
	c.Next()
}

func rateLimit(c *gin.Context) {
	if c.ClientIP() == "" {
		c.AbortWithStatus(429)
	}
}

func roleCheck(c *gin.Context) {
	if c.Param("role") != "admin" {
		c.AbortWithStatus(403)
	}
}

func cors(c *gin.Context) {
	c.Header("Access-Control-Allow-Origin", "*")
	c.Next()
}

func sameName(c *gin.Context) {
	var ctx Context
	if ctx.Get("Authorization") == "" {
		c.Next()
	}
}

func traceHeader(c *gin.Context) {
	// c.Get reads a value an earlier handler stored, not the request.
	if _, ok := c.Get("access_token"); ok || c.GetHeader("X-Trace") != "" || c.Query("page") != "" {
		c.Next()
	}
}

func main() {
	r := gin.New()

	r.Use(logger, requestID, cors)

	use := r.Group("/use")
	use.Use(headerAuth)
	use.GET("/x", h)

	cookie := r.Group("/cookie", cookieAuth)
	cookie.GET("/x", h)

	query := r.Group("/query")
	query.Use(queryAuth)
	query.GET("/x", h)

	status := r.Group("/status")
	status.Use(statusAuth)
	status.GET("/x", h)

	js := r.Group("/json")
	js.Use(jsonAuth)
	js.GET("/x", h)

	raw := r.Group("/raw")
	raw.Use(rawHeaderAuth)
	raw.GET("/x", h)

	factory := r.Group("/factory")
	factory.Use(requireKey())
	factory.GET("/x", h)

	byGroup := r.Group("/group", groupAuth)
	byGroup.GET("/x", h)

	r.GET("/route", routeAuth, h)

	mapped := r.Group("/mapped")
	mapped.Use(mappedAuth)
	mapped.GET("/x", h)

	quiet := r.Group("/quiet")
	quiet.Use(rateLimit, roleCheck, sameName, traceHeader)
	quiet.GET("/x", h)

	_ = r.Run()
}
