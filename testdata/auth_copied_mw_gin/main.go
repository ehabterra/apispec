// Package main copies a middleware variable before it is used. A copy is what
// its source held WHERE it was made: `cp := src` reads src at that statement,
// and a later write to either is not part of it (#996). Each case is a
// function of its own with an open sibling route, since two routers in one
// function share a Use. The first group below resolves; the second cannot be
// read and must be reported, never left silently open.
package main

import (
	"os"

	"auth-copied-mw-gin/auth"

	"github.com/gin-gonic/gin"
)

func h(c *gin.Context) { c.String(200, "ok") }

func cond() bool { return os.Getenv("X") != "" }

// --- resolved ---------------------------------------------------------------

// A copy, a copy of a copy, and the written forms of a copy.
func copies(r *gin.Engine) {
	src := auth.Bearer()
	r.GET("/direct", src, h)
	cp := src
	r.GET("/copy", cp, h)
	cp2 := cp
	r.GET("/copy2", cp2, h)
	var vc = src
	r.GET("/copy-var", vc, h)
	var vt gin.HandlerFunc = src
	r.GET("/copy-typed", vt, h)
	pc := (src)
	r.GET("/copy-paren", pc, h)
	conv := gin.HandlerFunc(src)
	r.GET("/copy-conv", conv, h)
	convCall := gin.HandlerFunc(auth.Bearer())
	r.GET("/copy-conv-call", convCall, h)
	r.GET("/copies-open", h)
}

// A copy of a middleware that guards nothing is open, and is not reported.
func openCopy(r *gin.Engine) {
	open := auth.Log()
	oc := open
	r.GET("/copy-open", oc, h)
	r.GET("/open-open", open, h)
}

// A copy is read where it was made: a later write to the source is not part of
// it, and a later write to the copy is not part of the source.
func snapshot(r *gin.Engine) {
	re := auth.Bearer()
	before := re
	re = auth.Log()
	r.GET("/snap-guarded", before, h)
	r.GET("/snap-open", re, h)
	r.GET("/snap-sibling", h)
}

// `a, b = b, a` reads both before it writes either.
func swap(r *gin.Engine) {
	a, b := auth.Bearer(), auth.Log()
	a, b = b, a
	r.GET("/swap-open", a, h)
	r.GET("/swap-guarded", b, h)
}

// A list written in the same statement as another value for the variable in it
// holds the variable's old value.
func listBeforeSwap(r *gin.Engine) {
	mw := auth.Bearer()
	list, mw := []gin.HandlerFunc{mw}, auth.Log()
	g := r.Group("/list-guarded")
	for _, m := range list {
		g.Use(m)
	}
	g.GET("/x", h)
	r.GET("/list-guarded-sibling", mw, h)
}

func listBeforeSwapOpen(r *gin.Engine) {
	mw := auth.Log()
	list, mw := []gin.HandlerFunc{mw}, auth.Bearer()
	g := r.Group("/list-open")
	for _, m := range list {
		g.Use(m) // @list-open
	}
	g.GET("/x", h)
	r.GET("/list-other", mw, h)
	r.GET("/list-open-sibling", h)
}

// A mapping on the name of named decides it, so it decides what named was copied
// into: a copy, a copy of that, and an element of a list. A copy that may hold
// something else is not decided by it.
func namedSource(r *gin.Engine) {
	base := auth.Log()
	named := base
	cn := named
	cn2 := cn
	ce := named
	if cond() {
		ce = auth.Log2()
	}
	r.GET("/name-source", named, h)
	r.GET("/name-copy", cn, h)
	r.GET("/name-copy2", cn2, h)
	r.GET("/name-either", ce, h)
	r.GET("/name-sibling", h)
	g := r.Group("/name-list")
	for _, m := range []gin.HandlerFunc{named} {
		g.Use(m) // @name-list
	}
	g.GET("/x", h)
}

