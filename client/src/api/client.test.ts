import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { ApiError, clearCSRFToken, request, requestRaw, setCSRFToken } from "./client";

const fetchMock = vi.fn();

beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  fetchMock.mockReset();
  clearCSRFToken();
});

afterEach(() => {
  vi.unstubAllGlobals();
});

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("request", () => {
  it("sends the method, path, credentials and no-store cache", async () => {
    fetchMock.mockResolvedValue(jsonResponse({ status: 200, message: "ok", data: null }));
    await request("GET", "/projects");
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/projects",
      expect.objectContaining({ method: "GET", credentials: "include", cache: "no-store" }),
    );
  });

  it("unwraps the data field on success", async () => {
    fetchMock.mockResolvedValue(jsonResponse({ status: 200, message: "ok", data: { id: "1" } }));
    await expect(request("GET", "/projects")).resolves.toEqual({ id: "1" });
  });

  it("adds a JSON content-type only when a body is present", async () => {
    fetchMock.mockResolvedValue(jsonResponse({ status: 200, data: null }));

    await request("POST", "/projects", { body: JSON.stringify({ name: "x" }) });
    const withBody = fetchMock.mock.calls[0][1] as RequestInit;
    expect((withBody.headers as Record<string, string>)["Content-Type"]).toBe("application/json");

    fetchMock.mockClear();
    await request("GET", "/projects");
    const withoutBody = fetchMock.mock.calls[0][1] as RequestInit;
    expect((withoutBody.headers as Record<string, string>)["Content-Type"]).toBeUndefined();
  });

  it("adds the CSRF header only on state-changing requests", async () => {
    setCSRFToken("tok");
    fetchMock.mockResolvedValue(jsonResponse({ status: 200, data: null }));

    await request("POST", "/projects", { body: "{}" });
    const post = fetchMock.mock.calls[0][1] as RequestInit;
    expect((post.headers as Record<string, string>)["X-CSRF-Token"]).toBe("tok");

    fetchMock.mockClear();
    await request("GET", "/projects");
    const get = fetchMock.mock.calls[0][1] as RequestInit;
    expect((get.headers as Record<string, string>)["X-CSRF-Token"]).toBeUndefined();
  });

  it("throws an ApiError with status, code and message on failure", async () => {
    fetchMock.mockResolvedValue(
      jsonResponse({ status: 404, code: "PROJECT_NOT_FOUND", message: "Project not found" }, 404),
    );
    const err = (await request("GET", "/projects/1").catch((e) => e)) as ApiError;
    expect(err).toBeInstanceOf(ApiError);
    expect(err.status).toBe(404);
    expect(err.code).toBe("PROJECT_NOT_FOUND");
    expect(err.message).toBe("Project not found");
  });

  it("falls back to a generic message for a non-JSON error body", async () => {
    fetchMock.mockResolvedValue(new Response("gateway error", { status: 502 }));
    const err = (await request("GET", "/x").catch((e) => e)) as ApiError;
    expect(err).toBeInstanceOf(ApiError);
    expect(err.status).toBe(502);
    expect(err.code).toBeUndefined();
    expect(err.message).toBe("Request failed (502)");
  });
});

describe("requestRaw", () => {
  it("returns the raw response on success", async () => {
    fetchMock.mockResolvedValue(jsonResponse({ status: 200, data: null }));
    const res = await requestRaw("/environments/1/export?format=json");
    expect(res).toBeInstanceOf(Response);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/environments/1/export?format=json",
      expect.objectContaining({ credentials: "include" }),
    );
  });

  it("throws an ApiError on failure", async () => {
    fetchMock.mockResolvedValue(jsonResponse({ status: 404, code: "X", message: "nope" }, 404));
    await expect(requestRaw("/x")).rejects.toBeInstanceOf(ApiError);
  });
});
