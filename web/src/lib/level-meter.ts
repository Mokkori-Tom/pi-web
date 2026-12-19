// Loudness of a live MediaStream in BLOCK_MS blocks, read by polling.

import { BLOCK_MS } from "./autostop";

// Loudness in dBFS around the block's mean, so a mic's DC offset is ignored.
export function blockLevel(samples: Float32Array): number {
  let sum = 0;
  for (const s of samples) sum += s;
  const mean = sum / samples.length;
  let power = 0;
  for (const s of samples) power += (s - mean) ** 2;
  return 10 * Math.log10(power / samples.length);
}

export class LevelMeter {
  private ctx: AudioContext;
  // held so the source is not garbage-collected mid-recording
  private source: MediaStreamAudioSourceNode;
  private analyser: AnalyserNode;
  private buf: Float32Array<ArrayBuffer>;
  private readTo = 0;

  // Null where WebAudio is missing or refuses the stream.
  static open(stream: MediaStream): LevelMeter | null {
    let ctx: AudioContext | null = null;
    try {
      ctx = new AudioContext();
      return new LevelMeter(ctx, stream);
    } catch {
      ctx?.close().catch(() => {});
      return null;
    }
  }

  private constructor(ctx: AudioContext, stream: MediaStream) {
    this.ctx = ctx;
    this.source = ctx.createMediaStreamSource(stream);
    this.analyser = ctx.createAnalyser();
    this.analyser.fftSize = 32768; // the largest: ~0.7 s, for throttled timers
    this.buf = new Float32Array(this.analyser.fftSize);
    this.source.connect(this.analyser);
    ctx.resume().catch(() => {});
  }

  // Levels of the audio since the last read. Progress follows the audio
  // clock, so a suspended context yields nothing rather than silence; audio
  // older than the analyser's buffer is skipped.
  read(): number[] {
    const block = Math.round((this.ctx.sampleRate * BLOCK_MS) / 1000);
    const now = Math.floor(this.ctx.currentTime * this.ctx.sampleRate);
    const due = Math.floor((now - this.readTo) / block);
    if (due <= 0) return [];
    const count = Math.min(due, Math.floor(this.buf.length / block));
    this.readTo += due * block;
    this.analyser.getFloatTimeDomainData(this.buf);
    const levels: number[] = [];
    for (let i = count; i > 0; i--) {
      const end = this.buf.length - (i - 1) * block;
      levels.push(blockLevel(this.buf.subarray(end - block, end)));
    }
    return levels;
  }

  close(): void {
    this.source.disconnect();
    this.ctx.close().catch(() => {});
  }
}
