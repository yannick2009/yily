import { describe, expect, it } from "vite-plus/test";
import { isStrongPassword } from "./password";

describe("isStrongPassword", () => {
  it("accepts a password with upper, lower, digit and special", () => {
    expect(isStrongPassword("Abcdef1!")).toBe(true);
  });

  it("requires an uppercase letter", () => {
    expect(isStrongPassword("abcdef1!")).toBe(false);
  });

  it("requires a lowercase letter", () => {
    expect(isStrongPassword("ABCDEF1!")).toBe(false);
  });

  it("requires a digit", () => {
    expect(isStrongPassword("Abcdefgh!")).toBe(false);
  });

  it("requires a special (non-alphanumeric) character", () => {
    expect(isStrongPassword("Abcdefg1")).toBe(false);
  });
});
