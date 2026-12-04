//go:build !windows

package piweb

import "syscall"

// groupAttr starts a child in its own process group so killGroup can signal
// it together with its descendants.
func groupAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }

// sessionAttr detaches a child into its own session (terminal servers).
func sessionAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }

// killGroup terminates the process group led by pid.
func killGroup(pid int) { _ = syscall.Kill(-pid, syscall.SIGTERM) }

const terminalsSupported = true
