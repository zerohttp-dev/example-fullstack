package models

// TokenResponse is the body of GET /api/csrf. Responses are not validated; the
// validate tag marks the field required in the OpenAPI schema and generated
// clients.
type TokenResponse struct {
	Token string `json:"token" validate:"required"`
}
