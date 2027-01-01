// Package main builds middleware lists the ways code really does and ranges over them into Use, each in a
// function of its own with an open sibling route, with ordinary middleware
// (ord), middleware that guards (auth), and each added on one path only (ordc,
// authc). A list that is not middleware's is quiet; one that guards is guarded
// or reported, never silent (#996).
package main

import (
	"os"

	"auth-lists-mw-gin/auth"

	"github.com/gin-gonic/gin"
)

type holder struct{ mws []gin.HandlerFunc }

func h(c *gin.Context) { c.String(200, "ok") }

func cond() bool { return os.Getenv("X") != "" }

func literal_ord(r *gin.Engine) {
	l := []gin.HandlerFunc{auth.Log()}
	g := r.Group("/literal-ord")
	for _, m := range l {
		g.Use(m) // @literal-ord
	}
	g.GET("/x", h)
	r.GET("/literal-ord-sib", h)
}

func var_ord(r *gin.Engine) {
	var l []gin.HandlerFunc
	l = append(l, auth.Log())
	g := r.Group("/var-ord")
	for _, m := range l {
		g.Use(m) // @var-ord
	}
	g.GET("/x", h)
	r.GET("/var-ord-sib", h)
}

func make0_ord(r *gin.Engine) {
	l := make([]gin.HandlerFunc, 0, 2)
	l = append(l, auth.Log())
	g := r.Group("/make0-ord")
	for _, m := range l {
		g.Use(m) // @make0-ord
	}
	g.GET("/x", h)
	r.GET("/make0-ord-sib", h)
}

func makeN_ord(r *gin.Engine) {
	l := make([]gin.HandlerFunc, 1)
	l[0] = auth.Log()
	g := r.Group("/makeN-ord")
	for _, m := range l {
		g.Use(m) // @makeN-ord
	}
	g.GET("/x", h)
	r.GET("/makeN-ord-sib", h)
}

func several_ord(r *gin.Engine) {
	var l []gin.HandlerFunc
	l = append(l, auth.Log(), auth.Log())
	g := r.Group("/several-ord")
	for _, m := range l {
		g.Use(m) // @several-ord
	}
	g.GET("/x", h)
	r.GET("/several-ord-sib", h)
}

func spreadapp_ord(r *gin.Engine) {
	a := []gin.HandlerFunc{auth.Log()}
	b := []gin.HandlerFunc{auth.Log()}
	a = append(a, b...)
	l := a
	g := r.Group("/spreadapp-ord")
	for _, m := range l {
		g.Use(m) // @spreadapp-ord
	}
	g.GET("/x", h)
	r.GET("/spreadapp-ord-sib", h)
}

func mk_ord() []gin.HandlerFunc {
	return []gin.HandlerFunc{auth.Log()}
}

func returned_ord(r *gin.Engine) {
	l := mk_ord()
	g := r.Group("/returned-ord")
	for _, m := range l {
		g.Use(m) // @returned-ord
	}
	g.GET("/x", h)
	r.GET("/returned-ord-sib", h)
}

func field_ord(r *gin.Engine) {
	s := holder{mws: []gin.HandlerFunc{auth.Log()}}
	g := r.Group("/field-ord")
	for _, m := range s.mws {
		g.Use(m) // @field-ord
	}
	g.GET("/x", h)
	r.GET("/field-ord-sib", h)
}

var pkg_ord = []gin.HandlerFunc{auth.Log(), auth.Log()}

func pkgvar_ord(r *gin.Engine) {
	g := r.Group("/pkgvar-ord")
	for _, m := range pkg_ord {
		g.Use(m) // @pkgvar-ord
	}
	g.GET("/x", h)
	r.GET("/pkgvar-ord-sib", h)
}

func par_ord(r *gin.Engine, mws ...gin.HandlerFunc) {
	g := r.Group("/param-ord")
	for _, m := range mws {
		g.Use(m) // @param-ord
	}
	g.GET("/x", h)
	r.GET("/param-ord-sib", h)
}

func empty_var(r *gin.Engine) {
	var l []gin.HandlerFunc
	g := r.Group("/empty-var")
	for _, m := range l {
		g.Use(m) // @empty-var
	}
	g.GET("/x", h)
	r.GET("/empty-var-sib", h)
}

