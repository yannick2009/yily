// App-wide auth state backed by the real API.
//
// Data (projects, variables, …) is no longer stored here — each route fetches
// what it needs through the API layer and keeps it in a createResource. This
// store holds boot/auth state and cached server metadata shared across the app.

import { createSignal } from "solid-js";
import { auth, system } from "../api";
import { clearCSRFToken } from "../api/client";
import type { UpdateInfo, User, VersionInfo } from "../types";

// The signed-in Super Admin, or null when there is no active session.
export const [currentUser, setCurrentUser] = createSignal<User | null>(null);

// Whether the instance has an account yet. null means "not determined yet".
export const [initialized, setInitialized] = createSignal<boolean | null>(null);

// Version of the server, fetched once after authentication.
export const [serverVersion, setServerVersion] = createSignal<VersionInfo | null>(null);

// Latest release information, loaded once after authentication.
export const [updateInfo, setUpdateInfo] = createSignal<UpdateInfo | null>(null);

// Whether the "how to update" dialog is open. It can be opened from the
// sidebar indicator or from Settings > About.
export const [updateDialogOpen, setUpdateDialogOpen] = createSignal(false);

// openUpdateDialog shows the update instructions modal.
export function openUpdateDialog(): void {
  setUpdateDialogOpen(true);
}

// closeUpdateDialog hides the update instructions modal.
export function closeUpdateDialog(): void {
  setUpdateDialogOpen(false);
}

async function loadVersion(): Promise<void> {
  try {
    setServerVersion(await system.getVersion());
  } catch {
    setServerVersion(null);
  }
}

async function loadUpdate(): Promise<void> {
  try {
    setUpdateInfo(await system.getUpdate());
  } catch {
    setUpdateInfo(null);
  }
}

// boot determines the auth state once at startup: whether the instance is
// initialized and, if so, whether the current session is valid. Version and
// update information are fetched only once the session is known to be valid.
export async function boot(): Promise<void> {
  try {
    const status = await auth.status();
    setInitialized(status.initialized);

    if (!status.initialized) {
      setCurrentUser(null);
      return;
    }

    try {
      setCurrentUser(await auth.me());
      await auth.fetchCSRFToken();
    } catch {
      setCurrentUser(null);
      return;
    }

    void loadUpdate();
    await loadVersion();
  } catch {
    setInitialized(false);
    setCurrentUser(null);
  }
}

// setup creates the initial Super Admin account. It does not sign the new
// admin in — the setup endpoint returns no session cookie, so the user must
// log in afterwards. We only mark the instance as initialized.
export async function setup(
  name: string,
  email: string,
  password: string,
  confirm: string,
  setupToken: string,
): Promise<void> {
  await auth.setup({ name, email, password, confirm, setup_token: setupToken });
  setCurrentUser(null);
  setInitialized(true);
}

// acceptLogin stores the authenticated user and loads server metadata shared
// by the authenticated routes.
async function acceptLogin(user: User): Promise<void> {
  setCurrentUser(user);
  setInitialized(true);
  void loadUpdate();
  await loadVersion();
}

// login signs the Super Admin in with a password and, when TOTP is enabled, a
// code from the authenticator app.
export async function login(email: string, password: string, totpCode?: string): Promise<void> {
  const user = await auth.login({
    email,
    password,
    ...(totpCode ? { totp_code: totpCode } : {}),
  });
  await acceptLogin(user);
}

// loginWithTOTP signs the Super Admin in with an authenticator code alone.
export async function loginWithTOTP(email: string, code: string): Promise<void> {
  const user = await auth.loginWithTOTP({ email, code });
  await acceptLogin(user);
}

// setTOTPEnabled keeps the cached user in sync after enabling or disabling TOTP.
export function setTOTPEnabled(enabled: boolean): void {
  const user = currentUser();
  if (user) setCurrentUser({ ...user, totp_enabled: enabled });
}

// logout revokes the server session and clears the local user state. The
// local state is cleared even when the server call fails (e.g. the session
// already expired), so the UI always signs out and the router guard redirects.
export async function logout(): Promise<void> {
  try {
    await auth.logout();
  } catch {
    // Session is already gone (or the network failed); clear local state anyway.
  }
  setCurrentUser(null);
  setServerVersion(null);
  setUpdateInfo(null);
  setUpdateDialogOpen(false);
  clearCSRFToken();
}
