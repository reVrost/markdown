package input

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadFromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.md")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	b, err := Read(path, os.Stdin)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if string(b) != "hello" {
		t.Fatalf("Read() = %q, want hello", string(b))
	}
}

func TestReadFromPipe(t *testing.T) {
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

	b, err := Read("", r)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if string(b) != "from-stdin" {
		t.Fatalf("Read() = %q, want from-stdin", string(b))
	}
}
