//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// hideWindow stops Windows from popping up a console window for the
// console-subsystem lilysvg server binary when it's spawned from this
// GUI-subsystem app. Without this, closing that console kills the server
// (and with it, the window's AssetServer proxy target).
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
