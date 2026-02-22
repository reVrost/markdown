package watch

import (
	"path/filepath"
	"testing"

	"github.com/fsnotify/fsnotify"
)

func TestIsTargetEvent(t *testing.T) {
	targetPath := filepath.Clean("/tmp/notes.md")
	targetDir := filepath.Dir(targetPath)
	targetBase := filepath.Base(targetPath)

	tests := []struct {
		name  string
		event fsnotify.Event
		want  bool
	}{
		{name: "write target", event: fsnotify.Event{Name: targetPath, Op: fsnotify.Write}, want: true},
		{name: "create target", event: fsnotify.Event{Name: targetPath, Op: fsnotify.Create}, want: true},
		{name: "different file", event: fsnotify.Event{Name: filepath.Join(targetDir, "other.md"), Op: fsnotify.Write}, want: false},
		{name: "different dir same base", event: fsnotify.Event{Name: filepath.Join("/tmp/other", targetBase), Op: fsnotify.Write}, want: false},
		{name: "unsupported event", event: fsnotify.Event{Name: targetPath, Op: 0}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isTargetEvent(tt.event, targetPath, targetDir, targetBase)
			if got != tt.want {
				t.Fatalf("isTargetEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}
