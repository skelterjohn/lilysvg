//go:build !bindings

package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
)

// setupApp does the real startup work - resolving the active lilypond
// version, building the initial scores, starting the watcher, and opening a
// plain TCP listener alongside the handler the Wails window uses directly
// (so the app also stays reachable from a regular browser tab or Vite's dev
// proxy, not just the native window).
//
// Gated behind !bindings: `wails build` compiles and actually runs a
// "bindings"-tagged build just to reflect over main.go's Bind list (see
// setup_bindings.go) - a build machine without a LilyPond install would
// otherwise fail here (no lilypond found) before Wails ever got to that
// step, the same class of bug the old subprocess-spawning version of this
// app hit for the same reason.
func setupApp() http.Handler {
	port := flag.Int("port", 8787, "port to also serve plain HTTP on (for a browser tab, or Vite's dev proxy)")
	lilypondPath := flag.String("lilypond", "", "path to the lilypond binary (auto-detected if omitted)")
	flag.Parse()

	files := flag.Args()
	if len(files) == 0 {
		log.Printf("no files given on startup; open one with the + button")
	}

	abs := make([]string, len(files))
	for i, f := range files {
		a, err := filepath.Abs(f)
		if err != nil {
			log.Fatalf("resolving %s: %v", f, err)
		}
		abs[i] = a
	}

	vc, err := newVersionConfig(*lilypondPath)
	if err != nil {
		log.Fatalf("setting up lilypond versions: %v", err)
	}
	lily := vc.activePath()
	if lily == "" {
		log.Fatalf("no lilypond installation found or configured; pass -lilypond /path/to/lilypond")
	}
	log.Printf("using lilypond: %s", lily)

	scores := newScoreSet(lily, abs)
	srv := newServer(scores, vc)

	w, err := newWatcher(scores)
	if err != nil {
		log.Fatalf("starting watcher: %v", err)
	}
	srv.watchDir = w.watchDir
	go w.run()

	go scores.buildAll()

	mux := srv.Mux()

	go func() {
		addr := fmt.Sprintf("localhost:%d", *port)
		log.Printf("also serving at http://%s", addr)
		if err := http.ListenAndServe(addr, mux); err != nil {
			log.Printf("plain http listener: %v", err)
		}
	}()

	return mux
}
