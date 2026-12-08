//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// hideWindow stops Windows from popping up a console window for a spawned
// console-subsystem process (lilypond.exe). This binary is itself a
// GUI-subsystem process (wails build sets -H windowsgui), so it has no
// console of its own for a console-subsystem child to attach to - Windows
// allocates a brand new visible console for it instead, once per spawn,
// unless this is set.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
