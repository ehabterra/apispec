package pages

import "net/http"

func about(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("about")
	w.WriteHeader(http.StatusAccepted)
}

// About returns an unexported handler of this package.
func About() http.HandlerFunc { return about }

// Home is exported, for a constructor of another package to return.
func Home(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("home")
	w.WriteHeader(http.StatusAccepted)
}
