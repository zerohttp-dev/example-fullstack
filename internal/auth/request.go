package auth

import (
	"net/http"

	"go.zerohttp.dev/zerohttp/v2/middleware/jwtauth"
)

// UserIDFromRequest returns the subject claim set by the JWT middleware.
func UserIDFromRequest(r *http.Request) string {
	return jwtauth.GetClaims(r).Subject()
}
