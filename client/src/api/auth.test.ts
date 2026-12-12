import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

const { request, requestRaw, setCSRFToken } = vi.hoisted(() => ({
  request: vi.fn(),
  requestRaw: vi.fn(),
  setCSRFToken: vi.fn(),
}));
const { downloadBlob } = vi.hoisted(() => ({ downloadBlob: vi.fn() }));

vi.mock("./client", () => ({ request, requestRaw, setCSRFToken }));
vi.mock("../lib/download", () => ({ downloadBlob }));

import * as auth from "./auth";

beforeEach(() => {
  vi.clearAllMocks();
});

describe("auth API", () => {
  it("status calls GET /auth/status", async () => {
    request.mockResolvedValue({ initialized: false });
    await expect(auth.status()).resolves.toEqual({ initialized: false });
    expect(request).toHaveBeenCalledWith("GET", "/auth/status");
  });

  it("login stores the CSRF token and returns the user", async () => {
    request.mockResolvedValue({ csrf_token: "tok", user: { id: "u1", email: "a@b.c" } });
    await expect(auth.login({ email: "a@b.c", password: "pw" })).resolves.toEqual({
      id: "u1",
      email: "a@b.c",
    });
    expect(request).toHaveBeenCalledWith("POST", "/auth/login", {
      body: JSON.stringify({ email: "a@b.c", password: "pw" }),
    });
    expect(setCSRFToken).toHaveBeenCalledWith("tok");
  });

  it("loginWithTOTP calls the TOTP endpoint", async () => {
    request.mockResolvedValue({ csrf_token: "tok", user: { id: "u1" } });
    await auth.loginWithTOTP({ email: "a@b.c", code: "123456" });
    expect(request).toHaveBeenCalledWith("POST", "/auth/login/totp", {
      body: JSON.stringify({ email: "a@b.c", code: "123456" }),
    });
  });

  it("setup posts JSON and downloads the recovery code", async () => {
    const res = {
      blob: vi.fn().mockResolvedValue(new Blob(["code"])),
      headers: { get: vi.fn().mockReturnValue(null) },
    };
    requestRaw.mockResolvedValue(res);

    await auth.setup({
      name: "Admin",
      email: "a@b.c",
      password: "pw",
      confirm: "pw",
      setup_token: "tok",
    });
    expect(requestRaw).toHaveBeenCalledWith("/auth/setup", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        name: "Admin",
        email: "a@b.c",
        password: "pw",
        confirm: "pw",
        setup_token: "tok",
      }),
    });
    expect(downloadBlob).toHaveBeenCalled();
  });

  it("recover posts JSON and downloads a fresh recovery code", async () => {
    const res = {
      blob: vi.fn().mockResolvedValue(new Blob(["code"])),
      headers: { get: vi.fn().mockReturnValue(null) },
    };
    requestRaw.mockResolvedValue(res);

    await auth.recover({ recovery_code: "rc", password: "pw", confirm: "pw" });
    expect(requestRaw).toHaveBeenCalledWith("/auth/recover", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ recovery_code: "rc", password: "pw", confirm: "pw" }),
    });
    expect(downloadBlob).toHaveBeenCalled();
  });

  it("totpSetup calls POST /auth/totp/setup", async () => {
    await auth.totpSetup();
    expect(request).toHaveBeenCalledWith("POST", "/auth/totp/setup");
  });

  it("totpConfirm calls POST /auth/totp/confirm", async () => {
    await auth.totpConfirm("123456");
    expect(request).toHaveBeenCalledWith("POST", "/auth/totp/confirm", {
      body: JSON.stringify({ code: "123456" }),
    });
  });

  it("totpDisable calls POST /auth/totp/disable", async () => {
    await auth.totpDisable("pw");
    expect(request).toHaveBeenCalledWith("POST", "/auth/totp/disable", {
      body: JSON.stringify({ password: "pw" }),
    });
  });

  it("fetchCSRFToken stores the returned token", async () => {
    request.mockResolvedValue({ csrf_token: "tok" });
    await auth.fetchCSRFToken();
    expect(request).toHaveBeenCalledWith("GET", "/auth/csrf");
    expect(setCSRFToken).toHaveBeenCalledWith("tok");
  });

  it("logout calls POST /auth/logout", async () => {
    await auth.logout();
    expect(request).toHaveBeenCalledWith("POST", "/auth/logout");
  });

  it("me calls GET /auth/me", async () => {
    request.mockResolvedValue({ id: "u1" });
    await auth.me();
    expect(request).toHaveBeenCalledWith("GET", "/auth/me");
  });

  it("updateProfile calls PATCH /auth/me", async () => {
    await auth.updateProfile({ name: "New" });
    expect(request).toHaveBeenCalledWith("PATCH", "/auth/me", {
      body: JSON.stringify({ name: "New" }),
    });
  });

  it("changePassword calls PATCH /auth/me/password", async () => {
    await auth.changePassword({ current_password: "a", new_password: "b", confirm: "b" });
    expect(request).toHaveBeenCalledWith("PATCH", "/auth/me/password", {
      body: JSON.stringify({ current_password: "a", new_password: "b", confirm: "b" }),
    });
  });
});
