package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"go.zerohttp.dev/zerohttp/v2/middleware/jwtauth"
)

func newTestStore() TokenStore {
	return NewTokenStore([]byte("test-secret-that-is-at-least-32-bytes!"), jwtauth.HS256Config{Issuer: "test"}, nil)
}

func TestTokenStoreRevokesByJTI(t *testing.T) {
	s := newTestStore()
	claims := map[string]any{
		jwtauth.JWTClaimSubject:    "usr_1",
		jwtauth.JWTClaimJWTID:      "jti-1",
		jwtauth.JWTClaimExpiration: float64(time.Now().Add(time.Hour).Unix()),
	}

	revoked, err := s.IsRevoked(context.Background(), claims)
	if err != nil || revoked {
		t.Fatalf("IsRevoked before Revoke = (%v, %v), want (false, nil)", revoked, err)
	}

	if err := s.Revoke(context.Background(), claims); err != nil {
		t.Fatalf("Revoke: %v", err)
	}

	revoked, err = s.IsRevoked(context.Background(), claims)
	if err != nil || !revoked {
		t.Fatalf("IsRevoked after Revoke = (%v, %v), want (true, nil)", revoked, err)
	}
}

func TestMemoryRevocationPrunesExpiredEntries(t *testing.T) {
	m := newMemoryRevocation()
	ctx := context.Background()

	if err := m.Revoke(ctx, "jti-expired", time.Nanosecond); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	time.Sleep(time.Millisecond)

	revoked, err := m.IsRevoked(ctx, "jti-expired")
	if err != nil || revoked {
		t.Fatalf("IsRevoked on expired entry = (%v, %v), want (false, nil)", revoked, err)
	}

	m.mu.Lock()
	size := len(m.revoked)
	m.mu.Unlock()
	if size != 0 {
		t.Fatalf("expired entry was not pruned, map size = %d", size)
	}
}

func TestMemoryRevocationIgnoresEmptyJTI(t *testing.T) {
	m := newMemoryRevocation()
	ctx := context.Background()

	if err := m.Revoke(ctx, "", time.Minute); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	revoked, err := m.IsRevoked(ctx, "")
	if err != nil || revoked {
		t.Fatalf("IsRevoked without jti = (%v, %v), want (false, nil)", revoked, err)
	}
}

// fakeRevocation records calls so the TokenStore delegation can be tested
// without Redis.
type fakeRevocation struct {
	revoked map[string]bool
	lastTTL time.Duration
}

func (f *fakeRevocation) Revoke(_ context.Context, jti string, ttl time.Duration) error {
	if f.revoked == nil {
		f.revoked = map[string]bool{}
	}
	f.revoked[jti] = true
	f.lastTTL = ttl
	return nil
}

func (f *fakeRevocation) IsRevoked(_ context.Context, jti string) (bool, error) {
	return f.revoked[jti], nil
}

func (f *fakeRevocation) Consume(_ context.Context, jti string, ttl time.Duration) (bool, error) {
	if f.revoked[jti] {
		return false, nil
	}
	if f.revoked == nil {
		f.revoked = map[string]bool{}
	}
	f.revoked[jti] = true
	f.lastTTL = ttl
	return true, nil
}

func (f *fakeRevocation) Close() error {
	return nil
}

func TestTokenStoreDelegatesToRevocationStore(t *testing.T) {
	fake := &fakeRevocation{}
	s := NewTokenStore([]byte("test-secret-that-is-at-least-32-bytes!"), jwtauth.HS256Config{}, fake)
	ctx := context.Background()

	claims := map[string]any{
		jwtauth.JWTClaimJWTID:      "jti-redis",
		jwtauth.JWTClaimExpiration: float64(time.Now().Add(time.Hour).Unix()),
	}
	if err := s.Revoke(ctx, claims); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if !fake.revoked["jti-redis"] {
		t.Fatal("Revoke did not reach the injected store")
	}
	if fake.lastTTL < 59*time.Minute || fake.lastTTL > time.Hour {
		t.Fatalf("ttl = %v, want about an hour", fake.lastTTL)
	}

	revoked, err := s.IsRevoked(ctx, claims)
	if err != nil || !revoked {
		t.Fatalf("IsRevoked = (%v, %v), want (true, nil)", revoked, err)
	}
}

func TestTokenStoreSkipsUnrevocableClaims(t *testing.T) {
	fake := &fakeRevocation{}
	s := NewTokenStore([]byte("test-secret-that-is-at-least-32-bytes!"), jwtauth.HS256Config{}, fake)
	ctx := context.Background()

	for _, claims := range []map[string]any{
		{jwtauth.JWTClaimSubject: "usr_1"},
		{
			jwtauth.JWTClaimJWTID:      "jti-expired",
			jwtauth.JWTClaimExpiration: float64(time.Now().Add(-time.Minute).Unix()),
		},
	} {
		if err := s.Revoke(ctx, claims); err != nil {
			t.Fatalf("Revoke: %v", err)
		}
	}
	if len(fake.revoked) != 0 {
		t.Fatalf("unexpected revocations: %v", fake.revoked)
	}
}

func TestTokenStoreGenerateAndValidate(t *testing.T) {
	s := newTestStore()
	ctx := context.Background()

	token, err := s.Generate(ctx, jwtauth.HS256Claims{
		jwtauth.JWTClaimSubject: "usr_1",
		jwtauth.JWTClaimJWTID:   "jti-1",
	}, jwtauth.AccessToken, time.Minute)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	claims, err := s.Validate(ctx, token)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if subject, _ := claimsAsMapForTest(claims)[jwtauth.JWTClaimSubject].(string); subject != "usr_1" {
		t.Fatalf("subject = %q, want usr_1", subject)
	}
}

