//go:build !windows

package main

import "os/exec"

// hideWindow is only meaningful on Windows (see hidewindow_windows.go).
func hideWindow(cmd *exec.Cmd) {}
