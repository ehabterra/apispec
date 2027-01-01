// Routes registered through a helper, some of them in the initialiser of a
// variable, which the walk from main does not come to. Such a route must not get
// the responses of another one that goes through the same helper.
package main

import "net/http"

type users struct{}
type orders struct{}

func (users) list(w http.ResponseWriter, _ *http.Request)  { w.WriteHeader(http.StatusOK) }
func (orders) list(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) }

func create(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) }
func remove(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }

func register(pattern string, h http.HandlerFunc)       { http.HandleFunc(pattern, h) }
func registerMethod(pattern string, h http.HandlerFunc) { http.HandleFunc(pattern, h) }
func registerLiteral(pattern string, h http.HandlerFunc) {
	http.HandleFunc(pattern, h)
}

var _ = func() bool {
	register("DELETE /early", remove)
	register("/create", remove) // every verb but the one main registers
	registerMethod("GET /early/orders", orders{}.list)
	registerLiteral("GET /early/literal", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	return true
}()

func main() {
	register("POST /create", create)
	registerMethod("GET /users", users{}.list)
	registerLiteral("GET /literal", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) })
	http.ListenAndServe(":8080", nil)
}
