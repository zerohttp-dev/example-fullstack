package web

import (
	"io/fs"
	"testing"
)

func TestDistIsEmbedded(t *testing.T) {
	entries, err := fs.ReadDir(Dist, "dist")
	if err != nil {
		t.Fatalf("read embedded dist: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("embedded dist directory is empty")
	}

	info, err := fs.Stat(Dist, "dist/.gitignore")
	if err != nil {
		t.Fatalf("stat dist/.gitignore: %v", err)
	}
	if info.IsDir() {
		t.Fatal("dist/.gitignore is a directory")
	}
}
