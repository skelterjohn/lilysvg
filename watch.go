package main

import (
	"log"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// watcher rebuilds a score whenever its source file, or any file it
// (transitively) \includes, changes on disk. Directories are watched (not
// files directly) so that editors which save via remove-and-rename are
// still caught.
type watcher struct {
	fsw     *fsnotify.Watcher
	scores  *scoreSet
	mu      sync.Mutex
	watched map[string]bool // directories already added to fsw, so repeat calls (e.g. every rebuild re-resolving \includes) are no-ops
}

func newWatcher(scores *scoreSet) (*watcher, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &watcher{fsw: fsw, scores: scores, watched: map[string]bool{}}
	for _, p := range scores.list() {
		if err := w.watchDir(filepath.Dir(p)); err != nil {
			fsw.Close()
			return nil, err
		}
	}
	return w, nil
}

// watchDir starts watching an additional directory - called when a file is
// opened at runtime (via /api/open), or when a build discovers a new
// \include living somewhere not already watched (see scoreSet.build).
// Safe to call repeatedly for an already-watched directory.
func (w *watcher) watchDir(dir string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.watched[dir] {
		return nil
	}
	if err := w.fsw.Add(dir); err != nil {
		return err
	}
	w.watched[dir] = true
	return nil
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
			// The changed path might be a top-level score, a shared
			// \included file (e.g. a "_common.ly"), both, or - once a
			// watched directory also holds files nobody includes - neither.
			// Debounce per *affected score*, not per changed path: a save
			// to a shared include can implicate several scores at once,
			// each wanting its own independent debounce/rebuild.
			for _, scorePath := range w.scores.scoresAffectedBy(ev.Name) {
				scorePath := scorePath
				if t, exists := debounce[scorePath]; exists {
					t.Stop()
				}
				debounce[scorePath] = time.AfterFunc(150*time.Millisecond, func() {
					w.scores.build(scorePath)
				})
			}
		case err, ok := <-w.fsw.Errors:
			if !ok {
				return
			}
			log.Printf("watch error: %v", err)
		}
	}
}
