// Fixture: methods of a project type that pass their path and handler
// parameters on to chi with a verb they fix themselves (issue #850):
//
//	func (s *srv) one(p string, f http.HandlerFunc) { s.r.Get(p, f) }
//
// Such a method was taken for a house router whose verb nobody named, so its
// routes fell to the POST default, and a method registering several routes was
// reduced to the first of them. The route lost that way left its response body
// on the one that stayed.
//
// The plain functions and the methods named for their verb are the controls:
// the same code in those shapes always resolved.
package main

import (
	"encoding/json"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"

	"method-helper-verb-chi/kit"
)

type srv struct{ r chi.Router }

const verbPatch = "PATCH"

// one registers one route; the verb is the name of the call.
func (s *srv) one(p string, f http.HandlerFunc) { s.r.Get(p, f) }

// constant and project name the verb in an argument: the library's constant
// and one this project declares.
func (s *srv) constant(p string, f http.HandlerFunc) { s.r.MethodFunc(http.MethodPut, p, f) }
func (s *srv) project(p string, f http.HandlerFunc)  { s.r.MethodFunc(verbPatch, p, f) }

// outer reaches chi through one, so the verb is two calls away.
func (s *srv) outer(p string, f http.HandlerFunc) { s.one(p, f) }

// two registers a second route beside the caller's.
func (s *srv) two(p string, f http.HandlerFunc) {
	s.r.Get(p, f)
	s.r.Get(p+"/get", get)
}

// own writes its own route first, so the caller's is not the first call.
func (s *srv) own(p string, f http.HandlerFunc) {
	s.r.Get(p+"/own", get)
	s.r.Delete(p, f)
}

// attach takes a handler value; the verb is a literal argument.
func (s *srv) attach(p string, h http.Handler) {
	s.r.Method("GET", p, h)
	s.r.Get(p+"/get", get)
}

// pair registers two verbs on one path.
func (s *srv) pair(p string, read, remove http.HandlerFunc) {
	s.r.Get(p, read)
	s.r.Delete(p, remove)
}

// branch registers one verb or the other.
func (s *srv) branch(p string, f http.HandlerFunc, write bool) {
	if write {
		s.r.Post(p, f)
	} else {
		s.r.Get(p, f)
	}
}

// same registers one route whichever branch runs.
func (s *srv) same(p string, f http.HandlerFunc, quiet bool) {
	if quiet {
		s.r.Put(p, f)
	} else {
		s.r.With(logged).Put(p, f)
	}
}

// nested registers its second route inside a closure.
func (s *srv) nested(p string, f http.HandlerFunc) {
	s.r.Get(p, f)
	s.r.Route(p+"/sub", func(r chi.Router) {
		r.Get("/leaf", get)
	})
}

// helper and method register their second route in another function, in
// another package.
func (s *srv) helper(p string, f http.HandlerFunc) {
	s.r.Get(p, f)
	kit.RegisterReady(s.r)
}

func (s *srv) method(p string, f http.HandlerFunc) {
	(&kit.Kit{R: s.r}).Health()
	s.r.Get(p, f)
}

// stacked reaches its routes through a method that registers two.
func (s *srv) stacked(p string, f http.HandlerFunc) { s.two(p, f) }

// runtime names a verb nobody can read.
func (s *srv) runtime(p string, f http.HandlerFunc) {
	m := os.Getenv("VERB")
	s.r.MethodFunc(m, p, f)
}

// mixed registers a verb nobody can read in one branch and PUT in the other,
// on the same path with the same handler.
func (s *srv) mixed(p string, f http.HandlerFunc) {
	if m := os.Getenv("VERB"); m != "" {
		s.r.MethodFunc(m, p, f)
	} else {
		s.r.Put(p, f)
	}
}

// Get is named for a verb it does not register.
func (s *srv) Get(p string, f http.HandlerFunc) { s.r.Post(p, f) }

// Delete is named for the verb it registers.
func (s *srv) Delete(p string, f http.HandlerFunc) { s.r.Delete(p, f) }

// Methods forwards the verbs its caller names.
func (s *srv) Methods(verbs, p string, f http.HandlerFunc) { s.r.MethodFunc(verbs, p, f) }

// every registers all verbs.
func (s *srv) every(p string, f http.HandlerFunc) { s.r.HandleFunc(p, f) }

// suffixed writes fixed text after the path.
func (s *srv) suffixed(p string, f http.HandlerFunc) { s.r.Get(p+"/a", f) }

// api embeds srv, so it calls the methods above as its own.
type api struct{ *srv }

// promoted reaches chi through a promoted method.
func (a *api) promoted(p string, f http.HandlerFunc) { a.one(p, f) }

