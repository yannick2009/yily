import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

const { request, requestRaw } = vi.hoisted(() => ({ request: vi.fn(), requestRaw: vi.fn() }));
vi.mock("./client", () => ({ request, requestRaw }));

import {
  clone,
  create,
  exportFile,
  get,
  importFile,
  list,
  remove,
  rename,
  setDescription,
} from "./environments";

beforeEach(() => {
  vi.clearAllMocks();
});

describe("environments API", () => {
  it("list calls GET /projects/:id/environments", async () => {
    request.mockResolvedValue([{ id: "e1" }]);
    await expect(list("p1")).resolves.toEqual([{ id: "e1" }]);
    expect(request).toHaveBeenCalledWith("GET", "/projects/p1/environments");
  });

  it("create calls POST with name and description", async () => {
    await create("p1", { name: "prod", description: "Production" });
    expect(request).toHaveBeenCalledWith("POST", "/projects/p1/environments", {
      body: JSON.stringify({ name: "prod", description: "Production" }),
    });
  });

  it("clone calls POST /environments/:id/clone", async () => {
    await clone("e1", { name: "copy", copy_tags: true });
    expect(request).toHaveBeenCalledWith("POST", "/environments/e1/clone", {
      body: JSON.stringify({ name: "copy", copy_tags: true }),
    });
  });

  it("get calls GET /environments/:id", async () => {
    await get("e1");
    expect(request).toHaveBeenCalledWith("GET", "/environments/e1");
  });

  it("rename calls PATCH /environments/:id/name", async () => {
    await rename("e1", "New");
    expect(request).toHaveBeenCalledWith("PATCH", "/environments/e1/name", {
      body: JSON.stringify({ name: "New" }),
    });
  });

  it("setDescription calls PATCH /environments/:id/description", async () => {
    await setDescription("e1", "desc");
    expect(request).toHaveBeenCalledWith("PATCH", "/environments/e1/description", {
      body: JSON.stringify({ description: "desc" }),
    });
  });

  it("remove calls DELETE /environments/:id", async () => {
    await remove("e1");
    expect(request).toHaveBeenCalledWith("DELETE", "/environments/e1");
  });

  it("importFile posts a multipart FormData", async () => {
    const file = new File(["x"], "secrets.env");
    await importFile("e1", file);
    expect(request).toHaveBeenCalledWith(
      "POST",
      "/environments/e1/imports",
      expect.objectContaining({ body: expect.any(FormData) }),
    );
    const body = (request.mock.calls[0][2] as { body: FormData }).body;
    expect(body.get("file")).toBe(file);
  });

  it("exportFile requests raw and returns the blob and filename", async () => {
    const blob = new Blob(["k=v"]);
    const res = new Response(blob, {
      headers: { "Content-Disposition": 'attachment; filename="export_prod.env"' },
    });
    res.blob = vi.fn().mockResolvedValue(blob);
    requestRaw.mockResolvedValue(res);

    const out = await exportFile("e1", "env");
    expect(requestRaw).toHaveBeenCalledWith("/environments/e1/export?format=env");
    expect(out.filename).toBe("export_prod.env");
    expect(out.blob).toBe(blob);
  });

  it("exportFile falls back to a generic filename", async () => {
    const blob = new Blob(["k=v"]);
    const res = new Response(blob, { headers: {} });
    res.blob = vi.fn().mockResolvedValue(blob);
    requestRaw.mockResolvedValue(res);

    const out = await exportFile("e1", "json");
    expect(out.filename).toBe("export.json");
  });
});
