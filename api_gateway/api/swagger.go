package api

import (
	_ "embed"
	"net/http"
)

//go:embed openapi.yaml
var openAPISpec []byte

//go:embed swagger_sse.js
var swaggerSSEScript []byte

// OpenAPISpec serves the embedded OpenAPI document.
func OpenAPISpec(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(openAPISpec)
}

// SwaggerUI serves a small Swagger UI shell. The UI assets are loaded from
// unpkg while the API definition itself is served by this application.
func SwaggerUI(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/swagger/" {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(swaggerUIHTML))
}

// SwaggerSSEScript serves the streaming event viewer used by Swagger UI.
func SwaggerSSEScript(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(swaggerSSEScript)
}

const swaggerUIHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Knowledge Base API</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
  <style>
    #sse-viewer { max-width: 1100px; margin: 20px auto; padding: 18px; border: 1px solid #ddd; border-radius: 5px; font: 14px Arial, sans-serif; }
    #sse-viewer h2 { margin: 0 0 8px; }
    #sse-viewer p { margin: 8px 0 14px; }
    #sse-viewer form { display: flex; flex-wrap: wrap; align-items: end; gap: 10px; }
    #sse-viewer label { display: grid; gap: 5px; min-width: 220px; flex: 1; }
    #sse-viewer input { padding: 8px; border: 1px solid #aaa; border-radius: 3px; }
    #sse-viewer button { padding: 9px 14px; cursor: pointer; }
    #sse-events { max-height: 320px; min-height: 55px; overflow: auto; padding: 12px; background: #222; color: #eee; white-space: pre-wrap; overflow-wrap: anywhere; }
    .sse-custom-operation .try-out, .sse-custom-operation .execute-wrapper, .sse-custom-operation .btn-group, .sse-custom-operation .loading-container { display: none !important; }
  </style>
</head>
<body>
  <section id="sse-viewer" aria-label="AI chat event viewer">
    <h2>Live SSE stream</h2>
    <p>Use Connect for this endpoint. Connect before sending a message; events are not replayed. When an answer is ready, its text appears below. You can enter an assistant message ID to fetch its current status after connecting.</p>
    <form id="sse-form">
      <label>Chat ID <input id="sse-chat-id" type="text" required placeholder="ID from POST /chats"></label>
      <label>Bearer token (optional if authorized above) <input id="sse-token" type="password" autocomplete="off" placeholder="Uses Swagger Authorize if blank"></label>
      <label>Assistant message ID (optional) <input id="sse-message-id" type="text" placeholder="ID from POST /messages"></label>
      <button type="submit">Connect</button>
      <button id="sse-stop" type="button" disabled>Disconnect</button>
    </form>
    <p id="sse-status" role="status">Disconnected</p>
    <pre id="sse-events" aria-live="polite"></pre>
  </section>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.swaggerUI = SwaggerUIBundle({
      url: "/swagger/openapi.yaml",
      dom_id: "#swagger-ui",
      deepLinking: true,
      persistAuthorization: true,
      displayRequestDuration: true
    });
  </script>
  <script src="/swagger/sse.js"></script>
</body>
</html>`
