package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadInputFromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.md")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	b, err := readInput(path, os.Stdin)
	if err != nil {
		t.Fatalf("readInput() error = %v", err)
	}
	if string(b) != "hello" {
		t.Fatalf("readInput() = %q, want hello", string(b))
	}
}

func TestReadInputFromPipe(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Pipe() error = %v", err)
	}
	defer r.Close()

	if _, err := w.Write([]byte("from-stdin")); err != nil {
		t.Fatalf("pipe write error = %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("pipe close error = %v", err)
	}

	b, err := readInput("", r)
	if err != nil {
		t.Fatalf("readInput() error = %v", err)
	}
	if string(b) != "from-stdin" {
		t.Fatalf("readInput() = %q, want from-stdin", string(b))
	}
}
