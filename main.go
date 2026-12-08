package main

import (
	"flag"
	"fmt"
	"log"
	"path/filepath"
)

func main() {
	port := flag.Int("port", 8787, "port to serve on")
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

	// Build in the background rather than blocking startup on it: the
	// server used to not accept a single connection until every initial
	// file had finished building, so one slow score held up the whole app
	// opening even though /api/files already reports a per-file "building"
	// flag the frontend polls for exactly this case.
	go scores.buildAll()

	addr := fmt.Sprintf("localhost:%d", *port)
	log.Printf("lilysvg serving at http://%s", addr)
	if err := srv.ListenAndServe(addr); err != nil {
		log.Fatal(err)
	}
}
