package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
)

func main() {
	port := flag.Int("port", 8787, "port to serve on")
	lilypondPath := flag.String("lilypond", "", "path to the lilypond binary (auto-detected if omitted)")
	flag.Parse()

	files := flag.Args()
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "usage: lilysvg [-port N] [-lilypond PATH] file.ly [file2.ly ...]")
		os.Exit(1)
	}

	abs := make([]string, len(files))
	for i, f := range files {
		a, err := filepath.Abs(f)
		if err != nil {
			log.Fatalf("resolving %s: %v", f, err)
		}
		abs[i] = a
	}

	lily, err := resolveLilypond(*lilypondPath)
	if err != nil {
		log.Fatalf("finding lilypond: %v", err)
	}
	log.Printf("using lilypond: %s", lily)

	scores := newScoreSet(lily, abs)
	scores.buildAll()

	srv := newServer(scores)

	w, err := newWatcher(scores, srv.broadcast)
	if err != nil {
		log.Fatalf("starting watcher: %v", err)
	}
	go w.run()

	addr := fmt.Sprintf("localhost:%d", *port)
	log.Printf("lilysvg serving at http://%s", addr)
	if err := srv.ListenAndServe(addr); err != nil {
		log.Fatal(err)
	}
}
