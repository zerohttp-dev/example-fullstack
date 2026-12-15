package auth

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func TestNewRedisClientConnects(t *testing.T) {
	mr := miniredis.RunT(t)

	client, err := NewRedisClient("redis://" + mr.Addr())
	if err != nil {
		t.Fatalf("NewRedisClient: %v", err)
	}
	if err := client.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestNewRedisClientUnreachable(t *testing.T) {
	if _, err := NewRedisClient("redis://127.0.0.1:1"); err == nil {
		t.Fatal("NewRedisClient connected to an unreachable server")
	}
}

func TestRedisRevocation(t *testing.T) {
	mr := miniredis.RunT(t)
	client, err := NewRedisClient("redis://" + mr.Addr())
	if err != nil {
		t.Fatalf("NewRedisClient: %v", err)
	}
	defer func() { _ = client.Close() }()

	store := NewRedisRevocation(client, "test:")
	ctx := context.Background()

	// Empty identifiers and non-positive TTLs are no-ops.
	if err := store.Revoke(ctx, "", time.Minute); err != nil {
		t.Fatalf("Revoke(\"\"): %v", err)
	}
	if err := store.Revoke(ctx, "jti", 0); err != nil {
		t.Fatalf("Revoke(ttl=0): %v", err)
	}
	if revoked, err := store.IsRevoked(ctx, ""); err != nil || revoked {
		t.Fatalf("IsRevoked(\"\") = (%v, %v), want (false, nil)", revoked, err)
	}
	if consumed, err := store.Consume(ctx, "", time.Minute); err != nil || consumed {
		t.Fatalf("Consume(\"\") = (%v, %v), want (false, nil)", consumed, err)
	}
	if consumed, err := store.Consume(ctx, "jti", 0); err != nil || consumed {
		t.Fatalf("Consume(ttl=0) = (%v, %v), want (false, nil)", consumed, err)
	}

	if err := store.Revoke(ctx, "jti-1", time.Minute); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if revoked, err := store.IsRevoked(ctx, "jti-1"); err != nil || !revoked {
		t.Fatalf("IsRevoked(jti-1) = (%v, %v), want (true, nil)", revoked, err)
	}
	if revoked, err := store.IsRevoked(ctx, "jti-other"); err != nil || revoked {
		t.Fatalf("IsRevoked(jti-other) = (%v, %v), want (false, nil)", revoked, err)
	}

	// The revocation expires with the token.
	mr.FastForward(2 * time.Minute)
	if revoked, err := store.IsRevoked(ctx, "jti-1"); err != nil || revoked {
		t.Fatalf("IsRevoked(expired) = (%v, %v), want (false, nil)", revoked, err)
	}

	consumed, err := store.Consume(ctx, "jti-consume", time.Minute)
	if err != nil || !consumed {
		t.Fatalf("Consume(jti-consume) = (%v, %v), want (true, nil)", consumed, err)
	}
	consumed, err = store.Consume(ctx, "jti-consume", time.Minute)
	if err != nil || consumed {
		t.Fatalf("second Consume(jti-consume) = (%v, %v), want (false, nil)", consumed, err)
	}

	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}
