// Fixture: julienschmidt/httprouter registrations (issue #378).
//
// httprouter's Handle is a three-argument func(w, r, Params), not an
// http.HandlerFunc, and path parameters are read from that Params value with
// ps.ByName — or, behind the Handler/HandlerFunc adapters, from the request
// context with httprouter.ParamsFromContext. The handlers cover every value
// shape a registration can take: a named func, a method value, an inline
// closure and a var-assigned closure. See
// generator/testdata_httprouter_test.go.
package main

import (
	"encoding/json"
	"net/http"

	"github.com/golang-jwt/jwt/v5"
	"github.com/julienschmidt/httprouter"
)

// MethodPropfind is a WebDAV verb: no OpenAPI path item can hold it.
const MethodPropfind = "PROPFIND"

type Item struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Profile struct {
	User string `json:"user"`
}

type server struct{}

// listItems is a method value registration.
func (s *server) listItems(w http.ResponseWriter, r *http.Request, _ httprouter.Params) {
	_ = r.URL.Query().Get("limit")
	_ = json.NewEncoder(w).Encode([]Item{})
}

func getItem(w http.ResponseWriter, r *http.Request, ps httprouter.Params) {
	item := Item{ID: ps.ByName("id")}
	// "ghost" is not a segment of the route's path: reading it must not
	// invent a path parameter.
	_ = ps.ByName("ghost")
	_ = json.NewEncoder(w).Encode(item)
}

func createItem(w http.ResponseWriter, r *http.Request, _ httprouter.Params) {
	var in Item
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(in)
}

func patchItem(w http.ResponseWriter, r *http.Request, ps httprouter.Params) {
	_ = json.NewEncoder(w).Encode(Item{ID: ps.ByName("id")})
}

func serveStatic(w http.ResponseWriter, r *http.Request, ps httprouter.Params) {
	http.ServeFile(w, r, ps.ByName("filepath"))
}

func listDAV(w http.ResponseWriter, r *http.Request, ps httprouter.Params) {
	_ = json.NewEncoder(w).Encode([]Item{{Name: ps.ByName("name")}})
}

func props(w http.ResponseWriter, r *http.Request, _ httprouter.Params) {
	w.WriteHeader(http.StatusMultiStatus)
}

// profile is a plain http.HandlerFunc behind the HandlerFunc adapter, which
// hands the route's parameters over in the request context.
func profile(w http.ResponseWriter, r *http.Request) {
	user := httprouter.ParamsFromContext(r.Context()).ByName("user")
	_ = json.NewEncoder(w).Encode(Profile{User: user})
}

// health is an http.Handler value behind the Handler adapter.
type health struct{}

// ServeHTTP reports service health.
func (*health) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}

// jwtAuth wraps a handle and validates a JWT before calling it; httprouter
// has no middleware slot, so auth is applied by wrapping.
func jwtAuth(next httprouter.Handle) httprouter.Handle {
	return func(w http.ResponseWriter, r *http.Request, ps httprouter.Params) {
		_, _ = jwt.Parse(r.Header.Get("Authorization"), func(t *jwt.Token) (interface{}, error) {
			return nil, nil
		})
		next(w, r, ps)
	}
}

func secret(w http.ResponseWriter, r *http.Request, _ httprouter.Params) {
	_ = json.NewEncoder(w).Encode(Profile{User: "me"})
}

// fakeRouter shares httprouter's method names; its registrations are not
// routes.
type fakeRouter struct{}

func (fakeRouter) GET(path string, h func()) {}

func (fakeRouter) ServeFiles(path string, fs http.FileSystem) {}

func main() {
	router := httprouter.New()
	s := &server{}

	router.GET("/items", s.listItems)
	router.GET("/items/:id", getItem)
	router.POST("/items", createItem)
	router.PUT("/items/:id", func(w http.ResponseWriter, r *http.Request, ps httprouter.Params) {
		var in Item
		_ = json.NewDecoder(r.Body).Decode(&in)
		in.ID = ps.ByName("id")
		_ = json.NewEncoder(w).Encode(in)
	})
	router.PATCH("/items/:id", patchItem)

	deleteItem := func(w http.ResponseWriter, r *http.Request, ps httprouter.Params) {
		_ = ps.ByName("id")
		w.WriteHeader(http.StatusNoContent)
	}
	router.DELETE("/items/:id", deleteItem)

	router.GET("/static/*filepath", serveStatic)

	// ServeFiles registers GET with no handler: its argument is a file system.
	router.ServeFiles("/files/*filepath", http.Dir("."))

	router.Handle(http.MethodGet, "/dav/:name", listDAV)
	router.Handle(MethodPropfind, "/dav/:name", props)

	router.HandlerFunc(http.MethodGet, "/users/:user/profile", profile)

	hh := &health{}
	router.Handler(http.MethodGet, "/health", hh)
	router.GET("/me", jwtAuth(secret))

	var fake fakeRouter
	fake.GET("/fake", func() {})
	fake.ServeFiles("/fake-files/*filepath", http.Dir("."))

	_ = http.ListenAndServe(":8080", router)
}
