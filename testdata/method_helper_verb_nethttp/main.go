// Fixture: the method helpers of method_helper_verb_chi on net/http, whose
// verb is part of the pattern text (issue #850):
//
//	func (s *srv) one(p string, h http.HandlerFunc) { s.mux.HandleFunc("GET "+p, h) }
package main

import (
	"encoding/json"
	"net/http"
	"os"
)

type srv struct{ mux *http.ServeMux }

const getPrefix = "GET "

// one writes the verb in front of the caller's path.
func (s *srv) one(p string, h http.HandlerFunc) { s.mux.HandleFunc("GET "+p, h) }

// local does so through a variable.
func (s *srv) local(p string, h http.HandlerFunc) {
	full := "PUT " + p
	s.mux.HandleFunc(full, h)
}

// named writes it as a constant.
func (s *srv) named(p string, h http.HandlerFunc) { s.mux.HandleFunc(getPrefix+p, h) }

// outer reaches the mux through one, so the verb is two calls away.
func (s *srv) outer(p string, h http.HandlerFunc) { s.one(p, h) }

// two registers a second route beside the caller's.
func (s *srv) two(p string, h http.HandlerFunc) {
	s.mux.HandleFunc("GET "+p, h)
	s.mux.HandleFunc("GET "+p+"/get", get)
}

// attach takes a handler value.
func (s *srv) attach(p string, h http.Handler) {
	s.mux.Handle("GET "+p, h)
	s.mux.HandleFunc("GET "+p+"/get", get)
}

// pair registers two verbs on one path.
func (s *srv) pair(p string, read, remove http.HandlerFunc) {
	s.mux.HandleFunc("GET "+p, read)
	s.mux.HandleFunc("DELETE "+p, remove)
}

// branch registers one verb or the other.
func (s *srv) branch(p string, h http.HandlerFunc, write bool) {
	if write {
		s.mux.HandleFunc("POST "+p, h)
	} else {
		s.mux.HandleFunc("GET "+p, h)
	}
}

// whole forwards a pattern its caller writes the verb in.
func (s *srv) whole(pattern string, h http.HandlerFunc) { s.mux.HandleFunc(pattern, h) }

// Get is named for a verb it does not register.
func (s *srv) Get(p string, h http.HandlerFunc) { s.mux.HandleFunc("POST "+p, h) }

// Delete is named for the verb, and the pattern it registers names none.
func (s *srv) Delete(p string, h http.HandlerFunc) { s.mux.HandleFunc(p, h) }

// Trace is named for the verb it writes, one that no operation documents.
func (s *srv) Trace(p string, h http.HandlerFunc) { s.mux.HandleFunc("TRACE "+p, h) }

// crossed is a router whose verb methods share a helper that registers OPTIONS
// beside the caller's verb, so the handler reaches the mux through two calls.
type crossed struct{ mux *http.ServeMux }

func (a *crossed) Get(p string, h http.HandlerFunc)  { a.handle("GET", p, h) }
func (a *crossed) Post(p string, h http.HandlerFunc) { a.handle("POST", p, h) }
func (a *crossed) handle(m, p string, h http.HandlerFunc) {
	a.mux.HandleFunc(m+" "+p, h)
	a.mux.HandleFunc("OPTIONS "+p, cors)
}

// adapted converts or wraps its parameter in the registration itself, or hands
// it on wrapped. None of these routes serves A, the one type with a ServeHTTP.
type adapted struct{ mux *http.ServeMux }

func (a *adapted) convert(p string, h http.HandlerFunc) {
	a.mux.Handle("POST "+p, http.HandlerFunc(h))
	a.mux.HandleFunc("OPTIONS "+p, cors)
}

func (a *adapted) convertIn(p string, h http.HandlerFunc) {
	a.mux.Handle("POST "+p, around(http.HandlerFunc(h)))
	a.mux.HandleFunc("OPTIONS "+p, cors)
}

