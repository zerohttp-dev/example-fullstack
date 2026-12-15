package api

import (
	"net/http"
	"strings"

	"go.zerohttp.dev/zerohttp/v2/httpx"
)

// cacheImmutable is the Cache-Control value for Vite's content-hashed assets.
const cacheImmutable = httpx.CacheControlPublic + ", " +
	httpx.CacheControlMaxAge + "=31536000, " + httpx.CacheControlImmutable

// csrfHeader is the response header that mirrors the current CSRF token.
const csrfHeader = httpx.HeaderXCSRFToken

// csrfUnlessBearer bypasses CSRF validation for requests carrying a Bearer
// token. Those requests are not cookie-authenticated, and a cross-site HTML
// form cannot set the Authorization header, so they are not CSRF-able. The JWT
// middleware still validates the token. Everything else goes through the CSRF
// middleware unchanged.
//
// The header check intentionally matches jwtauth's extractor: the scheme is
// case-sensitive and the token must be non-empty. A lowercase "bearer" header
// therefore does not bypass CSRF while authentication falls back to the cookie.
func csrfUnlessBearer(protect func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	const prefix = "Bearer "
	return func(next http.Handler) http.Handler {
		protected := protect(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth := r.Header.Get(httpx.HeaderAuthorization)
			if strings.HasPrefix(auth, prefix) && strings.TrimSpace(auth[len(prefix):]) != "" {
				next.ServeHTTP(w, r)
				return
			}
			protected.ServeHTTP(w, r)
		})
	}
}
