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
