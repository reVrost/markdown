package watch

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/fsnotify/fsnotify"
)

type FileWatcher struct {
	Changes <-chan struct{}
	Errors  <-chan error

	closeOnce sync.Once
	closeFn   func() error
}

func (w *FileWatcher) Close() error {
	if w == nil || w.closeFn == nil {
		return nil
	}
	var err error
	w.closeOnce.Do(func() {
		err = w.closeFn()
	})
	return err
}

func StartFileWatcher(ctx context.Context, path string) (*FileWatcher, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve watch path %s: %w", path, err)
	}

	targetDir := filepath.Dir(absPath)
	targetBase := filepath.Base(absPath)

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("create fs watcher: %w", err)
	}

	if err := watcher.Add(targetDir); err != nil {
		_ = watcher.Close()
		return nil, fmt.Errorf("watch %s: %w", targetDir, err)
	}

	changes := make(chan struct{}, 1)
	errs := make(chan error, 1)

	go func() {
		defer close(changes)
		defer close(errs)
		defer watcher.Close()

		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}
				if !isTargetEvent(event, absPath, targetDir, targetBase) {
					continue
				}
				select {
				case changes <- struct{}{}:
				default:
				}
			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				select {
				case errs <- fmt.Errorf("watcher error: %w", err):
				default:
				}
			}
		}
	}()

	return &FileWatcher{
		Changes: changes,
		Errors:  errs,
		closeFn: watcher.Close,
	}, nil
}

func isTargetEvent(event fsnotify.Event, targetAbsPath string, targetDir string, targetBase string) bool {
	mask := fsnotify.Write | fsnotify.Create | fsnotify.Rename | fsnotify.Remove | fsnotify.Chmod
	if event.Op&mask == 0 {
		return false
	}

	eventPath := filepath.Clean(event.Name)
	targetPath := filepath.Clean(targetAbsPath)
	if eventPath == targetPath {
		return true
	}

	return filepath.Clean(filepath.Dir(eventPath)) == filepath.Clean(targetDir) && filepath.Base(eventPath) == targetBase
}