func empty_lit(r *gin.Engine) {
	l := []gin.HandlerFunc{}
	g := r.Group("/empty-lit")
	for _, m := range l {
		g.Use(m) // @empty-lit
	}
	g.GET("/x", h)
	r.GET("/empty-lit-sib", h)
}

func empty_make(r *gin.Engine) {
	l := make([]gin.HandlerFunc, 0)
	g := r.Group("/empty-make")
	for _, m := range l {
		g.Use(m) // @empty-make
	}
	g.GET("/x", h)
	r.GET("/empty-make-sib", h)
}

func literal_ordc(r *gin.Engine) {
	l := []gin.HandlerFunc{auth.Log()}
	if cond() {
		l = []gin.HandlerFunc{auth.Log(), auth.Log()}
	}
	g := r.Group("/literal-ordc")
	for _, m := range l {
		g.Use(m) // @literal-ordc
	}
	g.GET("/x", h)
	r.GET("/literal-ordc-sib", h)
}

func var_ordc(r *gin.Engine) {
	var l []gin.HandlerFunc
	if cond() {
		l = append(l, auth.Log())
	}
	g := r.Group("/var-ordc")
	for _, m := range l {
		g.Use(m) // @var-ordc
	}
	g.GET("/x", h)
	r.GET("/var-ordc-sib", h)
}

func make0_ordc(r *gin.Engine) {
	l := make([]gin.HandlerFunc, 0, 2)
	if cond() {
		l = append(l, auth.Log())
	}
	g := r.Group("/make0-ordc")
	for _, m := range l {
		g.Use(m) // @make0-ordc
	}
	g.GET("/x", h)
	r.GET("/make0-ordc-sib", h)
}

func makeN_ordc(r *gin.Engine) {
	l := make([]gin.HandlerFunc, 1)
	if cond() {
		l[0] = auth.Log()
	}
	g := r.Group("/makeN-ordc")
	for _, m := range l {
		g.Use(m) // @makeN-ordc
	}
	g.GET("/x", h)
	r.GET("/makeN-ordc-sib", h)
}

func several_ordc(r *gin.Engine) {
	var l []gin.HandlerFunc
	if cond() {
		l = append(l, auth.Log(), auth.Log())
	}
	g := r.Group("/several-ordc")
	for _, m := range l {
		g.Use(m) // @several-ordc
	}
	g.GET("/x", h)
	r.GET("/several-ordc-sib", h)
}

func spreadapp_ordc(r *gin.Engine) {
	a := []gin.HandlerFunc{auth.Log()}
	b := []gin.HandlerFunc{auth.Log()}
	if cond() {
		a = append(a, b...)
	}
	l := a
	g := r.Group("/spreadapp-ordc")
	for _, m := range l {
		g.Use(m) // @spreadapp-ordc
	}
	g.GET("/x", h)
	r.GET("/spreadapp-ordc-sib", h)
}

func mk_ordc() []gin.HandlerFunc {
	l := []gin.HandlerFunc{auth.Log()}
	if cond() {
		l = append(l, auth.Log())
	}
	return l
}

func returned_ordc(r *gin.Engine) {
	l := mk_ordc()
	g := r.Group("/returned-ordc")
	for _, m := range l {
		g.Use(m) // @returned-ordc
	}
	g.GET("/x", h)
	r.GET("/returned-ordc-sib", h)
}

func field_ordc(r *gin.Engine) {
	s := holder{mws: []gin.HandlerFunc{auth.Log()}}
	if cond() {
		s.mws = append(s.mws, auth.Log())
	}
	g := r.Group("/field-ordc")
	for _, m := range s.mws {
		g.Use(m) // @field-ordc
	}
	g.GET("/x", h)
	r.GET("/field-ordc-sib", h)
}

var pkg_ordC = []gin.HandlerFunc{auth.Log(), auth.Log()}

func pkgvar_ordc(r *gin.Engine) {
	g := r.Group("/pkgvar-ordc")
	for _, m := range pkg_ordC {
		g.Use(m) // @pkgvar-ordc
	}
	g.GET("/x", h)
	r.GET("/pkgvar-ordc-sib", h)
}

func par_ordc(r *gin.Engine, mws ...gin.HandlerFunc) {
	mws = append(mws, auth.Log())
	g := r.Group("/param-ordc")
	for _, m := range mws {
		g.Use(m) // @param-ordc
	}
	g.GET("/x", h)
	r.GET("/param-ordc-sib", h)
}

