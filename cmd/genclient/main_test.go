package main

import (
	"path/filepath"
	"testing"
)

func TestGeneratedClientIsCurrent(t *testing.T) {
	out := filepath.Join("..", "..", "web", "src", "api")
	if err := run(out, true); err != nil {
		t.Fatalf("generated client is stale; run go run ./cmd/genclient: %v", err)
	}
}

func TestDocumentDescribeDeleteWithoutBody(t *testing.T) {
	doc, err := document()
	if err != nil {
		t.Fatalf("document: %v", err)
	}

	item := doc.Paths["/api/notes/{id}"]
	if item == nil || item.Delete == nil {
		t.Fatal("document is missing DELETE /api/notes/{id}")
	}
	if item.Delete.RequestBody != nil {
		t.Error("DELETE /api/notes/{id} must not declare a request body")
	}
}
