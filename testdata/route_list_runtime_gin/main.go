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

type route struct{ Pattern, Name string }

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

func pick(names []string, i int) string { return names[i] }

func at(g *gin.RouterGroup, path string) { g.GET(path, h) }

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
	known := []route{{Pattern: "/known"}} // all known
	known = append(known, route{Pattern: "/more"})
	for _, x := range known {
		g.GET(x.Pattern, h)
	}
	mixed := append([]route{{Pattern: "/first"}}, c.Routes...) // one known, the rest reported
	for _, x := range mixed {
		g.PATCH(x.Pattern, h)
	}
	// An entry that is replaced is not what it was, and the next one is not known.
	replaced := append([]route{{Pattern: "/old"}}, c.Routes...)
	replaced[0] = route{Pattern: "/new"}
	g.PUT(replaced[0].Pattern, h)
	renamed := append([]route{{Pattern: "/before"}}, c.Routes...)
	renamed[0].Pattern = "/after"
	g.PUT(renamed[0].Pattern, h)
	kept := append([]route{{Pattern: "/kept"}}, c.Routes...)
	one := kept[0]
	g.POST(one.Pattern, h)
	// The file's entries come first here, so the first one is not known.
	last := append(c.Routes, route{Pattern: "/last"})
	last[0].Name = "x"
	two := last[0]
	g.DELETE(two.Pattern, h)

	// One call for the entries of a list and for a path that looks like them.
	s := r.Group("/same")
	for _, x := range c.Routes {
		at(s, x.Pattern)
	}
	at(s, "/:Pattern")

	// One entry, and each of them, through the same helper.
	p := r.Group("/picked")
	if len(c.Names) > 0 {
		p.GET(pick(c.Names, 0), h)
	}
	for i := range c.Names {
		p.PUT(pick(c.Names, i), h)
	}
	_ = r.Run()
}
