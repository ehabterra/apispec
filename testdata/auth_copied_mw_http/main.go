// Package main copies a middleware variable before net/http uses it as a
// wrapper: `mux.Handle(p, mw(h))`. A copy is what its source held where it was
// made (#996). Each case is a function of its own with an open sibling route.
package main

import (
	"net/http"
	"os"

	"auth-copied-mw-http/auth"
)

type mw = func(http.Handler) http.Handler

func h(w http.ResponseWriter, r *http.Request) {}

func cond() bool { return os.Getenv("X") != "" }

// --- resolved ---------------------------------------------------------------

func copies(m *http.ServeMux) {
	src := auth.Bearer()
	m.Handle("/direct", src(http.HandlerFunc(h)))
	cp := src
	m.Handle("/copy", cp(http.HandlerFunc(h)))
	cp2 := cp
	m.Handle("/copy2", cp2(http.HandlerFunc(h)))
	var vc = src
	m.Handle("/copy-var", vc(http.HandlerFunc(h)))
	var vt mw = src
	m.Handle("/copy-typed", vt(http.HandlerFunc(h)))
	m.Handle("/copies-open", http.HandlerFunc(h))
}

func openCopy(m *http.ServeMux) {
	open := auth.Log()
	oc := open
	m.Handle("/copy-open", oc(http.HandlerFunc(h)))
	m.Handle("/open-open", open(http.HandlerFunc(h)))
}

func snapshot(m *http.ServeMux) {
	re := auth.Bearer()
	before := re
	re = auth.Log()
	m.Handle("/snap-guarded", before(http.HandlerFunc(h)))
	m.Handle("/snap-open", re(http.HandlerFunc(h)))
	m.Handle("/snap-sibling", http.HandlerFunc(h))
}

func swap(m *http.ServeMux) {
	a, b := auth.Bearer(), auth.Log()
	a, b = b, a
	m.Handle("/swap-open", a(http.HandlerFunc(h)))
	m.Handle("/swap-guarded", b(http.HandlerFunc(h)))
}

func inLiteral(m *http.ServeMux) {
	src := auth.Bearer()
	func() {
		in := src
		m.Handle("/lit-copy", in(http.HandlerFunc(h)))
	}()
	m.Handle("/lit-sibling", http.HandlerFunc(h))
}

type srv struct{ m *http.ServeMux }

func (s *srv) routes() {
	src := auth.Bearer()
	c := src
	s.m.Handle("/method-copy", c(http.HandlerFunc(h)))
	s.m.Handle("/method-sibling", http.HandlerFunc(h))
}

func sameSecurity(m *http.ServeMux) {
	b := auth.Bearer()
	if cond() {
		b = auth.Bearer2()
	}
	cp := b
	m.Handle("/same", cp(http.HandlerFunc(h)))
	m.Handle("/same-sibling", http.HandlerFunc(h))
}

func paramCopy(m *http.ServeMux, p mw) {
	m.Handle("/param-direct", p(http.HandlerFunc(h)))
	c := p
	m.Handle("/param-copy", c(http.HandlerFunc(h)))
	m.Handle("/param-sibling", http.HandlerFunc(h))
}

func rangePerRoute(m *http.ServeMux) {
	src := auth.Bearer()
	for _, w := range []mw{auth.Log(), src} {
		m.Handle("/range-lit", w(http.HandlerFunc(h)))
	}
	list := []mw{auth.Log(), src}
	for _, w := range list {
		m.Handle("/range-var", w(http.HandlerFunc(h)))
	}
	logs := []mw{auth.Log(), auth.Log2()}
	for _, w := range logs {
		m.Handle("/range-open", w(http.HandlerFunc(h)))
	}
	m.Handle("/range-sibling", http.HandlerFunc(h))
}

// --- cannot be read: reported ------------------------------------------------

func branch(m *http.ServeMux) {
	src := auth.Bearer()
	br := auth.Log()
	if cond() {
		br = src
	}
	cp := br
	m.Handle("/u-branch", cp(http.HandlerFunc(h)))
	m.Handle("/u-branch-sibling", http.HandlerFunc(h))
}

func heldList(m *http.ServeMux, list []mw) {
	for _, w := range list {
		m.Handle("/u-held", w(http.HandlerFunc(h)))
	}
	m.Handle("/u-held-sibling", http.HandlerFunc(h))
}

func index(m *http.ServeMux) {
	list := []mw{auth.Bearer()}
	ix := list[0]
	m.Handle("/u-index", ix(http.HandlerFunc(h)))
	m.Handle("/u-index-sibling", http.HandlerFunc(h))
}

func cycle(m *http.ServeMux) {
	a, b := auth.Log(), auth.Log()
	for i := 0; i < 2; i++ {
		a = b
		b = a
	}
	m.Handle("/u-cycle", a(http.HandlerFunc(h)))
	m.Handle("/u-cycle-sibling", http.HandlerFunc(h))
}

func main() {
	m := http.NewServeMux()
	copies(m)
	openCopy(m)
	snapshot(m)
	swap(m)
	inLiteral(m)
	(&srv{m}).routes()
	sameSecurity(m)
	paramCopy(m, auth.Bearer())
	rangePerRoute(m)
	branch(m)
	heldList(m, nil)
	index(m)
	cycle(m)
	_ = http.ListenAndServe(":8080", m)
}
