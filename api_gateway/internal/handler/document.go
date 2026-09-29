package handler

import "net/http"

type DocumentClientI interface {
	Proxy(w http.ResponseWriter, r *http.Request, userID, requestID string)
}

type DocumentHandler struct {
	client DocumentClientI
}

func NewDocumentHandler(client DocumentClientI) *DocumentHandler {
	return &DocumentHandler{client: client}
}

func (h *DocumentHandler) Upload(w http.ResponseWriter, r *http.Request) {
	h.proxy(w, r)
}

func (h *DocumentHandler) List(w http.ResponseWriter, r *http.Request) {
	h.proxy(w, r)
}

func (h *DocumentHandler) Download(w http.ResponseWriter, r *http.Request) {
	h.proxy(w, r)
}

func (h *DocumentHandler) proxy(w http.ResponseWriter, r *http.Request) {
	h.client.Proxy(
		w,
		r,
		UserIDFromContext(r.Context()),
		requestIDFromContext(r.Context()),
	)
}
