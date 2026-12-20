import { describe, expect, it } from "vitest";
import { createSessionBody } from "./api";

const red = { data: "cmVk", mimeType: "image/png" };
const blue = { data: "Ymx1ZQ==", mimeType: "image/jpeg" };

describe("createSessionBody", () => {
  const preset = { cwd: "/work", name: "", provider: "fake", modelId: "vis", thinking: undefined };

  it("carries the first message's images with its text", () => {
    expect(createSessionBody(preset, "what is this?", [red])).toEqual({
      message: "what is this?",
      cwd: "/work",
      name: undefined,
      provider: "fake",
      modelId: "vis",
      thinking: undefined,
      images: [red],
    });
  });

  it("sends an image-only first message", () => {
    const body = createSessionBody(preset, "", [red]);
    expect(body.message).toBe("");
    expect(body.images).toEqual([red]);
  });

  it("keeps every image in order", () => {
    expect(createSessionBody(preset, "compare", [red, blue]).images).toEqual([red, blue]);
  });

  it("leaves images out of a text-only message", () => {
    expect(createSessionBody(preset, "hello").images).toBeUndefined();
    expect(createSessionBody(preset, "hello", []).images).toBeUndefined();
  });

  it("maps a null cwd to undefined", () => {
    expect(createSessionBody({ cwd: null }, "hi").cwd).toBeUndefined();
  });
});
