import { beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { ApiError } from "../api/client";

const { t } = vi.hoisted(() => ({
  t: vi.fn((key: string) => {
    if (key === "errors.AUTH_INVALID_CREDENTIALS") return "Invalid email or password.";
    if (key === "errors.INTERNAL_ERROR") return "Something went wrong.";
    return key;
  }),
}));

vi.mock("./i18n", () => ({ t }));

import { errorMessage } from "./errors";

beforeEach(() => {
  vi.clearAllMocks();
});

describe("errorMessage", () => {
  it("translates a known error code", () => {
    const err = new ApiError(401, "server message", "AUTH_INVALID_CREDENTIALS");
    expect(errorMessage(err)).toBe("Invalid email or password.");
  });

  it("falls back to the server message for an unknown code", () => {
    const err = new ApiError(400, "server message", "UNKNOWN_CODE");
    expect(errorMessage(err)).toBe("server message");
  });

  it("returns the message for a code-less ApiError", () => {
    expect(errorMessage(new ApiError(500, "boom"))).toBe("boom");
  });

  it("returns the message for a plain Error", () => {
    expect(errorMessage(new Error("boom"))).toBe("boom");
  });

  it("returns a generic message for unknown values", () => {
    expect(errorMessage("nope")).toBe("Something went wrong.");
    expect(t).toHaveBeenCalledWith("errors.INTERNAL_ERROR");
  });
});
