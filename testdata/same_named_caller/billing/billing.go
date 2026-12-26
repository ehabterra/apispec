package billing

import "net/http"

func List(w http.ResponseWriter, r *http.Request) {
	req, _ := http.NewRequest("GET", "http://billing.internal", nil)
	_ = req.URL.Query().Get("sent")
	w.WriteHeader(204)
}

func Export(w http.ResponseWriter, r *http.Request) {
	req, _ := http.NewRequest("GET", "http://billing.internal", nil)
	_ = req.URL.Query().Get("sent")
	w.WriteHeader(204)
}
