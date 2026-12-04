//go:build windows

package piweb

import (
	"os/exec"
	"strconv"
	"syscall"
)

// groupAttr starts a child in a new process group (pi is often a .cmd
// wrapper around node.exe, so there is a tree to stop, not one process).
func groupAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

func sessionAttr() *syscall.SysProcAttr { return groupAttr() }

// killGroup stops pid and all of its descendants.
func killGroup(pid int) {
	cmd := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Run()
}

// terminalsSupported is false: private terminals need a PTY (ConPTY, Windows
// 10 1809+), which this build does not use so that it also runs on 1607.
const terminalsSupported = false
