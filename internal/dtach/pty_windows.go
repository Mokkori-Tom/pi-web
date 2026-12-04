//go:build windows

// Windows has no PTY here: private terminals need ConPTY (Windows 10 1809+),
// which pi-web does not use, and pi-web must also run on 1607. The terminal
// feature reports itself unsupported instead (see piweb/terminals.go).

package dtach

import (
	"errors"
	"os"
	"os/exec"
)

// ErrUnsupported is returned when a terminal is requested on Windows.
var ErrUnsupported = errors.New("private terminals are not supported on Windows")

func startPTY(cmd *exec.Cmd, cols, rows uint16) (*os.File, error) { return nil, ErrUnsupported }

func setWinsize(f *os.File, cols, rows uint16) {}
