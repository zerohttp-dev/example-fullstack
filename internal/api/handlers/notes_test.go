package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	zh "go.zerohttp.dev/zerohttp/v2"
	"go.zerohttp.dev/zerohttp/v2/middleware/jwtauth"

	"go.zerohttp.dev/example-fullstack/internal/models"
	"go.zerohttp.dev/example-fullstack/internal/store"
)

func TestNotesHandlerCRUD(t *testing.T) {
	h := &NotesHandler{Store: store.NewMemory()}
	w := httptest.NewRecorder()
	userID := "usr_1"

	first, err := h.Create(
		w,
		requestWithUser(http.MethodPost, "/api/notes", userID),
		&models.NoteCreateRequest{Title: "Alpha", Content: "first body"},
	)
	if err != nil {
		t.Fatalf("Create first note: %v", err)
	}
	if first.ID == "" || first.Title != "Alpha" {
		t.Fatalf("Create = %+v, want an Alpha note with an ID", first)
	}

	if _, err := h.Create(
		w,
		requestWithUser(http.MethodPost, "/api/notes", userID),
		&models.NoteCreateRequest{Title: "Beta", Content: "second body"},
	); err != nil {
		t.Fatalf("Create second note: %v", err)
	}

	all, err := h.List(w, requestWithUser(http.MethodGet, "/api/notes", userID), &models.NotesListRequest{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(all.Notes) != 2 {
		t.Fatalf("List returned %d notes, want 2", len(all.Notes))
	}

	filtered, err := h.List(w, requestWithUser(http.MethodGet, "/api/notes", userID), &models.NotesListRequest{Query: "alp"})
	if err != nil {
		t.Fatalf("List with query: %v", err)
	}
	if len(filtered.Notes) != 1 || filtered.Notes[0].ID != first.ID {
		t.Fatalf("List with query = %+v, want only Alpha", filtered.Notes)
	}

	limit := 1
	limited, err := h.List(w, requestWithUser(http.MethodGet, "/api/notes", userID), &models.NotesListRequest{Limit: &limit})
	if err != nil {
		t.Fatalf("List with limit: %v", err)
	}
	if len(limited.Notes) != 1 {
		t.Fatalf("List with limit returned %d notes, want 1", len(limited.Notes))
	}

	got, err := h.Get(w, requestWithUser(http.MethodGet, "/api/notes/"+first.ID, userID), &models.NotePathRequest{ID: first.ID})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ID != first.ID || got.Content != "first body" {
		t.Fatalf("Get = %+v, want the first note", got)
	}

	title := "Alpha edited"
	updated, err := h.Update(
		w,
		requestWithUser(http.MethodPatch, "/api/notes/"+first.ID, userID),
		&models.NoteUpdateRequest{ID: first.ID, Title: &title},
	)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Title != title || updated.Content != "first body" {
		t.Fatalf("Update = %+v, want title %q and the original content", updated, title)
	}

	empty := ""
	cleared, err := h.Update(
		w,
		requestWithUser(http.MethodPatch, "/api/notes/"+first.ID, userID),
		&models.NoteUpdateRequest{ID: first.ID, Content: &empty},
	)
	if err != nil {
		t.Fatalf("Update content: %v", err)
	}
	if cleared.Content != "" || cleared.Title != title {
		t.Fatalf("Update content = %+v, want empty content and title %q", cleared, title)
	}

	if _, err := h.Delete(w, requestWithUser(http.MethodDelete, "/api/notes/"+first.ID, userID), &models.NotePathRequest{ID: first.ID}); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := h.Get(w, requestWithUser(http.MethodGet, "/api/notes/"+first.ID, userID), &models.NotePathRequest{ID: first.ID}); err == nil {
		t.Fatal("Get after Delete succeeded, want not found")
	}
}

func TestNotesHandlerRequiresUser(t *testing.T) {
	h := &NotesHandler{Store: store.NewMemory()}
	r := requestWithUser(http.MethodGet, "/api/notes", "")
	w := httptest.NewRecorder()

	calls := map[string]func() error{
		"list": func() error {
			_, err := h.List(w, r, &models.NotesListRequest{})
			return err
		},
		"get": func() error {
			_, err := h.Get(w, r, &models.NotePathRequest{ID: "note_1"})
			return err
		},
		"create": func() error {
			_, err := h.Create(w, r, &models.NoteCreateRequest{Title: "Title"})
			return err
		},
		"update": func() error {
			title := "Title"
			_, err := h.Update(w, r, &models.NoteUpdateRequest{ID: "note_1", Title: &title})
			return err
		},
		"delete": func() error {
			_, err := h.Delete(w, r, &models.NotePathRequest{ID: "note_1"})
			return err
		},
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			assertProblem(t, call(), http.StatusUnauthorized)
		})
	}
}

