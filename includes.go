package main

import (
	"os"
	"path/filepath"
	"regexp"
)

// includeRe matches LilyPond's \include "path/to/file.ly" directive.
var includeRe = regexp.MustCompile(`\\include\s*"([^"]+)"`)

// parseIncludes reads path and returns the absolute paths of the files it
// \includes. A relative include is resolved against path's own directory,
// not the top-level score's - LilyPond does the same, which is why a
// shared "_common.ly" one directory below a score can itself \include
// "../bbarred.ly" relative to itself rather than to whatever score ends up
// including it.
func parseIncludes(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	dir := filepath.Dir(path)
	var out []string
	for _, m := range includeRe.FindAllStringSubmatch(string(b), -1) {
		abs, err := filepath.Abs(filepath.Join(dir, m[1]))
		if err == nil {
			out = append(out, abs)
		}
	}
	return out
}

// collectIncludes returns every file root \includes, transitively (not
// root itself), deduplicated - so the watcher can also catch edits to a
// shared included file, not just the top-level score file.
func collectIncludes(root string) []string {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return nil
	}
	seen := map[string]bool{rootAbs: true}
	var out []string
	queue := []string{rootAbs}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, inc := range parseIncludes(cur) {
			if seen[inc] {
				continue
			}
			seen[inc] = true
			out = append(out, inc)
			queue = append(queue, inc)
		}
	}
	return out
}

// dirsOf returns the deduplicated set of directories containing paths.
func dirsOf(paths []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range paths {
		d := filepath.Dir(p)
		if seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out
}
