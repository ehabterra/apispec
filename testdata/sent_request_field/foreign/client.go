package foreign

import "net/http"

func Build() *http.Request {
	req, _ := http.NewRequest("GET", "http://billing.internal/invoices", nil)
	return req
}
