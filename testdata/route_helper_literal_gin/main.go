// Package main registers gin routes through function literals that capture a
// group and take the path and the handler.
package main

import "github.com/gin-gonic/gin"

type User struct {
	Name string `json:"name"`
}

type Order struct {
	ID int `json:"id"`
}

func users(c *gin.Context)  { c.JSON(200, []User{}) }
func orders(c *gin.Context) { c.JSON(200, Order{}) }

func each(f func(string, gin.HandlerFunc)) { f("/value", users) }

func main() {
	r := gin.New()

	api := r.Group("/api")
	reg := func(path string, h gin.HandlerFunc) { api.GET(path, h) }
	reg("/users", users)
	reg("/orders", orders)

	// The method is given too.
	any := func(method, path string, h gin.HandlerFunc) { r.Handle(method, path, h) }
	any("GET", "/users", users)
	any("POST", "/orders", orders)

	// A group made in the helper.
	module := func(path string, h gin.HandlerFunc) {
		g := api.Group(path)
		g.GET("/list", h)
	}
	module("/m1", users)
	module("/m2", orders)
	chained := func(path string, h gin.HandlerFunc) { r.Group(path).GET("/list", h) }
	chained("/c1", users)
	chained("/c2", orders)

	// A helper that registers on two groups from outside: which path belongs to
	// which prefix is not told apart, so its routes are left out and reported.
	left, right := r.Group("/left"), r.Group("/right")
	both := func(path string, h gin.HandlerFunc) {
		g := left.Group(path)
		g.GET("/list", h)
		k := right.Group(path)
		k.GET("/list", h)
	}
	both("/b1", users)
	both("/b2", orders)

	// Handed on as a value: not every call of it is known.
	val := func(path string, h gin.HandlerFunc) { r.GET(path, h) }
	val("/known", users)
	each(val)

	_ = r.Run(":8080")
}