// slashed is a router whose verb methods share a helper that registers two
// routes, so the handler reaches chi through two calls.
type slashed struct{ r chi.Router }

func (a *slashed) Get(p string, h http.HandlerFunc)  { a.handle("GET", p, h) }
func (a *slashed) Post(p string, h http.HandlerFunc) { a.handle("POST", p, h) }
func (a *slashed) handle(m, p string, h http.HandlerFunc) {
	a.r.Method(m, p, h)
	a.r.Method(m, p+"/", h)
}

// crossed registers OPTIONS beside the caller's verb. Post names its handler
// like a function of this package, which is not the handler it is passed.
type crossed struct{ r chi.Router }

func (a *crossed) Get(p string, h http.HandlerFunc)       { a.handle("GET", p, h) }
func (a *crossed) Post(p string, create http.HandlerFunc) { a.handle("POST", p, create) }
func (a *crossed) Put(p string, h http.Handler)           { a.value("PUT", p, h) }
func (a *crossed) Patch(p string, h http.HandlerFunc)     { a.handle("PATCH", p, wrapped(h)) }
func (a *crossed) Delete(p string, h http.HandlerFunc)    { a.inside("DELETE", p, h) }
func (a *crossed) handle(m, p string, h http.HandlerFunc) {
	a.r.Method(m, p, h)
	a.r.Method("OPTIONS", p, http.HandlerFunc(cors))
}

// value takes a handler value, which a converted function is too.
func (a *crossed) value(m, p string, h http.Handler) {
	a.r.Method(m, p, h)
	a.r.Method("OPTIONS", p, http.HandlerFunc(cors))
}

// inside applies the middleware where it registers.
func (a *crossed) inside(m, p string, h http.HandlerFunc) {
	a.r.Method(m, p, wrapped(h))
	a.r.Method("OPTIONS", p, http.HandlerFunc(cors))
}

// adapted converts or wraps its parameter in the registration itself. A is the
// one type of this package with a ServeHTTP, and none of these routes serves it.
type adapted struct {
	r        chi.Router
	fallback http.HandlerFunc
	value    http.Handler
}

func (a *adapted) convert(p string, h http.HandlerFunc) {
	a.r.Method("POST", p, http.HandlerFunc(h))
	a.r.Method("OPTIONS", p, http.HandlerFunc(cors))
}

func (a *adapted) convertIn(p string, h http.HandlerFunc) {
	a.r.Method("POST", p, around(http.HandlerFunc(h)))
	a.r.Method("OPTIONS", p, http.HandlerFunc(cors))
}

func (a *adapted) wrap(p string, h http.Handler) {
	a.r.Method("POST", p, around(h))
	a.r.Method("OPTIONS", p, http.HandlerFunc(cors))
}

// twice converts what a method before it already converted.
func (a *adapted) twice(p string, h http.HandlerFunc) { a.convert(p, http.HandlerFunc(h)) }

// chosen picks its handler at run time and calls it create, like a function it
// does not register.
func (a *adapted) chosen(p string) {
	create := handlers[os.Getenv("HANDLER")]
	a.r.Method("POST", p, http.HandlerFunc(create))
	a.r.Method("OPTIONS", p, http.HandlerFunc(cors))
}

// replaced registers a handler of its own, in a variable named like its
// parameter, converted and as it is.
func (a *adapted) replaced(p string, h http.HandlerFunc) {
	if h := handlers[os.Getenv("HANDLER")]; h != nil {
		a.r.Method("POST", p, http.HandlerFunc(h))
		a.r.Method("PUT", p, h)
	}
}

// replacedOne does the same with a single route.
func (a *adapted) replacedOne(p string, h http.HandlerFunc) {
	if h := handlers[os.Getenv("HANDLER")]; h != nil {
		a.r.Method("POST", p, h)
	}
}

// replacedLate also wraps the parameter, which the variable does not hold.
func (a *adapted) replacedLate(p string, h http.HandlerFunc) {
	h = wrapped(h)
	a.fallback = h
	if h := handlers[os.Getenv("HANDLER")]; h != nil {
		a.r.Method("POST", p, h)
	}
}

// replacedVar, replacedValue and replacedEach hold the parameter in one variable
// of its name and register another, declared by var or by range.
func (a *adapted) replacedVar(p string, h http.HandlerFunc) {
	{
		h := h
		a.fallback = h
	}
	{
		var h http.HandlerFunc = handlers[os.Getenv("HANDLER")]
		a.r.Method("POST", p, http.HandlerFunc(h))
		a.r.Method("PUT", p, h)
	}
}

