package api

import (
	"net/http/httptest"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestOpenAPISpec(t *testing.T) {
	request := httptest.NewRequest("GET", "/swagger/openapi.yaml", nil)
	response := httptest.NewRecorder()

	OpenAPISpec(response, request)

	if response.Code != 200 {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if contentType := response.Header().Get("Content-Type"); contentType != "application/yaml; charset=utf-8" {
		t.Fatalf("Content-Type = %q", contentType)
	}

	var document struct {
		OpenAPI string                    `yaml:"openapi"`
		Paths   map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(response.Body.Bytes(), &document); err != nil {
		t.Fatalf("parse OpenAPI document: %v", err)
	}
	if document.OpenAPI != "3.0.3" {
		t.Fatalf("openapi = %q, want 3.0.3", document.OpenAPI)
	}

	wantPaths := []string{
		"/register", "/login", "/refresh", "/logout", "/documents", "/documents/{id}",
		"/chats", "/chats/{chat_id}/messages",
	}
	for _, path := range wantPaths {
		if _, ok := document.Paths[path]; !ok {
			t.Errorf("OpenAPI document does not contain path %q", path)
		}
	}
}

func TestSwaggerUI(t *testing.T) {
	request := httptest.NewRequest("GET", "/swagger/", nil)
	response := httptest.NewRecorder()

	SwaggerUI(response, request)

	if response.Code != 200 {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if !strings.Contains(response.Body.String(), `url: "/swagger/openapi.yaml"`) {
		t.Fatal("Swagger UI does not reference the embedded OpenAPI document")
	}
}

func TestSwaggerUINotFound(t *testing.T) {
	request := httptest.NewRequest("GET", "/swagger/unknown", nil)
	response := httptest.NewRecorder()

	SwaggerUI(response, request)

	if response.Code != 404 {
		t.Fatalf("status = %d, want 404", response.Code)
	}
}
