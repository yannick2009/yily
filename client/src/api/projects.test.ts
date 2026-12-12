import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

const { request } = vi.hoisted(() => ({ request: vi.fn() }));
vi.mock("./client", () => ({ request }));

import { clear, create, get, list, remove, rename } from "./projects";

beforeEach(() => {
  vi.clearAllMocks();
});

describe("projects API", () => {
  it("list calls GET /projects", async () => {
    request.mockResolvedValue([{ id: "p1" }]);
    await expect(list()).resolves.toEqual([{ id: "p1" }]);
    expect(request).toHaveBeenCalledWith("GET", "/projects");
  });

  it("list falls back to [] when the envelope has no data", async () => {
    request.mockResolvedValue(undefined);
    await expect(list()).resolves.toEqual([]);
  });

  it("create calls POST /projects with the name", async () => {
    request.mockResolvedValue({ id: "p1" });
    await create({ name: "Demo" });
    expect(request).toHaveBeenCalledWith("POST", "/projects", {
      body: JSON.stringify({ name: "Demo" }),
    });
  });

  it("get calls GET /projects/:id", async () => {
    await get("p1");
    expect(request).toHaveBeenCalledWith("GET", "/projects/p1");
  });

  it("rename calls PATCH /projects/:id", async () => {
    await rename("p1", "New");
    expect(request).toHaveBeenCalledWith("PATCH", "/projects/p1", {
      body: JSON.stringify({ name: "New" }),
    });
  });

  it("remove calls DELETE /projects/:id", async () => {
    await remove("p1");
    expect(request).toHaveBeenCalledWith("DELETE", "/projects/p1");
  });

  it("clear calls DELETE /projects", async () => {
    await clear();
    expect(request).toHaveBeenCalledWith("DELETE", "/projects");
  });
});
