import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

// theme.ts reads localStorage and touches <html> at import time, so load a
// fresh module instance per test after priming localStorage.
async function loadTheme() {
  vi.resetModules();
  return await import("./theme");
}

beforeEach(() => {
  localStorage.clear();
});

afterEach(() => {
  vi.resetModules();
  vi.restoreAllMocks();
});

describe("theme", () => {
  it("defaults to system when nothing is stored", async () => {
    const { theme } = await loadTheme();
    expect(theme()).toBe("system");
    expect(document.documentElement.getAttribute("data-theme")).toBe("system");
  });

  it("reads a valid stored theme", async () => {
    localStorage.setItem("yily-theme", "dark");
    const { theme } = await loadTheme();
    expect(theme()).toBe("dark");
  });

  it("falls back to system for invalid stored values", async () => {
    localStorage.setItem("yily-theme", "bogus");
    const { theme } = await loadTheme();
    expect(theme()).toBe("system");
  });

  it("applyTheme persists and updates <html data-theme>", async () => {
    const { theme, applyTheme } = await loadTheme();
    applyTheme("light");
    expect(theme()).toBe("light");
    expect(document.documentElement.getAttribute("data-theme")).toBe("light");
    expect(localStorage.getItem("yily-theme")).toBe("light");
  });

  it("cycleTheme advances system → light → dark → system", async () => {
    const { theme, applyTheme, cycleTheme } = await loadTheme();
    applyTheme("system");
    cycleTheme();
    expect(theme()).toBe("light");
    cycleTheme();
    expect(theme()).toBe("dark");
    cycleTheme();
    expect(theme()).toBe("system");
  });

  it("applyTheme swallows localStorage failures", async () => {
    const { theme, applyTheme } = await loadTheme();
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("denied");
    });
    expect(() => applyTheme("dark")).not.toThrow();
    expect(theme()).toBe("dark");
    expect(document.documentElement.getAttribute("data-theme")).toBe("dark");
  });
});
