package piweb

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListSessionsParsing(t *testing.T) {
	dir := t.TempDir()
	writeSessionFixture(t, dir, "11111111-0000-0000-0000-000000000000", "set up systemd for the api server")
	writeSessionFixture(t, dir, "22222222-0000-0000-0000-000000000000", "debug postgres oom")

	// Non-session files are ignored.
	if err := os.WriteFile(filepath.Join(dir, "junk.jsonl"), []byte("not json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	sessions, err := listSessions(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("expected 2 sessions, got %d: %+v", len(sessions), sessions)
	}
	byID := map[string]SessionInfo{}
	for _, s := range sessions {
		byID[s.ID] = s
	}
	got := byID["11111111-0000-0000-0000-000000000000"]
	if got.Title != "set up systemd for the api server" {
		t.Errorf("title = %q", got.Title)
	}
	if got.Cwd != "/tmp/workspace" {
		t.Errorf("cwd = %q", got.Cwd)
	}
}

func TestListSessionsMissingDir(t *testing.T) {
	sessions, err := listSessions(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Fatalf("missing dir should not error: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("expected no sessions, got %d", len(sessions))
	}
}

func TestSummarizeTitle(t *testing.T) {
	long := strings.Repeat("workspace ", 30)
	title := summarizeTitle(long)
	if len(title) > 90 {
		t.Errorf("title not truncated: %d chars", len(title))
	}
	if summarizeTitle("  hello\n  world ") != "hello world" {
		t.Errorf("whitespace not collapsed: %q", summarizeTitle("  hello\n  world "))
	}
}

// TestListSessionsUsesSessionName asserts a /name rename (pi appends a
// session_info entry anywhere in the file) becomes the listed title, follows
// later renames incrementally, survives long lines, and falls back to the
// first message when cleared.
func TestListSessionsUsesSessionName(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s.jsonl")
	appendLines := func(lines ...string) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		for _, l := range lines {
			if _, err := f.WriteString(l + "\n"); err != nil {
				t.Fatal(err)
			}
		}
	}
	title := func() string {
		t.Helper()
		sessions, err := listSessions(dir)
		if err != nil || len(sessions) != 1 {
			t.Fatalf("listSessions: %v, %d sessions", err, len(sessions))
		}
		return sessions[0].Title
	}

	appendLines(
		`{"type":"session","id":"n1","cwd":"/w"}`,
		`{"type":"message","message":{"role":"user","content":"first prompt"}}`,
	)
	if got := title(); got != "first prompt" {
		t.Fatalf("unnamed title = %q", got)
	}

	// a tool result longer than the scan buffer, then the rename
	long := `{"type":"message","message":{"role":"toolResult","content":"` + strings.Repeat("x", 200<<10) + `"}}`
	appendLines(long, `{"type":"session_info","id":"i1","name":"my work"}`)
	if got := title(); got != "my work" {
		t.Fatalf("named title = %q", got)
	}

	appendLines(`{"type":"message","message":{"role":"user","content":"more"}}`, `{"type":"session_info","id":"i2","name":"renamed"}`)
	if got := title(); got != "renamed" {
		t.Fatalf("renamed title = %q", got)
	}

	appendLines(`{"type":"session_info","id":"i3","name":"  "}`)
	if got := title(); got != "first prompt" {
		t.Fatalf("cleared title = %q, want the first message", got)
	}
}
