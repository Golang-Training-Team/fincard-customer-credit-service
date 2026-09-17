// Package docs provides Swagger UI and OpenAPI specification handlers.
package docs

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Handler serves Swagger UI and OpenAPI documentation.
type Handler struct {
	spec []byte
}

// NewHandler creates a new docs Handler.
func NewHandler(spec []byte) *Handler {
	return &Handler{spec: spec}
}

const swaggerUIHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Swagger UI - Fincard Customer Credit Service</title>
  <link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5/swagger-ui.css" />
  <style>
    html { box-sizing: border-box; overflow: -moz-scrollbars-vertical; overflow-y: scroll; }
    *, *:before, *:after { box-sizing: inherit; }
    body { margin: 0; background: #fafafa; }
  </style>
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5/swagger-ui-bundle.js" charset="UTF-8"></script>
  <script src="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5/swagger-ui-standalone-preset.js" charset="UTF-8"></script>
  <script>
    window.onload = function() {
      SwaggerUIBundle({
        url: "/swagger.yaml",
        dom_id: '#swagger-ui',
        deepLinking: true,
        presets: [
          SwaggerUIBundle.presets.apis,
          SwaggerUIStandalonePreset
        ],
        plugins: [
          SwaggerUIBundle.plugins.DownloadUrl
        ],
        layout: "StandaloneLayout"
      });
    };
  </script>
</body>
</html>`

var swaggerUIHTMLBytes = []byte(swaggerUIHTML)

// UI serves the Swagger UI HTML page.
func (h *Handler) UI(c *gin.Context) {
	c.Data(http.StatusOK, "text/html; charset=utf-8", swaggerUIHTMLBytes)
}

// Spec serves the OpenAPI YAML specification.
func (h *Handler) Spec(c *gin.Context) {
	c.Data(http.StatusOK, "application/yaml; charset=utf-8", h.spec)
}
