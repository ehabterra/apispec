package generic

import "net/http"

type client struct{ req *http.Request }

func set[T any](target *T, value T) { *target = value }

func Handle(w http.ResponseWriter, r *http.Request) {
	c := &client{}
	c.req, _ = http.NewRequest("GET", "http://billing.internal/invoices", nil)
	set(c.req, *r)
	_ = c.req.URL.Query().Get("generic")
	w.WriteHeader(204)
}
