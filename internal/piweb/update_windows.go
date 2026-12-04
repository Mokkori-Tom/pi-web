//go:build windows

package piweb

import "errors"

// applySudo has no Windows equivalent; self-update on Windows only works when
// the install directory is writable by the user (or is disabled with
// -update-interval 0).
func applySudo(exePath string, data []byte) error {
	return errors.New("self-update needs a writable install directory on Windows")
}
