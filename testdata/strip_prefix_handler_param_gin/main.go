// Package main mounts gin routers passed through http.Handler parameters and
// return types behind http.StripPrefix (issue #1249).
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func h(c *gin.Context)                      { c.Status(http.StatusNoContent) }
func logged(next http.Handler) http.Handler { return next }

func users() http.Handler {
	e := gin.New()
	e.GET("/users", h)
	return e
}

func usersViaLocal() http.Handler {
	e := gin.New()
	e.GET("/via-local", h)
	var out http.Handler = e
	return out
}

func usersOrNil(ok bool) http.Handler {
	if !ok {
		return nil
	}
	e := gin.New()
	e.GET("/or-nil", h)
	return e
}

func maybe(flag bool) http.Handler {
	if flag {
		e := gin.New()
		e.GET("/maybe-inner", h)
		return e
	}
	return http.FileServer(http.Dir("."))
}

func staticFiles() http.Handler {
	return http.FileServer(http.Dir("."))
}

func versioned(sub http.Handler) *gin.Engine {
	r := gin.New()
	r.Any("/v/*p", gin.WrapH(http.StripPrefix("/v", sub)))
	return r
}

func versionedHandler(sub http.Handler) http.Handler {
	r := gin.New()
	r.Any("/vh/*p", gin.WrapH(http.StripPrefix("/vh", sub)))
	return r
}

func outer(sub http.Handler) *gin.Engine {
	return versioned(sub)
}

func mount(r *gin.Engine, prefix string, sub http.Handler) {
	r.Any(prefix+"/*p", gin.WrapH(http.StripPrefix(prefix, sub)))
}

func versionedLocal(sub http.Handler) *gin.Engine {
	r := gin.New()
	sh := http.StripPrefix("/vl", sub)
	r.Any("/vl/*p", gin.WrapH(sh))
	return r
}

func versionedMW(sub http.Handler) *gin.Engine {
	r := gin.New()
	r.Any("/vmw/*p", gin.WrapH(http.StripPrefix("/vmw", logged(sub))))
	return r
}

func main() {
	r := gin.New()

	// Reported shape (#1249) plus return-as-http.Handler, direct mount, and 2-hop forwarding.
	r.Any("/a/*p", gin.WrapH(http.StripPrefix("/a", versioned(users()))))
	r.Any("/both/*p", gin.WrapH(http.StripPrefix("/both", versionedHandler(users()))))
	r.Any("/direct/*p", gin.WrapH(http.StripPrefix("/direct", users())))
	r.Any("/hop/*p", gin.WrapH(http.StripPrefix("/hop", outer(users()))))

	// One helper called with both a router and a non-router handler.
	mount(r, "/m-router", users())
	mount(r, "/m-files", staticFiles())

	// Local StripPrefix and middleware on either side of the parameter.
	r.Any("/lstrip/*p", gin.WrapH(http.StripPrefix("/lstrip", versionedLocal(users()))))
	r.Any("/mwin/*p", gin.WrapH(http.StripPrefix("/mwin", versionedMW(users()))))
	r.Any("/mwout/*p", gin.WrapH(http.StripPrefix("/mwout", versioned(logged(users())))))

	// Local http.Handler holding a returned router.
	u := users()
	r.Any("/uvar/*p", gin.WrapH(http.StripPrefix("/uvar", u)))
	r.Any("/uvar-h/*p", gin.WrapH(http.StripPrefix("/uvar-h", versioned(u))))

	// Indirect and nil-guarded router returns.
	r.Any("/vialocal/*p", gin.WrapH(http.StripPrefix("/vialocal", usersViaLocal())))
	r.Any("/ornil/*p", gin.WrapH(http.StripPrefix("/ornil", usersOrNil(true))))

	// Non-router and ambiguous returns stay routes.
	r.Any("/static/*p", gin.WrapH(http.StripPrefix("/static", staticFiles())))
	r.Any("/maybe/*p", gin.WrapH(http.StripPrefix("/maybe", maybe(true))))
	r.Any("/stacked/*p", gin.WrapH(http.StripPrefix("/stacked", versioned(http.StripPrefix("/inner", users())))))

	_ = r.Run(":8080")
}