func literal_auth(r *gin.Engine) {
	l := []gin.HandlerFunc{auth.Bearer()}
	g := r.Group("/literal-auth")
	for _, m := range l {
		g.Use(m) // @literal-auth
	}
	g.GET("/x", h)
	r.GET("/literal-auth-sib", h)
}

func var_auth(r *gin.Engine) {
	var l []gin.HandlerFunc
	l = append(l, auth.Bearer())
	g := r.Group("/var-auth")
	for _, m := range l {
		g.Use(m) // @var-auth
	}
	g.GET("/x", h)
	r.GET("/var-auth-sib", h)
}

func make0_auth(r *gin.Engine) {
	l := make([]gin.HandlerFunc, 0, 2)
	l = append(l, auth.Bearer())
	g := r.Group("/make0-auth")
	for _, m := range l {
		g.Use(m) // @make0-auth
	}
	g.GET("/x", h)
	r.GET("/make0-auth-sib", h)
}

func makeN_auth(r *gin.Engine) {
	l := make([]gin.HandlerFunc, 1)
	l[0] = auth.Bearer()
	g := r.Group("/makeN-auth")
	for _, m := range l {
		g.Use(m) // @makeN-auth
	}
	g.GET("/x", h)
	r.GET("/makeN-auth-sib", h)
}

func several_auth(r *gin.Engine) {
	var l []gin.HandlerFunc
	l = append(l, auth.Log(), auth.Bearer())
	g := r.Group("/several-auth")
	for _, m := range l {
		g.Use(m) // @several-auth
	}
	g.GET("/x", h)
	r.GET("/several-auth-sib", h)
}

func spreadapp_auth(r *gin.Engine) {
	a := []gin.HandlerFunc{auth.Log()}
	b := []gin.HandlerFunc{auth.Bearer()}
	a = append(a, b...)
	l := a
	g := r.Group("/spreadapp-auth")
	for _, m := range l {
		g.Use(m) // @spreadapp-auth
	}
	g.GET("/x", h)
	r.GET("/spreadapp-auth-sib", h)
}

func mk_auth() []gin.HandlerFunc {
	return []gin.HandlerFunc{auth.Bearer()}
}

func returned_auth(r *gin.Engine) {
	l := mk_auth()
	g := r.Group("/returned-auth")
	for _, m := range l {
		g.Use(m) // @returned-auth
	}
	g.GET("/x", h)
	r.GET("/returned-auth-sib", h)
}

func field_auth(r *gin.Engine) {
	s := holder{mws: []gin.HandlerFunc{auth.Bearer()}}
	g := r.Group("/field-auth")
	for _, m := range s.mws {
		g.Use(m) // @field-auth
	}
	g.GET("/x", h)
	r.GET("/field-auth-sib", h)
}

var pkg_auth = []gin.HandlerFunc{auth.Log(), auth.Bearer()}

func pkgvar_auth(r *gin.Engine) {
	g := r.Group("/pkgvar-auth")
	for _, m := range pkg_auth {
		g.Use(m) // @pkgvar-auth
	}
	g.GET("/x", h)
	r.GET("/pkgvar-auth-sib", h)
}

func par_auth(r *gin.Engine, mws ...gin.HandlerFunc) {
	g := r.Group("/param-auth")
	for _, m := range mws {
		g.Use(m) // @param-auth
	}
	g.GET("/x", h)
	r.GET("/param-auth-sib", h)
}

func literal_authc(r *gin.Engine) {
	l := []gin.HandlerFunc{auth.Log()}
	if cond() {
		l = []gin.HandlerFunc{auth.Log(), auth.Bearer()}
	}
	g := r.Group("/literal-authc")
	for _, m := range l {
		g.Use(m) // @literal-authc
	}
	g.GET("/x", h)
	r.GET("/literal-authc-sib", h)
}

func var_authc(r *gin.Engine) {
	var l []gin.HandlerFunc
	if cond() {
		l = append(l, auth.Bearer())
	}
	g := r.Group("/var-authc")
	for _, m := range l {
		g.Use(m) // @var-authc
	}
	g.GET("/x", h)
	r.GET("/var-authc-sib", h)
}

