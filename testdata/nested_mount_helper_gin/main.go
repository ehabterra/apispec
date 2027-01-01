// The gin form of a mount helper called for two levels (issue #1248).
//
// mount writes the StripPrefix mount once. Both calls run that one call, so
// the inner prefix was taken for a second visit of the outer mount and dropped.
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func h(c *gin.Context) { c.Status(http.StatusNoContent) }

func mount(r *gin.Engine, path string, sub *gin.Engine) {
	r.Any(path+"/*p", gin.WrapH(http.StripPrefix(path, sub)))
}

func users() *gin.Engine {
	r := gin.New()
	r.GET("/users", h)
	return r
}

func main() {
	root := gin.New()

	v := gin.New()
	mount(v, "/v", users())
	mount(root, "/a", v)

	inlineUsers := users()
	inline := gin.New()
	inline.Any("/v/*p", gin.WrapH(http.StripPrefix("/v", inlineUsers)))
	root.Any("/inline/*p", gin.WrapH(http.StripPrefix("/inline", inline)))

	mount(root, "/once", users())

	root.Run(":8080")
}
