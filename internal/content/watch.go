package content

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

type WatchEvent struct {
	Snapshot *Snapshot
	Err      error
}

// Watch debounces source edits and loads the complete tree for every candidate.
// Invalid candidates are reported and never emitted as snapshots.
func Watch(ctx context.Context, sourceRoot, assetRoot string, debounce time.Duration) (<-chan WatchEvent, error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("create content watcher: %w", err)
	}
	addDirectories := func() error {
		return filepath.WalkDir(sourceRoot, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return watcher.Add(path)
			}
			return nil
		})
	}
	if err := addDirectories(); err != nil {
		watcher.Close()
		return nil, fmt.Errorf("watch content directory: %w", err)
	}
	events := make(chan WatchEvent, 1)
	go func() {
		defer close(events)
		defer watcher.Close()
		var timer *time.Timer
		var timerC <-chan time.Time
		reset := func() {
			if timer == nil {
				timer = time.NewTimer(debounce)
			} else {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(debounce)
			}
			timerC = timer.C
		}
		for {
			select {
			case <-ctx.Done():
				if timer != nil {
					timer.Stop()
				}
				return
			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				select {
				case events <- WatchEvent{Err: fmt.Errorf("content watcher: %w", err)}:
				default:
				}
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}
				if event.Op&fsnotify.Create != 0 {
					_ = addDirectories()
				}
				if strings.EqualFold(filepath.Ext(event.Name), ".toml") {
					reset()
				}
			case <-timerC:
				timerC = nil
				snapshot, loadErr := Load(sourceRoot, assetRoot)
				result := WatchEvent{Snapshot: snapshot, Err: loadErr}
				select {
				case events <- result:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return events, nil
}
