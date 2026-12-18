import { describe, expect, it } from "vite-plus/test";
import { deploymentKind, formatVersion, isDevVersion } from "./version";

describe("formatVersion", () => {
  it("prefixes release versions with v", () => {
    expect(formatVersion("1.0.0")).toBe("v1.0.0");
    expect(formatVersion("1.0.0-rc.1")).toBe("v1.0.0-rc.1");
  });

  it("leaves already-prefixed versions untouched", () => {
    expect(formatVersion("v1.0.0")).toBe("v1.0.0");
  });

  it("leaves dev builds without the v prefix", () => {
    expect(formatVersion("0.1.3-dev")).toBe("0.1.3-dev");
  });

  it("trims whitespace and handles empty values", () => {
    expect(formatVersion(" 1.2.3 ")).toBe("v1.2.3");
    expect(formatVersion("")).toBe("");
  });
});

describe("isDevVersion", () => {
  it("detects dev builds", () => {
    expect(isDevVersion("0.1.3-dev")).toBe(true);
    expect(isDevVersion("1.0.0-rc.1")).toBe(false);
  });
});

describe("deploymentKind", () => {
  it("accepts known deployment kinds", () => {
    expect(deploymentKind("docker")).toBe("docker");
    expect(deploymentKind("binary")).toBe("binary");
  });

  it("falls back to binary for unknown values", () => {
    expect(deploymentKind(undefined)).toBe("binary");
    expect(deploymentKind("unknown")).toBe("binary");
  });
});
