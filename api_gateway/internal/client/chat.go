package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

type AIChatClient struct {
	proxy *httputil.ReverseProxy
}

func NewAIChatClient(address string, transport http.RoundTripper, logger *slog.Logger) (*AIChatClient, error) {
	baseURL, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return nil, fmt.Errorf("parse ai chat service address: %w", err)
	}
	if (baseURL.Scheme != "http" && baseURL.Scheme != "https") || baseURL.Host == "" ||
		baseURL.Path != "" && baseURL.Path != "/" || baseURL.RawQuery != "" || baseURL.Fragment != "" {
		return nil, fmt.Errorf("ai chat service address must be an HTTP origin without a path, query, or fragment")
	}
	baseURL.Path = "/api/v1"
	if transport == nil {
		transport = http.DefaultTransport
	}
	if logger == nil {
		logger = slog.Default()
	}

	proxy := &httputil.ReverseProxy{
		Rewrite: func(request *httputil.ProxyRequest) {
			request.SetURL(baseURL)
			request.Out.Host = baseURL.Host
		},
		Transport: transport,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			logger.ErrorContext(r.Context(), "call ai chat service", "request_id", r.Header.Get("X-Request-ID"), "error", err)
			status := http.StatusServiceUnavailable
			message := "ai chat service unavailable"
			var networkError net.Error
			if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &networkError) && networkError.Timeout() {
				status = http.StatusGatewayTimeout
				message = "ai chat service timed out"
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
		},
	}
	return &AIChatClient{proxy: proxy}, nil
}

func (c *AIChatClient) Proxy(w http.ResponseWriter, r *http.Request, requestID string) {
	request := r.Clone(r.Context())
	request.Header = r.Header.Clone()
	request.Header.Del("X-User-ID")
	request.Header.Set("X-Request-ID", requestID)
	c.proxy.ServeHTTP(w, request)
}
