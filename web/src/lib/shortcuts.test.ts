import { describe, expect, it } from "vitest";
import { sendIntent } from "./shortcuts";

const key = (k: string, mods: Partial<Record<"shiftKey" | "altKey" | "ctrlKey" | "metaKey", boolean>> = {}) => ({
  key: k,
  shiftKey: false,
  altKey: false,
  ctrlKey: false,
  metaKey: false,
  ...mods,
});

describe("sendIntent", () => {
  it("sends on Enter", () => {
    expect(sendIntent(key("Enter"))).toBe("send");
  });

  it("sends a follow-up on Alt+Enter", () => {
    expect(sendIntent(key("Enter", { altKey: true }))).toBe("followUp");
  });

  it("leaves Shift+Enter for a new line", () => {
    expect(sendIntent(key("Enter", { shiftKey: true }))).toBeNull();
    expect(sendIntent(key("Enter", { shiftKey: true, altKey: true }))).toBeNull();
  });

  it("keeps Ctrl/Cmd+Enter a plain send", () => {
    expect(sendIntent(key("Enter", { ctrlKey: true }))).toBe("send");
    expect(sendIntent(key("Enter", { metaKey: true, altKey: true }))).toBe("send");
  });

  it("ignores other keys", () => {
    expect(sendIntent(key("a", { altKey: true }))).toBeNull();
  });
});
