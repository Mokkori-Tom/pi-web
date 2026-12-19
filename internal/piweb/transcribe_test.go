package piweb

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTranscribeTestServer(t *testing.T, sttURL string, language ...string) *httptest.Server {
	t.Helper()
	cfg := helperConfig(t)
	cfg.STTURL = sttURL
	if len(language) > 0 {
		cfg.STTLanguage = language[0]
	}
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
	var gotPath, gotFile, gotFileName, gotFileType string
	var gotLength int64
	gotFields := map[string]string{}
	stt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotLength = r.URL.Path, r.ContentLength
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("upstream body is not multipart: %v", err)
			return
		}
		for k, v := range r.MultipartForm.Value {
			gotFields[k] = v[0]
		}
		f, fh, err := r.FormFile("file")
		if err != nil {
			t.Errorf("no file part: %v", err)
			return
		}
		b, _ := io.ReadAll(f)
		gotFile, gotFileName, gotFileType = string(b), fh.Filename, fh.Header.Get("Content-Type")
		w.Write([]byte(`{"text":"kapitsaでQwen4が動いてるか確認して","duration":4.0}`))
	}))
	defer stt.Close()
	ts := newTranscribeTestServer(t, stt.URL, "ja")

	code, out := postAudio(t, ts.URL)
	if code != http.StatusOK {
		t.Fatalf("status %d: %v", code, out)
	}
	if gotPath != "/v1/audio/transcriptions" {
		t.Fatalf("upstream path = %q", gotPath)
	}
	// OpenAI's form: the clip in "file" with its type kept, plus the
	// standard fields whisper-server and friends read
	if gotFile != "OPUSDATA" || gotFileName != "clip.webm" || gotFileType != "audio/webm;codecs=opus" {
		t.Fatalf("file part = %q name=%q type=%q", gotFile, gotFileName, gotFileType)
	}
	want := map[string]string{"model": "whisper-1", "response_format": "json", "language": "ja"}
	if len(gotFields) != len(want) {
		t.Fatalf("fields = %v", gotFields)
	}
	for k, v := range want {
		if gotFields[k] != v {
			t.Fatalf("fields = %v", gotFields)
		}
	}
	// a sized body, not chunked: simple servers read Content-Length only
	if gotLength <= 0 {
		t.Fatalf("upstream Content-Length = %d", gotLength)
	}
	// exact wire shape: only the text is passed back
	if len(out) != 1 || out["text"] != "kapitsaでQwen4が動いてるか確認して" {
		t.Fatalf("reply = %v", out)
	}
}

func TestTranscribeOmitsEmptyLanguage(t *testing.T) {
	var fields map[string][]string
	stt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err == nil {
			fields = r.MultipartForm.Value
		}
		w.Write([]byte(`{"text":"x"}`))
	}))
	defer stt.Close()
	ts := newTranscribeTestServer(t, stt.URL, "")

	if code, out := postAudio(t, ts.URL); code != http.StatusOK {
		t.Fatalf("status %d: %v", code, out)
	}
	if _, ok := fields["language"]; ok || fields["model"] == nil {
		t.Fatalf("fields = %v", fields)
	}
}

func TestTranscriptionFormFileNames(t *testing.T) {
	for typ, name := range map[string]string{
		"audio/mp4":               "clip.m4a",
		"audio/ogg;codecs=opus":   "clip.ogg",
		"audio/wav":               "clip.wav",
		"":                        "clip.bin",
		"application/x-something": "clip.bin",
	} {
		body, ctype, err := transcriptionForm([]byte("A"), typ, "ja")
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", ctype)
		_, fh, err := req.FormFile("file")
		if err != nil || fh.Filename != name {
			t.Fatalf("%q: file %v err %v", typ, fh, err)
		}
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

func TestSettingsReportAutoStop(t *testing.T) {
	cfg := helperConfig(t)
	cfg.STTSilence = 1500 * time.Millisecond
	cfg.STTMax = 5 * time.Minute
	sv := newSupervisor(cfg)
	t.Cleanup(sv.closeAll)
	rec := httptest.NewRecorder()
	newServer(cfg, sv, newUpdater(cfg, testWriter{t}), newTestPiManager(t, cfg, sv), newTestTerminalManager(t)).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/settings", nil))
	want := `"transcribeMax":300,"transcribeSilence":1.5`
	if !strings.Contains(rec.Body.String(), want) {
		t.Fatalf("settings = %s, want it to contain %s", rec.Body, want)
	}
}
