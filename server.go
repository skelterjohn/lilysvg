package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

// The frontend is a Vite + React app; `npm run build` in frontend/ must
// have been run before `go build`/`go run`, since go:embed needs these
// files to exist at Go build time (see README.md).
//
//go:embed frontend/dist
var distFS embed.FS

// server exposes the current build state over HTTP and pushes rebuild
// notifications to connected browser tabs over Server-Sent Events (chosen
// over a websocket library to keep this to stdlib-only dependencies).
type server struct {
	scores *scoreSet

	mu   sync.Mutex
	subs map[chan string]bool
}

func newServer(scores *scoreSet) *server {
	return &server{scores: scores, subs: map[chan string]bool{}}
}

func (s *server) broadcast(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.subs {
		select {
		case ch <- path:
		default:
		}
	}
}

func (s *server) ListenAndServe(addr string) error {
	dist, err := fs.Sub(distFS, "frontend/dist")
	if err != nil {
		log.Fatalf("frontend build not found (did you run `npm run build` in frontend/?): %v", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(dist))
	mux.HandleFunc("/api/files", s.handleFiles)
	mux.HandleFunc("/api/svg", s.handleSVG)
	mux.HandleFunc("/api/events", s.handleEvents)
	return http.ListenAndServe(addr, mux)
}

type fileInfo struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Pages int    `json:"pages"`
	Error string `json:"error,omitempty"`
}

func (s *server) handleFiles(w http.ResponseWriter, r *http.Request) {
	var out []fileInfo
	for _, p := range s.scores.order {
		sc := s.scores.scores[p]
		sc.mu.Lock()
		out = append(out, fileInfo{
			Path:  p,
			Name:  filepath.Base(p),
			Pages: len(sc.pages),
			Error: sc.lastErr,
		})
		sc.mu.Unlock()
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

func (s *server) handleSVG(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	page := 0
	if pq := r.URL.Query().Get("page"); pq != "" {
		if n, err := strconv.Atoi(pq); err == nil {
			page = n
		}
	}
	sc, ok := s.scores.scores[path]
	if !ok {
		http.Error(w, "unknown file", http.StatusNotFound)
		return
	}
	sc.mu.Lock()
	defer sc.mu.Unlock()
	if page < 0 || page >= len(sc.pages) {
		http.Error(w, "no such page", http.StatusNotFound)
		return
	}
	b, err := os.ReadFile(sc.pages[page])
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Write(b)
}

func (s *server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ch := make(chan string, 8)
	s.mu.Lock()
	s.subs[ch] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.subs, ch)
		s.mu.Unlock()
	}()

	for {
		select {
		case path := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", path)
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}
