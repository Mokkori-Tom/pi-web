import { describe, expect, it } from "vitest";
import { isSilent, noTextReason, type ClipInfo } from "./mic-report";

const clip = (o: Partial<ClipInfo>): ClipInfo => ({ seconds: 5, peakDb: -20, bytes: 60_000, ...o });

describe("noTextReason", () => {
  it("tells the reasons apart", () => {
    expect(noTextReason(clip({ seconds: 0.4, bytes: 4500 }))).toBe("short");
    // Firefox and Chromium clips of digital silence
    expect(noTextReason(clip({ seconds: 4, peakDb: -Infinity, bytes: 2751 }))).toBe("silent");
    expect(noTextReason(clip({ seconds: 4, peakDb: null, bytes: 963 }))).toBe("silent");
    expect(noTextReason(clip({ peakDb: -62 }))).toBe("faint");
    expect(noTextReason(clip({}))).toBe("unclear");
    expect(noTextReason(clip({ peakDb: null }))).toBe("unclear");
  });
  it("does not call it silence when only the meter hears nothing", () => {
    expect(isSilent({ seconds: 4, peakDb: -Infinity, bytes: 60_000 })).toBe(false);
  });
});
