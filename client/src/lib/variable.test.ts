import { describe, expect, it } from "vite-plus/test";
import { normalizeVariableName } from "./variable";

describe("normalizeVariableName", () => {
  it("trims, uppercases and collapses whitespace runs", () => {
    expect(normalizeVariableName(" my var ")).toBe("MY_VAR");
    expect(normalizeVariableName("a   b\tc")).toBe("A_B_C");
    expect(normalizeVariableName("  leading and trailing  ")).toBe("LEADING_AND_TRAILING");
  });

  it("preserves hyphens", () => {
    expect(normalizeVariableName("my-var")).toBe("MY-VAR");
    expect(normalizeVariableName("foo-bar-baz")).toBe("FOO-BAR-BAZ");
  });

  it("preserves underscores", () => {
    expect(normalizeVariableName("my_var")).toBe("MY_VAR");
  });

  it("uppercases", () => {
    expect(normalizeVariableName("hello")).toBe("HELLO");
  });
});
