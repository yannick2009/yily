// Formatting helpers for server version strings and deployment kinds.
import type { DeploymentKind } from "../types";

// formatVersion prefixes release versions with "v" but leaves dev builds and
// already-prefixed values untouched.
export function formatVersion(version: string): string {
  const value = version.trim();
  if (!value) return "";
  if (value.startsWith("v") || value.endsWith("-dev")) return value;
  return `v${value}`;
}

// isDevVersion reports whether the version is a development build.
export function isDevVersion(version: string): boolean {
  return version.trim().endsWith("-dev");
}

// deploymentKind narrows the deployment string returned by GET /version,
// falling back to "binary" for unknown or missing values.
export function deploymentKind(value: string | undefined): DeploymentKind {
  switch (value) {
    case "docker":
    case "binary":
      return value;
    default:
      return "binary";
  }
}
