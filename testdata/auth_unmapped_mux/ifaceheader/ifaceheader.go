package ifaceheader

import "net/http"

// Header is an interface that http.Header satisfies.
type Header interface{ Get(string) string }

// IfaceHeaderAuth reads the Authorization header through the interface.
func IfaceHeaderAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var x Header = r.Header
		if x.Get("Authorization") == "" {
			http.Error(w, "no", 403)
			return
		}
		next.ServeHTTP(w, r)
	})
}
