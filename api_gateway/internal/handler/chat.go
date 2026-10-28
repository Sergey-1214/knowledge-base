package handler

import "net/http"

type AIChatClientI interface {
	Proxy(w http.ResponseWriter, r *http.Request, requestID string)
}

type AIChatHandler struct {
	client AIChatClientI
}

func NewAIChatHandler(client AIChatClientI) *AIChatHandler {
	return &AIChatHandler{client: client}
}

func (h *AIChatHandler) Proxy(w http.ResponseWriter, r *http.Request) {
	h.client.Proxy(w, r, requestIDFromContext(r.Context()))
}
