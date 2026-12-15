package api

import (
	"context"
	"errors"
	"testing"

	"go.zerohttp.dev/example-fullstack/internal/store"
)

func TestSeedIsIdempotent(t *testing.T) {
	ctx := context.Background()
	data := store.NewMemory()

	if err := seed(ctx, data); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := seed(ctx, data); err != nil {
		t.Fatalf("second seed: %v", err)
	}

	user, err := data.UserByEmail(ctx, "demo@example.com")
	if err != nil {
		t.Fatalf("UserByEmail: %v", err)
	}
	if user.Name != "Demo User" {
		t.Fatalf("seeded user = %+v, want Demo User", user)
	}
}

func TestSeedStoreFailure(t *testing.T) {
	boom := errors.New("store unavailable")
	err := seed(context.Background(), failingSeedStore{err: boom})
	if !errors.Is(err, boom) {
		t.Fatalf("seed error = %v, want %v", err, boom)
	}
}

// failingSeedStore fails user creation for seed tests.
type failingSeedStore struct {
	store.DataStore
	err error
}

func (s failingSeedStore) CreateUser(context.Context, store.User) (store.User, error) {
	return store.User{}, s.err
}
