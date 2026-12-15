package handlers

import (
	"testing"

	"go.zerohttp.dev/zerohttp/v2/middleware/jwtauth"
)

func TestClaimsAsMap(t *testing.T) {
	plain := map[string]any{"sub": "usr_1"}
	if got := claimsAsMap(plain); len(got) != 1 || got["sub"] != "usr_1" {
		t.Fatalf("claimsAsMap(map[string]any) = %v", got)
	}

	hs := jwtauth.HS256Claims{"sub": "usr_2"}
	if got := claimsAsMap(hs); got["sub"] != "usr_2" {
		t.Fatalf("claimsAsMap(HS256Claims) = %v", got)
	}

	// Named map types are not map[string]any, so they take the reflection path.
	type customClaims map[string]any
	custom := customClaims{"sub": "usr_3", "scope": "read"}
	got := claimsAsMap(custom)
	if got["sub"] != "usr_3" || got["scope"] != "read" {
		t.Fatalf("claimsAsMap(customClaims) = %v", got)
	}

	for name, claims := range map[string]jwtauth.JWTClaims{
		"wrong value type": map[string]string{"sub": "usr_4"},
		"non-map":          "claims",
		"nil":              nil,
	} {
		if got := claimsAsMap(claims); got != nil {
			t.Errorf("%s: claimsAsMap = %v, want nil", name, got)
		}
	}
}
