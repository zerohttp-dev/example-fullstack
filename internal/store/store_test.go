package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func newUser(t *testing.T, s DataStore, email string) User {
	t.Helper()
	u, err := s.CreateUser(context.Background(), User{Name: "Test", Email: email})
	if err != nil {
		t.Fatalf("CreateUser(%q): %v", email, err)
	}
	return u
}

func TestCreateUserRejectsDuplicateEmailCaseInsensitively(t *testing.T) {
	s := NewMemory()
	newUser(t, s, "Demo@Example.com")

	_, err := s.CreateUser(context.Background(), User{Name: "Other", Email: "demo@example.COM"})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
}

func TestUserByEmailIsCaseInsensitive(t *testing.T) {
	s := NewMemory()
	created := newUser(t, s, "Demo@Example.com")

	got, err := s.UserByEmail(context.Background(), "DEMO@example.com")
	if err != nil {
		t.Fatalf("UserByEmail: %v", err)
	}
	if got.ID != created.ID {
		t.Fatalf("got user %q, want %q", got.ID, created.ID)
	}
}

func TestNotesAreScopedToOwner(t *testing.T) {
	ctx := context.Background()
	s := NewMemory()
	alice := newUser(t, s, "alice@example.com")
	bob := newUser(t, s, "bob@example.com")

	note, err := s.CreateNote(ctx, alice.ID, "Alice's note", "")
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}

	if _, err := s.NoteByID(ctx, bob.ID, note.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bob read alice's note: err = %v", err)
	}
	if _, err := s.UpdateNote(ctx, bob.ID, note.ID, new("hijacked"), nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bob updated alice's note: err = %v", err)
	}
	if err := s.DeleteNote(ctx, bob.ID, note.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bob deleted alice's note: err = %v", err)
	}

	notes, err := s.ListNotes(ctx, alice.ID, "", 0)
	if err != nil {
		t.Fatalf("ListNotes: %v", err)
	}
	if len(notes) != 1 {
		t.Fatal("alice's note disappeared after bob's failed operations")
	}
}

func TestListNotesSearchAndLimit(t *testing.T) {
	ctx := context.Background()
	s := NewMemory()
	u := newUser(t, s, "alice@example.com")

	mustCreateNote(t, s, u.ID, "Groceries", "milk and eggs")
	mustCreateNote(t, s, u.ID, "Ideas", "grocery list app")
	mustCreateNote(t, s, u.ID, "Unrelated", "nothing to see")

	count := func(query string, limit int) int {
		t.Helper()
		notes, err := s.ListNotes(ctx, u.ID, query, limit)
		if err != nil {
			t.Fatalf("ListNotes(%q, %d): %v", query, limit, err)
		}
		return len(notes)
	}

	if got := count("", 0); got != 3 {
		t.Fatalf("expected 3 notes, got %d", got)
	}
	// "grocer" is a substring of "Groceries", so both notes match.
	if got := count("grocer", 0); got != 2 {
		t.Fatalf("expected 2 matches for 'grocer', got %d", got)
	}
	if got := count("grocer", 1); got != 1 {
		t.Fatalf("expected limit of 1, got %d", got)
	}
	if got := count("nothing", 0); got != 1 {
		t.Fatalf("expected 1 match for 'nothing', got %d", got)
	}
}

func mustCreateNote(t *testing.T, s DataStore, userID, title, content string) Note {
	t.Helper()
	n, err := s.CreateNote(context.Background(), userID, title, content)
	if err != nil {
		t.Fatalf("CreateNote(%q): %v", title, err)
	}
	return n
}

func TestMemoryPing(t *testing.T) {
	if err := NewMemory().Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}
}

func TestMemoryNotFoundLookups(t *testing.T) {
	ctx := context.Background()
	s := NewMemory()

	if _, err := s.UserByEmail(ctx, "missing@example.com"); !errors.Is(err, ErrNotFound) {
		t.Errorf("UserByEmail error = %v, want ErrNotFound", err)
	}
	if _, err := s.NoteByID(ctx, "usr_1", "note_missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("NoteByID error = %v, want ErrNotFound", err)
	}
}

func TestCreateUserRequiresEmail(t *testing.T) {
	if _, err := NewMemory().CreateUser(context.Background(), User{Name: "No Email"}); err == nil {
		t.Fatal("CreateUser accepted an empty email")
	}
}

func TestUserByID(t *testing.T) {
	s := NewMemory()
	created := newUser(t, s, "alice@example.com")

	got, err := s.UserByID(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("UserByID: %v", err)
	}
	if got.ID != created.ID || got.Email != created.Email {
		t.Fatalf("UserByID = %+v, want %+v", got, created)
	}

	if _, err := s.UserByID(context.Background(), "usr_missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("UserByID(usr_missing) error = %v, want ErrNotFound", err)
	}
}

func TestUpdateNoteFields(t *testing.T) {
	ctx := context.Background()
	s := NewMemory()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }

	u := newUser(t, s, "alice@example.com")
	n := mustCreateNote(t, s, u.ID, "Title", "Content")

	title := "New title"
	now = now.Add(time.Minute)
	updated, err := s.UpdateNote(ctx, u.ID, n.ID, &title, nil)
	if err != nil {
		t.Fatalf("UpdateNote(title): %v", err)
	}
	if updated.Title != title || updated.Content != "Content" {
		t.Fatalf("UpdateNote(title) = %+v", updated)
	}
	if !updated.UpdatedAt.Equal(now) {
		t.Fatalf("UpdatedAt = %v, want %v", updated.UpdatedAt, now)
	}

	content := "New content"
	now = now.Add(time.Minute)
	updated, err = s.UpdateNote(ctx, u.ID, n.ID, nil, &content)
	if err != nil {
		t.Fatalf("UpdateNote(content): %v", err)
	}
	if updated.Title != title || updated.Content != content {
		t.Fatalf("UpdateNote(content) = %+v", updated)
	}
	if !updated.UpdatedAt.Equal(now) {
		t.Fatalf("UpdatedAt = %v, want %v", updated.UpdatedAt, now)
	}

	if _, err := s.UpdateNote(ctx, u.ID, "note_missing", &title, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateNote(note_missing) error = %v, want ErrNotFound", err)
	}
}

func TestDeleteNote(t *testing.T) {
	ctx := context.Background()
	s := NewMemory()
	u := newUser(t, s, "alice@example.com")
	n := mustCreateNote(t, s, u.ID, "Gone", "")

	if err := s.DeleteNote(ctx, u.ID, n.ID); err != nil {
		t.Fatalf("DeleteNote: %v", err)
	}
	if _, err := s.NoteByID(ctx, u.ID, n.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("NoteByID after delete error = %v, want ErrNotFound", err)
	}
	if err := s.DeleteNote(ctx, u.ID, n.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second DeleteNote error = %v, want ErrNotFound", err)
	}
}
