import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

const { request, requestRaw } = vi.hoisted(() => ({ request: vi.fn(), requestRaw: vi.fn() }));
vi.mock("./client", () => ({ request, requestRaw }));

import { exportCSV, list } from "./audit";

beforeEach(() => {
  vi.clearAllMocks();
});

describe("audit API", () => {
  it("list calls GET /audit with no query by default", async () => {
    request.mockResolvedValue({ events: [], total: 0 });
    await expect(list()).resolves.toEqual({ events: [], total: 0 });
    expect(request).toHaveBeenCalledWith("GET", "/audit");
  });

  it("list encodes the query parameters", async () => {
    request.mockResolvedValue({ events: [], total: 0 });
    await list({ search: "foo", actorType: "token", action: "created", limit: 20, offset: 5 });
    expect(request).toHaveBeenCalledWith(
      "GET",
      "/audit?search=foo&actor_type=token&action=created&limit=20&offset=5",
    );
  });

  it("list normalizes missing fields", async () => {
    request.mockResolvedValue({});
    await expect(list()).resolves.toEqual({ events: [], total: 0 });
  });

  it("exportCSV requests raw and returns blob + filename", async () => {
    const blob = new Blob(["csv"]);
    const res = new Response(blob, {
      headers: { "Content-Disposition": 'attachment; filename="audit-log.csv"' },
    });
    res.blob = vi.fn().mockResolvedValue(blob);
    requestRaw.mockResolvedValue(res);

    const out = await exportCSV({ action: "created" });
    expect(requestRaw).toHaveBeenCalledWith("/audit/export?action=created");
    expect(out.filename).toBe("audit-log.csv");
    expect(out.blob).toBe(blob);
  });
});
