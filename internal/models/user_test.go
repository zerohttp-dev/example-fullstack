package models

import (
	"encoding/json"
	"testing"
	"time"

	"go.zerohttp.dev/example-fullstack/internal/store"
)

func TestUserFromStore(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	stored := store.User{
		ID:           "usr_1",
		Name:         "Ada",
		Email:        "ada@example.com",
		PasswordHash: "secret-hash",
		CreatedAt:    created,
	}

	got := UserFromStore(stored)
	if got.ID != stored.ID || got.Name != stored.Name || got.Email != stored.Email {
		t.Fatalf("UserFromStore = %+v, want ID %q, name %q, email %q", got, stored.ID, stored.Name, stored.Email)
	}
	if !got.CreatedAt.Equal(created) {
		t.Fatalf("UserFromStore createdAt = %v, want %v", got.CreatedAt, created)
	}
}

func TestUserResponse(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	model := User{
		ID:        "usr_1",
		Name:      "Ada",
		Email:     "ada@example.com",
		CreatedAt: created,
	}

	resp := model.Response()
	if resp != UserResponse(model) {
		t.Fatalf("Response() = %+v, want %+v", resp, UserResponse(model))
	}

	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}

	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	for _, key := range []string{"id", "name", "email", "created_at"} {
		if _, ok := body[key]; !ok {
			t.Errorf("JSON body is missing %q: %s", key, raw)
		}
	}
	if _, ok := body["password_hash"]; ok {
		t.Errorf("JSON body includes the password hash: %s", raw)
	}
}
