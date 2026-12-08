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
	notify func(path string)
}

func newWatcher(scores *scoreSet, notify func(path string)) (*watcher, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	dirs := map[string]bool{}
	for _, p := range scores.order {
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
			if _, watched := w.scores.scores[path]; !watched {
				continue
			}
			if t, exists := debounce[path]; exists {
				t.Stop()
			}
			debounce[path] = time.AfterFunc(150*time.Millisecond, func() {
				w.scores.build(path)
				w.notify(path)
			})
		case err, ok := <-w.fsw.Errors:
			if !ok {
				return
			}
			log.Printf("watch error: %v", err)
		}
	}
}
