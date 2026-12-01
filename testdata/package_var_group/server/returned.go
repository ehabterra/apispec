package server

import "github.com/gin-gonic/gin"

// V1 is assigned by SetupReturned; Ret holds the group a helper builds on it
// and returns. The Group call in newRet is a read of V1, so it hangs under V1's
// producer, not in newRet's body: routes bound to Ret's value follow it there.
var (
	V1  *gin.RouterGroup
	Ret *gin.RouterGroup
)

func newRet() *gin.RouterGroup { return V1.Group("/ret") }

func SetupReturned() {
	V1 = Engine.Group("/v1")
	Ret = newRet()
}

// RegisterReturned reads Ret directly, passes it through a forwarding helper,
// and registers on a local holding newRet's result.
func RegisterReturned() {
	Ret.GET("/direct", OK)
	forward(Ret)
	l := newRet()
	l.GET("/local-ret", OK)
}

// PluginRet registers its parameter on the returned group.
func PluginRet(path string) { Ret.GET(path, OK) }

func RegisterPluginRet() {
	PluginRet("/rp1")
	PluginRet("/rp2")
}
