package models

import (
	"time"

	"go.zerohttp.dev/example-fullstack/internal/store"
)

// Note is the internal representation of a note.
type Note struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NoteResponse is the JSON response body for a note owned by the authenticated
// user. Responses are not validated; the validate tags mark fields required in
// the OpenAPI schema and generated clients.
type NoteResponse struct {
	ID        string    `json:"id" validate:"required"`
	Title     string    `json:"title" validate:"required"`
	Content   string    `json:"content" validate:"required"`
	CreatedAt time.Time `json:"created_at" validate:"required"`
	UpdatedAt time.Time `json:"updated_at" validate:"required"`
}

// NotesListRequest is the request for GET /api/notes. Limit is a pointer so an
// absent parameter (nil, default limit) is distinct from an explicit zero,
// which fails validation.
type NotesListRequest struct {
	Query string `query:"q"`
	Limit *int   `query:"limit" validate:"min=1,max=100"`
}

// NotesListResponse is the body of GET /api/notes. The validate tag marks the
// field required in the OpenAPI schema and generated clients.
type NotesListResponse struct {
	Notes []NoteResponse `json:"notes" validate:"required"`
}

// NoteCreateRequest is the body of POST /api/notes.
type NoteCreateRequest struct {
	Title   string `json:"title" validate:"required,min=1,max=120"`
	Content string `json:"content" validate:"max=10000"`
}

// NotePathRequest is the request for routes addressing a single note.
type NotePathRequest struct {
	ID string `json:"-" path:"id" validate:"required"`
}

// NoteUpdateRequest is the body of PATCH /api/notes/{id}. Fields are pointers
// so an omitted field is left unchanged while an explicit empty string clears
// it. At least one field must be present, enforced by the handler.
type NoteUpdateRequest struct {
	ID      string  `json:"-" path:"id" validate:"required"`
	Title   *string `json:"title" validate:"omitempty,min=1,max=120"`
	Content *string `json:"content" validate:"omitempty,max=10000"`
}

// NoteFromStore adapts a stored note to the API model.
func NoteFromStore(n store.Note) Note {
	return Note{
		ID:        n.ID,
		Title:     n.Title,
		Content:   n.Content,
		CreatedAt: n.CreatedAt,
		UpdatedAt: n.UpdatedAt,
	}
}

// Response converts the model to its JSON response body.
func (n Note) Response() NoteResponse {
	return NoteResponse(n)
}
