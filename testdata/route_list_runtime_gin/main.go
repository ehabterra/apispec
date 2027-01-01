// Package main registers routes from a configuration file (issue #1085). A
// registration with the path of a list entry stands for as many routes as the file
// has entries, so it is reported. One with a single value, or with a text in front
// of the entry, says where its routes are and is documented.
package main

import (
	"encoding/json"
	"os"

	"github.com/gin-gonic/gin"
)

type route struct{ Pattern string }

type config struct {
	Base   string
	Paths  map[string]string
	Routes []route
	Names  []string
}

func h(c *gin.Context) { c.Status(204) }

func load() (c config) {
	c.Base = "base"
	b, _ := os.ReadFile("c.json")
	_ = json.Unmarshal(b, &c)
	return c
}

func add(g *gin.RouterGroup, r route) { g.GET(r.Pattern, h) }

func main() {
	r := gin.New()
	c := load()
	g := r.Group("/api")
	for _, x := range c.Routes { // reported
		g.GET(x.Pattern, h)
	}
	for i := range c.Routes { // reported
		g.POST(c.Routes[i].Pattern, h)
	}
	for _, x := range c.Routes { // reported
		add(g.Group("/added"), x)
	}
	for _, n := range c.Names { // reported
		g.PUT(n, h)
	}
	for _, n := range c.Names { // one place, many names
		g.GET("/plugins/"+n, h)
	}
	g.GET(c.Base, h) // one setting
	if path, ok := c.Paths["login"]; ok {
		g.GET(path, h) // one value of a map
	}
	if len(c.Names) > 0 {
		g.DELETE(c.Names[0], h) // one entry
	}
	known := []route{{"/known"}} // all known
	known = append(known, route{"/more"})
	for _, x := range known {
		g.GET(x.Pattern, h)
	}
	mixed := append([]route{{"/first"}}, c.Routes...) // one known, the rest reported
	for _, x := range mixed {
		g.PATCH(x.Pattern, h)
	}
	_ = r.Run()
}
