// Fixture: the method helpers of method_helper_verb_chi on gin, whose verb
// calls are spelled in capitals and whose handler chain is variadic (issue
// #850):
//
//	func (s *srv) add(p string, h gin.HandlerFunc) { s.e.GET(p, h) }
package main

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"

	"method-helper-verb-gin/kit"
)

type srv struct{ e *gin.Engine }

// add registers one route; the verb is the name of the call.
func (s *srv) add(p string, h gin.HandlerFunc) { s.e.GET(p, h) }

// chain forwards a variadic chain, whose last element is the handler.
func (s *srv) chain(p string, hs ...gin.HandlerFunc) { s.e.PUT(p, hs...) }

// outer reaches gin through add, so the verb is two calls away.
func (s *srv) outer(p string, h gin.HandlerFunc) { s.add(p, h) }

// two registers a second route beside the caller's.
func (s *srv) two(p string, h gin.HandlerFunc) {
	s.e.GET(p, h)
	s.e.GET(p+"/get", get)
}

// attach names its verb in an argument.
func (s *srv) attach(p string, h gin.HandlerFunc) {
	s.e.Handle(http.MethodPatch, p, h)
	s.e.GET(p+"/get", get)
}

// listed names several verbs at once.
func (s *srv) listed(p string, h gin.HandlerFunc) {
	s.e.Match([]string{http.MethodGet, http.MethodPut}, p, h)
}

// webdav names a verb no OpenAPI operation can hold.
func (s *srv) webdav(p string, h gin.HandlerFunc) { s.e.Handle("PROPFIND", p, h) }

// pair registers two verbs on one path.
func (s *srv) pair(p string, read, remove gin.HandlerFunc) {
	s.e.GET(p, read)
	s.e.DELETE(p, remove)
}

// branch registers one verb or the other.
func (s *srv) branch(p string, h gin.HandlerFunc, write bool) {
	if write {
		s.e.POST(p, h)
	} else {
		s.e.GET(p, h)
	}
}

// grouped registers the caller's path under a prefix of its own.
func (s *srv) grouped(p string, h gin.HandlerFunc) {
	g := s.e.Group("/v1")
	g.GET(p, h)
}

// GET is named for a verb it does not register.
func (s *srv) GET(p string, h gin.HandlerFunc) { s.e.POST(p, h) }

// DELETE is named for the verb it registers.
func (s *srv) DELETE(p string, h gin.HandlerFunc) { s.e.DELETE(p, h) }

// Methods forwards the verb its caller names.
func (s *srv) Methods(verb, p string, h gin.HandlerFunc) { s.e.Handle(verb, p, h) }

// every registers all verbs.
func (s *srv) every(p string, h gin.HandlerFunc) { s.e.Any(p, h) }

// crossed is a router whose verb methods share a helper that registers OPTIONS
// beside the caller's verb, so the chain reaches gin through two calls.
type crossed struct{ e *gin.Engine }

func (a *crossed) GET(p string, hs ...gin.HandlerFunc) { a.handle("GET", p, hs...) }
func (a *crossed) POST(p string, h gin.HandlerFunc)    { a.handle("POST", p, logged, h) }
func (a *crossed) PUT(p string, h gin.HandlerFunc)     { a.one("PUT", p, h) }
func (a *crossed) handle(m, p string, hs ...gin.HandlerFunc) {
	a.e.Handle(m, p, hs...)
	a.e.Handle("OPTIONS", p, cors)
}
func (a *crossed) one(m, p string, h gin.HandlerFunc) {
	a.e.Handle(m, p, h)
	a.e.Handle("OPTIONS", p, cors)
}

// replaced and replacedOn register a chain of their own, in a variable named
// like their parameter.
func (a *crossed) replaced(p string, hs ...gin.HandlerFunc) {
	if hs := chains[os.Getenv("CHAIN")]; hs != nil {
		a.e.Handle("DELETE", p, hs...)
		a.e.Handle("OPTIONS", p, cors)
	}
}
func (a *crossed) replacedOn(p string, hs ...gin.HandlerFunc) {
	if hs := chains[os.Getenv("CHAIN")]; hs != nil {
		a.handle("PATCH", p, hs...)
	}
}

