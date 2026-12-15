package models

import (
	"encoding/json"
	"testing"
)

func TestTokenResponse(t *testing.T) {
	raw, err := json.Marshal(TokenResponse{Token: "csrf-token"})
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}

	var body map[string]string
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if body["token"] != "csrf-token" {
		t.Fatalf("token = %q, want csrf-token", body["token"])
	}
}
