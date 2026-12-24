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
	_ = e.Run()
}
