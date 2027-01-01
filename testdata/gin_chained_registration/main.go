// gin's registrations return the router too (issue #871).
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

type Item struct {
	ID int `json:"id"`
}

type In struct {
	Name string `json:"name"`
}

func get(c *gin.Context) { c.JSON(http.StatusOK, Item{}) }
func del(c *gin.Context) { c.Status(http.StatusNoContent) }

func create(c *gin.Context) {
	var in In
	if err := c.ShouldBindJSON(&in); err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	c.JSON(http.StatusCreated, Item{})
}

// jwtAuth guards the one route it is given to, not the next in the statement.
func jwtAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		_, _ = jwt.Parse(c.GetHeader("Authorization"), func(*jwt.Token) (any, error) { return nil, nil })
		c.Next()
	}
}

func guard(c *gin.Context) { c.Next() }

// register takes the interface that both the engine and a group satisfy.
func register(r gin.IRouter) {
	r.GET("/x", get)
	r.POST("/y", create).DELETE("/y", del)
}

// routes takes the interface a chained call returns too: a Use on the parameter
// guards the router, not one statement.
func routes(r gin.IRoutes) {
	r.Use(jwtAuth())
	r.GET("/items", get)
}

// openRoutes has no Use, so its route stays open.
func openRoutes(r gin.IRoutes) {
	r.GET("/items", get)
}

func main() {
	e := gin.New()
	e.GET("/two/x", get).DELETE("/two/y", del)
	e.GET("/same", get).POST("/same", create).DELETE("/same", del)
	e.GET("/used/x", get).Use(guard).DELETE("/used/y", del)
	e.Group("/group").GET("/x", get).DELETE("/y", del)

	// The empty path registers the group's own prefix.
	e.Group("/empty").GET("", get).POST("", create)
	e.GET("/auth/x", jwtAuth(), get).DELETE("/auth/y", del)
	e.GET("/open/x", get).DELETE("/open/y", jwtAuth(), del)
	register(e.Group("/interface"))

	// A Use in the statement guards the routes chained after it, and no other.
	scoped := e.Group("/scoped")
	scoped.GET("/x", get).Use(jwtAuth()).DELETE("/y", del).POST("/z", create)
	e.GET("/after/scoped", get)
	twice := e.Group("/twice")
	twice.Use(guard).Use(jwtAuth())
	twice.GET("/x", get)
	e.GET("/after/twice", get)

	// The same statement on two groups: only the second one's /y is guarded.
	plain, secured := e.Group("/plain"), e.Group("/secured")
	plain.GET("/x", get).DELETE("/y", del)
	secured.GET("/x", get).DELETE("/y", jwtAuth(), del)

	// A router held as gin.IRoutes, in a parameter and in a variable.
	routes(e.Group("/routes/param"))
	openRoutes(e.Group("/routes/open"))
	var held gin.IRoutes = e.Group("/routes/var")
	held.Use(jwtAuth())
	held.GET("/items", get)
	e.GET("/after/routes", get)

	// The second call is made on the first one's result, held in a variable.
	v1 := e.Group("/v1")
	ch := v1.GET("/a", get)
	ch.POST("/b", create)

	// A file server has no handler, and is a route of its own all the same.
	e.GET("/st", get).StaticFile("/asset", "a.txt")
	e.GET("/st/dir", get).Static("/files", "./files").DELETE("/st/gone", del)
	e.GET("/st/fs", get).StaticFS("/tree", http.Dir("."))

	// Every group of a chain counts, in an argument list too.
	register(e.Group("/outer", jwtAuth()).Group("/inner"))
	_ = e.Run()
}
