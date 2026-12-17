// Fixture: the method helpers of method_helper_verb_chi on gorilla/mux, where
// one registration is a chain of calls and the verb is one of its links (issue
// #850):
//
//	func (s *srv) one(p string, h http.HandlerFunc) { s.r.HandleFunc(p, h).Methods("DELETE") }
package main

import (
	"encoding/json"
	"net/http"

	"github.com/gorilla/mux"
)

type srv struct{ r *mux.Router }

// one names its verb after the path and the handler.
func (s *srv) one(p string, h http.HandlerFunc) { s.r.HandleFunc(p, h).Methods("DELETE") }

// lead names it first and spreads the rest over the chain.
func (s *srv) lead(p string, h http.HandlerFunc) { s.r.Methods("PUT").Path(p).HandlerFunc(h) }

// outer reaches the router through one, so the verb is two calls away.
func (s *srv) outer(p string, h http.HandlerFunc) { s.one(p, h) }

// reg forwards the verb its caller names.
func (s *srv) reg(verb, p string, h http.HandlerFunc) { s.r.HandleFunc(p, h).Methods(verb) }

// two registers a second route beside the caller's.
func (s *srv) two(p string, h http.HandlerFunc) {
	s.r.HandleFunc(p, h).Methods("DELETE")
	s.r.HandleFunc(p+"/get", get).Methods("GET")
}

// pair registers two verbs on one path.
func (s *srv) pair(p string, remove, read http.HandlerFunc) {
	s.r.HandleFunc(p, remove).Methods("DELETE")
	s.r.HandleFunc(p, read).Methods("GET")
}

// under puts a prefix of its own in front of the caller's path.
func (s *srv) under(p string, h http.HandlerFunc) {
	s.r.PathPrefix("/v1").Subrouter().HandleFunc(p, h).Methods("PUT")
}

// Get is named for the verb it registers.
func (s *srv) Get(p string, h http.HandlerFunc) { s.r.HandleFunc(p, h).Methods("GET") }

// crossed registers OPTIONS beside the caller's verb, with the handler as it
// is, converted, or wrapped in a middleware. None of these routes serves A, the
// one type with a ServeHTTP.
type crossed struct{ r *mux.Router }

func (a *crossed) handle(m, p string, h http.HandlerFunc) {
	a.r.HandleFunc(p, h).Methods(m)
	a.r.HandleFunc(p, cors).Methods("OPTIONS")
}
func (a *crossed) Post(p string, h http.HandlerFunc)   { a.handle("POST", p, h) }
func (a *crossed) WrapOn(p string, h http.HandlerFunc) { a.handle("POST", p, wrapped(h)) }

func (a *crossed) convert(m, p string, h http.HandlerFunc) {
	a.r.Handle(p, http.HandlerFunc(h)).Methods(m)
	a.r.HandleFunc(p, cors).Methods("OPTIONS")
}

func (a *crossed) convertIn(m, p string, h http.HandlerFunc) {
	a.r.Handle(p, around(http.HandlerFunc(h))).Methods(m)
	a.r.HandleFunc(p, cors).Methods("OPTIONS")
}

func (a *crossed) wrap(m, p string, h http.Handler) {
	a.r.Handle(p, around(h)).Methods(m)
	a.r.HandleFunc(p, cors).Methods("OPTIONS")
}

func (a *crossed) wrapFunc(m, p string, h http.HandlerFunc) {
	a.r.HandleFunc(p, wrapped(h)).Methods(m)
	a.r.HandleFunc(p, cors).Methods("OPTIONS")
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

// create reads a request body as well.
func create(w http.ResponseWriter, r *http.Request) {
	var in In
	_ = json.NewDecoder(r.Body).Decode(&in)
	_ = json.NewEncoder(w).Encode(Item{})
}

func wrapped(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r) }
}

func around(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { next.ServeHTTP(w, r) })
}

func main() {
	r := mux.NewRouter()
	s := &srv{r: r}
	s.one("/one", item)
	s.lead("/lead", item)
	s.outer("/outer", item)
	s.reg("PATCH", "/reg", item)
	s.two("/two", item)
	s.pair("/pair", item, get)
	s.under("/under", item)
	s.Get("/get", item)

	c := &crossed{r: r}
	c.Post("/crossed/b", create)
	c.Post("/crossed/b/get", get)
	c.WrapOn("/crossed/wrap-on", create)
	c.WrapOn("/crossed/wrap-on/get", get)
	c.convert("POST", "/crossed/convert", create)
	c.convert("POST", "/crossed/convert/get", get)
	c.convertIn("POST", "/crossed/convert-in", create)
	c.convertIn("POST", "/crossed/convert-in/get", get)
	c.wrap("POST", "/crossed/wrap", http.HandlerFunc(create))
	c.wrap("POST", "/crossed/wrap/get", http.HandlerFunc(get))
	c.wrapFunc("POST", "/crossed/wrap-func", create)
	c.wrapFunc("POST", "/crossed/wrap-func/get", get)
	r.Handle("/value", A{}).Methods("GET")
	r.Handle("/direct/converted", http.HandlerFunc(create)).Methods("POST")
	r.Handle("/direct/wrapped", around(http.HandlerFunc(create))).Methods("POST")
	r.Handle("/direct/wrapped/get", around(http.HandlerFunc(get))).Methods("POST")
	r.HandleFunc("/direct/wrapped-func", wrapped(create)).Methods("POST")
	r.HandleFunc("/direct/wrapped-func/get", wrapped(get)).Methods("POST")
	r.Methods("POST").Path("/direct/lead").Handler(around(http.HandlerFunc(create)))
	_ = http.ListenAndServe(":8080", r)
}