func (a *adapted) replacedValue(p string, h http.Handler) {
	{
		h := h
		a.value = h
	}
	{
		var h http.Handler = handlers[os.Getenv("HANDLER")]
		a.r.Method("POST", p, h)
	}
}

func (a *adapted) replacedEach(p string, h http.HandlerFunc) {
	{
		h := h
		a.fallback = h
	}
	for _, h := range handlers {
		a.r.Method("POST", p, h)
	}
}

// rewrapped and asserted register what they are handed, through a variable of
// the parameter's name.
func (a *adapted) rewrapped(p string, h http.HandlerFunc) {
	if h := wrapped(h); h != nil {
		a.r.Method("POST", p, h)
	}
}

func (a *adapted) rewrappedTwice(p string, h http.HandlerFunc) {
	if h := wrapped(h); h != nil {
		a.r.Method("POST", p, http.HandlerFunc(h))
		a.r.Method("PUT", p, h)
	}
}

func (a *adapted) rewrappedVar(p string, h http.HandlerFunc) {
	{
		var h = wrapped(h)
		a.r.Method("POST", p, http.HandlerFunc(h))
		a.r.Method("PUT", p, h)
	}
}

func (a *adapted) rewrappedValue(p string, h http.Handler) {
	{
		var h http.Handler = around(h)
		a.r.Method("POST", p, h)
	}
}

func (a *adapted) asserted(p string, h any) {
	switch h := h.(type) {
	case http.HandlerFunc:
		a.r.Method("POST", p, h)
	}
}

// plainAsserted does too, in a plain function.
func plainAsserted(r chi.Router, p string, h any) {
	if h, ok := h.(http.HandlerFunc); ok {
		r.Post(p, h)
	}
}

// choose hands its callback a handler picked at run time.
func choose(register func(h http.HandlerFunc)) { register(handlers[os.Getenv("HANDLER")]) }

// plainWrap names its parameter like that function too.
func plainWrap(r chi.Router, p string, create http.HandlerFunc) {
	r.Post(p, wrapped(create))
	r.Options(p, cors)
}

// plainConvert is adapted.convert as a function.
func plainConvert(r chi.Router, p string, create http.HandlerFunc) {
	r.Method("POST", p, http.HandlerFunc(create))
	r.Method("OPTIONS", p, http.HandlerFunc(cors))
}

// The plain functions that always resolved.
// tagged is no middleware by its shape: what it wraps is said by the conversion.
func tagged(h http.HandlerFunc, tag string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Tag", tag)
		h(w, r)
	}
}

func plainTagged(r chi.Router, p string, create http.HandlerFunc) {
	r.Post(p, tagged(http.HandlerFunc(create), "a"))
}

// either serves one of the two, and which is not known.
func either(a, b http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("b") {
			b.ServeHTTP(w, r)
			return
		}
		a.ServeHTTP(w, r)
	}
}

func plainEither(r chi.Router, p string, create, other http.HandlerFunc) {
	r.Post(p, either(http.HandlerFunc(create), http.HandlerFunc(other)))
}

// The verbs are those the handler answers, so it has to be known here.
func plainWrapAny(r chi.Router, p string, create http.HandlerFunc) {
	r.HandleFunc(p, wrapped(create))
}

func plainOne(r chi.Router, p string, f http.HandlerFunc) { r.Get(p, f) }
func plainTwo(r chi.Router, p string, f http.HandlerFunc) {
	r.Get(p, f)
	r.Get(p+"/get", get)
}
func plainStacked(r chi.Router, p string, f http.HandlerFunc) { plainTwo(r, p, f) }
func plainRuntime(r chi.Router, p string, f http.HandlerFunc) {
	m := os.Getenv("VERB")
	r.MethodFunc(m, p, f)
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

// dispatch serves two verbs from one registration.
func dispatch(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(Got{})
	case http.MethodPut:
		_ = json.NewEncoder(w).Encode(Item{})
	}
}

// create reads a request body as well.
func create(w http.ResponseWriter, r *http.Request) {
	var in In
	_ = json.NewDecoder(r.Body).Decode(&in)
	_ = json.NewEncoder(w).Encode(Item{})
}

// create as a method.
func (api) create(w http.ResponseWriter, r *http.Request) { create(w, r) }

// produce returns its handler.
func produce() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(Out{}) }
}

func cors(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }

func wrapped(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r) }
}

func logged(next http.Handler) http.Handler { return next }

func around(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { next.ServeHTTP(w, r) })
}

var handlers = map[string]http.HandlerFunc{}

