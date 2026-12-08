package piweb

// resolveShebang is a no-op on Windows, which has no shebang lines.
func resolveShebang(command []string) []string { return command }

// useTermuxResolver is a no-op on Windows.
func useTermuxResolver() {}

// useTermuxCerts is a no-op on Windows.
func useTermuxCerts() {}
