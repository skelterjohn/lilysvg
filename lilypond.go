package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// resolveLilypond finds the lilypond binary to use. An explicit path always
// wins; otherwise it tries PATH, then (on Windows) the well-known versioned
// install directories. This is a stopgap until the real version-picker
// (docs/design.md) exists.
func resolveLilypond(explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	if p, err := exec.LookPath("lilypond"); err == nil {
		return p, nil
	}
	if p := findWindowsLilypond(); p != "" {
		return p, nil
	}
	return "", fmt.Errorf("lilypond not found on PATH; pass -lilypond /path/to/lilypond")
}

func findWindowsLilypond() string {
	patterns := []string{
		`C:\Program Files\lilypond-*\bin\lilypond.exe`,
		`C:\Program Files (x86)\lilypond-*\bin\lilypond.exe`,
	}
	var found []string
	for _, pat := range patterns {
		matches, _ := filepath.Glob(pat)
		found = append(found, matches...)
	}
	if len(found) == 0 {
		return ""
	}
	// Naive lexical sort: works for same-width version numbers (2.20 vs
	// 2.26) but not across width changes (2.4 vs 2.26). Fine for a
	// stopgap; the real version picker won't need to guess at all.
	sort.Strings(found)
	return found[len(found)-1]
}

// score tracks one watched .ly file and the SVG page(s) built from it.
type score struct {
	mu      sync.Mutex
	path    string // absolute path to the .ly file
	dir     string
	base    string // filename without extension
	pages   []string
	lastErr string
}

// scoreSet is the live set of watched files. It starts from the command-line
// arguments but can grow and shrink at runtime via open()/close(), called
// from the /api/open and /api/close handlers.
type scoreSet struct {
	lily string

	mu     sync.RWMutex
	scores map[string]*score
	order  []string // display/open order
}

func newScoreSet(lily string, paths []string) *scoreSet {
	ss := &scoreSet{lily: lily, scores: map[string]*score{}}
	for _, p := range paths {
		ss.open(p)
	}
	return ss
}

// open adds path to the set if it isn't already there. Returns true if it
// was actually added (false if it was already open).
func (ss *scoreSet) open(path string) bool {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if _, exists := ss.scores[path]; exists {
		return false
	}
	dir := filepath.Dir(path)
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	ss.scores[path] = &score{path: path, dir: dir, base: base}
	ss.order = append(ss.order, path)
	return true
}

// close removes path from the set and deletes its generated SVG pages.
func (ss *scoreSet) close(path string) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	s, ok := ss.scores[path]
	if !ok {
		return
	}
	s.mu.Lock()
	s.cleanOutputs()
	s.mu.Unlock()
	delete(ss.scores, path)
	for i, p := range ss.order {
		if p == path {
			ss.order = append(ss.order[:i], ss.order[i+1:]...)
			break
		}
	}
}

// list returns a snapshot of the currently open paths, in open order.
func (ss *scoreSet) list() []string {
	ss.mu.RLock()
	defer ss.mu.RUnlock()
	out := make([]string, len(ss.order))
	copy(out, ss.order)
	return out
}

func (ss *scoreSet) get(path string) (*score, bool) {
	ss.mu.RLock()
	defer ss.mu.RUnlock()
	s, ok := ss.scores[path]
	return s, ok
}

func (ss *scoreSet) buildAll() {
	for _, p := range ss.list() {
		ss.build(p)
	}
}

func (ss *scoreSet) build(path string) {
	s, ok := ss.get(path)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	s.cleanOutputs()

	cmd := exec.Command(ss.lily, "-dbackend=svg", "-dpoint-and-click", "-o", s.base, s.path)
	cmd.Dir = s.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		s.lastErr = string(out)
		s.pages = nil
		return
	}
	s.lastErr = ""
	s.pages = s.collectPages()
}

func (s *score) cleanOutputs() {
	os.Remove(filepath.Join(s.dir, s.base+".svg"))
	candidates, _ := filepath.Glob(filepath.Join(s.dir, s.base+"-*.svg"))
	for _, f := range candidates {
		if pageNumRe.MatchString(filepath.Base(f)) {
			os.Remove(f)
		}
	}
}

// LilyPond's SVG backend names a single-page score "<base>.svg", and a
// multi-page score "<base>-1.svg", "<base>-2.svg", etc. (not "-pageN.svg",
// despite what the docs' phrasing might suggest).
var pageNumRe = regexp.MustCompile(`-(\d+)\.svg$`)

func (s *score) collectPages() []string {
	var pages []string
	single := filepath.Join(s.dir, s.base+".svg")
	if _, err := os.Stat(single); err == nil {
		pages = append(pages, single)
	}
	candidates, _ := filepath.Glob(filepath.Join(s.dir, s.base+"-*.svg"))
	var multi []string
	for _, f := range candidates {
		if pageNumRe.MatchString(filepath.Base(f)) {
			multi = append(multi, f)
		}
	}
	sort.Slice(multi, func(i, j int) bool {
		return pageNum(multi[i]) < pageNum(multi[j])
	})
	pages = append(pages, multi...)
	return pages
}

func pageNum(p string) int {
	m := pageNumRe.FindStringSubmatch(p)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}
