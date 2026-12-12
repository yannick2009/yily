import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

const { request } = vi.hoisted(() => ({ request: vi.fn() }));
vi.mock("./client", () => ({ request }));

import {
  addVersion,
  clearValue,
  create,
  get,
  getCurrentVersion,
  getValue,
  list,
  listVersions,
  remove,
  rename,
  setTags,
  setVersionActive,
} from "./variables";

beforeEach(() => {
  vi.clearAllMocks();
});

describe("variables API", () => {
  it("list calls GET with no query when no options", async () => {
    request.mockResolvedValue([]);
    await list("e1");
    expect(request).toHaveBeenCalledWith("GET", "/environments/e1/variables");
  });

  it("list encodes filters and sort as query params", async () => {
    request.mockResolvedValue([]);
    await list("e1", { tagIds: ["t1", "t2"], search: " API ", sort: "created_at", order: "desc" });
    expect(request).toHaveBeenCalledWith(
      "GET",
      "/environments/e1/variables?tag_ids=t1%2Ct2&search=API&sort=created_at&order=desc",
    );
  });

  it("create calls POST with name and value", async () => {
    await create("e1", { name: "API_KEY", value: "secret" });
    expect(request).toHaveBeenCalledWith("POST", "/environments/e1/variables", {
      body: JSON.stringify({ name: "API_KEY", value: "secret" }),
    });
  });

  it("get calls GET /variables/:id", async () => {
    await get("v1");
    expect(request).toHaveBeenCalledWith("GET", "/variables/v1");
  });

  it("getValue unwraps the value field", async () => {
    request.mockResolvedValue({ value: "secret" });
    await expect(getValue("v1")).resolves.toBe("secret");
    expect(request).toHaveBeenCalledWith("GET", "/variables/v1/value");
  });

  it("rename calls PATCH /variables/:id", async () => {
    await rename("v1", "NEW");
    expect(request).toHaveBeenCalledWith("PATCH", "/variables/v1", {
      body: JSON.stringify({ name: "NEW" }),
    });
  });

  it("remove calls DELETE /variables/:id", async () => {
    await remove("v1");
    expect(request).toHaveBeenCalledWith("DELETE", "/variables/v1");
  });

  it("setTags calls PUT with tag_ids", async () => {
    await setTags("v1", ["t1", "t2"]);
    expect(request).toHaveBeenCalledWith("PUT", "/variables/v1/tags", {
      body: JSON.stringify({ tag_ids: ["t1", "t2"] }),
    });
  });

  it("addVersion calls POST /variables/:id/versions", async () => {
    await addVersion("v1", "v2");
    expect(request).toHaveBeenCalledWith("POST", "/variables/v1/versions", {
      body: JSON.stringify({ value: "v2" }),
    });
  });

  it("listVersions calls GET /variables/:id/versions", async () => {
    request.mockResolvedValue([]);
    await listVersions("v1");
    expect(request).toHaveBeenCalledWith("GET", "/variables/v1/versions");
  });

  it("getCurrentVersion calls GET .../versions/current", async () => {
    await getCurrentVersion("v1");
    expect(request).toHaveBeenCalledWith("GET", "/variables/v1/versions/current");
  });

  it("setVersionActive calls PATCH with active", async () => {
    await setVersionActive("v1", "ver1", false);
    expect(request).toHaveBeenCalledWith("PATCH", "/variables/v1/versions/ver1", {
      body: JSON.stringify({ active: false }),
    });
  });

  it("clearValue calls DELETE /variables/:id/value", async () => {
    await clearValue("v1");
    expect(request).toHaveBeenCalledWith("DELETE", "/variables/v1/value");
  });
});
