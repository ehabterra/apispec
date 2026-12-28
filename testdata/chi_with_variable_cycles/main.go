// Package main pins how a router variable that is written many times, or from
// itself, is resolved (issue #1169): once per declaration, so the work is linear
// in the writes, and every candidate stays available to the report.
//
//	A  r = r.With(...) twice, in a loop, ten times
//	B  two variables written from each other
//	C  a copy kept for one write, an alias of an undecided router
//	D  a mount whose routes carry the middleware with another one beside it
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
)

func auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = jwt.Parse(r.Header.Get("Authorization"), func(t *jwt.Token) (interface{}, error) {
			return nil, nil
		})
		next.ServeHTTP(w, r)
	})
}

func admin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Admin") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }

func twice() {
	var r chi.Router = chi.NewRouter()
	r = r.With(auth)
	r = r.With(admin)
	r.Get("/a_twice", h)
}

func loop(r chi.Router, n int) {
	var a chi.Router = r
	for i := 0; i < n; i++ {
		a = a.With(auth)
	}
	a.Get("/a_loop", h)
}

func tenWrites(r chi.Router) {
	var a chi.Router = r.With(auth)
	a = a.With(admin)
	a = a.With(auth)
	a = a.With(admin)
	a = a.With(auth)
	a = a.With(admin)
	a = a.With(auth)
	a = a.With(admin)
	a = a.With(auth)
	a = a.With(admin)
	a.Get("/a_ten", h)
}

func each(r chi.Router) {
	a := r.With(auth)
	b := a.With(admin)
	for i := 0; i < 3; i++ {
		a = b.With(auth)
		b = a.With(admin)
	}
	b.Get("/b_each", h)
}

func copies(r chi.Router, on bool) {
	guarded := r.With(auth)
	a := guarded
	if on {
		a = r
	}
	a.Get("/c_copy", h)
}

func viaAlias(r chi.Router, on bool) {
	a := r
	if on {
		a = r.With(auth)
	}
	var b chi.Router = r
	b = a
	b.Get("/c_alias", h)
}

// ladder builds each pair of routers from the pair before it, so one middleware
// is reached on twice as many paths at every step.
func ladder(r chi.Router, on bool) {
	v0a, v0b := r.With(auth), r.With(admin)
	v1a, v1b := v0a.With(auth), v0b.With(admin)
	if on {
		v1a, v1b = v0b.With(auth), v0a.With(admin)
	}
	v2a, v2b := v1a.With(auth), v1b.With(admin)
	if on {
		v2a, v2b = v1b.With(auth), v1a.With(admin)
	}
	v3a, v3b := v2a.With(auth), v2b.With(admin)
	if on {
		v3a, v3b = v2b.With(auth), v2a.With(admin)
	}
	v4a, v4b := v3a.With(auth), v3b.With(admin)
	if on {
		v4a, v4b = v3b.With(auth), v3a.With(admin)
	}
	v5a, v5b := v4a.With(auth), v4b.With(admin)
	if on {
		v5a, v5b = v4b.With(auth), v4a.With(admin)
	}
	v6a, v6b := v5a.With(auth), v5b.With(admin)
	if on {
		v6a, v6b = v5b.With(auth), v5a.With(admin)
	}
	v7a, v7b := v6a.With(auth), v6b.With(admin)
	if on {
		v7a, v7b = v6b.With(auth), v6a.With(admin)
	}
	v8a, v8b := v7a.With(auth), v7b.With(admin)
	if on {
		v8a, v8b = v7b.With(auth), v7a.With(admin)
	}
	v9a, v9b := v8a.With(auth), v8b.With(admin)
	if on {
		v9a, v9b = v8b.With(auth), v8a.With(admin)
	}
	v10a, v10b := v9a.With(auth), v9b.With(admin)
	if on {
		v10a, v10b = v9b.With(auth), v9a.With(admin)
	}
	v11a, v11b := v10a.With(auth), v10b.With(admin)
	if on {
		v11a, v11b = v10b.With(auth), v10a.With(admin)
	}
	v12a, v12b := v11a.With(auth), v11b.With(admin)
	if on {
		v12a, v12b = v11b.With(auth), v11a.With(admin)
	}
	v13a, v13b := v12a.With(auth), v12b.With(admin)
	if on {
		v13a, v13b = v12b.With(auth), v12a.With(admin)
	}
	v14a, v14b := v13a.With(auth), v13b.With(admin)
	if on {
		v14a, v14b = v13b.With(auth), v13a.With(admin)
	}
	v15a, v15b := v14a.With(auth), v14b.With(admin)
	if on {
		v15a, v15b = v14b.With(auth), v14a.With(admin)
	}
	v16a, v16b := v15a.With(auth), v15b.With(admin)
	if on {
		v16a, v16b = v15b.With(auth), v15a.With(admin)
	}
	v17a, v17b := v16a.With(auth), v16b.With(admin)
	if on {
		v17a, v17b = v16b.With(auth), v16a.With(admin)
	}
	v18a, v18b := v17a.With(auth), v17b.With(admin)
	if on {
		v18a, v18b = v17b.With(auth), v17a.With(admin)
	}
	v19a, v19b := v18a.With(auth), v18b.With(admin)
	if on {
		v19a, v19b = v18b.With(auth), v18a.With(admin)
	}
	v20a, v20b := v19a.With(auth), v19b.With(admin)
	if on {
		v20a, v20b = v19b.With(auth), v19a.With(admin)
	}
	v21a, v21b := v20a.With(auth), v20b.With(admin)
	if on {
		v21a, v21b = v20b.With(auth), v20a.With(admin)
	}
	v22a, v22b := v21a.With(auth), v21b.With(admin)
	if on {
		v22a, v22b = v21b.With(auth), v21a.With(admin)
	}
	v23a, v23b := v22a.With(auth), v22b.With(admin)
	if on {
		v23a, v23b = v22b.With(auth), v22a.With(admin)
	}
	v24a, v24b := v23a.With(auth), v23b.With(admin)
	if on {
		v24a, v24b = v23b.With(auth), v23a.With(admin)
	}
	v24a.Get("/e_ladder", h)
	v24b.Get("/e_ladder2", h)
}

func main() {
	r := chi.NewRouter()
	twice()
	loop(r, 3)
	tenWrites(r)
	each(r)
	copies(r, true)
	viaAlias(r, true)
	ladder(r, true)

	// D: the callback's routes already carry auth, and admin as well.
	a := r.With(auth)
	a.Group(func(s chi.Router) {
		s.Use(auth, admin)
		s.Get("/d_both", h)
	})
	_ = http.ListenAndServe(":8080", r)
}
