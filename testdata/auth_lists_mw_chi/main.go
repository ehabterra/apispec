// Package main builds middleware lists the ways code really does and ranges over them into Use, each in a
// function of its own with an open sibling route, with ordinary middleware
// (ord), middleware that guards (auth), and each added on one path only (ordc,
// authc). A list that is not middleware's is quiet; one that guards is guarded
// or reported, never silent (#996).
package main

import (
	"net/http"
	"os"

	"auth-lists-mw-chi/auth"

	"github.com/go-chi/chi/v5"
)

type mw = func(http.Handler) http.Handler

type holder struct{ mws []mw }

func h(w http.ResponseWriter, r *http.Request) {}

func cond() bool { return os.Getenv("X") != "" }

func literal_ord(r chi.Router) {
	l := []mw{auth.Log()}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @literal-ord
		}
		g.Get("/literal-ord", h)
	})
	r.Get("/literal-ord-sib", h)
}

func var_ord(r chi.Router) {
	var l []mw
	l = append(l, auth.Log())
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @var-ord
		}
		g.Get("/var-ord", h)
	})
	r.Get("/var-ord-sib", h)
}

func make0_ord(r chi.Router) {
	l := make([]mw, 0, 2)
	l = append(l, auth.Log())
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @make0-ord
		}
		g.Get("/make0-ord", h)
	})
	r.Get("/make0-ord-sib", h)
}

func makeN_ord(r chi.Router) {
	l := make([]mw, 1)
	l[0] = auth.Log()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @makeN-ord
		}
		g.Get("/makeN-ord", h)
	})
	r.Get("/makeN-ord-sib", h)
}

func several_ord(r chi.Router) {
	var l []mw
	l = append(l, auth.Log(), auth.Log())
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @several-ord
		}
		g.Get("/several-ord", h)
	})
	r.Get("/several-ord-sib", h)
}

func spreadapp_ord(r chi.Router) {
	a := []mw{auth.Log()}
	b := []mw{auth.Log()}
	a = append(a, b...)
	l := a
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @spreadapp-ord
		}
		g.Get("/spreadapp-ord", h)
	})
	r.Get("/spreadapp-ord-sib", h)
}

func mk_ord() []mw {
	return []mw{auth.Log()}
}

func returned_ord(r chi.Router) {
	l := mk_ord()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @returned-ord
		}
		g.Get("/returned-ord", h)
	})
	r.Get("/returned-ord-sib", h)
}

func field_ord(r chi.Router) {
	s := holder{mws: []mw{auth.Log()}}
	r.Group(func(g chi.Router) {
		for _, m := range s.mws {
			g.Use(m) // @field-ord
		}
		g.Get("/field-ord", h)
	})
	r.Get("/field-ord-sib", h)
}

var pkg_ord = []mw{auth.Log(), auth.Log()}

func pkgvar_ord(r chi.Router) {
	r.Group(func(g chi.Router) {
		for _, m := range pkg_ord {
			g.Use(m) // @pkgvar-ord
		}
		g.Get("/pkgvar-ord", h)
	})
	r.Get("/pkgvar-ord-sib", h)
}

func par_ord(r chi.Router, mws ...mw) {
	r.Group(func(g chi.Router) {
		for _, m := range mws {
			g.Use(m) // @param-ord
		}
		g.Get("/param-ord", h)
	})
	r.Get("/param-ord-sib", h)
}

func empty_var(r chi.Router) {
	var l []mw
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @empty-var
		}
		g.Get("/empty-var", h)
	})
	r.Get("/empty-var-sib", h)
}

func empty_lit(r chi.Router) {
	l := []mw{}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @empty-lit
		}
		g.Get("/empty-lit", h)
	})
	r.Get("/empty-lit-sib", h)
}

func empty_make(r chi.Router) {
	l := make([]mw, 0)
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @empty-make
		}
		g.Get("/empty-make", h)
	})
	r.Get("/empty-make-sib", h)
}

func literal_ordc(r chi.Router) {
	l := []mw{auth.Log()}
	if cond() {
		l = []mw{auth.Log(), auth.Log()}
	}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @literal-ordc
		}
		g.Get("/literal-ordc", h)
	})
	r.Get("/literal-ordc-sib", h)
}

