//go:build bindings

package main

import (
	"net/http"
	"os/exec"
)

// setupServer is a no-op stub under the "bindings" tag: `wails build`
// generates JS bindings by compiling and actually running the app with this
// tag set, purely to reflect over the Bind list - it never opens a real
// window, so spawning the real server here would be pointless and (since
// the binding-generation run happens from a temp directory with no sibling
// server binary) would just fail.
func setupServer() (*exec.Cmd, http.Handler, error) {
	return nil, http.NotFoundHandler(), nil
}