func main() {
	r := chi.NewRouter()
	s := &srv{r: r}
	s.one("/one", item)
	s.one("/one/again", get)
	s.constant("/constant", item)
	s.project("/project", item)
	s.outer("/outer", item)
	s.two("/two", item)
	s.two("/two/again", item)
	s.own("/own", item)
	s.attach("/m", A{})
	s.pair("/pair", get, item)
	s.branch("/branch", item, os.Getenv("WRITE") != "")
	s.same("/same", item, os.Getenv("QUIET") != "")
	s.nested("/nested", item)
	s.helper("/helper", item)
	s.method("/method", item)
	s.stacked("/stacked", item)
	s.runtime("/runtime", item)
	s.mixed("/mixed", item)
	s.Get("/named", item)
	s.Delete("/delete", item)
	s.Methods("GET,POST", "/methods", item)
	s.every("/every", dispatch)
	s.every("/every/one", item)
	s.suffixed("/suffixed", item)

	a := &api{s}
	a.promoted("/promoted", item)
	a.one("/embedded", item)

	k := &kit.Kit{R: r}
	k.Remove("/kit/remove", item)
	k.Pair("/kit/pair", item)

	k.Both("/kit/both", create)

	sl := &slashed{r: r}
	sl.Get("/slashed/a", get)
	sl.Post("/slashed/b", create)

	c := &crossed{r: r}
	c.Get("/crossed/a", get)
	c.Post("/crossed/b", create)
	c.Post("/crossed/other", item)
	c.Get("/crossed/produced", produce())
	c.Put("/crossed/value", A{})
	c.Put("/crossed/converted", http.HandlerFunc(create))
	c.Patch("/crossed/wrapped", item)
	c.Delete("/crossed/inside", item)

	c.Patch("/crossed/wrapped/create", create)
	c.Delete("/crossed/inside/create", create)

	ad := &adapted{r: r}
	ad.convert("/adapted/convert", create)
	ad.convert("/adapted/convert/get", get)
	ad.convertIn("/adapted/convert-in", create)
	ad.convertIn("/adapted/convert-in/get", get)
	ad.wrap("/adapted/wrap", http.HandlerFunc(create))
	ad.wrap("/adapted/wrap/get", http.HandlerFunc(get))
	ad.twice("/adapted/twice", create)
	ad.twice("/adapted/twice/get", get)
	ad.chosen("/adapted/chosen")
	ad.replaced("/adapted/replaced", create)
	ad.replacedOne("/adapted/replaced/one", create)
	ad.replacedLate("/adapted/replaced/late", create)
	ad.replacedVar("/adapted/replaced/var", create)
	ad.replacedValue("/adapted/replaced/value", http.HandlerFunc(create))
	ad.replacedEach("/adapted/replaced/each", create)
	ad.rewrapped("/adapted/rewrapped", create)
	ad.rewrappedVar("/adapted/rewrapped/var", create)
	ad.rewrappedValue("/adapted/rewrapped/value", http.HandlerFunc(create))
	ad.rewrappedTwice("/adapted/rewrapped/twice", create)
	ad.asserted("/adapted/asserted", http.HandlerFunc(create))
	plainAsserted(r, "/plain/asserted", http.HandlerFunc(create))
	r.Post("/direct/wrapped", wrapped(create))
	r.Post("/direct/wrapped/get", wrapped(get))
	r.Post("/direct/method", wrapped(a.create))
	r.Post("/direct/package", wrapped(kit.Create))
	r.Post("/direct/literal", wrapped(func(w http.ResponseWriter, r *http.Request) {
		var in In
		_ = json.NewDecoder(r.Body).Decode(&in)
		_ = json.NewEncoder(w).Encode(Got{})
	}))

	plainWrap(r, "/plain/wrap", create)
	plainWrap(r, "/plain/wrap/get", get)
	plainWrap(r, "/plain/wrap/chosen", handlers[os.Getenv("HANDLER")])
	// The parameter named like create can be a literal's.
	choose(func(create http.HandlerFunc) {
		r.Post("/literal/wrap", wrapped(create))
		r.Options("/literal/wrap", cors)
	})
	plainTagged(r, "/plain/tagged", create)
	plainEither(r, "/plain/either", create, get)
	// The caller's handler can be a closure it holds in a variable.
	dispatch := func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(Got{})
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		}
	}
	plainWrapAny(r, "/plain/wrap/closure", dispatch)
	plainConvert(r, "/plain/convert", create)
	plainConvert(r, "/plain/convert/get", get)
	plainOne(r, "/plain/one", item)
	plainTwo(r, "/plain/two", item)
	plainStacked(r, "/plain/stacked", item)
	plainRuntime(r, "/plain/runtime", item)
	_ = http.ListenAndServe(":8080", r)
}
