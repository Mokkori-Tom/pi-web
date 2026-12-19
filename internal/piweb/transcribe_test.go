package piweb

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTranscribeTestServer(t *testing.T, sttURL string) *httptest.Server {
	t.Helper()
	cfg := helperConfig(t)
	cfg.STTURL = sttURL
	sv := newSupervisor(cfg)
	t.Cleanup(sv.closeAll)
	pi := newTestPiManager(t, cfg, sv)
	ts := httptest.NewServer(newServer(cfg, sv, newUpdater(cfg, testWriter{t}), pi, newTestTerminalManager(t)))
	t.Cleanup(ts.Close)
	return ts
}

func postAudio(t *testing.T, url string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Post(url+"/api/transcribe", "audio/webm;codecs=opus", strings.NewReader("OPUSDATA"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, out
}

func TestTranscribeRelaysAudioAndText(t *testing.T) {
	var gotPath, gotType, gotBody string
	var gotLength int64
	stt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotPath, gotType, gotBody, gotLength = r.URL.Path, r.Header.Get("Content-Type"), string(b), r.ContentLength
		w.Write([]byte(`{"text":"kapitsaでQwen4が動いてるか確認して","duration":4.0}`))
	}))
	defer stt.Close()
	ts := newTranscribeTestServer(t, stt.URL)

	code, out := postAudio(t, ts.URL)
	if code != http.StatusOK {
		t.Fatalf("status %d: %v", code, out)
	}
	if gotPath != "/v1/audio/transcriptions" || gotType != "audio/webm;codecs=opus" || gotBody != "OPUSDATA" {
		t.Fatalf("upstream got path=%q type=%q body=%q", gotPath, gotType, gotBody)
	}
	// a sized body, not chunked: simple servers read Content-Length only
	if gotLength != int64(len("OPUSDATA")) {
		t.Fatalf("upstream Content-Length = %d", gotLength)
	}
	// exact wire shape: only the text is passed back
	if len(out) != 1 || out["text"] != "kapitsaでQwen4が動いてるか確認して" {
		t.Fatalf("reply = %v", out)
	}
}

func TestTranscribeForwardsPartialFlag(t *testing.T) {
	var gotQuery string
	stt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Write([]byte(`{"text":"途中"}`))
	}))
	defer stt.Close()
	ts := newTranscribeTestServer(t, stt.URL)

	resp, err := http.Post(ts.URL+"/api/transcribe?partial=1", "audio/webm", strings.NewReader("X"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if gotQuery != "partial=1" {
		t.Fatalf("upstream query = %q", gotQuery)
	}
	if _, out := postAudio(t, ts.URL); out["text"] != "途中" || gotQuery != "" {
		t.Fatalf("final request: query %q, reply %v", gotQuery, out)
	}
}

func TestTranscribeFlattensUpstreamError(t *testing.T) {
	stt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":{"message":"ffmpeg could not decode the audio"}}`))
	}))
	defer stt.Close()
	ts := newTranscribeTestServer(t, stt.URL)

	code, out := postAudio(t, ts.URL)
	if code != http.StatusBadGateway {
		t.Fatalf("status %d", code)
	}
	if msg, _ := out["error"].(string); !strings.Contains(msg, "(400): ffmpeg could not decode the audio") {
		t.Fatalf("error = %v", out["error"])
	}
}

func TestTranscribeUnreachableAndUnconfigured(t *testing.T) {
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()
	if code, _ := postAudio(t, newTranscribeTestServer(t, deadURL).URL); code != http.StatusBadGateway {
		t.Fatalf("unreachable: status %d", code)
	}
	if code, _ := postAudio(t, newTranscribeTestServer(t, "").URL); code != http.StatusNotFound {
		t.Fatalf("unconfigured: status %d", code)
	}
}

func TestSettingsReportTranscribe(t *testing.T) {
	for _, tc := range []struct {
		url  string
		want bool
	}{{"", false}, {"http://127.0.0.1:1", true}} {
		resp, err := http.Get(newTranscribeTestServer(t, tc.url).URL + "/api/settings")
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		if out["transcribe"] != tc.want {
			t.Fatalf("stt-url %q: transcribe = %v", tc.url, out["transcribe"])
		}
	}
}
