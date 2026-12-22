// Decides when a forgotten recording should end: after a stretch of silence,
// or at a length limit. Pure logic fed with short loudness blocks; the
// WebAudio side lives in level-meter.ts.
//
// Silence is judged against the surroundings, not a fixed level: the noise
// floor is a low percentile of the last few seconds. Speech dips to the floor
// between syllables, so its louder blocks stand out however quiet the voice
// is, while steady noise never stands out however loud it is.

// Short enough to resolve syllables (~5 a second); longer blocks average fluent
// speech into something as even as noise.
export const BLOCK_MS = 50;
const WARN_SECONDS = 5;

const FLOOR_WINDOW = 10_000 / BLOCK_MS;
const FLOOR_PERCENTILE = 0.1;
const VOICE_MARGIN_DB = 5;
// Browser noise suppression gates pauses to almost nothing; without a lower
// bound, flutter down there would pass for voice.
const VOICE_MIN_DB = -60;
// This many loud blocks out of the last few: a syllable, but not a click.
const VOICE_BLOCKS = 3;
const VOICE_SPAN = 6;

// "lost": the browser or the system took the microphone away
export type StopReason = "silence" | "limit" | "lost";

export interface AutoStopLimits {
  silenceMs: number; // 0 disables
  maxMs: number; // 0 disables
}

function voiceThreshold(levels: number[]): number {
  const sorted = [...levels].sort((a, b) => a - b);
  const floor = sorted[Math.floor(sorted.length * FLOOR_PERCENTILE)] ?? -Infinity;
  return Math.max(floor + VOICE_MARGIN_DB, VOICE_MIN_DB);
}

function hasVoice(levels: number[], threshold: number): boolean {
  let loud = 0;
  return levels.some((db, i) => {
    if (db > threshold) loud++;
    if (i >= VOICE_SPAN && levels[i - VOICE_SPAN] > threshold) loud--;
    return loud >= VOICE_BLOCKS;
  });
}

export class AutoStop {
  private levels: number[] = [];
  private quietMs = 0;
  private voiced = false;
  // Nothing but digital zero so far: a muted or stalled audio graph, which
  // says nothing about whether anyone is speaking.
  private live = false;

  constructor(private limits: AutoStopLimits) {}

  // One BLOCK_MS block of loudness in dBFS; -Infinity is digital zero.
  push(db: number): void {
    if (db > -Infinity) this.live = true;
    if (!this.live) return;
    this.levels.push(db);
    if (hasVoice(this.levels.slice(-VOICE_SPAN), voiceThreshold(this.levels.slice(-FLOOR_WINDOW)))) {
      this.voiced = true;
      this.quietMs = 0;
    } else {
      this.quietMs += BLOCK_MS;
    }
  }

  // Only metered audio counts as silence, so a stalled meter never stops a
  // recording; elapsedMs is wall time and bounds it regardless.
  check(elapsedMs: number): { stop: StopReason | null; secondsLeft: number | null } {
    const { silenceMs, maxMs } = this.limits;
    const silenceLeft = silenceMs > 0 ? silenceMs - this.quietMs : Infinity;
    const maxLeft = maxMs > 0 ? maxMs - elapsedMs : Infinity;
    if (maxLeft <= 0) return { stop: "limit", secondsLeft: null };
    if (silenceLeft <= 0) return { stop: "silence", secondsLeft: null };
    // a short silence setting would otherwise count down between sentences
    const silenceNear = silenceLeft <= Math.min(WARN_SECONDS * 1000, silenceMs / 2);
    const near = silenceNear || maxLeft <= WARN_SECONDS * 1000;
    return { stop: null, secondsLeft: near ? Math.ceil(Math.min(silenceLeft, maxLeft) / 1000) : null };
  }

  // False only when the meter worked and never heard a voice. The whole clip
  // is judged again in hindsight: someone already talking when the recording
  // starts is their own noise floor until the first pause.
  mayHaveVoice(): boolean {
    if (!this.live || this.voiced) return true;
    return hasVoice(this.levels, voiceThreshold(this.levels));
  }
}