func TestNotesHandlerErrors(t *testing.T) {
	h := &NotesHandler{Store: store.NewMemory()}
	w := httptest.NewRecorder()
	userID := "usr_1"

	t.Run("update without fields", func(t *testing.T) {
		_, err := h.Update(
			w,
			requestWithUser(http.MethodPatch, "/api/notes/missing", userID),
			&models.NoteUpdateRequest{ID: "missing"},
		)
		assertProblem(t, err, http.StatusBadRequest)
	})

	t.Run("get missing note", func(t *testing.T) {
		_, err := h.Get(
			w,
			requestWithUser(http.MethodGet, "/api/notes/missing", userID),
			&models.NotePathRequest{ID: "missing"},
		)
		assertProblem(t, err, http.StatusNotFound)
	})

	t.Run("update missing note", func(t *testing.T) {
		title := "Title"
		_, err := h.Update(
			w,
			requestWithUser(http.MethodPatch, "/api/notes/missing", userID),
			&models.NoteUpdateRequest{ID: "missing", Title: &title},
		)
		assertProblem(t, err, http.StatusNotFound)
	})

	t.Run("delete missing note", func(t *testing.T) {
		_, err := h.Delete(
			w,
			requestWithUser(http.MethodDelete, "/api/notes/missing", userID),
			&models.NotePathRequest{ID: "missing"},
		)
		assertProblem(t, err, http.StatusNotFound)
	})
}

func TestNotesHandlerStoreFailure(t *testing.T) {
	boom := errors.New("database unavailable")
	h := &NotesHandler{Store: failingNotesStore{err: boom}}
	w := httptest.NewRecorder()
	r := requestWithUser(http.MethodGet, "/api/notes", "usr_1")

	calls := map[string]func() error{
		"list": func() error {
			_, err := h.List(w, r, &models.NotesListRequest{})
			return err
		},
		"get": func() error {
			_, err := h.Get(w, r, &models.NotePathRequest{ID: "note_1"})
			return err
		},
		"create": func() error {
			_, err := h.Create(w, r, &models.NoteCreateRequest{Title: "Title"})
			return err
		},
		"update": func() error {
			title := "Title"
			_, err := h.Update(w, r, &models.NoteUpdateRequest{ID: "note_1", Title: &title})
			return err
		},
		"delete": func() error {
			_, err := h.Delete(w, r, &models.NotePathRequest{ID: "note_1"})
			return err
		},
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			if err := call(); !errors.Is(err, boom) {
				t.Fatalf("error = %v, want %v", err, boom)
			}
		})
	}
}

func TestNotesHandlerRegisterRoutes(t *testing.T) {
	app := zh.New()
	(&NotesHandler{Store: store.NewMemory()}).RegisterRoutes(app)

	for _, route := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/notes"},
		{http.MethodPost, "/api/notes"},
		{http.MethodGet, "/api/notes/{id}"},
		{http.MethodPatch, "/api/notes/{id}"},
		{http.MethodDelete, "/api/notes/{id}"},
	} {
		if _, ok := app.RouteHandler(route.method, route.path); !ok {
			t.Errorf("%s %s is not registered", route.method, route.path)
		}
	}
}

func assertProblem(t *testing.T, err error, status int) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want a %d problem detail", status)
	}
	pd := (*zh.ProblemDetail)(nil)
	if !errors.As(err, &pd) {
		t.Fatalf("error = %T, want *ProblemDetail", err)
	}
	if pd.Status != status {
		t.Fatalf("problem status = %d, want %d", pd.Status, status)
	}
}

// failingNotesStore implements store.DataStore and returns err from every note
// operation.
type failingNotesStore struct {
	store.DataStore
	err error
}

func (s failingNotesStore) ListNotes(context.Context, string, string, int) ([]store.Note, error) {
	return nil, s.err
}

