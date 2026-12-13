import { describe, expect, it } from "vitest";
import { parseBuiltin } from "./commands";

describe("parseBuiltin", () => {
  it("splits a built-in command from its argument", () => {
    expect(parseBuiltin("/clone")).toEqual({ name: "clone", arg: "" });
    expect(parseBuiltin("/name  my work ")).toEqual({ name: "name", arg: "my work" });
    expect(parseBuiltin("/compact keep the\ncode changes")).toEqual({ name: "compact", arg: "keep the\ncode changes" });
  });

  it("leaves other text and session commands to pi", () => {
    expect(parseBuiltin("/fix-tests now")).toBeNull();
    expect(parseBuiltin("/cloned")).toBeNull();
    expect(parseBuiltin("please /clone")).toBeNull();
  });
});
