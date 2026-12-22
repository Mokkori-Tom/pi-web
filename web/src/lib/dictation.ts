// Voice dictation for the composer: record with MediaRecorder, relay the clip
// through /api/transcribe, and splice the text in at the caret. Never sends.
// While recording, the audio so far is re-sent every PREVIEW_MS as a partial
// so the operator sees what is being heard; the inserted text always comes
// from one final pass over the whole clip, so previews cost no accuracy.
// A recording left running ends itself; see autostop.ts.

import { api } from "./api";
import { AutoStop, type AutoStopLimits, type StopReason } from "./autostop";
import { LevelMeter } from "./level-meter";
import { isSilent, type ClipInfo } from "./mic-report";

const PREVIEW_MS = 1500;
const METER_MS = 200;
// no signal at all for this long is worth saying while still recording
const SILENT_AFTER_S = 3;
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

// Gives the microphone back; a track left live keeps it from other pages.
function release(stream: MediaStream): void {
  stream.getTracks().forEach((t) => t.stop());
}

export interface MicLevel {
  seconds: number;
  silent: boolean; // nothing but digital zero so far
}

export interface DictationOptions {
  limits: AutoStopLimits;
  onPreview: (text: string) => void;
  // seconds until an automatic stop, null while none is near
  onCountdown: (seconds: number | null) => void;
  // the recording should end now; the caller calls stop()
  onAutoStop: (reason: StopReason) => void;
  // several times a second while recording
  onLevel: (level: MicLevel) => void;
}

export class Dictation {
  private recorder: MediaRecorder | null = null;
  private chunks: Blob[] = [];
  private previewBusy = false;
  private onPreview: ((text: string) => void) | null = null;
  private autoStop: AutoStop | null = null;
  private endWatch: (() => void) | null = null;
  // counts start/stop/cancel, so a microphone that opens late is let go
  private turn = 0;
  private startedAt = 0;
  private peakDb: number | null = null;
  private bytes = 0;
  // what the last finished recording was like
  last: ClipInfo | null = null;

  static available(): boolean {
    return !!navigator.mediaDevices?.getUserMedia && typeof MediaRecorder !== "undefined";
  }

  // False when it was cancelled before the microphone opened.
  async start(opts: DictationOptions): Promise<boolean> {
    if (!Dictation.available()) {
      // browsers only grant the mic on https or localhost
      throw new Error("Microphone unavailable: open pi-web over localhost or https.");
    }
    const turn = ++this.turn;
    let stream: MediaStream;
    try {
      stream = await navigator.mediaDevices.getUserMedia({ audio: true });
    } catch (err) {
      if (turn !== this.turn) return false; // cancelled: nobody is waiting for the error
      throw err;
    }
    if (turn !== this.turn) {
      release(stream);
      return false;
    }
    try {
      this.record(stream, opts);
    } catch (err) {
      release(stream); // a recorder that will not start must not keep the mic
      this.recorder = null;
      throw err;
    }
    return true;
  }

  private record(stream: MediaStream, opts: DictationOptions): void {
    const mimeType = pickMimeType();
    const chunks: Blob[] = [];
    this.chunks = chunks;
    this.bytes = 0;
    this.peakDb = null;
    this.previewBusy = false;
    this.onPreview = opts.onPreview;
    const rec = new MediaRecorder(stream, mimeType ? { mimeType } : undefined);
    this.recorder = rec;
    rec.ondataavailable = (e) => {
      if (e.data.size > 0) {
        chunks.push(e.data); // this recording's own list: two must never mix
        if (this.chunks === chunks) this.bytes += e.data.size;
      }
      if (this.recorder === rec && rec.state === "recording") this.preview(rec);
    };
    // timeslice chunks concatenated from the first one form a playable file
    // (webm/ogg), so the clip so far can be transcribed while recording
    rec.start(PREVIEW_MS);
    this.startedAt = performance.now();
    this.watch(stream, opts);
    for (const t of stream.getAudioTracks()) {
      t.onended = () => {
        if (this.recorder === rec) opts.onAutoStop("lost");
      };
    }
  }

  private watch(stream: MediaStream, opts: DictationOptions): void {
    const autoStop = new AutoStop(opts.limits);
    const meter = LevelMeter.open(stream);
    const timer = setInterval(() => {
      const levels = meter?.read() ?? [];
      for (const db of levels) autoStop.push(db);
      if (levels.length) this.peakDb = Math.max(this.peakDb ?? -Infinity, ...levels);
      const elapsedMs = performance.now() - this.startedAt;
      const seconds = elapsedMs / 1000;
      const silent = seconds >= SILENT_AFTER_S && isSilent({ seconds, peakDb: this.peakDb, bytes: this.bytes });
      opts.onLevel({ seconds, silent });
      const { stop, secondsLeft } = autoStop.check(elapsedMs);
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
    this.last = null;
    if (!rec) return "";
    this.turn++;
    this.recorder = null;
    const seconds = (performance.now() - this.startedAt) / 1000;
    this.onPreview = null;
    this.endWatch?.();
    // already inactive when the browser took the mic away; no onstop follows
    if (rec.state !== "inactive") {
      const stopped = new Promise<void>((resolve) => (rec.onstop = () => resolve()));
      rec.stop();
      await stopped;
    }
    release(rec.stream);
    const clip = new Blob(this.chunks, { type: rec.mimeType || "audio/webm" });
    this.chunks = [];
    this.last = { seconds, peakDb: this.peakDb, bytes: clip.size };
    if (seconds >= SILENT_AFTER_S && isSilent(this.last)) return ""; // nothing in it to transcribe
    if (clip.size === 0 || (auto && !this.autoStop?.mayHaveVoice())) return "";
    return (await api.transcribe(clip)).text;
  }

  cancel(): void {
    this.turn++;
    const rec = this.recorder;
    this.recorder = null;
    this.onPreview = null;
    this.endWatch?.();
    this.chunks = [];
    if (!rec) return;
    if (rec.state !== "inactive") rec.stop();
    release(rec.stream);
  }
}
