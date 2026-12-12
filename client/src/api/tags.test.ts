import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

const { request } = vi.hoisted(() => ({ request: vi.fn() }));
vi.mock("./client", () => ({ request }));

import { create, list, remove } from "./tags";

beforeEach(() => {
  vi.clearAllMocks();
});

describe("tags API", () => {
  it("list calls GET /projects/:id/tags", async () => {
    request.mockResolvedValue([{ id: "t1" }]);
    await expect(list("p1")).resolves.toEqual([{ id: "t1" }]);
    expect(request).toHaveBeenCalledWith("GET", "/projects/p1/tags");
  });

  it("create calls POST with names and normalizes the result", async () => {
    request.mockResolvedValue({ created: [{ id: "t1" }], skipped: ["t2"] });
    await expect(create("p1", ["t1", "t2"])).resolves.toEqual({
      created: [{ id: "t1" }],
      skipped: ["t2"],
    });
    expect(request).toHaveBeenCalledWith("POST", "/projects/p1/tags", {
      body: JSON.stringify({ names: ["t1", "t2"] }),
    });
  });

  it("create falls back to empty arrays when the envelope has no data", async () => {
    request.mockResolvedValue(undefined);
    await expect(create("p1", ["t1"])).resolves.toEqual({ created: [], skipped: [] });
  });

  it("remove calls DELETE /projects/:id/tags/:tagId", async () => {
    await remove("p1", "t1");
    expect(request).toHaveBeenCalledWith("DELETE", "/projects/p1/tags/t1");
  });
});
