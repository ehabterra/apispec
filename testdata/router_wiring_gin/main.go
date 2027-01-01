// Ways to hand a gin router on that the text of the registration does not show:
// the route is served at a prefix that another function, a variable or a field
// gave its router.
package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

var on = os.Getenv("ON") != ""

func h(c *gin.Context) { c.Status(http.StatusNoContent) }

type server struct {
	group  *gin.RouterGroup
	engine *gin.Engine
	prefix string
}

func (s server) register(path string) { s.engine.GET(s.prefix+path, h) }

// A group, and a prefix, kept in a field (#676, #1238).
func fields(r *gin.Engine) {
	s := server{}
	s.group = r.Group("/field")
	s.group.GET("/x", h)
	server{engine: r, prefix: "/field-prefix"}.register("/x")
}

// A group variable written again with what a helper makes of it (#1089), and the
// helper called on its own result (#1198).
func below(g *gin.RouterGroup, prefix string) *gin.RouterGroup { return g.Group(prefix) }

func writtenAgain(r *gin.Engine) {
	g := r.Group("/again")
	g.GET("/before", h)
	g = below(g, "/below")
	g.GET("/after", h)

	a := below(r.Group("/twice"), "/a")
	b := below(a, "/b")
	a.GET("/x", h)
	b.GET("/y", h)
}

// A copy that a branch replaces (#1199).
func copied(app gin.IRouter) {
	api := app
	if on {
		api = app.Group("/copied")
	}
	api.GET("/copy", h)

	var constant gin.IRouter = app
	if true {
		constant = app.Group("/constant")
	}
	constant.GET("/x", h)
}

// One of two groups, handed to a helper that makes another of it.
func helperOnEither(r *gin.Engine) {
	g := r.Group("/one")
	if on {
		g = r.Group("/other")
	}
	s := inAndBelow(g)
	s.GET("/x", h)
}

func inAndBelow(g *gin.RouterGroup) *gin.RouterGroup {
	g.GET("/in", h)
	return g.Group("/below")
}

// A table under a prefix (#1085).
type route struct {
	path    string
	handler gin.HandlerFunc
}

var table = []route{{"/one", h}, {"/two", h}}

func tables(r *gin.Engine) {
	g := r.Group("/table")
	for _, t := range table {
		g.GET(t.path, t.handler)
	}
}

// A group made in a callback, with the prefix of the function around it (#1238).
func each(f func()) { f() }

func inCallback(r *gin.Engine, prefix, path string) {
	each(func() {
		g := r.Group(prefix)
		g.GET(path, h)
	})
}

// A local helper that registers on two groups, and one that is handed on too.
func localHelpers(r *gin.Engine) {
	a, b := r.Group("/both-a"), r.Group("/both-b")
	both := func(path string, h gin.HandlerFunc) {
		a.GET(path, h)
		b.GET(path, h)
	}
	both("/1", h)
	both("/2", h)

	register := func(path string, h gin.HandlerFunc) { r.GET(path, h) }
	register("/direct", h)
	handed(register)
}

func handed(register func(string, gin.HandlerFunc)) { register("/handed", h) }

// Literals that run after the group they read was written again.
func stored(r *gin.Engine) {
	g := r.Group("/early")
	late := func() { g.GET("/stored", h) }
	defer func() { g.GET("/deferred", h) }()
	g = r.Group("/late")
	late()
}

// A router taken as an http.Handler and mounted behind a prefix (#1249).
func strip(r *gin.Engine, prefix string, sub http.Handler) {
	r.Any(prefix+"/*path", gin.WrapH(http.StripPrefix(prefix, sub)))
}

// A base path that is cut out of a setting: the routes are where they are when
// nobody sets it.
type config struct {
	SiteURL string `json:"siteUrl"`
}

func (c *config) site() string {
	if c.SiteURL == "" {
		return "http://localhost:8080/"
	}
	return c.SiteURL
}

func (c *config) uri(path string) string {
	u, err := url.Parse(c.site())
	if err != nil {
		return path
	}
	return strings.TrimRight(u.EscapedPath(), "/") + path
}

// A list of verbs in a package variable.
var writes = []string{http.MethodPut, http.MethodPost}

func main() {
	r := gin.New()
	fields(r)
	writtenAgain(r)
	copied(r)
	helperOnEither(r)
	tables(r)
	inCallback(r, "/callback-a", "/x")
	inCallback(r, "/callback-b", "/y")
	localHelpers(r)
	stored(r)
	sub := gin.New()
	sub.GET("/users", h)
	strip(r, "/stripped", sub)
	r.Match(writes, "/writes", h)
	conf := &config{}
	_ = json.Unmarshal([]byte(os.Getenv("CONFIG")), conf)
	r.GET(conf.uri("/based"), h)
	r.Group(conf.uri("/based-group")).GET("/x", h)
	_ = r.Run(":8080")
}