func var_ordc(r chi.Router) {
	var l []mw
	if cond() {
		l = append(l, auth.Log())
	}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @var-ordc
		}
		g.Get("/var-ordc", h)
	})
	r.Get("/var-ordc-sib", h)
}

func make0_ordc(r chi.Router) {
	l := make([]mw, 0, 2)
	if cond() {
		l = append(l, auth.Log())
	}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @make0-ordc
		}
		g.Get("/make0-ordc", h)
	})
	r.Get("/make0-ordc-sib", h)
}

func makeN_ordc(r chi.Router) {
	l := make([]mw, 1)
	if cond() {
		l[0] = auth.Log()
	}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @makeN-ordc
		}
		g.Get("/makeN-ordc", h)
	})
	r.Get("/makeN-ordc-sib", h)
}

func several_ordc(r chi.Router) {
	var l []mw
	if cond() {
		l = append(l, auth.Log(), auth.Log())
	}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @several-ordc
		}
		g.Get("/several-ordc", h)
	})
	r.Get("/several-ordc-sib", h)
}

func spreadapp_ordc(r chi.Router) {
	a := []mw{auth.Log()}
	b := []mw{auth.Log()}
	if cond() {
		a = append(a, b...)
	}
	l := a
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @spreadapp-ordc
		}
		g.Get("/spreadapp-ordc", h)
	})
	r.Get("/spreadapp-ordc-sib", h)
}

func mk_ordc() []mw {
	l := []mw{auth.Log()}
	if cond() {
		l = append(l, auth.Log())
	}
	return l
}

func returned_ordc(r chi.Router) {
	l := mk_ordc()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @returned-ordc
		}
		g.Get("/returned-ordc", h)
	})
	r.Get("/returned-ordc-sib", h)
}

func field_ordc(r chi.Router) {
	s := holder{mws: []mw{auth.Log()}}
	if cond() {
		s.mws = append(s.mws, auth.Log())
	}
	r.Group(func(g chi.Router) {
		for _, m := range s.mws {
			g.Use(m) // @field-ordc
		}
		g.Get("/field-ordc", h)
	})
	r.Get("/field-ordc-sib", h)
}

var pkg_ordC = []mw{auth.Log(), auth.Log()}

func pkgvar_ordc(r chi.Router) {
	r.Group(func(g chi.Router) {
		for _, m := range pkg_ordC {
			g.Use(m) // @pkgvar-ordc
		}
		g.Get("/pkgvar-ordc", h)
	})
	r.Get("/pkgvar-ordc-sib", h)
}

func par_ordc(r chi.Router, mws ...mw) {
	mws = append(mws, auth.Log())
	r.Group(func(g chi.Router) {
		for _, m := range mws {
			g.Use(m) // @param-ordc
		}
		g.Get("/param-ordc", h)
	})
	r.Get("/param-ordc-sib", h)
}

func literal_auth(r chi.Router) {
	l := []mw{auth.Bearer()}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @literal-auth
		}
		g.Get("/literal-auth", h)
	})
	r.Get("/literal-auth-sib", h)
}

func var_auth(r chi.Router) {
	var l []mw
	l = append(l, auth.Bearer())
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @var-auth
		}
		g.Get("/var-auth", h)
	})
	r.Get("/var-auth-sib", h)
}

func make0_auth(r chi.Router) {
	l := make([]mw, 0, 2)
	l = append(l, auth.Bearer())
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @make0-auth
		}
		g.Get("/make0-auth", h)
	})
	r.Get("/make0-auth-sib", h)
}

func makeN_auth(r chi.Router) {
	l := make([]mw, 1)
	l[0] = auth.Bearer()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @makeN-auth
		}
		g.Get("/makeN-auth", h)
	})
	r.Get("/makeN-auth-sib", h)
}

func several_auth(r chi.Router) {
	var l []mw
	l = append(l, auth.Log(), auth.Bearer())
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @several-auth
		}
		g.Get("/several-auth", h)
	})
	r.Get("/several-auth-sib", h)
}

func spreadapp_auth(r chi.Router) {
	a := []mw{auth.Log()}
	b := []mw{auth.Bearer()}
	a = append(a, b...)
	l := a
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @spreadapp-auth
		}
		g.Get("/spreadapp-auth", h)
	})
	r.Get("/spreadapp-auth-sib", h)
}

func mk_auth() []mw {
	return []mw{auth.Bearer()}
}

