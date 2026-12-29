package ownrequest

import "net/http"

// Request wraps an *http.Request and has its own FormValue.
type Request struct{ r *http.Request }

func (q *Request) FormValue(k string) string { return q.r.FormValue(k) }

// OwnRequestAuth reads an API key through the wrapper type.
func OwnRequestAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := &Request{r}
		if q.FormValue("api_key") == "" {
			http.Error(w, "no", 403)
			return
		}
		next.ServeHTTP(w, r)
	})
}
