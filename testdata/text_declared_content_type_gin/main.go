package main

import "github.com/gin-gonic/gin"

func main() {
	r := gin.New()
	// Nothing declared: c.String sends text/plain.
	r.GET("/undeclared", func(c *gin.Context) { c.String(200, "x") })
	// c.String sets text/plain only when no Content-Type is set yet, so the
	// declared one is what goes out.
	r.GET("/json", func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		c.String(200, "{}")
	})
	r.GET("/csv", func(c *gin.Context) {
		c.Header("Content-Type", "text/csv")
		c.String(200, "a,b")
	})
	// Declared through net/http's header map instead of the shorthand.
	r.GET("/writer-csv", func(c *gin.Context) {
		c.Writer.Header().Set("Content-Type", "text/csv")
		c.String(200, "a,b")
	})
	// A header write whose value is only known at runtime is read as no
	// declaration today, so the fallback is still claimed. Kept as a
	// change-detector: when a runtime Content-Type write counts as an unknown
	// declaration, this route stops documenting text/plain.
	r.GET("/runtime", func(c *gin.Context) {
		c.Header("Content-Type", c.Query("type"))
		c.String(200, "x")
	})
	_ = r.Run()
}
