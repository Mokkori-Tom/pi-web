import { describe, expect, it } from "vitest";
import { externalImage, isSelfImage } from "./images";

const origin = "http://127.0.0.1:9999";

describe("isSelfImage", () => {
  it("loads pi-web's own images and in-page data", () => {
    for (const src of [
      "/api/raw?path=out.png",
      "out.png",
      "./img/a.png",
      "http://127.0.0.1:9999/api/raw?path=a.png",
      "data:image/png;base64,iVBORw0KGgo=",
      "blob:http://127.0.0.1:9999/7d0c",
    ]) {
      expect(isSelfImage(src, origin), src).toBe(true);
    }
  });

  it("holds back every other origin", () => {
    for (const src of [
      "http://evil.example/x?d=secret",
      "https://evil.example/x.png",
      "//evil.example/x",
      " http://evil.example/x",
      "http://localhost:9999/x", // same port, another site
      "http://127.0.0.1:18502/x", // same host, another port
      "javascript:alert(1)",
      "http://[bad",
    ]) {
      expect(isSelfImage(src, origin), src).toBe(false);
    }
  });
});

describe("externalImage", () => {
  it("offers http(s) as a link with its host", () => {
    expect(externalImage("//evil.example:8080/x?d=1", origin)).toEqual({
      href: "http://evil.example:8080/x?d=1",
      host: "evil.example:8080",
    });
  });

  it("never links other schemes", () => {
    expect(externalImage("javascript:alert(1)", origin)).toBeNull();
    expect(externalImage("file:///etc/passwd", origin)).toBeNull();
    expect(externalImage("http://[bad", origin)).toBeNull();
  });
});
