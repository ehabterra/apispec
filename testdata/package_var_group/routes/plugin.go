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

func RegisterPlugins() {
	Plugin("/p1", server.OK)
	Plugin("/p2", server.OK)
}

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
