import { createRoot } from "solid-js";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { createRevealController } from "./reveal";

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

function make(seconds = 3) {
  let dispose!: () => void;
  const controller = createRoot((d) => {
    dispose = d;
    return createRevealController(seconds);
  });
  return { ...controller, dispose };
}

describe("createRevealController", () => {
  it("reveals an id and counts down each second", () => {
    const c = make();
    c.show("a");
    expect(c.isRevealed("a")).toBe(true);
    expect(c.countdownFor("a")).toBe(3);

    vi.advanceTimersByTime(1000);
    expect(c.countdownFor("a")).toBe(2);
    vi.advanceTimersByTime(1000);
    expect(c.countdownFor("a")).toBe(1);
  });

  it("auto-hides after the countdown elapses", () => {
    const c = make();
    c.show("a");
    vi.advanceTimersByTime(3000);
    expect(c.isRevealed("a")).toBe(false);
    expect(c.countdownFor("a")).toBe(0);
  });

  it("manual hide clears the countdown and timer", () => {
    const c = make();
    c.show("a");
    c.hide("a");
    expect(c.isRevealed("a")).toBe(false);
    expect(c.countdownFor("a")).toBe(0);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("tracks multiple ids independently", () => {
    const c = make();
    c.show("a");
    vi.advanceTimersByTime(1000);
    c.show("b");
    expect(c.countdownFor("a")).toBe(2);
    expect(c.countdownFor("b")).toBe(3);
    vi.advanceTimersByTime(2000);
    expect(c.isRevealed("a")).toBe(false);
    expect(c.isRevealed("b")).toBe(true);
  });

  it("cleanup clears all timers", () => {
    const c = make();
    c.show("a");
    c.show("b");
    expect(vi.getTimerCount()).toBe(2);
    c.dispose();
    expect(vi.getTimerCount()).toBe(0);
  });
});
