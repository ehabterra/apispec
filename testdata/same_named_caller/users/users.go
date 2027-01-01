package users

import "net/http"

type Handler struct{}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	req := r.WithContext(r.Context())
	_ = req.URL.Query().Get("page")
	w.WriteHeader(204)
}

func (h *Handler) Export() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		req := r.WithContext(r.Context())
		_ = req.URL.Query().Get("format")
		w.WriteHeader(204)
	}
}
