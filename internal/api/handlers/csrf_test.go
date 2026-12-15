package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	csrfmw "go.zerohttp.dev/zerohttp/v2/middleware/csrf"
	"go.zerohttp.dev/zerohttp/v2/openapi"
)

func TestCSRFToken(t *testing.T) {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/csrf", nil)
	r = r.WithContext(context.WithValue(r.Context(), csrfmw.ContextKey, "token-123"))

	resp, err := CSRFToken(httptest.NewRecorder(), r, (*openapi.NoBody)(nil))
	if err != nil {
		t.Fatalf("CSRFToken: %v", err)
	}
	if resp.Token != "token-123" {
		t.Fatalf("Token = %q, want token-123", resp.Token)
	}
}
