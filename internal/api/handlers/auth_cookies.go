package handlers

import (
	"net/http"

	"go.zerohttp.dev/zerohttp/v2/middleware/jwtauth"
)

// tokenPair holds a freshly issued access and refresh token.
type tokenPair struct {
	AccessToken  string
	RefreshToken string
}

// setAuthCookies writes the access and refresh cookies.
//
// The access token cookie is scoped to "/api" so API requests carry it but
// static assets do not. The refresh token cookie is scoped to the refresh path
// (default "/api/auth") so it is only sent to the endpoints that need it. Both
// are HttpOnly, which keeps them out of reach of JavaScript.
func setAuthCookies(w http.ResponseWriter, t tokenPair, cfg jwtauth.Config) {
	jwtauth.SetCookie(w, t.AccessToken, cfg)
	jwtauth.SetRefreshCookie(w, t.RefreshToken, cfg)
}

// clearAuthCookies deletes both auth cookies.
func clearAuthCookies(w http.ResponseWriter, cfg jwtauth.Config) {
	jwtauth.DeleteCookie(w, cfg)
	jwtauth.DeleteRefreshCookie(w, cfg)
}