// A copy made inside a function literal, and one in a method.
func inLiteral(r *gin.Engine) {
	src := auth.Bearer()
	func() {
		in := src
		r.GET("/lit-copy", in, h)
	}()
	r.GET("/lit-sibling", h)
}

type srv struct{ r *gin.Engine }

func (s *srv) routes() {
	src := auth.Bearer()
	c := src
	s.r.GET("/method-copy", c, h)
	s.r.GET("/method-sibling", h)
}

// Two values with one security are that security.
func sameSecurity(r *gin.Engine) {
	b := auth.Bearer()
	if cond() {
		b = auth.Bearer2()
	}
	cp := b
	r.GET("/same", cp, h)
	r.GET("/same-sibling", h)
}

// The copy is a middleware that guards, held where it is copied from.
func groupAndUse(r *gin.Engine) {
	src := auth.Bearer()
	cp := src
	g := r.Group("/grp", cp)
	g.GET("/x", h)
	r.GET("/grp-sibling", h)
}

func useCopy(r *gin.Engine) {
	src := auth.Bearer()
	cp := src
	g := r.Group("/use")
	g.Use(cp)
	g.GET("/x", h)
	r.GET("/use-sibling", h)
}

// A parameter copied is the parameter used: nothing says what it is.
func paramCopy(r *gin.Engine, p gin.HandlerFunc) {
	r.GET("/param-direct", p, h)
	mw := p
	r.GET("/param-copy", mw, h)
	r.GET("/param-sibling", h)
}

// A list written out in the function, in the clause or in a variable nothing
// changes in between: a per-route middleware takes any element, so it is
// reported when one may guard.
func rangePerRoute(r *gin.Engine) {
	src := auth.Bearer()
	for _, m := range []gin.HandlerFunc{auth.Log(), src} {
		r.GET("/range-lit", m, h)
	}
	list := []gin.HandlerFunc{auth.Log(), src}
	for _, m := range list {
		r.GET("/range-var", m, h)
	}
	logs := []gin.HandlerFunc{auth.Log(), auth.Log2()}
	for _, m := range logs {
		r.GET("/range-open", m, h)
	}
	r.GET("/range-sibling", h)
}

// `Use` directly in the loop applies every element.
func useRange(r *gin.Engine) {
	src := auth.Bearer()
	list := []gin.HandlerFunc{auth.Log(), src}
	g := r.Group("/guse")
	for _, m := range list {
		g.Use(m)
	}
	g.GET("/all", h)
	r.GET("/guse-sibling", h)
}

func useRangeLit(r *gin.Engine) {
	g := r.Group("/guse-lit")
	for _, m := range []gin.HandlerFunc{auth.Log(), auth.Bearer()} {
		g.Use(m)
	}
	g.GET("/all", h)
	r.GET("/guse-lit-sibling", h)
}

// Nothing to guard: the loop applies only what holds no guard.
func useRangeOpen(r *gin.Engine) {
	g := r.Group("/guse-open")
	for _, m := range []gin.HandlerFunc{auth.Log(), auth.Log2()} {
		g.Use(m) // @guse-open
	}
	g.GET("/all", h)
}

// --- cannot be read: reported ------------------------------------------------

// Two values that document different security.
func branch(r *gin.Engine) {
	src := auth.Bearer()
	br := auth.Log()
	if cond() {
		br = src
	}
	cp := br
	r.GET("/u-branch", cp, h)
	r.GET("/u-branch-sibling", h)
}

// A conditional `Use` in a loop may apply none of them.
func useConditional(r *gin.Engine) {
	list := []gin.HandlerFunc{auth.Log(), auth.Bearer()}
	g := r.Group("/u-cond")
	for _, m := range list {
		if cond() {
			g.Use(m) // @u-cond
		}
	}
	g.GET("/x", h)
	r.GET("/u-cond-sibling", h)
}

