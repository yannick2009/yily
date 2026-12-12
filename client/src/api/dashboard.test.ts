import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

const { request } = vi.hoisted(() => ({ request: vi.fn() }));
vi.mock("./client", () => ({ request }));

import { get } from "./dashboard";

beforeEach(() => {
  vi.clearAllMocks();
});

describe("dashboard API", () => {
  it("get calls GET /dashboard", async () => {
    const dashboard = { stats: {}, recent_activity: [], projects: [] };
    request.mockResolvedValue(dashboard);
    await expect(get()).resolves.toEqual(dashboard);
    expect(request).toHaveBeenCalledWith("GET", "/dashboard");
  });
});
