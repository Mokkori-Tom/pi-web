//go:build !windows

package piweb

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeExec(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestResolveShebangMissingEnv(t *testing.T) {
	dir := t.TempDir()
	node := filepath.Join(dir, "node")
	writeExec(t, node, "#!/bin/sh\n")
	pi := filepath.Join(dir, "pi")
	writeExec(t, pi, "#!/nonexistent/usr/bin/env node\nconsole.log(1)\n")
	t.Setenv("PATH", dir)

	got := resolveShebang([]string{"pi", "--version"})
	want := []string{node, pi, "--version"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestResolveShebangMissingInterpreterUsesPrefix(t *testing.T) {
	prefix := t.TempDir()
	if err := os.Mkdir(filepath.Join(prefix, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	sh := filepath.Join(prefix, "bin", "sh")
	writeExec(t, sh, "")
	t.Setenv("PREFIX", prefix)
	script := filepath.Join(t.TempDir(), "s")
	writeExec(t, script, "#!/nonexistent/bin/sh -e\n")

	got := resolveShebang([]string{script})
	want := []string{sh, "-e", script}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestResolveShebangUnchanged(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "s")
	writeExec(t, script, "#!/bin/sh\n")
	bin := filepath.Join(dir, "b")
	writeExec(t, bin, "\x7fELF")
	for _, cmd := range [][]string{{script, "a"}, {bin}, {"does-not-exist"}} {
		if got := resolveShebang(cmd); !slices.Equal(got, cmd) {
			t.Errorf("resolveShebang(%q) = %q, want unchanged", cmd, got)
		}
	}
}

func TestParseNameservers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "resolv.conf")
	if err := os.WriteFile(path, []byte("# c\nnameserver 8.8.8.8\noptions x\nnameserver 2001:4860:4860::8888\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got := parseNameservers(f)
	want := []string{"8.8.8.8", "2001:4860:4860::8888"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