func (s failingNotesStore) CreateNote(context.Context, string, string, string) (store.Note, error) {
	return store.Note{}, s.err
}

func (s failingNotesStore) NoteByID(context.Context, string, string) (store.Note, error) {
	return store.Note{}, s.err
}

func (s failingNotesStore) UpdateNote(context.Context, string, string, *string, *string) (store.Note, error) {
	return store.Note{}, s.err
}

func (s failingNotesStore) DeleteNote(context.Context, string, string) error {
	return s.err
}

func TestNotesHandlerHTTPLifecycle(t *testing.T) {
	h := newNotesTestServer(store.NewMemory(), "usr_1")

	w := serveJSON(t, h, http.MethodPost, "/api/notes", map[string]string{"title": "First", "content": "Hello"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", w.Code, w.Body.String())
	}

	var created models.NoteResponse
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.ID == "" || created.Title != "First" {
		t.Fatalf("created = %+v", created)
	}

	w = serveJSON(t, h, http.MethodPatch, "/api/notes/"+created.ID,
		map[string]string{"title": "Renamed"})
	if w.Code != http.StatusOK {
		t.Fatalf("update status = %d, body = %s", w.Code, w.Body.String())
	}
	var updated models.NoteResponse
	if err := json.Unmarshal(w.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode update: %v", err)
	}
	if updated.Title != "Renamed" {
		t.Fatalf("title = %q, want Renamed", updated.Title)
	}

	w = serveJSON(t, h, http.MethodGet, "/api/notes", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list status = %d", w.Code)
	}
	var list models.NotesListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Notes) != 1 || list.Notes[0].ID != created.ID {
		t.Fatalf("list = %+v, want the created note", list.Notes)
	}

	w = serveJSON(t, h, http.MethodDelete, "/api/notes/"+created.ID, nil)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d", w.Code)
	}

	w = serveJSON(t, h, http.MethodGet, "/api/notes/"+created.ID, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("get after delete status = %d, want 404", w.Code)
	}
}

func TestNotesHandlerHTTPErrors(t *testing.T) {
	h := newNotesTestServer(store.NewMemory(), "usr_1")

	if w := serveJSON(t, h, http.MethodPatch, "/api/notes/note_missing", map[string]string{}); w.Code != http.StatusBadRequest {
		t.Errorf("empty update status = %d, want 400", w.Code)
	}
	if w := serveJSON(t, h, http.MethodPatch, "/api/notes/note_missing", map[string]string{"title": "x"}); w.Code != http.StatusNotFound {
		t.Errorf("missing update status = %d, want 404", w.Code)
	}
	if w := serveJSON(t, h, http.MethodDelete, "/api/notes/note_missing", nil); w.Code != http.StatusNotFound {
		t.Errorf("missing delete status = %d, want 404", w.Code)
	}
}

func TestNotesHandlerHTTPRejectsZeroLimit(t *testing.T) {
	h := newNotesTestServer(store.NewMemory(), "usr_1")

	if w := serveJSON(t, h, http.MethodGet, "/api/notes?limit=0", nil); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("limit=0 status = %d, want 422", w.Code)
	}
	if w := serveJSON(t, h, http.MethodGet, "/api/notes?limit=1", nil); w.Code != http.StatusOK {
		t.Errorf("limit=1 status = %d, want 200", w.Code)
	}
}

func TestNotesHandlerIsolatesUsers(t *testing.T) {
	h := &NotesHandler{Store: store.NewMemory()}
	w := httptest.NewRecorder()

	created, err := h.Create(
		w,
		requestWithUser(http.MethodPost, "/api/notes", "usr_alice"),
		&models.NoteCreateRequest{Title: "Alice's secret"},
	)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	_, err = h.Get(
		w,
		requestWithUser(http.MethodGet, "/api/notes/"+created.ID, "usr_bob"),
		&models.NotePathRequest{ID: created.ID},
	)
	assertProblem(t, err, http.StatusNotFound)
}

func newNotesTestServer(data store.DataStore, userID string) http.Handler {
	app := zh.New()
	app.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims := jwtauth.HS256Claims{jwtauth.JWTClaimSubject: userID}
			ctx := context.WithValue(r.Context(), jwtauth.ClaimsContextKey, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	})
	(&NotesHandler{Store: data}).RegisterRoutes(app)
	return app
}
