//go:build !windows

package piweb

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// applySudo installs data over exePath with `sudo -n` (never prompts). The
// original owner and mode are preserved, and the old binary is kept as .old
// until the swap succeeds.
func applySudo(exePath string, data []byte) error {
	info, err := os.Stat(exePath)
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("cannot determine binary ownership")
	}

	tmp, err := os.CreateTemp("", "pi-web-update-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	newPath := exePath + ".new"
	oldPath := exePath + ".old"
	steps := [][]string{
		{"cp", tmpPath, newPath},
		{"chown", fmt.Sprintf("%d:%d", st.Uid, st.Gid), newPath},
		{"chmod", fmt.Sprintf("%o", info.Mode().Perm()), newPath},
		{"mv", exePath, oldPath},
	}
	for _, step := range steps {
		if err := runSudo(step...); err != nil {
			runSudo("rm", "-f", newPath)
			return err
		}
	}
	if err := runSudo("mv", newPath, exePath); err != nil {
		runSudo("mv", oldPath, exePath)
		return err
	}
	runSudo("rm", "-f", oldPath)
	return nil
}
