// Fixture for issue #697: a helper mounting a factory's router at its own
// prefix PARAMETER, called from more than one site.
//
//	/a/own, /b/own     MountAt(r, "/a"), MountAt(r, "/b"): each call site's
//	                   Mount binds its own prefix; no copy is left that binds
//	                   none, so there is no /{at}/own
//	/sa/owna           SubAt and SubBaseAt share the parameter name `prefix`
//	/sb/ownb             and both mount on one router: neither reads the
//	/sc/owna             other's call, so there is no /sa/ownb or /sb/owna
//	/one/own           a helper called once
//	/e/own             a call site whose prefix is known beside one whose
//	/{dyn}/own           prefix is read at runtime: the placeholder stays,
//	                     once, and does not swallow the known site
//	/fa/own, /fb/own   the helper reached through two forwarding functions,
//	                     each passing its own prefix
//	/lit/own           a forwarding function passing a literal for a
//	                     parameter its own `at` shares the name of: the
//	                     helper reads the literal, never /wrong
//	/ga/own, /gb/own   the helper reached through ONE forwarding function
//	                     invoked twice: each invocation binds its own
//	                     prefix, and there is no /{pre}/own (issue #753)
//	/ka/own            the same, invoked with a literal and with a value
//	/{kp}/own            read at runtime: the placeholder stays, once
//	/ha/own, /hb/own   the helper reached through two forwarding levels,
//	                     the outer invoked twice: no placeholder, and
//	                     neither invocation reads the other's prefix
//	/ma/own, /mb/own   the helper called directly and through a forwarding
//	                     function: the direct site's copy binds its own
//	                     prefix, and there is no /{mx}/own (issue #753)
//	/mc/own, /md/own,  the same, the direct call between two invocations of
//	/me/own              a forwarding function passing its own prefix
//	/dc/own, /dd/own,  MountRet called from two sites, the first caller
//	/dc/dmore            registering on the router it returns; MountRetInl
//	/ic/own, /id/own,    the same with the result used inline (issue #756)
//	/ic/imore
package main

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }

func base() chi.Router { b := chi.NewRouter(); b.Get("/own", h); return b }

func baseA() chi.Router { b := chi.NewRouter(); b.Get("/owna", h); return b }
func baseB() chi.Router { b := chi.NewRouter(); b.Get("/ownb", h); return b }

// MountAt is called from two sites on one router.
func MountAt(parent chi.Router, at string) chi.Router {
	s := base()
	parent.Mount(at, s)
	return s
}

// SubAt and SubBaseAt name their prefix parameter alike.
func SubAt(parent chi.Router, prefix string) chi.Router {
	s := baseA()
	parent.Mount(prefix, s)
	return s
}

func SubBaseAt(parent chi.Router, prefix string) chi.Router {
	s := baseB()
	parent.Mount(prefix, s)
	return s
}

// MountOnce has a single call site.
func MountOnce(parent chi.Router, at string) chi.Router {
	s := base()
	parent.Mount(at, s)
	return s
}

// MountEnv is called with a literal and with a value read at runtime.
func MountEnv(parent chi.Router, dyn string) chi.Router {
	s := base()
	parent.Mount(dyn, s)
	return s
}

// MountFwd is reached through viaFwd, which forwards its own prefix.
func MountFwd(parent chi.Router, at string) chi.Router {
	s := base()
	parent.Mount(at, s)
	return s
}

func viaFwdA(p chi.Router) { MountFwd(p, "/fa") }
func viaFwdB(p chi.Router) { MountFwd(p, "/fb") }

// MountLit is reached through viaLit, whose own `at` is not what it passes.
func MountLit(parent chi.Router, at string) chi.Router {
	s := base()
	parent.Mount(at, s)
	return s
}

func viaLit(p chi.Router, at string) { _ = at; MountLit(p, "/lit") }

// MountPre is reached through one forwarding call site, viaPre, which main
// invokes twice: one Mount copy per invocation.
func MountPre(parent chi.Router, pre string) chi.Router {
	s := base()
	parent.Mount(pre, s)
	return s
}

func viaPre(p chi.Router, pre string) { MountPre(p, pre) }

// MountKeep is reached through viaKeep, invoked with a literal and with a
// value read at runtime.
func MountKeep(parent chi.Router, kp string) chi.Router {
	s := base()
	parent.Mount(kp, s)
	return s
}

func viaKeep(p chi.Router, v string) { MountKeep(p, v) }

// MountTwo is reached through viaOuter -> viaInner, the outer invoked twice.
func MountTwo(parent chi.Router, at string) chi.Router {
	s := base()
	parent.Mount(at, s)
	return s
}

func viaInner(q chi.Router, in string)  { MountTwo(q, in) }
func viaOuter(p chi.Router, out string) { viaInner(p, out) }

// MountMix is called directly and through viaMix, which passes a literal.
func MountMix(parent chi.Router, mx string) chi.Router {
	s := base()
	parent.Mount(mx, s)
	return s
}

func viaMix(p chi.Router) { MountMix(p, "/mb") }

func viaMixP(p chi.Router, v string) { MountMix(p, v) }

// MountRet is called from two sites on one router, and the first site's
// caller adds routes to the router it returns; MountRetInl the same, with
// the result used inline.
func MountRet(parent chi.Router, at string) chi.Router {
	s := base()
	parent.Mount(at, s)
	return s
}

func MountRetInl(parent chi.Router, at string) chi.Router {
	s := base()
	parent.Mount(at, s)
	return s
}

func main() {
	r := chi.NewRouter()
	MountAt(r, "/a")
	MountAt(r, "/b")

	v := chi.NewRouter()
	SubAt(v, "/sa")
	SubBaseAt(v, "/sb")
	SubAt(v, "/sc")

	o := chi.NewRouter()
	MountOnce(o, "/one")

	e := chi.NewRouter()
	MountEnv(e, "/e")
	MountEnv(e, os.Getenv("PREFIX"))

	f := chi.NewRouter()
	viaFwdA(f)
	viaFwdB(f)

	l := chi.NewRouter()
	viaLit(l, "/wrong")

	g := chi.NewRouter()
	viaPre(g, "/ga")
	viaPre(g, "/gb")

	k := chi.NewRouter()
	viaKeep(k, "/ka")
	viaKeep(k, os.Getenv("KEEP"))

	w := chi.NewRouter()
	viaOuter(w, "/ha")
	viaOuter(w, "/hb")

	x := chi.NewRouter()
	MountMix(x, "/ma")
	viaMix(x)

	y := chi.NewRouter()
	viaMixP(y, "/mc")
	MountMix(y, "/md")
	viaMixP(y, "/me")

	d := chi.NewRouter()
	dc := MountRet(d, "/dc")
	dc.Get("/dmore", h)
	MountRet(d, "/dd")
	MountRetInl(d, "/ic").Get("/imore", h)
	MountRetInl(d, "/id")

	r.Mount("/", v)
	r.Mount("/", o)
	r.Mount("/", e)
	r.Mount("/", f)
	r.Mount("/", l)
	r.Mount("/", g)
	r.Mount("/", k)
	r.Mount("/", w)
	r.Mount("/", x)
	r.Mount("/", y)
	r.Mount("/", d)
	_ = http.ListenAndServe(":8080", r)
}
