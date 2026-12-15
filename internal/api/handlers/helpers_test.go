package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"

	"go.zerohttp.dev/zerohttp/v2/middleware/jwtauth"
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
