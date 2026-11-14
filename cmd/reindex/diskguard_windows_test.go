package main

import (
	"path/filepath"
	"testing"
)

func TestStatfsFreeWindows(t *testing.T) {
	dir := t.TempDir()
	if _, err := statfsFree(dir); err != nil {
		t.Fatalf("existing directory: %v", err)
	}
	if _, err := statfsFree(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("expected an error for a missing directory")
	}
}
