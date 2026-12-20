package piweb

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCleanTranscript(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		// removed: notes on sound, laughs and coughs, subtitle closers at the end
		{"今日は晴れ。ご視聴ありがとうございました", "今日は晴れ。"},
		{"ご視聴ありがとうございました。", ""},
		{"今日は晴れ、チャンネル登録お願いします", "今日は晴れ"},
		{"ご視聴ありがとうございました。チャンネル登録をお願いします。", ""},
		{"この曲の(音楽)部分を直して", "この曲の部分を直して"},
		{"[Music]", ""},
		{"（拍手）", ""},
		{"♪～", "～"},
		{"Cough, cough.", ""},
		{"*cough*", ""},
		{"それでいいよ。www", "それでいいよ。"},
		{"笑", ""},
		{"lol", ""},
		{"Mm.", ""},
		{"!", ""},
		{"?\".", ""},
		{"Thank you for watching.", ""},
		// kept: what a person may really say
		{"ありがとうございました", "ありがとうございました"},
		{"おやすみなさい", "おやすみなさい"},
		{"音楽", "音楽"},
		{"Thank you.", "Thank you."},
		{"ありがとうございました、次はテストをお願い", "ありがとうございました、次はテストをお願い"},
		{"レビューありがとうございました。マージして", "レビューありがとうございました。マージして"},
		{"おやすみなさいモードを作って", "おやすみなさいモードを作って"},
		{"動画の最後のご視聴ありがとうございましたを消して", "動画の最後のご視聴ありがとうございましたを消して"},
		{"テスト音楽", "テスト音楽"},
		{"笑い声を消す機能", "笑い声を消す機能"},
		{"面白い笑", "面白い笑"},
		{"(音声入力)のテスト", "(音声入力)のテスト"},
		{"haha that's funny", "haha that's funny"},
		{"yeah", "yeah"},
		{"Mmm, そうだね", "Mmm, そうだね"},
		{"2*3*4を計算して", "2*3*4を計算して"},
		{"kapitsaでQwen4が動いてるか確認して", "kapitsaでQwen4が動いてるか確認して"},
	} {
		if got := cleanTranscript(c.in); got != c.want {
			t.Errorf("cleanTranscript(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTranscribeCleansText(t *testing.T) {
	const reply = `{"text":"PiWebのテスト。ご視聴ありがとうございました"}`
	stt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, reply)
	}))
	t.Cleanup(stt.Close)
	for _, c := range []struct {
		raw     bool
		partial bool
		want    string
	}{
		{false, false, "PiWebのテスト。"},
		{false, true, "PiWebのテスト。"},
		{true, false, "PiWebのテスト。ご視聴ありがとうございました"},
	} {
		cfg := helperConfig(t)
		cfg.STTURL, cfg.STTRaw = stt.URL, c.raw
		sv := newSupervisor(cfg)
		t.Cleanup(sv.closeAll)
		ts := httptest.NewServer(newServer(cfg, sv, newUpdater(cfg, testWriter{t}), newTestPiManager(t, cfg, sv), newTestTerminalManager(t)))
		t.Cleanup(ts.Close)
		path := ts.URL + "/api/transcribe"
		if c.partial {
			path += "?partial=1"
		}
		resp, err := http.Post(path, "audio/webm", strings.NewReader("OPUSDATA"))
		if err != nil {
			t.Fatal(err)
		}
		var out struct{ Text string }
		json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		if out.Text != c.want {
			t.Errorf("raw=%v partial=%v: text %q, want %q", c.raw, c.partial, out.Text, c.want)
		}
	}
}