func returned_auth(r chi.Router) {
	l := mk_auth()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @returned-auth
		}
		g.Get("/returned-auth", h)
	})
	r.Get("/returned-auth-sib", h)
}

func field_auth(r chi.Router) {
	s := holder{mws: []mw{auth.Bearer()}}
	r.Group(func(g chi.Router) {
		for _, m := range s.mws {
			g.Use(m) // @field-auth
		}
		g.Get("/field-auth", h)
	})
	r.Get("/field-auth-sib", h)
}

var pkg_auth = []mw{auth.Log(), auth.Bearer()}

func pkgvar_auth(r chi.Router) {
	r.Group(func(g chi.Router) {
		for _, m := range pkg_auth {
			g.Use(m) // @pkgvar-auth
		}
		g.Get("/pkgvar-auth", h)
	})
	r.Get("/pkgvar-auth-sib", h)
}

func par_auth(r chi.Router, mws ...mw) {
	r.Group(func(g chi.Router) {
		for _, m := range mws {
			g.Use(m) // @param-auth
		}
		g.Get("/param-auth", h)
	})
	r.Get("/param-auth-sib", h)
}

func literal_authc(r chi.Router) {
	l := []mw{auth.Log()}
	if cond() {
		l = []mw{auth.Log(), auth.Bearer()}
	}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @literal-authc
		}
		g.Get("/literal-authc", h)
	})
	r.Get("/literal-authc-sib", h)
}

func var_authc(r chi.Router) {
	var l []mw
	if cond() {
		l = append(l, auth.Bearer())
	}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @var-authc
		}
		g.Get("/var-authc", h)
	})
	r.Get("/var-authc-sib", h)
}

func make0_authc(r chi.Router) {
	l := make([]mw, 0, 2)
	if cond() {
		l = append(l, auth.Bearer())
	}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @make0-authc
		}
		g.Get("/make0-authc", h)
	})
	r.Get("/make0-authc-sib", h)
}

func makeN_authc(r chi.Router) {
	l := make([]mw, 1)
	if cond() {
		l[0] = auth.Bearer()
	}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @makeN-authc
		}
		g.Get("/makeN-authc", h)
	})
	r.Get("/makeN-authc-sib", h)
}

func several_authc(r chi.Router) {
	var l []mw
	if cond() {
		l = append(l, auth.Log(), auth.Bearer())
	}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @several-authc
		}
		g.Get("/several-authc", h)
	})
	r.Get("/several-authc-sib", h)
}

func spreadapp_authc(r chi.Router) {
	a := []mw{auth.Log()}
	b := []mw{auth.Bearer()}
	if cond() {
		a = append(a, b...)
	}
	l := a
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @spreadapp-authc
		}
		g.Get("/spreadapp-authc", h)
	})
	r.Get("/spreadapp-authc-sib", h)
}

func mk_authc() []mw {
	l := []mw{auth.Log()}
	if cond() {
		l = append(l, auth.Bearer())
	}
	return l
}

func returned_authc(r chi.Router) {
	l := mk_authc()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @returned-authc
		}
		g.Get("/returned-authc", h)
	})
	r.Get("/returned-authc-sib", h)
}

func field_authc(r chi.Router) {
	s := holder{mws: []mw{auth.Log()}}
	if cond() {
		s.mws = append(s.mws, auth.Bearer())
	}
	r.Group(func(g chi.Router) {
		for _, m := range s.mws {
			g.Use(m) // @field-authc
		}
		g.Get("/field-authc", h)
	})
	r.Get("/field-authc-sib", h)
}

var pkg_authC = []mw{auth.Log(), auth.Bearer()}

func pkgvar_authc(r chi.Router) {
	r.Group(func(g chi.Router) {
		for _, m := range pkg_authC {
			g.Use(m) // @pkgvar-authc
		}
		g.Get("/pkgvar-authc", h)
	})
	r.Get("/pkgvar-authc-sib", h)
}

func par_authc(r chi.Router, mws ...mw) {
	mws = append(mws, auth.Bearer())
	r.Group(func(g chi.Router) {
		for _, m := range mws {
			g.Use(m) // @param-authc
		}
		g.Get("/param-authc", h)
	})
	r.Get("/param-authc-sib", h)
}

func main() {
	r := chi.NewRouter()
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
	_ = http.ListenAndServe(":8080", r)
}