func (a *adapted) wrap(p string, h http.Handler) {
	a.mux.Handle("POST "+p, around(h))
	a.mux.HandleFunc("OPTIONS "+p, cors)
}

func (a *adapted) wrapFunc(p string, h http.HandlerFunc) {
	a.mux.HandleFunc("POST "+p, wrapped(h))
	a.mux.HandleFunc("OPTIONS "+p, cors)
}

func (a *adapted) wrapOn(p string, h http.HandlerFunc) {
	(&crossed{mux: a.mux}).handle("POST", p, wrapped(h))
}

// each registers what it is handed through a range variable of the parameter's
// name.
func (a *adapted) each(p string, h ...http.HandlerFunc) {
	for _, h := range h {
		a.mux.HandleFunc("POST "+p, h)
	}
}

// plainEach is adapted.each as a function.
func plainEach(mux *http.ServeMux, p string, h ...http.HandlerFunc) {
	for _, h := range h {
		mux.HandleFunc("POST "+p, h)
	}
}

// plainTwo always resolved.
func plainTwo(mux *http.ServeMux, p string, h http.HandlerFunc) {
	mux.HandleFunc("GET "+p, h)
	mux.HandleFunc("GET "+p+"/get", get)
}

type Got struct {
	Got string `json:"got"`
}

type Out struct {
	Out string `json:"out"`
}

type In struct {
	Name string `json:"name"`
}

type Item struct {
	ID int `json:"id"`
}

type A struct{}

func (A) ServeHTTP(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(Out{}) }

func get(w http.ResponseWriter, r *http.Request)  { _ = json.NewEncoder(w).Encode(Got{}) }
func item(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(Item{}) }

func cors(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }

func wrapped(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r) }
}

func around(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { next.ServeHTTP(w, r) })
}

// create reads a request body as well.
func create(w http.ResponseWriter, r *http.Request) {
	var in In
	_ = json.NewDecoder(r.Body).Decode(&in)
	_ = json.NewEncoder(w).Encode(Item{})
}

// dispatch serves two verbs from one registration.
func dispatch(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(Got{})
	case http.MethodPut:
		_ = json.NewEncoder(w).Encode(Item{})
	}
}

func main() {
	mux := http.NewServeMux()
	s := &srv{mux: mux}
	s.one("/one", item)
	s.one("/one/{id}", get)
	s.local("/local", item)
	s.named("/constant", item)
	s.outer("/outer", item)
	s.two("/two", item)
	s.attach("/m", A{})
	s.pair("/pair", get, item)
	s.branch("/branch", item, os.Getenv("WRITE") != "")
	s.whole("PATCH /whole/{rest...}", item)
	s.whole("/dispatch", dispatch)
	s.Get("/named", item)
	s.Delete("/delete", item)
	s.Trace("/trace", item)

	c := &crossed{mux: mux}
	c.Get("/crossed/a", get)
	c.Post("/crossed/b", create)

	ad := &adapted{mux: mux}
	ad.convert("/adapted/convert", create)
	ad.convert("/adapted/convert/get", get)
	ad.convertIn("/adapted/convert-in", create)
	ad.convertIn("/adapted/convert-in/get", get)
	ad.wrap("/adapted/wrap", http.HandlerFunc(create))
	ad.wrap("/adapted/wrap/get", http.HandlerFunc(get))
	ad.wrapFunc("/adapted/wrap-func", create)
	ad.wrapFunc("/adapted/wrap-func/get", get)
	ad.wrapOn("/adapted/wrap-on", create)
	ad.wrapOn("/adapted/wrap-on/get", get)
	ad.each("/adapted/each", create)
	plainEach(mux, "/plain/each", create)
	mux.HandleFunc("POST /direct/wrapped", wrapped(create))
	mux.HandleFunc("POST /direct/wrapped/get", wrapped(get))

	plainTwo(mux, "/plain/two", item)
	_ = http.ListenAndServe(":8080", mux)
}
