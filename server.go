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
	"strings"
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
	scores   *scoreSet
	versions *versionConfig
	watchDir func(string) error // set by main() once the watcher exists

	mu   sync.Mutex
	subs map[chan buildEvent]bool
}

// buildEvent is pushed over SSE both when a rebuild starts ("building" - so
// the frontend can grey out stale content while it waits) and when it
// finishes ("done" - so it knows to refetch).
type buildEvent struct {
	Path   string `json:"path"`
	Status string `json:"status"`
}

func newServer(scores *scoreSet, versions *versionConfig) *server {
	return &server{scores: scores, versions: versions, subs: map[chan buildEvent]bool{}}
}

func (s *server) broadcast(path, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ev := buildEvent{Path: path, Status: status}
	for ch := range s.subs {
		select {
		case ch <- ev:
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
	mux.HandleFunc("/api/open", s.handleOpen)
	mux.HandleFunc("/api/close", s.handleClose)
	mux.HandleFunc("/api/lilypond", s.handleLilypondList)
	mux.HandleFunc("/api/lilypond/active", s.handleLilypondActive)
	mux.HandleFunc("/api/lilypond/add", s.handleLilypondAdd)
	return http.ListenAndServe(addr, mux)
}

type fileInfo struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Pages int    `json:"pages"`
	Error string `json:"error,omitempty"`
}

func (s *server) handleFiles(w http.ResponseWriter, r *http.Request) {
	out := []fileInfo{}
	for _, p := range s.scores.list() {
		sc, ok := s.scores.get(p)
		if !ok {
			continue
		}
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
	sc, ok := s.scores.get(path)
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

type pathRequest struct {
	Path string `json:"path"`
}

func (s *server) handleOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req pathRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Path) == "" {
		http.Error(w, "missing path", http.StatusBadRequest)
		return
	}
	abs, err := filepath.Abs(req.Path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	st, err := os.Stat(abs)
	if err != nil {
		http.Error(w, "file not found: "+abs, http.StatusNotFound)
		return
	}
	if st.IsDir() {
		http.Error(w, "not a file: "+abs, http.StatusBadRequest)
		return
	}

	isNew := s.scores.open(abs)
	if isNew && s.watchDir != nil {
		if err := s.watchDir(filepath.Dir(abs)); err != nil {
			log.Printf("watch %s: %v", filepath.Dir(abs), err)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"path": abs})

	if isNew {
		go func() {
			s.broadcast(abs, "building")
			s.scores.build(abs)
			s.broadcast(abs, "done")
		}()
	} else {
		s.broadcast(abs, "done")
	}
}

func (s *server) handleClose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req pathRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Path == "" {
		http.Error(w, "missing path", http.StatusBadRequest)
		return
	}
	s.scores.close(req.Path)
	s.broadcast(req.Path, "done")
	w.WriteHeader(http.StatusNoContent)
}

type lilypondListResponse struct {
	Versions []lilypondVersion `json:"versions"`
	Active   string            `json:"active"`
}

func (s *server) handleLilypondList(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(lilypondListResponse{
		Versions: s.versions.list(),
		Active:   s.versions.activePath(),
	})
}

// rebuildAllAndBroadcast rebuilds every open file concurrently, broadcasting
// each one as it finishes - run in the background after switching versions,
// so a rebuild that takes several seconds (easily true for a multi-page
// score) doesn't leave the triggering request hanging. Concurrent, not
// sequential: a slow file (score.mu only guards that one score's own build
// state) would otherwise block every other open file from even starting its
// rebuild until its turn came up, which looked indistinguishable from the
// version switch not having taken effect at all.
func (s *server) rebuildAllAndBroadcast() {
	var wg sync.WaitGroup
	for _, p := range s.scores.list() {
		wg.Add(1)
		go func(p string) {
			defer wg.Done()
			s.broadcast(p, "building")
			s.scores.build(p)
			s.broadcast(p, "done")
		}(p)
	}
	wg.Wait()
}

// handleLilypondActive switches which lilypond binary builds run with, then
// rebuilds every currently open file in the background so the effect is
// immediate rather than waiting for the next edit.
func (s *server) handleLilypondActive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req pathRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Path == "" {
		http.Error(w, "missing path", http.StatusBadRequest)
		return
	}
	if err := s.versions.setActive(req.Path); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.scores.setLily(req.Path)
	w.WriteHeader(http.StatusNoContent)
	go s.rebuildAllAndBroadcast()
}

// handleLilypondAdd registers a new lilypond binary (probing it to confirm
// it's actually runnable and to derive its version label) and makes it
// active.
func (s *server) handleLilypondAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req pathRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Path) == "" {
		http.Error(w, "missing path", http.StatusBadRequest)
		return
	}
	v, err := s.versions.add(req.Path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.versions.setActive(v.Path); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.scores.setLily(v.Path)
	go s.rebuildAllAndBroadcast()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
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

	ch := make(chan buildEvent, 8)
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
		case ev := <-ch:
			b, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}