// A loop that stops early applies only the first ones.
func useBreak(r *gin.Engine) {
	list := []gin.HandlerFunc{auth.Log(), auth.Bearer()}
	g := r.Group("/u-break")
	for _, m := range list {
		g.Use(m) // @u-break
		if cond() {
			break
		}
	}
	g.GET("/x", h)
	r.GET("/u-break-sibling", h)
}

// An element of a list nothing shows, an index, a map read, a list that
// changes before the loop, and a call that names a list.
func heldList(r *gin.Engine, list []gin.HandlerFunc) {
	for _, m := range list {
		r.GET("/u-held", m, h)
	}
	r.GET("/u-held-sibling", h)
}

func index(r *gin.Engine) {
	list := []gin.HandlerFunc{auth.Bearer()}
	ix := list[0]
	r.GET("/u-index", ix, h)
	mp := map[string]gin.HandlerFunc{"a": auth.Bearer()}
	mv := mp["a"]
	r.GET("/u-map", mv, h)
	r.GET("/u-index-sibling", h)
}

func changedList(r *gin.Engine) {
	list := []gin.HandlerFunc{auth.Log()}
	list = append(list, auth.Bearer())
	for _, m := range list {
		r.GET("/u-changed", m, h)
	}
	r.GET("/u-changed-sibling", h)
}

func bearers() []gin.HandlerFunc { return []gin.HandlerFunc{auth.Bearer()} }

func calledList(r *gin.Engine) {
	for _, m := range bearers() {
		r.GET("/u-called", m, h)
	}
	r.GET("/u-called-sibling", h)
}

// --- lists changed in place, and lists spread into Use ---------------------------

// A list stored into after it was written is not what it was written with: in
// place, through a helper, or through an alias. Read as first written, the first
// would document a guard that is not there and the second leave one unreported.
func storedGuard(r *gin.Engine) {
	g := r.Group("/l-store")
	l := []gin.HandlerFunc{auth.Log()}
	l[0] = auth.Bearer()
	for _, m := range l {
		g.Use(m) // @l-store
	}
	g.GET("/x", h)
	r.GET("/l-store-sibling", h)
}

func storedOpen(r *gin.Engine) {
	g := r.Group("/l-store-open")
	l := []gin.HandlerFunc{auth.Bearer()}
	l[0] = auth.Log()
	for _, m := range l {
		g.Use(m) // @l-store-open
	}
	g.GET("/x", h)
	r.GET("/l-store-open-sibling", h)
}

func fill(l []gin.HandlerFunc) { l[0] = auth.Bearer() }

func storedByHelper(r *gin.Engine) {
	g := r.Group("/l-fill")
	l := []gin.HandlerFunc{auth.Log()}
	fill(l)
	for _, m := range l {
		g.Use(m) // @l-fill
	}
	g.GET("/x", h)
	r.GET("/l-fill-sibling", h)
}

func storedByAlias(r *gin.Engine) {
	g := r.Group("/l-alias")
	l := []gin.HandlerFunc{auth.Log()}
	l2 := l
	l2[0] = auth.Bearer()
	for _, m := range l {
		g.Use(m) // @l-alias
	}
	g.GET("/x", h)
	r.GET("/l-alias-sibling", h)
}

func storedPerRoute(r *gin.Engine) {
	l := []gin.HandlerFunc{auth.Log()}
	l[0] = auth.Bearer()
	for _, m := range l {
		r.GET("/l-store-route", m, h)
	}
	r.GET("/l-store-route-sibling", h)
}

// A list that is not changed is still read: an unchanged one stays guarded.
func unchangedList(r *gin.Engine) {
	g := r.Group("/l-same")
	l := []gin.HandlerFunc{auth.Log(), auth.Bearer()}
	for _, m := range l {
		g.Use(m)
	}
	g.GET("/x", h)
	r.GET("/l-same-sibling", h)
}

