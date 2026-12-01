package routes

import (
	"github.com/ehabterra/apispec/testdata/package_var_group/server"
	"github.com/gin-gonic/gin"
)

// Plugin registers whatever its caller hands it: the path and the handler are
// its parameters, bound differently at each call site.
func Plugin(path string, h gin.HandlerFunc) {
	server.API.GET(path, h)
}

// RegisterPlugins calls Plugin twice with different handlers: each route keeps
// its own, never the other call's.
func RegisterPlugins() {
	Plugin("/p1", server.OK)
	Plugin("/p2", listWidgets)
}

func listWidgets(c *gin.Context) { c.JSON(200, []Widget{}) }

// Nested hands its own parameter on to Plugin, so Plugin's path is bound by
// Nested's caller, one invocation further out.
func Nested(p string) { Plugin(p, server.OK) }

func RegisterNested() {
	Nested("/n1")
	Nested("/n2")
}

// Recur reaches its registration through itself: its frames never end, so the
// route keeps its invocation and no prefix.
func Recur(path string, n int) {
	if n > 0 {
		Recur(path, n-1)
		return
	}
	server.API.GET(path, server.OK)
}

func RegisterRecur() { Recur("/recur", 1) }

type Widget struct {
	Name string `json:"name"`
}

type Handlers struct{}

func (h *Handlers) List(c *gin.Context) { c.JSON(200, []Widget{}) }

// Mount reads only its receiver, which no call site binds as a parameter.
func (h *Handlers) Mount() {
	server.API.GET("/method", h.List)
}

// RegisterWith's handler is read off its parameter.
func RegisterWith(h *Handlers) {
	server.API.GET("/with", h.List)
}

// RegisterDI reads its parameters in the handlers it registers: a method value
// off one, and a literal capturing another. /di-ok reads neither.
func RegisterDI(h *Handlers, name string) {
	server.API.GET("/di", h.List)
	server.API.GET("/di-lit", func(c *gin.Context) { c.JSON(200, server.Item{ID: name}) })
	server.API.GET("/di-ok", server.OK)
}

// Helper registers on the group it is handed; Pass hands it server's.
func Helper(g *gin.RouterGroup) { g.GET("/helped", server.OK) }

func Pass() { Helper(server.API) }

// RegisterAt registers what its caller hands it — the path and the handler as
// well as the group; PassAt hands it server's group read across packages.
func RegisterAt(g *gin.RouterGroup, path string, h gin.HandlerFunc) { g.GET(path, h) }

func PassAt() { RegisterAt(server.API, "/at", server.OK) }

func identity(g *gin.RouterGroup) *gin.RouterGroup { return g }

// apiGroup returns server's group through a helper that returns its argument.
func apiGroup() *gin.RouterGroup { return identity(server.API) }

func RegisterIdentity() {
	g := apiGroup()
	g.GET("/identity", server.OK)
}

// groups holds a group in a field: a selector on a local, not a package var.
type groups struct{ G *gin.RouterGroup }

func fieldGroup(gs groups) *gin.RouterGroup { return identity(gs.G) }

// RegisterField takes neither server.API's prefix nor its framing: the group
// it registers on is its own.
func RegisterField() {
	gs := groups{G: server.Engine.Group("/fld")}
	RegisterAt(gs.G, "/at-field", server.OK)
	g := fieldGroup(gs)
	g.GET("/field", server.OK)
}
