package main

import (
	"log"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
)

// watcher rebuilds a score whenever its source file changes on disk.
// Directories are watched (not files directly) so that editors which save
// via remove-and-rename are still caught.
type watcher struct {
	fsw    *fsnotify.Watcher
	scores *scoreSet
	notify func(path, status string)
}

func newWatcher(scores *scoreSet, notify func(path, status string)) (*watcher, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	dirs := map[string]bool{}
	for _, p := range scores.list() {
		dirs[filepath.Dir(p)] = true
	}
	for d := range dirs {
		if err := fsw.Add(d); err != nil {
			fsw.Close()
			return nil, err
		}
	}
	return &watcher{fsw: fsw, scores: scores, notify: notify}, nil
}

// watchDir starts watching an additional directory - called when a file is
// opened at runtime (via /api/open) whose directory wasn't already watched.
// Safe to call for an already-watched directory.
func (w *watcher) watchDir(dir string) error {
	return w.fsw.Add(dir)
}

func (w *watcher) run() {
	debounce := map[string]*time.Timer{}
	for {
		select {
		case ev, ok := <-w.fsw.Events:
			if !ok {
				return
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) == 0 {
				continue
			}
			path := ev.Name
			if _, watched := w.scores.get(path); !watched {
				continue
			}
			if t, exists := debounce[path]; exists {
				t.Stop()
			}
			debounce[path] = time.AfterFunc(150*time.Millisecond, func() {
				w.notify(path, "building")
				w.scores.build(path)
				w.notify(path, "done")
			})
		case err, ok := <-w.fsw.Errors:
			if !ok {
				return
			}
			log.Printf("watch error: %v", err)
		}
	}
}