// A list of middleware that guards nothing, ranged over into Use: ordinary code, and
// nothing to report with the default config.
func spreadStd(r *gin.Engine) {
	std := []gin.HandlerFunc{gin.Logger(), gin.Recovery()}
	g := r.Group("/sp-std")
	for _, m := range std {
		g.Use(m) // @sp-std
	}
	g.GET("/x", h)
	r.GET("/sp-std-sibling", h)
}

// Appended to on one path: the extra element is possible, and guards nothing.
func spreadAppended(r *gin.Engine) {
	std := []gin.HandlerFunc{gin.Logger()}
	if cond() {
		std = append(std, gin.Recovery())
	}
	g := r.Group("/sp-app")
	for _, m := range std {
		g.Use(m) // @sp-app
	}
	g.GET("/x", h)
	r.GET("/sp-app-sibling", h)
}

// A listed that holds a guard applies it.
func spreadAuth(r *gin.Engine) {
	std := []gin.HandlerFunc{gin.Logger(), auth.Bearer()}
	g := r.Group("/sp-auth")
	for _, m := range std {
		g.Use(m) // @sp-auth
	}
	g.GET("/x", h)
	r.GET("/sp-auth-sibling", h)
}

// A guard added on one path may or may not be there: reported, not guessed.
func spreadAuthMaybe(r *gin.Engine) {
	std := []gin.HandlerFunc{gin.Logger()}
	if cond() {
		std = append(std, auth.Bearer())
	}
	g := r.Group("/sp-maybe")
	for _, m := range std {
		g.Use(m) // @sp-maybe
	}
	g.GET("/x", h)
	r.GET("/sp-maybe-sibling", h)
}

// Each is the other's value, in a loop: no value ever starts it.
func cycle(r *gin.Engine) {
	a, b := auth.Log(), auth.Log()
	for i := 0; i < 2; i++ {
		a = b
		b = a
	}
	r.GET("/u-cycle", a, h)
	r.GET("/u-cycle-sibling", h)
}

// --- used as they are: unchanged ----------------------------------------------

type deps struct{ mw gin.HandlerFunc }

var pkgMW = auth.Bearer()

// A field, a package variable and a parameter used directly, and copies of
// them, are read as they always were. What they hold is not read at all (#1044).
func direct(r *gin.Engine) {
	d := deps{mw: auth.Bearer()}
	r.GET("/field-direct", d.mw, h)
	dm := d.mw
	r.GET("/field-copy", dm, h)
	r.GET("/pkgvar", pkgMW, h)
	pk := pkgMW
	r.GET("/pkgvar-copy", pk, h)
	r.GET("/direct-sibling", h)
}

// A plain local behaves as it did, and a logger held in one is open.
func plain(r *gin.Engine) {
	g := auth.Bearer()
	r.GET("/plain-guarded", g, h)
	l := auth.Log()
	r.GET("/plain-open", l, h)
}

func main() {
	r := gin.New()
	copies(r)
	openCopy(r)
	snapshot(r)
	swap(r)
	listBeforeSwap(r)
	listBeforeSwapOpen(r)
	namedSource(r)
	inLiteral(r)
	(&srv{r}).routes()
	sameSecurity(r)
	groupAndUse(r)
	useCopy(r)
	paramCopy(r, auth.Bearer())
	rangePerRoute(r)
	useRange(r)
	useRangeLit(r)
	useRangeOpen(r)
	branch(r)
	useConditional(r)
	useBreak(r)
	heldList(r, nil)
	index(r)
	changedList(r)
	storedGuard(r)
	storedOpen(r)
	storedByHelper(r)
	storedByAlias(r)
	storedPerRoute(r)
	unchangedList(r)
	spreadStd(r)
	spreadAppended(r)
	spreadAuth(r)
	spreadAuthMaybe(r)
	calledList(r)
	cycle(r)
	direct(r)
	plain(r)
	_ = r.Run()
}