func claimsAsMapForTest(claims jwtauth.JWTClaims) map[string]any {
	if m, ok := claims.(map[string]any); ok {
		return m
	}
	if m, ok := claims.(jwtauth.HS256Claims); ok {
		return m
	}
	return nil
}

func TestTokenStoreConsumeRejectsUnconsumableClaims(t *testing.T) {
	s := newTestStore()
	ctx := context.Background()

	for _, claims := range []map[string]any{
		{jwtauth.JWTClaimSubject: "usr_1"},
		{jwtauth.JWTClaimJWTID: "jti-1"},
	} {
		consumed, err := s.Consume(ctx, claims)
		if consumed || !errors.Is(err, jwtauth.ErrTokenNotConsumable) {
			t.Fatalf("Consume(%v) = (%v, %v), want (false, ErrTokenNotConsumable)", claims, consumed, err)
		}
	}

	consumed, err := s.Consume(ctx, map[string]any{
		jwtauth.JWTClaimJWTID:      "jti-expired",
		jwtauth.JWTClaimExpiration: float64(time.Now().Add(-time.Minute).Unix()),
	})
	if consumed || err != nil {
		t.Fatalf("Consume(expired) = (%v, %v), want (false, nil)", consumed, err)
	}
}

func TestTokenStoreConsumeIsAtomic(t *testing.T) {
	s := newTestStore()
	claims := map[string]any{
		jwtauth.JWTClaimJWTID:      "jti-race",
		jwtauth.JWTClaimExpiration: float64(time.Now().Add(time.Hour).Unix()),
	}

	const callers = 20
	var wg sync.WaitGroup
	results := make(chan bool, callers)
	for range callers {
		wg.Go(func() {
			consumed, err := s.Consume(context.Background(), claims)
			if err != nil {
				t.Errorf("Consume: %v", err)
			}
			results <- consumed
		})
	}
	wg.Wait()
	close(results)

	winners := 0
	for consumed := range results {
		if consumed {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("Consume winners = %d, want 1", winners)
	}

	revoked, err := s.IsRevoked(context.Background(), claims)
	if err != nil || !revoked {
		t.Fatalf("IsRevoked = (%v, %v), want (true, nil)", revoked, err)
	}
}

func TestTokenStoreIsRevokedWithoutJTI(t *testing.T) {
	s := newTestStore()

	revoked, err := s.IsRevoked(context.Background(), map[string]any{
		jwtauth.JWTClaimSubject: "usr_1",
	})
	if err != nil || revoked {
		t.Fatalf("IsRevoked without jti = (%v, %v), want (false, nil)", revoked, err)
	}
}

func TestMemoryRevocationConsume(t *testing.T) {
	m := newMemoryRevocation()
	ctx := context.Background()

	if consumed, err := m.Consume(ctx, "", time.Minute); err != nil || consumed {
		t.Fatalf("Consume(\"\") = (%v, %v), want (false, nil)", consumed, err)
	}
	if consumed, err := m.Consume(ctx, "jti", 0); err != nil || consumed {
		t.Fatalf("Consume(ttl=0) = (%v, %v), want (false, nil)", consumed, err)
	}

	consumed, err := m.Consume(ctx, "jti", time.Minute)
	if err != nil || !consumed {
		t.Fatalf("Consume = (%v, %v), want (true, nil)", consumed, err)
	}
	consumed, err = m.Consume(ctx, "jti", time.Minute)
	if err != nil || consumed {
		t.Fatalf("second Consume = (%v, %v), want (false, nil)", consumed, err)
	}

	// An expired revocation can be consumed again.
	m.mu.Lock()
	m.revoked["jti-expired"] = time.Now().Add(-time.Minute)
	m.mu.Unlock()
	consumed, err = m.Consume(ctx, "jti-expired", time.Minute)
	if err != nil || !consumed {
		t.Fatalf("Consume(expired) = (%v, %v), want (true, nil)", consumed, err)
	}

	if err := m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestMemoryRevocationPrunesOnRevoke(t *testing.T) {
	m := newMemoryRevocation()
	now := time.Now()

	m.mu.Lock()
	for i := range pruningThreshold - 1 {
		m.revoked[fmt.Sprintf("expired-%d", i)] = now.Add(-time.Minute)
	}
	m.mu.Unlock()

	if err := m.Revoke(context.Background(), "fresh", time.Hour); err != nil {
		t.Fatalf("Revoke: %v", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.revoked["fresh"]; !ok {
		t.Fatal("pruning removed the live revocation")
	}
	if len(m.revoked) != 1 {
		t.Fatalf("map size = %d, want 1 after pruning", len(m.revoked))
	}
}

func TestExpirationFromClaims(t *testing.T) {
	want := time.Unix(1_700_000_000, 0)

	tests := map[string]struct {
		value any
		want  time.Time
	}{
		"float64":           {float64(want.Unix()), want},
		"int64":             {want.Unix(), want},
		"int":               {int(want.Unix()), want},
		"json.Number int":   {json.Number("1700000000"), want},
		"json.Number float": {json.Number("1700000000.9"), want},
		"time.Time":         {want, want},
		"invalid number":    {json.Number("not-a-number"), time.Time{}},
		"string":            {"1700000000", time.Time{}},
		"missing":           {nil, time.Time{}},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := expirationFromClaims(map[string]any{
				jwtauth.JWTClaimExpiration: tc.value,
			})
			if !got.Equal(tc.want) {
				t.Fatalf("expirationFromClaims(%v) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}
