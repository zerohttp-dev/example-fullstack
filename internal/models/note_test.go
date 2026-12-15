package models

import (
	"encoding/json"
	"testing"
	"time"

	"go.zerohttp.dev/example-fullstack/internal/store"
)

func TestNoteFromStore(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	updated := created.Add(time.Hour)
	stored := store.Note{
		ID:        "note_1",
		UserID:    "usr_1",
		Title:     "First",
		Content:   "body",
		CreatedAt: created,
		UpdatedAt: updated,
	}

	got := NoteFromStore(stored)
	if got.ID != stored.ID || got.Title != stored.Title || got.Content != stored.Content {
		t.Fatalf("NoteFromStore = %+v, want ID %q, title %q, content %q", got, stored.ID, stored.Title, stored.Content)
	}
	if !got.CreatedAt.Equal(created) || !got.UpdatedAt.Equal(updated) {
		t.Fatalf("NoteFromStore timestamps = %v/%v, want %v/%v", got.CreatedAt, got.UpdatedAt, created, updated)
	}
}

func TestNoteResponse(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	updated := created.Add(time.Hour)
	model := Note{
		ID:        "note_1",
		Title:     "First",
		Content:   "body",
		CreatedAt: created,
		UpdatedAt: updated,
	}

	resp := model.Response()
	if resp != NoteResponse(model) {
		t.Fatalf("Response() = %+v, want %+v", resp, NoteResponse(model))
	}

	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}

	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	for _, key := range []string{"id", "title", "content", "created_at", "updated_at"} {
		if _, ok := body[key]; !ok {
			t.Errorf("JSON body is missing %q: %s", key, raw)
		}
	}
	if _, ok := body["UpdatedAt"]; ok {
		t.Errorf("JSON body uses Go field names: %s", raw)
	}
}
