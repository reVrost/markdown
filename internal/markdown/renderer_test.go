package markdown

import (
	"strings"
	"testing"
)

func TestRenderFragment(t *testing.T) {
	r := New(false)
	out, err := r.RenderFragment([]byte("# Title\n\n- a\n- b\n"))
	if err != nil {
		t.Fatalf("RenderFragment() error = %v", err)
	}

	s := string(out)
	if !strings.Contains(s, "<h1") {
		t.Fatalf("expected heading HTML, got %q", s)
	}
	if !strings.Contains(s, "<ul>") {
		t.Fatalf("expected list HTML, got %q", s)
	}
}

func TestRenderDocument(t *testing.T) {
	r := New(false)
	out, err := r.RenderDocument([]byte("hello"), DocumentOptions{Title: "Doc"})
	if err != nil {
		t.Fatalf("RenderDocument() error = %v", err)
	}

	s := string(out)
	if !strings.Contains(s, "<title>Doc</title>") {
		t.Fatalf("expected title in document, got %q", s)
	}
	if !strings.Contains(s, "<main class=\"markdown-body\">") {
		t.Fatalf("expected markdown body wrapper, got %q", s)
	}
}
