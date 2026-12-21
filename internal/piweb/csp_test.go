package piweb

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every response carries the policy that keeps automatic fetches (images
// named in a reply, above all) on pi-web's own origin.
func TestResponsesCarryCSP(t *testing.T) {
	ts, _ := newTestServer(t)
	for _, path := range []string{"/", "/api/sessions", "/version"} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		csp := resp.Header.Get("Content-Security-Policy")
		for _, want := range []string{"default-src 'self'", "img-src 'self' data: blob:", "connect-src 'self'"} {
			if !strings.Contains(csp, want) {
				t.Errorf("%s: CSP %q lacks %q", path, csp, want)
			}
		}
		if strings.Contains(csp, "*") || strings.Contains(csp, "http") {
			t.Errorf("%s: CSP %q allows another origin", path, csp)
		}
		if rp := resp.Header.Get("Referrer-Policy"); rp != "no-referrer" {
			t.Errorf("%s: Referrer-Policy = %q", path, rp)
		}
	}
}

// Workspace files opened in their own tab run no script and fetch nothing
// external; PDFs keep working (Chrome will not render one sandboxed).
func TestRawCSP(t *testing.T) {
	ts, cfg := newTestServer(t)
	files := map[string]string{
		"page.html": `<img src="http://evil.example/x">`,
		"pic.svg":   `<svg xmlns="http://www.w3.org/2000/svg"></svg>`,
		"doc.pdf":   "%PDF-1.4\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(cfg.Workspace, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name := range files {
		resp, err := http.Get(ts.URL + "/api/raw?path=" + name)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		csp := resp.Header.Get("Content-Security-Policy")
		if !strings.HasPrefix(csp, "default-src 'none'") {
			t.Errorf("%s: CSP = %q", name, csp)
		}
		if sandboxed := strings.Contains(csp, "sandbox"); sandboxed == (name == "doc.pdf") {
			t.Errorf("%s: sandbox = %v (CSP %q)", name, sandboxed, csp)
		}
	}
}

func TestWithExportCSP(t *testing.T) {
	meta := `<meta http-equiv="Content-Security-Policy" content="` + exportCSP + `">`
	for _, tc := range []struct{ in, want string }{
		{"<!doctype html><html><head><title>x</title>", "<!doctype html><html><head>" + meta + "<title>x</title>"},
		{`<HTML lang="ja"><HEAD data-x="1"><img src=y>`, `<HTML lang="ja"><HEAD data-x="1">` + meta + "<img src=y>"},
		{"<html>body", "<html>" + meta + "body"},
		{"plain <b>text</b>", meta + "plain <b>text</b>"},
	} {
		if got := string(withExportCSP([]byte(tc.in))); got != tc.want {
			t.Errorf("withExportCSP(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if strings.Contains(exportCSP, "http") || strings.Contains(exportCSP, "*") {
		t.Errorf("export CSP %q allows another origin", exportCSP)
	}
}
