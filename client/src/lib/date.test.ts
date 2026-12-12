import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

const { t, locale } = vi.hoisted(() => ({
  t: vi.fn((key: string) => key),
  locale: vi.fn(() => "xx-YY"),
}));

vi.mock("./i18n", () => ({ t, locale }));

import { formatDate, timeAgo } from "./date";

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe("formatDate", () => {
  it("formats with the i18n locale, not the system locale", () => {
    const spy = vi.spyOn(Date.prototype, "toLocaleDateString");
    formatDate("2026-12-12T00:00:00Z");
    expect(locale).toHaveBeenCalled();
    expect(spy).toHaveBeenCalledWith("xx-YY", { month: "short", day: "numeric", year: "numeric" });
  });
});

describe("timeAgo", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-12-12T12:00:00Z"));
  });

  it("returns just-now for under a minute", () => {
    expect(timeAgo("2026-12-12T11:59:30Z")).toBe("time.justNow");
    expect(t).toHaveBeenCalledWith("time.justNow");
  });

  it("returns minutes for under an hour", () => {
    expect(timeAgo("2026-12-12T11:55:00Z")).toBe("time.minutesAgo");
    expect(t).toHaveBeenCalledWith("time.minutesAgo", { n: 5 });
  });

  it("returns hours for under a day", () => {
    expect(timeAgo("2026-12-12T10:00:00Z")).toBe("time.hoursAgo");
    expect(t).toHaveBeenCalledWith("time.hoursAgo", { n: 2 });
  });

  it("returns days for under 30 days", () => {
    expect(timeAgo("2026-12-10T12:00:00Z")).toBe("time.daysAgo");
    expect(t).toHaveBeenCalledWith("time.daysAgo", { n: 2 });
  });

  it("falls back to a date for 30 days or older", () => {
    const spy = vi.spyOn(Date.prototype, "toLocaleDateString");
    timeAgo("2026-11-02T12:00:00Z");
    expect(spy).toHaveBeenCalled();
  });
});
