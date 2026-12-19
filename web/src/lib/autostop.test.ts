import { describe, expect, it } from "vitest";
import { AutoStop, BLOCK_MS } from "./autostop";
import { blockLevel } from "./level-meter";

const SILENCE = 15_000;
const MAX = 300_000;

// Deterministic jitter in [-1, 1].
function noise(seed: number): () => number {
  let s = seed;
  return () => {
    s = (s * 1103515245 + 12345) % 2147483648;
    return (s / 2147483648) * 2 - 1;
  };
}

class Scene {
  stopper: AutoStop;
  elapsed = 0;
  stopped: { reason: string; at: number } | null = null;
  warnings: number[] = [];
  private jitter = noise(7);

  constructor(silenceMs = SILENCE, maxMs = MAX) {
    this.stopper = new AutoStop({ silenceMs, maxMs });
  }

  play(seconds: number, level: (i: number) => number | null): this {
    for (let i = 0; i < (seconds * 1000) / BLOCK_MS && !this.stopped; i++) {
      const db = level(i);
      if (db !== null) this.stopper.push(db);
      this.elapsed += BLOCK_MS;
      const { stop, secondsLeft } = this.stopper.check(this.elapsed);
      if (stop) this.stopped = { reason: stop, at: this.elapsed / 1000 };
      if (secondsLeft !== null && this.warnings.at(-1) !== secondsLeft) this.warnings.push(secondsLeft);
    }
    return this;
  }

  quiet(seconds: number, floor = -70, spread = 1.5): this {
    return this.play(seconds, () => floor + spread * this.jitter());
  }

  // Fluent speech: 100 ms up at peak, 100 ms dip to the noise floor.
  speak(seconds: number, peak = -30, floor = -70): this {
    return this.play(seconds, (i) => (i % 4 < 2 ? peak : floor) + this.jitter());
  }
}

describe("AutoStop", () => {
  it("stops once a silence follows speech, warning first", () => {
    const s = new Scene().quiet(1).speak(5).quiet(30);
    expect(s.stopped?.reason).toBe("silence");
    expect(s.stopped!.at).toBeCloseTo(21, 0);
    expect(s.warnings).toEqual([5, 4, 3, 2, 1]);
    expect(s.stopper.mayHaveVoice()).toBe(true);
  });

  it("keeps going through thinking pauses", () => {
    const s = new Scene();
    for (let i = 0; i < 6; i++) s.speak(2).quiet(13);
    expect(s.stopped).toBeNull();
  });

  it("follows the surrounding noise", () => {
    const s = new Scene().speak(5, -25, -38).quiet(30, -38);
    expect(s.stopped?.reason).toBe("silence");
    expect(s.stopped!.at).toBeCloseTo(20, 0);
  });

  it("adapts when steady noise starts mid-recording", () => {
    const s = new Scene().speak(5).quiet(3).quiet(60, -45);
    expect(s.stopped?.reason).toBe("silence");
    expect(s.stopped!.at).toBeLessThan(40);
  });

  it("does not take a quiet voice for silence", () => {
    expect(new Scene().quiet(2).speak(60, -55).stopped).toBeNull();
    // barely above a loud room
    expect(new Scene().quiet(2, -40).speak(60, -32, -40).stopped).toBeNull();
  });

  it("runs to the limit when the surroundings never settle", () => {
    const s = new Scene().speak(400, -35, -50);
    expect(s.stopped).toEqual({ reason: "limit", at: 300 });
    expect(s.warnings).toEqual([5, 4, 3, 2, 1]);
  });

  it("ignores clicks and gated near-silence", () => {
    const s = new Scene().quiet(3).speak(2).play(30, (i) => (i % 20 < 2 ? -30 : i % 3 ? -90 : -66));
    expect(s.stopped?.reason).toBe("silence");
    expect(s.stopped!.at).toBeCloseTo(20, 0);
  });

  it("knows when nobody spoke", () => {
    for (const floor of [-85, -70, -40]) {
      const s = new Scene().quiet(60, floor);
      expect(s.stopped).toEqual({ reason: "silence", at: 15 });
      expect(s.stopper.mayHaveVoice()).toBe(false);
    }
  });

  it("recognizes speech that began before any pause", () => {
    const s = new Scene().play(1, () => -30).quiet(30);
    expect(s.stopped?.reason).toBe("silence");
    expect(s.stopper.mayHaveVoice()).toBe(true);
  });

  it("hears someone who talks from the first instant without a pause", () => {
    expect(new Scene().speak(60, -30, -38).stopped).toBeNull();
  });

  it("falls back to the limit without a working meter", () => {
    for (const level of [() => null, () => -Infinity]) {
      const s = new Scene().play(400, level);
      expect(s.stopped).toEqual({ reason: "limit", at: 300 });
      expect(s.stopper.mayHaveVoice()).toBe(true);
    }
  });

  it("treats 0 as disabled", () => {
    expect(new Scene(0, MAX).speak(2).quiet(400).stopped).toEqual({ reason: "limit", at: 300 });
    expect(new Scene(SILENCE, 0).speak(400).stopped).toBeNull();
    expect(new Scene(0, 0).quiet(400).stopped).toBeNull();
  });
});

describe("blockLevel", () => {
  it("measures loudness without the DC offset", () => {
    const tone = Float32Array.from({ length: 4800 }, (_, i) => 0.2 + 0.1 * Math.sin((2 * Math.PI * i) / 48));
    expect(blockLevel(tone)).toBeCloseTo(-23, 0);
    expect(blockLevel(new Float32Array(4800))).toBe(-Infinity);
  });
});
