import { afterEach, describe, expect, it, vi } from "vite-plus/test";
import {
  generateApiKey,
  generateBase64,
  generateHex,
  generatePassword,
  generateUrlSafe,
  generateUuid,
} from "./generate";

const UUID_V4 = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("generate", () => {
  it("generatePassword produces printable characters of the requested length", () => {
    const p = generatePassword(24);
    expect(p).toHaveLength(24);
    expect(p).toMatch(/^[!-~]+$/);
  });

  it("generateApiKey applies the prefix and appends lowercase hex", () => {
    expect(generateApiKey(8)).toMatch(/^[0-9a-f]{8}$/);
    expect(generateApiKey(8, "yily_")).toMatch(/^yily_[0-9a-f]{8}$/);
  });

  it("generateHex produces 2 lowercase hex chars per byte", () => {
    const h = generateHex(16);
    expect(h).toHaveLength(32);
    expect(h).toMatch(/^[0-9a-f]+$/);
  });

  it("generateBase64 produces valid padded base64 of the right byte length", () => {
    const b = generateBase64(16);
    expect(b).toMatch(/^[A-Za-z0-9+/]+={0,2}$/);
    const decoded = Uint8Array.from(atob(b), (c) => c.charCodeAt(0));
    expect(decoded).toHaveLength(16);
  });

  it("generateUrlSafe uses only the URL-safe alphabet", () => {
    const u = generateUrlSafe(40);
    expect(u).toHaveLength(40);
    expect(u).toMatch(/^[A-Za-z0-9_-]+$/);
  });

  it("generateUuid returns an RFC 4122 v4 uuid", () => {
    expect(generateUuid()).toMatch(UUID_V4);
  });

  it("generateUuid falls back when crypto.randomUUID is unavailable", () => {
    const real = globalThis.crypto;
    vi.stubGlobal("crypto", {
      getRandomValues: real.getRandomValues.bind(real),
      randomUUID: undefined,
    });
    expect(generateUuid()).toMatch(UUID_V4);
  });

  it("uses the injected random bytes deterministically", () => {
    vi.stubGlobal("crypto", {
      getRandomValues: (arr: Uint8Array) => {
        arr.fill(0);
        return arr;
      },
      randomUUID: undefined,
    });
    expect(generateHex(4)).toBe("00000000");
  });
});
