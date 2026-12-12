import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

const { request } = vi.hoisted(() => ({ request: vi.fn() }));
vi.mock("./client", () => ({ request }));

import { create, list, revoke, rotate } from "./tokens";

beforeEach(() => {
  vi.clearAllMocks();
});

describe("tokens API", () => {
  it("list calls GET /tokens", async () => {
    request.mockResolvedValue([{ id: "t1" }]);
    await expect(list()).resolves.toEqual([{ id: "t1" }]);
    expect(request).toHaveBeenCalledWith("GET", "/tokens");
  });

  it("create calls POST /tokens with the full input", async () => {
    await create({ name: "CI", scope: "write", expires_in_days: 30 });
    expect(request).toHaveBeenCalledWith("POST", "/tokens", {
      body: JSON.stringify({ name: "CI", scope: "write", expires_in_days: 30 }),
    });
  });

  it("rotate calls POST /tokens/:id/rotate", async () => {
    await rotate("t1", { expires_in_days: null });
    expect(request).toHaveBeenCalledWith("POST", "/tokens/t1/rotate", {
      body: JSON.stringify({ expires_in_days: null }),
    });
  });

  it("revoke calls DELETE /tokens/:id", async () => {
    await revoke("t1");
    expect(request).toHaveBeenCalledWith("DELETE", "/tokens/t1");
  });
});
