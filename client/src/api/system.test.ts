import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

const { request } = vi.hoisted(() => ({ request: vi.fn() }));
vi.mock("./client", () => ({ request }));

import { getUpdate, getVersion } from "./system";

beforeEach(() => {
  vi.clearAllMocks();
});

describe("system API", () => {
  it("getVersion calls GET /version", async () => {
    request.mockResolvedValue({ version: "1.0.0" });
    await expect(getVersion()).resolves.toEqual({ version: "1.0.0" });
    expect(request).toHaveBeenCalledWith("GET", "/version");
  });

  it("getUpdate calls GET /version/update", async () => {
    request.mockResolvedValue({ latest_version: "1.1.0" });
    await expect(getUpdate()).resolves.toEqual({ latest_version: "1.1.0" });
    expect(request).toHaveBeenCalledWith("GET", "/version/update");
  });
});
