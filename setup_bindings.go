//go:build bindings

package main

import "net/http"

// setupApp is a no-op stub under the "bindings" tag - see setup.go for why.
func setupApp() http.Handler {
	return http.NotFoundHandler()
}
