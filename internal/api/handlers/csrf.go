package handlers

import (
	"net/http"

	csrfmw "go.zerohttp.dev/zerohttp/v2/middleware/csrf"
	"go.zerohttp.dev/zerohttp/v2/openapi"

	"go.zerohttp.dev/example-fullstack/internal/models"
)

// CSRFToken returns the current CSRF token so the SPA can bootstrap before its
// first mutating request. The CSRF middleware has already stored the token in
// the request context.
func CSRFToken(w http.ResponseWriter, r *http.Request, _ *openapi.NoBody) (*models.TokenResponse, error) {
	return &models.TokenResponse{Token: csrfmw.Get(r)}, nil
}
