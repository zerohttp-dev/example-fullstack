package auth

import (
	"context"
	"encoding/json"
	"time"

	"go.zerohttp.dev/zerohttp/v2/middleware/jwtauth"
)

// RevocationStore is the atomic revocation backend used by NewTokenStore.
type RevocationStore interface {
	Revoke(ctx context.Context, jti string, ttl time.Duration) error
	IsRevoked(ctx context.Context, jti string) (bool, error)
	Consume(ctx context.Context, jti string, ttl time.Duration) (bool, error)
	Close() error
}

// TokenStore signs, validates, revokes, and atomically consumes tokens.
type TokenStore = jwtauth.Store

// tokenStore keeps HS256 validation and generation from the core store while
// delegating revocation and consumption to RevocationStore.
type tokenStore struct {
	*jwtauth.HS256Store
	revocation RevocationStore
}

// NewTokenStore returns a store that signs and validates with secret and
// revokes through the given backend. If revocation is nil, revocations are
// kept in memory for the life of the process.
func NewTokenStore(secret []byte, opts jwtauth.HS256Config, revocation RevocationStore) TokenStore {
	if revocation == nil {
		revocation = newMemoryRevocation()
	}
	return &tokenStore{
		HS256Store: jwtauth.NewHS256Store(secret, opts),
		revocation: revocation,
	}
}

func (s *tokenStore) Revoke(ctx context.Context, claims map[string]any) error {
	jti, ttl, ok := revocationTarget(claims)
	if !ok {
		return nil
	}
	return s.revocation.Revoke(ctx, jti, ttl)
}

func (s *tokenStore) IsRevoked(ctx context.Context, claims map[string]any) (bool, error) {
	jti := jwtauth.GetJTI(claims)
	if jti == "" {
		return false, nil
	}
	return s.revocation.IsRevoked(ctx, jti)
}

func (s *tokenStore) Consume(ctx context.Context, claims map[string]any) (bool, error) {
	jti := jwtauth.GetJTI(claims)
	exp := expirationFromClaims(claims)
	if jti == "" || exp.IsZero() {
		return false, jwtauth.ErrTokenNotConsumable
	}
	ttl := time.Until(exp)
	if ttl <= 0 {
		return false, nil
	}
	return s.revocation.Consume(ctx, jti, ttl)
}

// revocationTarget returns the token identifier and remaining lifetime for a
// revocable claims map. ok is false when the token has no jti or expiration.
func revocationTarget(claims map[string]any) (string, time.Duration, bool) {
	jti := jwtauth.GetJTI(claims)
	exp := expirationFromClaims(claims)
	if jti == "" || exp.IsZero() {
		return "", 0, false
	}
	ttl := time.Until(exp)
	return jti, ttl, ttl > 0
}

// expirationFromClaims reads the exp claim as a time.Time. It accepts the
// numeric types produced by common JWT libraries.
func expirationFromClaims(claims map[string]any) time.Time {
	switch exp := claims[jwtauth.JWTClaimExpiration].(type) {
	case float64:
		return time.Unix(int64(exp), 0)
	case int64:
		return time.Unix(exp, 0)
	case int:
		return time.Unix(int64(exp), 0)
	case json.Number:
		if i, err := exp.Int64(); err == nil {
			return time.Unix(i, 0)
		}
		if f, err := exp.Float64(); err == nil {
			return time.Unix(int64(f), 0)
		}
	case time.Time:
		return exp
	}
	return time.Time{}
}

var (
	_ RevocationStore = (*memoryRevocation)(nil)
	_ RevocationStore = (*redisRevocation)(nil)
)
