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

type DocumentClient struct {
	proxy *httputil.ReverseProxy
}

func NewDocumentClient(address string, transport http.RoundTripper, logger *slog.Logger) (*DocumentClient, error) {
	baseURL, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return nil, fmt.Errorf("parse document service address: %w", err)
	}
	if (baseURL.Scheme != "http" && baseURL.Scheme != "https") || baseURL.Host == "" {
		return nil, fmt.Errorf("document service address must be an absolute HTTP URL")
	}
	if baseURL.RawQuery != "" || baseURL.Fragment != "" {
		return nil, fmt.Errorf("document service address must not contain a query or fragment")
	}

	if logger == nil {
		logger = slog.Default()
	}
	if transport == nil {
		transport = http.DefaultTransport
	}

	proxy := &httputil.ReverseProxy{
		Rewrite: func(request *httputil.ProxyRequest) {
			request.SetURL(baseURL)
			request.Out.Host = baseURL.Host
		},
		Transport:    transport,
		ErrorHandler: documentServiceTransportErrorHandler(logger),
	}

	return &DocumentClient{proxy: proxy}, nil
}

func documentServiceTransportErrorHandler(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		logger.ErrorContext(r.Context(), "call document service",
			"request_id", r.Header.Get("X-Request-ID"),
			"error", err,
		)

		status := http.StatusServiceUnavailable
		message := "document service unavailable"
		var networkError net.Error
		if errors.Is(err, context.DeadlineExceeded) ||
			(errors.As(err, &networkError) && networkError.Timeout()) {
			status = http.StatusGatewayTimeout
			message = "document service timed out"
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
	}
}

func (c *DocumentClient) Proxy(
	w http.ResponseWriter,
	r *http.Request,
	userID string,
	requestID string,
) {
	request := r.Clone(r.Context())
	request.Header = r.Header.Clone()
	request.Header.Del("Authorization")
	request.Header.Set("X-User-ID", userID)
	if requestID == "" {
		request.Header.Del("X-Request-ID")
	} else {
		request.Header.Set("X-Request-ID", requestID)
	}

	c.proxy.ServeHTTP(w, request)
}
