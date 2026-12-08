//go:build !bindings

package main

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

const serverPort = "8788"

// setupServer spawns the lilysvg server binary as a child process and
// returns a handler pointed at it, plus the *exec.Cmd so the caller can
// kill it on shutdown.
//
// The handler doesn't wait for the server to be ready before returning:
// an early version of this blocked on a fixed timeout before calling
// wails.Run, which meant a server that happened to take a bit longer to
// build its initial file(s) (multi-page scores can easily take more than
// the 10s that used to be allowed) left the window showing a failed load
// that needed a manual refresh. Instead the handler itself serves a
// self-refreshing "starting up" page until a background readiness check
// succeeds, then switches to proxying for real - no guessed timeout, no
// manual refresh.
func setupServer() (*exec.Cmd, http.Handler, error) {
	serverBin, err := findServerBinary()
	if err != nil {
		return nil, nil, fmt.Errorf("finding lilysvg server binary (build it first: go build -o lilysvg.exe . from the repo root): %w", err)
	}

	args := append([]string{"-port", serverPort}, os.Args[1:]...)
	cmd := exec.Command(serverBin, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return nil, nil, fmt.Errorf("starting lilysvg server: %w", err)
	}

	target, err := url.Parse("http://localhost:" + serverPort)
	if err != nil {
		return cmd, nil, err
	}
	proxy := httputil.NewSingleHostReverseProxy(target)

	state := &serverReadyState{}
	go state.watch(cmd, "http://localhost:"+serverPort+"/api/files")

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if state.ready.Load() {
			proxy.ServeHTTP(w, r)
			return
		}
		state.mu.Lock()
		failed := state.exitErr
		state.mu.Unlock()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if failed != nil {
			fmt.Fprintf(w, waitingPageHTML, "", "lilysvg server exited before starting up: "+failed.Error())
		} else {
			fmt.Fprintf(w, waitingPageHTML, `<meta http-equiv="refresh" content="1">`, "Starting lilysvg…")
		}
	})

	return cmd, handler, nil
}

type serverReadyState struct {
	ready   atomic.Bool
	mu      sync.Mutex
	exitErr error
}

// watch polls url until it responds, or stops early if cmd exits first
// (so a server that fails fast shows an error instead of refreshing
// forever against a target that will never come up).
func (s *serverReadyState) watch(cmd *exec.Cmd, url string) {
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-exited:
			s.mu.Lock()
			s.exitErr = err
			if s.exitErr == nil {
				s.exitErr = fmt.Errorf("exited with no error (likely a usage problem)")
			}
			s.mu.Unlock()
			return
		case <-ticker.C:
			resp, err := http.Get(url)
			if err == nil {
				resp.Body.Close()
				s.ready.Store(true)
				return
			}
		}
	}
}

const waitingPageHTML = `<!doctype html>
<html>
<head>
<meta charset="utf-8">
<title>lilysvg</title>
%s
<style>
  body { font-family: system-ui, sans-serif; background: #1e1e1e; color: #eee; display: flex; align-items: center; justify-content: center; height: 100vh; margin: 0; }
</style>
</head>
<body>
  <p>%s</p>
</body>
</html>
`

// findServerBinary looks next to this executable first (the expected layout
// once both are built side by side), then one directory up (useful when
// running the desktop binary via `go run .` from desktop/ during
// development, with the server binary at the repo root), then falls back
// to PATH.
func findServerBinary() (string, error) {
	candidates := []string{"lilysvg.exe", "lilysvg"}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		for _, c := range candidates {
			if fileExists(filepath.Join(dir, c)) {
				return filepath.Join(dir, c), nil
			}
			if fileExists(filepath.Join(dir, "..", c)) {
				return filepath.Join(dir, "..", c), nil
			}
		}
	}
	return exec.LookPath("lilysvg")
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
