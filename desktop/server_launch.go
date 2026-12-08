//go:build !bindings

package main

import (
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const serverPort = "8788"

// setupServer spawns the lilysvg server binary as a child process and
// returns a reverse-proxy handler pointed at it, plus the *exec.Cmd so the
// caller can kill it on shutdown.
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

	if !waitForServer("http://localhost:"+serverPort+"/api/files", 10*time.Second) {
		log.Println("warning: server did not respond within 10s, opening the window anyway")
	}

	target, err := url.Parse("http://localhost:" + serverPort)
	if err != nil {
		return cmd, nil, err
	}
	return cmd, httputil.NewSingleHostReverseProxy(target), nil
}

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

func waitForServer(url string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := http.Get(url)
		if err == nil {
			resp.Body.Close()
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}
