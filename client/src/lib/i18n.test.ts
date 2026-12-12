import { beforeEach, describe, expect, it } from "vite-plus/test";
import { LANGUAGES, applyLang, lang, plural, t, translationKeys } from "./i18n";

beforeEach(() => {
  localStorage.clear();
  applyLang("en");
});

describe("t", () => {
  it("returns the translation for the current language", () => {
    expect(t("common.cancel")).toBe("Cancel");
    applyLang("fr");
    const french = t("common.cancel");
    expect(french).not.toBe("Cancel");
    expect(french).not.toBe("common.cancel");
  });

  it("interpolates {param} placeholders", () => {
    const out = t("common.deleteAria", { name: "Prod" });
    expect(out).toContain("Prod");
    expect(out).not.toContain("{name}");
  });

  it("falls back to the key when no language defines it", () => {
    expect(t("no.such.key")).toBe("no.such.key");
  });
});

describe("plural", () => {
  it("uses one/other in English", () => {
    applyLang("en");
    expect(plural("projects.environments", 1)).toBe("1 environment");
    expect(plural("projects.environments", 5)).toBe("5 environments");
  });

  it("uses one/few/many in Russian", () => {
    applyLang("ru");
    expect(plural("projects.environments", 1)).toBe("1 окружение");
    expect(plural("projects.environments", 2)).toBe("2 окружения");
    expect(plural("projects.environments", 5)).toBe("5 окружений");
  });

  it("applies Russian edge-case plural rules", () => {
    applyLang("ru");
    expect(plural("projects.environments", 11)).toBe("11 окружений"); // 11-19 → many
    expect(plural("projects.environments", 21)).toBe("21 окружение"); // x1 → one
    expect(plural("projects.environments", 22)).toBe("22 окружения"); // x2 → few
    expect(plural("projects.environments", 25)).toBe("25 окружений"); // x5 → many
  });
});

describe("applyLang", () => {
  it("updates the signal, <html lang> and localStorage", () => {
    applyLang("de");
    expect(lang()).toBe("de");
    expect(document.documentElement.lang).toBe("de");
    expect(localStorage.getItem("yily-lang")).toBe("de");
  });
});

describe("translationKeys completeness", () => {
  it("every language exposes the same key set as English", () => {
    const english = new Set(translationKeys("en"));
    for (const { code } of LANGUAGES) {
      const keys = new Set(translationKeys(code));
      for (const key of english) {
        expect(keys.has(key), `${code} is missing "${key}"`).toBe(true);
      }
    }
  });
});

// Every stable error code emitted by the server (cross-checked against
// server/internal/handler/errors.go) must have an `errors.<CODE>` translation
// in every language.
const SERVER_ERROR_CODES = [
  "INTERNAL_ERROR",
  "BAD_REQUEST",
  "INVALID_ID",
  "VALIDATION_FAILED",
  "INVALID_REQUEST_BODY",
  "FILE_PARSE_FAILED",
  "FILE_OPEN_FAILED",
  "FILE_READ_FAILED",
  "AUTH_INVALID_CREDENTIALS",
  "AUTH_UNAUTHORIZED",
  "AUTH_SESSION_EXPIRED",
  "AUTH_SESSION_REVOKED",
  "AUTH_WEAK_PASSWORD",
  "AUTH_PASSWORD_TOO_LONG",
  "AUTH_PASSWORD_NOT_COMPLEX",
  "AUTH_USER_ALREADY_EXISTS",
  "AUTH_USER_NOT_FOUND",
  "AUTH_INVALID_SETUP_TOKEN",
  "AUTH_ALREADY_INITIALIZED",
  "SETUP_TOKEN_NOT_CONFIGURED",
  "AUTH_INVALID_RECOVERY_CODE",
  "AUTH_RECOVERY_UNAVAILABLE",
  "AUTH_INVALID_EMAIL",
  "AUTH_CURRENT_PASSWORD_REQUIRED",
  "AUTH_INVALID_CURRENT_PASSWORD",
  "AUTH_TOTP_REQUIRED",
  "AUTH_INVALID_TOTP_CODE",
  "AUTH_TOTP_ALREADY_ENABLED",
  "AUTH_TOTP_NOT_ENABLED",
  "AUTH_TOTP_LOCKED",
  "TOKEN_REQUIRED",
  "TOKEN_EXPIRED",
  "TOKEN_REVOKED",
  "TOKEN_NOT_FOUND",
  "TOKEN_INVALID_NAME",
  "TOKEN_INVALID_EXPIRATION",
  "TOKEN_INVALID_SCOPE",
  "TOKEN_WRITE_FORBIDDEN",
  "PROJECT_NOT_FOUND",
  "ENVIRONMENT_NOT_FOUND",
  "ENVIRONMENT_DESCRIPTION_TOO_LONG",
  "ENVIRONMENT_DESCRIPTION_INVALID_CHARS",
  "VARIABLE_NOT_FOUND",
  "VARIABLE_VERSION_NOT_FOUND",
  "VARIABLE_VERSION_INVALID",
  "VARIABLE_SELECTION_DUPLICATE",
  "VARIABLE_NAME_ALREADY_EXISTS",
  "NAME_TOO_LONG",
  "NAME_INVALID_CHARS",
  "NAME_REQUIRED",
  "TAG_NOT_FOUND",
  "TAG_NAME_ALREADY_EXISTS",
  "TAG_NOT_IN_PROJECT",
  "FILE_UNSUPPORTED_TYPE",
  "FILE_INVALID_JSON",
  "FILE_INVALID_YAML",
  "FILE_INVALID_ENV_FORMAT",
  "FILE_DUPLICATE_VARIABLE",
];

describe("error code translations", () => {
  it("every server error code has a translation in every language", () => {
    for (const code of SERVER_ERROR_CODES) {
      for (const { code: language } of LANGUAGES) {
        expect(
          translationKeys(language).includes(`errors.${code}`),
          `${language} is missing "errors.${code}"`,
        ).toBe(true);
      }
    }
  });
});
