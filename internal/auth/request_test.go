package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.zerohttp.dev/zerohttp/v2/middleware/jwtauth"
)

func TestUserIDFromRequest(t *testing.T) {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/me", nil)
	if got := UserIDFromRequest(r); got != "" {
		t.Fatalf("UserIDFromRequest without claims = %q, want empty", got)
	}

	claims := jwtauth.HS256Claims{jwtauth.JWTClaimSubject: "usr_1"}
	r = r.WithContext(context.WithValue(r.Context(), jwtauth.ClaimsContextKey, claims))
	if got := UserIDFromRequest(r); got != "usr_1" {
		t.Fatalf("UserIDFromRequest = %q, want usr_1", got)
	}
}
