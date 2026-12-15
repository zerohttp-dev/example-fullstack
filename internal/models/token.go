package models

// TokenResponse is the body of GET /api/csrf.
type TokenResponse struct {
	Token string `json:"token"`
}