func make0_authc(r *gin.Engine) {
	l := make([]gin.HandlerFunc, 0, 2)
	if cond() {
		l = append(l, auth.Bearer())
	}
	g := r.Group("/make0-authc")
	for _, m := range l {
		g.Use(m) // @make0-authc
	}
	g.GET("/x", h)
	r.GET("/make0-authc-sib", h)
}

func makeN_authc(r *gin.Engine) {
	l := make([]gin.HandlerFunc, 1)
	if cond() {
		l[0] = auth.Bearer()
	}
	g := r.Group("/makeN-authc")
	for _, m := range l {
		g.Use(m) // @makeN-authc
	}
	g.GET("/x", h)
	r.GET("/makeN-authc-sib", h)
}

func several_authc(r *gin.Engine) {
	var l []gin.HandlerFunc
	if cond() {
		l = append(l, auth.Log(), auth.Bearer())
	}
	g := r.Group("/several-authc")
	for _, m := range l {
		g.Use(m) // @several-authc
	}
	g.GET("/x", h)
	r.GET("/several-authc-sib", h)
}

func spreadapp_authc(r *gin.Engine) {
	a := []gin.HandlerFunc{auth.Log()}
	b := []gin.HandlerFunc{auth.Bearer()}
	if cond() {
		a = append(a, b...)
	}
	l := a
	g := r.Group("/spreadapp-authc")
	for _, m := range l {
		g.Use(m) // @spreadapp-authc
	}
	g.GET("/x", h)
	r.GET("/spreadapp-authc-sib", h)
}

func mk_authc() []gin.HandlerFunc {
	l := []gin.HandlerFunc{auth.Log()}
	if cond() {
		l = append(l, auth.Bearer())
	}
	return l
}

func returned_authc(r *gin.Engine) {
	l := mk_authc()
	g := r.Group("/returned-authc")
	for _, m := range l {
		g.Use(m) // @returned-authc
	}
	g.GET("/x", h)
	r.GET("/returned-authc-sib", h)
}

func field_authc(r *gin.Engine) {
	s := holder{mws: []gin.HandlerFunc{auth.Log()}}
	if cond() {
		s.mws = append(s.mws, auth.Bearer())
	}
	g := r.Group("/field-authc")
	for _, m := range s.mws {
		g.Use(m) // @field-authc
	}
	g.GET("/x", h)
	r.GET("/field-authc-sib", h)
}

var pkg_authC = []gin.HandlerFunc{auth.Log(), auth.Bearer()}

func pkgvar_authc(r *gin.Engine) {
	g := r.Group("/pkgvar-authc")
	for _, m := range pkg_authC {
		g.Use(m) // @pkgvar-authc
	}
	g.GET("/x", h)
	r.GET("/pkgvar-authc-sib", h)
}

func par_authc(r *gin.Engine, mws ...gin.HandlerFunc) {
	mws = append(mws, auth.Bearer())
	g := r.Group("/param-authc")
	for _, m := range mws {
		g.Use(m) // @param-authc
	}
	g.GET("/x", h)
	r.GET("/param-authc-sib", h)
}

func main() {
	r := gin.New()
	literal_ord(r)
	var_ord(r)
	make0_ord(r)
	makeN_ord(r)
	several_ord(r)
	spreadapp_ord(r)
	returned_ord(r)
	field_ord(r)
	pkgvar_ord(r)
	par_ord(r, auth.Log())
	empty_var(r)
	empty_lit(r)
	empty_make(r)
	literal_ordc(r)
	var_ordc(r)
	make0_ordc(r)
	makeN_ordc(r)
	several_ordc(r)
	spreadapp_ordc(r)
	returned_ordc(r)
	field_ordc(r)
	pkgvar_ordc(r)
	par_ordc(r, auth.Log())
	literal_auth(r)
	var_auth(r)
	make0_auth(r)
	makeN_auth(r)
	several_auth(r)
	spreadapp_auth(r)
	returned_auth(r)
	field_auth(r)
	pkgvar_auth(r)
	par_auth(r, auth.Bearer())
	literal_authc(r)
	var_authc(r)
	make0_authc(r)
	makeN_authc(r)
	several_authc(r)
	spreadapp_authc(r)
	returned_authc(r)
	field_authc(r)
	pkgvar_authc(r)
	par_authc(r, auth.Log())
	_ = r.Run()
}
