package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.zerohttp.dev/zerohttp/v2/middleware/jwtauth"
	"go.zerohttp.dev/zerohttp/v2/zhtest"
)

// requestWithUser builds a request carrying the JWT subject claim, as the JWT
// middleware would after authenticating the caller.
func requestWithUser(method, target, userID string) *http.Request {
	r := httptest.NewRequestWithContext(context.Background(), method, target, nil)
	if userID == "" {
		return r
	}

	claims := jwtauth.HS256Claims{jwtauth.JWTClaimSubject: userID}
	return r.WithContext(context.WithValue(r.Context(), jwtauth.ClaimsContextKey, claims))
}

// serveJSON sends an optional JSON body to h and returns the response.
func serveJSON(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()

	req := zhtest.NewRequest(method, path)
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		req = req.WithBytes(raw).WithHeader("Content-Type", "application/json")
	}
	return zhtest.Serve(h, req.Build())
}
