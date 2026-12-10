// Fixture for issue #697 on gorilla/mux: a helper making a subrouter at its
// own prefix PARAMETER on the router it is handed, called from more than one
// site.
//
//	/a/own, /b/own   subAt(r, "/a"), subAt(r, "/b"): each call site's
//	                 PathPrefix binds its own prefix; there is no /{at}/own
//	/v/sa/owna       subA and subB share the parameter name `prefix` and
//	/v/sb/ownb         both make a subrouter on v: neither reads the other's
//	/v/sc/owna         call
//	/f/c/own           subFwd reached through ONE forwarding function,
//	/f/d/own             viaFwd, invoked twice on one router: there is no
//	                     /f/{at}/own (issue #753)
package main

import (
	"net/http"

	"github.com/gorilla/mux"
)

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }

func subAt(parent *mux.Router, at string) *mux.Router {
	s := parent.PathPrefix(at).Subrouter()
	s.HandleFunc("/own", h).Methods(http.MethodGet)
	return s
}

func subA(parent *mux.Router, prefix string) *mux.Router {
	s := parent.PathPrefix(prefix).Subrouter()
	s.HandleFunc("/owna", h).Methods(http.MethodGet)
	return s
}

func subB(parent *mux.Router, prefix string) *mux.Router {
	s := parent.PathPrefix(prefix).Subrouter()
	s.HandleFunc("/ownb", h).Methods(http.MethodGet)
	return s
}

func subFwd(parent *mux.Router, at string) *mux.Router {
	s := parent.PathPrefix(at).Subrouter()
	s.HandleFunc("/own", h).Methods(http.MethodGet)
	return s
}

func viaFwd(p *mux.Router, x string) { subFwd(p, x) }

func main() {
	r := mux.NewRouter()
	subAt(r, "/a")
	subAt(r, "/b")

	v := r.PathPrefix("/v").Subrouter()
	subA(v, "/sa")
	subB(v, "/sb")
	subA(v, "/sc")

	f := r.PathPrefix("/f").Subrouter()
	viaFwd(f, "/c")
	viaFwd(f, "/d")

	_ = http.ListenAndServe(":8080", r)
}
