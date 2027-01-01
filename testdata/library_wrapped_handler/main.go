package main

import (
	"net/http"
	"time"

	"example.com/lib"
)

func one(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) }

type items struct{}

func (items) ServeHTTP(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusAccepted) }

type deps struct{ handler http.Handler }

func newItems() http.Handler { return items{} }

func newItemsOrError() (http.Handler, error) { return items{}, nil }

func newMissingOrError() (http.Handler, error) { return http.NotFoundHandler(), nil }

func limited() http.Handler { return http.TimeoutHandler(http.HandlerFunc(one), time.Second, "") }

func wrap(h http.Handler) http.Handler { return http.TimeoutHandler(h, time.Second, "") }

func register(mux *http.ServeMux, pattern string, h http.Handler) { mux.Handle(pattern, h) }

func main() {
	mux := http.NewServeMux()

	mux.Handle("GET /inline", http.TimeoutHandler(http.HandlerFunc(one), time.Second, ""))

	k := http.TimeoutHandler(http.HandlerFunc(one), time.Second, "")
	mux.Handle("GET /var", k)

	mux.Handle("GET /strip", http.StripPrefix("/a", http.HandlerFunc(one)))
	mux.Handle("GET /bytes", http.MaxBytesHandler(http.HandlerFunc(one), 10))
	mux.Handle("GET /semicolons", http.AllowQuerySemicolons(http.HandlerFunc(one)))
	missing := http.NotFoundHandler()
	mux.Handle("GET /missing", missing)

	nested := http.TimeoutHandler(http.StripPrefix("/a", http.HandlerFunc(one)), time.Second, "")
	mux.Handle("GET /nested", nested)
	mux.Handle("GET /nested-inline", http.TimeoutHandler(http.StripPrefix("/a", http.HandlerFunc(one)), time.Second, ""))

	mux.Handle("GET /built", limited())
	register(mux, "GET /param", http.TimeoutHandler(http.HandlerFunc(one), time.Second, ""))

	mux.Handle("GET /own", http.TimeoutHandler(items{}, time.Second, ""))
	own := http.TimeoutHandler(items{}, time.Second, "")
	mux.Handle("GET /own-var", own)

	var wrapped http.Handler = items{}
	wrapped = http.TimeoutHandler(wrapped, time.Second, "")
	mux.Handle("GET /rewrapped", wrapped)

	mux.Handle("GET /made", newItems())
	made := newItems()
	mux.Handle("GET /made-var", made)

	mux.Handle("GET /helper", wrap(http.HandlerFunc(one)))
	mux.Handle("GET /helper-own", wrap(items{}))
	mux.Handle("GET /helper-nested", http.TimeoutHandler(limited(), time.Second, ""))

	var either http.Handler = items{}
	if time.Now().Year() > 2000 {
		either = http.NotFoundHandler()
	}
	mux.Handle("GET /either", either)

	var eitherWrapped http.Handler = items{}
	if time.Now().Year() > 2000 {
		eitherWrapped = http.StripPrefix("/a", http.NotFoundHandler())
	}
	mux.Handle("GET /either-wrapped", eitherWrapped)

	mux.Handle("GET /must", lib.Must(newItemsOrError()))
	must := lib.Must(newItemsOrError())
	mux.Handle("GET /must-var", must)
	mux.Handle("GET /must-missing", lib.Must(newMissingOrError()))

	mux.Handle("GET /literal", lib.New(lib.Options{Handler: newItems()}))
	mux.Handle("GET /literal-pointer", lib.NewFrom(&lib.Options{Handler: items{}}))
	literal := lib.New(lib.Options{Handler: newItems()})
	mux.Handle("GET /literal-var", literal)
	mux.Handle("GET /literal-func", lib.New(lib.Options{Handler: http.HandlerFunc(one)}))
	mux.Handle("GET /literal-empty", lib.New(lib.Options{}))

	served := http.NewServeMux()
	found, _ := served.Handler(nil)
	mux.Handle("GET /method", found)

	d := deps{handler: items{}}
	mux.Handle("GET /field", d.handler)

	http.ListenAndServe(":0", mux)
}
