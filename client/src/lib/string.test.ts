import { describe, expect, it } from "vite-plus/test";
import { truncateMiddle } from "./string";

describe("truncateMiddle", () => {
  it("returns short values unchanged", () => {
    expect(truncateMiddle("short")).toBe("short");
  });

  it("returns values at the boundary unchanged", () => {
    // head=16 + tail=6 + 1 = 23 characters fit without truncation.
    expect(truncateMiddle("a".repeat(23))).toBe("a".repeat(23));
  });

  it("truncates just past the boundary", () => {
    const out = truncateMiddle("a".repeat(24));
    expect(out).toBe("a".repeat(16) + "…" + "a".repeat(6));
  });

  it("keeps the head and tail with custom lengths", () => {
    expect(truncateMiddle("abcdefghijklmnopqrstuvwxyz", 5, 3)).toBe("abcde…xyz");
  });
});
