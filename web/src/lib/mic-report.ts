// What a recording was like, and why it gave no text. Pure; the composer
// picks the words.

export interface ClipInfo {
  seconds: number;
  // loudest 50 ms block in dBFS; -Infinity is digital zero, null: not metered
  peakDb: number | null;
  bytes: number;
}

export type NoTextReason = "short" | "silent" | "faint" | "unclear";

const SHORT_SECONDS = 1;
const SILENT_DB = -80;
const FAINT_DB = -45;
// Opus writes under 1 KB/s for silence and 10 KB/s or more for any sound at
// the bitrates browsers pick.
const SILENT_BYTES_PER_SEC = 3000;

// No signal at all, not a quiet room. The meter and the recorder read the
// stream separately, so a stalled meter alone is never taken for silence.
export function isSilent(info: ClipInfo): boolean {
  if (info.peakDb !== null && info.peakDb > SILENT_DB) return false;
  return info.bytes / Math.max(info.seconds, 0.1) < SILENT_BYTES_PER_SEC;
}

export function noTextReason(info: ClipInfo): NoTextReason {
  if (info.seconds < SHORT_SECONDS) return "short";
  if (isSilent(info)) return "silent";
  return info.peakDb !== null && info.peakDb < FAINT_DB ? "faint" : "unclear";
}
