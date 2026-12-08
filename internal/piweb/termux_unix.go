//go:build !windows

package piweb

import (
	"bufio"
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// termuxPrefix is where Termux keeps what other systems keep under /usr.
func termuxPrefix() string {
	if p := os.Getenv("PREFIX"); p != "" {
		return p
	}
	return "/data/data/com.termux/files/usr"
}

// resolveShebang makes a script's interpreter explicit when the kernel could
// not find it on its own. npm installs pi as a "#!/usr/bin/env node" script,
// and Termux has no /usr/bin/env: shells get the path rewritten by
// termux-exec, but Go's exec does not go through it. On systems where the
// interpreter exists, command is returned unchanged.
func resolveShebang(command []string) []string {
	if len(command) == 0 {
		return command
	}
	script, err := exec.LookPath(command[0])
	if err != nil {
		return command
	}
	interp, args, ok := readShebang(script)
	if !ok {
		return command
	}
	if _, err := os.Stat(interp); err == nil {
		return command
	}
	if filepath.Base(interp) == "env" {
		for len(args) > 0 && strings.HasPrefix(args[0], "-") {
			args = args[1:] // e.g. env -S
		}
		if len(args) == 0 {
			return command
		}
		path, err := exec.LookPath(args[0])
		if err != nil {
			return command
		}
		interp, args = path, args[1:]
	} else {
		path := filepath.Join(termuxPrefix(), "bin", filepath.Base(interp))
		if _, err := os.Stat(path); err != nil {
			return command
		}
		interp = path
	}
	out := append([]string{interp}, args...)
	out = append(out, script)
	return append(out, command[1:]...)
}

// readShebang returns the interpreter and its arguments from a "#!" line.
func readShebang(path string) (string, []string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", nil, false
	}
	defer f.Close()
	line, err := bufio.NewReader(f).ReadString('\n')
	if err != nil && line == "" {
		return "", nil, false
	}
	rest, ok := strings.CutPrefix(line, "#!")
	if !ok {
		return "", nil, false
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "", nil, false
	}
	return fields[0], fields[1:], true
}

// useTermuxResolver points Go's DNS resolver at Termux's resolv.conf.
// Without /etc/resolv.conf, Go asks localhost:53, so pi's update check fails
// with "connection refused" on Android. Does nothing where /etc/resolv.conf
// exists.
func useTermuxResolver() {
	if _, err := os.Stat("/etc/resolv.conf"); err == nil {
		return
	}
	f, err := os.Open(filepath.Join(termuxPrefix(), "etc", "resolv.conf"))
	if err != nil {
		return
	}
	defer f.Close()
	servers := parseNameservers(f)
	if len(servers) == 0 {
		return
	}
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			var err error
			for _, s := range servers {
				var c net.Conn
				if c, err = d.DialContext(ctx, network, net.JoinHostPort(s, "53")); err == nil {
					return c, nil
				}
			}
			return nil, err
		},
	}
}

// useTermuxCerts points Go's TLS at Termux's CA bundle. A GOOS=linux build
// looks for roots only under /etc/ssl and /etc/pki, which Android lacks, so
// HTTPS fails with "certificate signed by unknown authority". Does nothing
// where either exists or SSL_CERT_FILE/SSL_CERT_DIR is already set.
func useTermuxCerts() {
	if os.Getenv("SSL_CERT_FILE") != "" || os.Getenv("SSL_CERT_DIR") != "" {
		return
	}
	for _, dir := range []string{"/etc/ssl", "/etc/pki"} {
		if _, err := os.Stat(dir); err == nil {
			return
		}
	}
	bundle := filepath.Join(termuxPrefix(), "etc", "tls", "cert.pem")
	if _, err := os.Stat(bundle); err == nil {
		os.Setenv("SSL_CERT_FILE", bundle)
	}
}

// parseNameservers returns the "nameserver" addresses of a resolv.conf.
func parseNameservers(f *os.File) []string {
	var servers []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 && fields[0] == "nameserver" {
			servers = append(servers, fields[1])
		}
	}
	return servers
}
