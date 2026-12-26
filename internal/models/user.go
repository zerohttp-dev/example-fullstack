package models

import (
	"time"

	"go.zerohttp.dev/example-fullstack/internal/store"
)

// User is the internal representation of a user.
type User struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

// UserResponse is the JSON response body for a user. It never includes the
// password hash. Responses are not validated; the validate tags mark fields
// required in the OpenAPI schema and generated clients.
type UserResponse struct {
	ID        string    `json:"id" validate:"required"`
	Name      string    `json:"name" validate:"required"`
	Email     string    `json:"email" validate:"required"`
	CreatedAt time.Time `json:"created_at" validate:"required"`
}

// UserRegisterRequest is the body of POST /api/auth/register.
type UserRegisterRequest struct {
	Name     string `json:"name" validate:"required,min=2,max=50"`
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=8,max=128"`
}

// UserLoginRequest is the body of POST /api/auth/login.
type UserLoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

// UserFromStore adapts a stored user to the API model.
func UserFromStore(u store.User) User {
	return User{
		ID:        u.ID,
		Name:      u.Name,
		Email:     u.Email,
		CreatedAt: u.CreatedAt,
	}
}

// Response converts the model to its JSON response body.
func (u User) Response() UserResponse {
	return UserResponse(u)
}
