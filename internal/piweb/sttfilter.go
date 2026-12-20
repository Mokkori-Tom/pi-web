package piweb

import (
	"regexp"
	"strings"
)

// Whisper writes text for sounds that are not speech: notes such as "(音楽)",
// a laugh as "www", a cough as "*cough*", and, over a noisy tail, the closing
// line of a video's subtitles ("ご視聴ありがとうございました"). cleanTranscript
// removes those from a transcription before it reaches the composer. It only
// removes what a person would not dictate: a stock phrase in the middle of a
// sentence, or a polite phrase said on its own, is kept.

const sttClose = `)）\]］】〕>＞`

// sttNote is a sound note in brackets, a music sign, or *a word* in asterisks.
var sttNote = regexp.MustCompile(`[(（\[［【〔<＜][^` + sttClose + `]{0,12}?` +
	`(?:音楽|拍手|笑|歓声|BGM|字幕|効果音|物音|雑音|ため息|咳|いびき|雨音|雨|(?i:music|applause|laughter|laughs))` +
	`[^` + sttClose + `]{0,12}?[` + sttClose + `]|[♪♫♬🎵🎶]|\*[A-Za-z][A-Za-z ]{0,18}\*`)

// sttNonverbal is a run of laughs, coughs or hums at the end of the text. It
// counts only when it starts the text or follows punctuation or a space,
// so "yeah" or "面白い笑顔" keep their endings.
var sttNonverbal = regexp.MustCompile(`(?i)(^|[。、.,!?！？\s])(?:(?:cough|lol|ha|ah|hmm|mm+|um+|[wｗ]{2,}|笑)[\s,.!?、。…]*)+$`)

// sttTailPhrases come from video subtitles and are removed when they end the
// text. Elsewhere in a sentence they are being talked about, so they stay.
var sttTailPhrases = []string{
	"最後までご視聴いただきありがとうございました",
	"最後までご視聴ありがとうございました",
	"ご視聴ありがとうございました",
	"ご視聴ありがとうございます",
	"ご清聴ありがとうございました",
	"高評価とチャンネル登録お願いします",
	"チャンネル登録よろしくお願いします",
	"チャンネル登録をお願いします",
	"チャンネル登録お願いします",
}

// sttPunct is what is left when nothing was said.
const sttPunct = "。、.,!?！？・… 　\"'「」"

// cleanTranscript applies the rules above; text with nothing left but
// punctuation becomes empty.
func cleanTranscript(text string) string {
	t := sttNote.ReplaceAllString(text, "")
	if m := sttNonverbal.FindStringSubmatchIndex(t); m != nil {
		t = t[:m[3]] // keep the punctuation before the run
	}
	t = strings.TrimSpace(t)
	for changed := true; changed; { // one stock phrase can follow another
		changed = false
		core := strings.TrimRight(t, sttPunct)
		for _, p := range sttTailPhrases {
			if strings.HasSuffix(core, p) {
				t = strings.TrimRight(strings.TrimSuffix(core, p), "、, 　")
				changed = true
				break
			}
		}
	}
	if strings.EqualFold(strings.Trim(t, sttPunct), "Thank you for watching") {
		return ""
	}
	if strings.Trim(t, sttPunct) == "" {
		return ""
	}
	return strings.TrimSpace(t)
}