// extended and extendedOn put a middleware in front of what they are handed,
// in such a variable.
func (a *crossed) extended(p string, hs ...gin.HandlerFunc) {
	if hs := append([]gin.HandlerFunc{logged}, hs...); len(hs) > 1 {
		a.e.Handle("DELETE", p, hs...)
		a.e.Handle("OPTIONS", p, cors)
	}
}
func (a *crossed) extendedOn(p string, hs ...gin.HandlerFunc) {
	if hs := append([]gin.HandlerFunc{logged}, hs...); len(hs) > 1 {
		a.handle("PATCH", p, hs...)
	}
}

// mixed is a router whose verb methods take the path and the handler in the same
// places, GET as a single handler and POST as a chain that ends in it.
type mixed struct{ e *gin.Engine }

func (a *mixed) GET(p string, h gin.HandlerFunc)      { a.e.GET(p, h) }
func (a *mixed) POST(p string, hs ...gin.HandlerFunc) { a.e.POST(p, hs...) }

// sealed and tail are such a pair under fixed verbs; tail drops the first of
// the chain it is handed.
func (a *mixed) sealed(p string, h gin.HandlerFunc) { a.e.PUT(p, h) }
func (a *mixed) tail(p string, hs ...gin.HandlerFunc) {
	{
		hs := hs[1:]
		a.e.PUT(p, hs...)
	}
}

var chains = map[string][]gin.HandlerFunc{}

// plainTwo always resolved.
func plainTwo(e *gin.Engine, p string, h gin.HandlerFunc) {
	e.GET(p, h)
	e.GET(p+"/get", get)
}

type Got struct {
	Got string `json:"got"`
}

type In struct {
	Name string `json:"name"`
}

type Item struct {
	ID int `json:"id"`
}

func get(c *gin.Context)  { c.JSON(http.StatusOK, Got{}) }
func item(c *gin.Context) { c.JSON(http.StatusOK, Item{}) }
func cors(c *gin.Context) { c.Status(http.StatusNoContent) }

// logged runs before a handler.
func logged(c *gin.Context) { c.Next() }

// create reads a request body as well.
func create(c *gin.Context) {
	var in In
	_ = c.ShouldBindJSON(&in)
	c.JSON(http.StatusOK, Item{})
}

// dispatch serves two verbs from one registration.
func dispatch(c *gin.Context) {
	switch c.Request.Method {
	case http.MethodGet:
		c.JSON(http.StatusOK, Got{})
	case http.MethodPut:
		c.JSON(http.StatusOK, Item{})
	}
}

func main() {
	e := gin.New()
	s := &srv{e: e}
	s.add("/add", item)
	s.add("/add/:id", get)
	s.chain("/chain", logged, item)
	s.outer("/outer", item)
	s.two("/two", item)
	s.attach("/attach", item)
	s.listed("/listed", item)
	s.webdav("/webdav", item)
	s.pair("/pair", get, item)
	s.branch("/branch", item, os.Getenv("WRITE") != "")
	s.grouped("/grouped", item)
	s.GET("/named", item)
	s.DELETE("/delete", item)
	s.Methods("PATCH", "/methods", item)
	s.every("/every", dispatch)

	k := &kit.Kit{E: e}
	k.Remove("/kit/remove", item)
	k.Pair("/kit/pair", item)

	c := &crossed{e: e}
	c.GET("/crossed/a", get)
	c.GET("/crossed/b", logged, item)
	c.POST("/crossed/c", create)
	c.PUT("/crossed/d", create)
	c.replaced("/crossed/replaced", create)
	c.replacedOn("/crossed/replaced/on", create)
	c.extended("/crossed/extended", create)
	c.extendedOn("/crossed/extended/on", create)

	m := &mixed{e: e}
	m.GET("/mixed/one", create)
	m.POST("/mixed/chain", logged, create)
	m.sealed("/mixed/sealed", create)
	m.tail("/mixed/tail", logged, create)

	plainTwo(e, "/plain/two", item)
	_ = e.Run(":8080")
}
