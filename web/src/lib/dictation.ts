// Voice dictation for the composer: record with MediaRecorder, relay the clip
// through /api/transcribe, and splice the text in at the caret. Never sends.
// While recording, the audio so far is re-sent every PREVIEW_MS as a partial
// so the operator sees what is being heard; the inserted text always comes
// from one final pass over the whole clip, so previews cost no accuracy.
// A recording left running ends itself; see autostop.ts.

import { api } from "./api";
import { AutoStop, type AutoStopLimits, type StopReason } from "./autostop";
import { LevelMeter } from "./level-meter";

const PREVIEW_MS = 1500;
const METER_MS = 200;
const SENTENCE_END = /[。、．，！？!?.,;:…・」』）)\]\s]/;

// Space only between two ASCII words; Japanese and other unspaced scripts
// join directly, also next to ASCII ("PiWebのComposer").
function needsSpace(left: string, right: string): boolean {
  if (!left || !right || /\s/.test(left) || /\s/.test(right)) return false;
  return /[\x21-\x7e]/.test(left) && /[\x21-\x7e]/.test(right);
}

// Appending after a finished-looking run of text with no punctuation would
// glue two dictations together ("マイクテスト問題点は"): close it with "。"
// (or a space after ASCII). Mid-text inserts follow needsSpace only.
function separator(before: string, said: string, atEnd: boolean): string {
  const last = before.slice(-1);
  if (!atEnd || !last || SENTENCE_END.test(last)) return needsSpace(last, said[0]) ? " " : "";
  return /[\x21-\x7e]/.test(last) ? " " : "。";
}

export function insertDictation(
  text: string,
  caret: number,
  spoken: string,
): { text: string; caret: number } {
  const said = spoken.trim();
  if (!said) return { text, caret };
  const before = text.slice(0, caret);
  const after = text.slice(caret);
  const lead = separator(before, said, after.trim() === "");
  const tail = needsSpace(said.slice(-1), after[0] ?? "") ? " " : "";
  const inserted = lead + said + tail;
  return { text: before + inserted + after, caret: caret + lead.length + said.length };
}

function pickMimeType(): string {
  for (const t of ["audio/webm;codecs=opus", "audio/ogg;codecs=opus", "audio/mp4"]) {
    if (typeof MediaRecorder !== "undefined" && MediaRecorder.isTypeSupported(t)) return t;
  }
  return "";
}

export interface DictationOptions {
  limits: AutoStopLimits;
  onPreview: (text: string) => void;
  // seconds until an automatic stop, null while none is near
  onCountdown: (seconds: number | null) => void;
  // the recording should end now; the caller calls stop()
  onAutoStop: (reason: StopReason) => void;
}

export class Dictation {
  private recorder: MediaRecorder | null = null;
  private chunks: Blob[] = [];
  private previewBusy = false;
  private onPreview: ((text: string) => void) | null = null;
  private autoStop: AutoStop | null = null;
  private endWatch: (() => void) | null = null;

  static available(): boolean {
    return !!navigator.mediaDevices?.getUserMedia && typeof MediaRecorder !== "undefined";
  }

  async start(opts: DictationOptions): Promise<void> {
    if (!Dictation.available()) {
      // browsers only grant the mic on https or localhost
      throw new Error("Microphone unavailable: open pi-web over localhost or https.");
    }
    const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
    const mimeType = pickMimeType();
    this.chunks = [];
    this.previewBusy = false;
    this.onPreview = opts.onPreview;
    const rec = new MediaRecorder(stream, mimeType ? { mimeType } : undefined);
    this.recorder = rec;
    rec.ondataavailable = (e) => {
      if (e.data.size > 0) this.chunks.push(e.data);
      if (this.recorder === rec && rec.state === "recording") this.preview(rec);
    };
    // timeslice chunks concatenated from the first one form a playable file
    // (webm/ogg), so the clip so far can be transcribed while recording
    rec.start(PREVIEW_MS);
    this.watch(stream, opts);
  }

  private watch(stream: MediaStream, opts: DictationOptions): void {
    const autoStop = new AutoStop(opts.limits);
    const meter = opts.limits.silenceMs > 0 ? LevelMeter.open(stream) : null;
    const startedAt = performance.now();
    const timer = setInterval(() => {
      for (const db of meter?.read() ?? []) autoStop.push(db);
      const { stop, secondsLeft } = autoStop.check(performance.now() - startedAt);
      opts.onCountdown(secondsLeft);
      if (!stop) return;
      this.endWatch?.();
      opts.onAutoStop(stop);
    }, METER_MS);
    this.autoStop = autoStop;
    this.endWatch = () => {
      clearInterval(timer);
      meter?.close();
      this.endWatch = null;
    };
  }

  // one preview in flight at a time; a slow server just previews less often
  private preview(rec: MediaRecorder): void {
    if (this.previewBusy || !this.onPreview || rec.mimeType.startsWith("audio/mp4")) return;
    this.previewBusy = true;
    const clip = new Blob(this.chunks, { type: rec.mimeType || "audio/webm" });
    api
      .transcribe(clip, true)
      .then((r) => {
        if (this.recorder === rec && r.text) this.onPreview?.(r.text);
      })
      .catch(() => {
        /* previews are best effort; the final pass reports errors */
      })
      .finally(() => {
        this.previewBusy = false;
      });
  }

  // Stops recording and returns the transcript ("" when nothing was said).
  // An automatic stop skips the server when no voice was ever heard: speech
  // models tend to invent text for silence.
  async stop(auto = false): Promise<string> {
    const rec = this.recorder;
    if (!rec) return "";
    this.recorder = null;
    this.onPreview = null;
    this.endWatch?.();
    // already inactive when the browser took the mic away; no onstop follows
    if (rec.state !== "inactive") {
      const stopped = new Promise<void>((resolve) => (rec.onstop = () => resolve()));
      rec.stop();
      await stopped;
    }
    rec.stream.getTracks().forEach((t) => t.stop());
    const clip = new Blob(this.chunks, { type: rec.mimeType || "audio/webm" });
    this.chunks = [];
    if (clip.size === 0 || (auto && !this.autoStop?.mayHaveVoice())) return "";
    return (await api.transcribe(clip)).text;
  }

  cancel(): void {
    const rec = this.recorder;
    this.recorder = null;
    this.onPreview = null;
    this.endWatch?.();
    this.chunks = [];
    if (!rec) return;
    rec.onstop = () => rec.stream.getTracks().forEach((t) => t.stop());
    if (rec.state !== "inactive") rec.stop();
  }
}
