import { describe, expect, it } from "vitest";
import { insertDictation } from "./dictation";

describe("insertDictation", () => {
  it("closes an unpunctuated sentence before appending", () => {
    expect(insertDictation("マイクテスト", 6, "問題点は")).toEqual({ text: "マイクテスト。問題点は", caret: 11 });
    expect(insertDictation("run it", 6, "git status")).toEqual({ text: "run it git status", caret: 17 });
    expect(insertDictation("Qwen4", 5, "で試して")).toEqual({ text: "Qwen4 で試して", caret: 10 });
  });
  it("adds nothing after existing punctuation or whitespace", () => {
    expect(insertDictation("確認した。", 5, "次へ")).toEqual({ text: "確認した。次へ", caret: 7 });
    expect(insertDictation("a、", 2, "b")).toEqual({ text: "a、b", caret: 3 });
    expect(insertDictation("line\n", 5, "次")).toEqual({ text: "line\n次", caret: 6 });
    expect(insertDictation("a ", 2, "b")).toEqual({ text: "a b", caret: 3 });
  });
  it("inserts mid-text without a period", () => {
    expect(insertDictation("これを送って", 3, "確認して")).toEqual({ text: "これを確認して送って", caret: 7 });
    expect(insertDictation("xy", 1, "abc")).toEqual({ text: "x abc y", caret: 5 });
    expect(insertDictation("PiWebに", 5, "のComposer")).toEqual({ text: "PiWebのComposerに", caret: 14 });
  });
  it("starts an empty box plainly and ignores empty speech", () => {
    expect(insertDictation("", 0, " Qwen4 ")).toEqual({ text: "Qwen4", caret: 5 });
    expect(insertDictation("abc", 1, "  ")).toEqual({ text: "abc", caret: 1 });
  });
});
