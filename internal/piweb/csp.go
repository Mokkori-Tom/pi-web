package piweb

import (
	"bytes"
	"strings"
)

// Rendered model output is attacker-influenced (a mail or web page the agent
// read can steer what it writes). If the browser fetches whatever URL a reply
// names — an image is enough, no click needed — the URL itself carries data
// out. These policies keep every automatic fetch on pi-web's own origin; the
// UI turns external images into links the operator has to open.

// uiCSP covers the app and every API response. 'wasm-unsafe-eval' is for
// shiki's regex engine; inline styles are Svelte's style attributes.
const uiCSP = "default-src 'self'; " +
	"script-src 'self' 'wasm-unsafe-eval'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; " +
	"media-src 'self' data: blob:; " +
	"font-src 'self' data:; " +
	"connect-src 'self'; " +
	"frame-src 'self'; " +
	"worker-src 'self' blob:; " +
	"object-src 'none'; " +
	"base-uri 'none'; " +
	"form-action 'self'"

// rawCSP is for workspace files served as-is. The agent can write those, so
// an HTML or SVG file opened in its own tab must not run script on pi-web's
// origin (it could call the bash API) nor fetch anything external. Chrome
// will not render a PDF in a sandboxed document, and its PDF viewer runs no
// page script, so PDFs skip the sandbox.
func rawCSP(contentType string) string {
	p := "default-src 'none'; img-src 'self' data:; media-src 'self'; style-src 'unsafe-inline'"
	if !strings.HasPrefix(contentType, "application/pdf") {
		p += "; sandbox"
	}
	return p
}

// exportCSP rides inside an exported session file as a <meta> tag: the file
// is opened later from disk, where no response header reaches it. pi's
// export page is self-contained (inline script and style, data: images).
const exportCSP = "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; " +
	"img-src data: blob:; media-src data: blob:; font-src data:"

// withExportCSP puts the export policy first in the document's <head> (or
// right after <html>, or at the very start) so it applies before any
// content that could fetch.
func withExportCSP(doc []byte) []byte {
	meta := []byte(`<meta http-equiv="Content-Security-Policy" content="` + exportCSP + `">`)
	lower := bytes.ToLower(doc)
	at := 0
	for _, tag := range []string{"<head", "<html"} {
		i := bytes.Index(lower, []byte(tag))
		if i < 0 {
			continue
		}
		end := bytes.IndexByte(lower[i:], '>')
		if end < 0 {
			continue
		}
		at = i + end + 1
		break
	}
	out := make([]byte, 0, len(doc)+len(meta))
	out = append(out, doc[:at]...)
	out = append(out, meta...)
	return append(out, doc[at:]...)
}
