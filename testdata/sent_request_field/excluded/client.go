package excluded

import "net/http"

type client struct{ req *http.Request }

func Handle(w http.ResponseWriter, r *http.Request) {
	req, _ := http.NewRequest("GET", "http://billing.internal/invoices", nil)
	c := &client{req: req}
	c.forward(r)
	_ = c.req.URL.Query().Get("excluded")
	w.WriteHeader(204)
}
