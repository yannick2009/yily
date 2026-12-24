// Main layout: sidebar navigation + content area rendering the route children.
// On small screens the sidebar collapses into a drawer opened from a hamburger.
import { createEffect, createMemo, createSignal, onCleanup, Show } from "solid-js";
import { A, useNavigate, type RouteSectionProps } from "@solidjs/router";
import { t } from "../lib/i18n";
import { formatVersion, isDevVersion } from "../lib/version";
import { cycleTheme, theme } from "../lib/theme";
import { UpdateDialog } from "../components/shared";
import { Icon, type IconName } from "../components/ui/Icon";
import { currentUser, logout, openUpdateDialog, serverVersion, updateInfo } from "../store";

// Sidebar content shared by the desktop sidebar and the mobile drawer.
function SidebarContent(props: { onNavigate?: () => void }) {
  const navigate = useNavigate();

  // Avatar initials from the user's name ("Jane Doe" → "JD").
  const initials = createMemo(() =>
    (currentUser()?.name ?? "")
      .split(" ")
      .map((part) => part[0] ?? "")
      .join("")
      .toUpperCase(),
  );

  // Sign out, then return to the login page even if the server call failed.
  const signOut = async () => {
    await logout();
    navigate("/login", { replace: true });
  };

  return (
    <>
      <div class="flex h-30 items-center justify-center px-5">
        <img src="/logo.svg" alt="Yily" class="h-14 w-auto" />
      </div>

      <nav class="flex-1 space-y-1 px-2 py-3">
        <p class="px-3 pb-2 text-xs font-medium uppercase tracking-wide text-ink-faint">
          {t("nav.workspace")}
        </p>
        <A
          href="/"
          end
          onClick={props.onNavigate}
          class="flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium"
          inactiveClass="text-ink-muted hover:bg-surface-2 hover:text-ink"
          activeClass="bg-brand text-on-brand"
        >
          <Icon name="squares-2x2" size={15} />
          {t("dashboard.title")}
        </A>
        <A
          href="/projects"
          onClick={props.onNavigate}
          class="flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium"
          inactiveClass="text-ink-muted hover:bg-surface-2 hover:text-ink"
          activeClass="bg-brand text-on-brand"
        >
          <Icon name="folder" size={15} />
          {t("nav.projects")}
        </A>
        <A
          href="/tokens"
          onClick={props.onNavigate}
          class="flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium"
          inactiveClass="text-ink-muted hover:bg-surface-2 hover:text-ink"
          activeClass="bg-brand text-on-brand"
        >
          <Icon name="key" size={15} />
          {t("nav.tokens")}
        </A>
        <A
          href="/audit"
          onClick={props.onNavigate}
          class="flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium"
          inactiveClass="text-ink-muted hover:bg-surface-2 hover:text-ink"
          activeClass="bg-brand text-on-brand"
        >
          <Icon name="clock" size={15} />
          {t("audit.title")}
        </A>
      </nav>

      <Show when={updateInfo()?.update_available && !isDevVersion(serverVersion()?.version ?? "")}>
        <div class="px-2 pb-2">
          <button
            type="button"
            onClick={openUpdateDialog}
            class="flex w-full items-center gap-2.5 rounded-lg border border-brand/40 bg-brand-subtle px-3 py-2 text-left transition-colors hover:border-brand"
          >
            <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-md bg-brand text-on-brand">
              <Icon name="download" size={14} />
            </span>
            <span class="min-w-0 flex-1 text-xs font-medium leading-4 text-brand">
              {t("about.updateAvailable", {
                version: formatVersion(updateInfo()!.latest_version),
              })}
            </span>
            <Icon name="chevron-right" size={13} class="shrink-0 text-brand" />
          </button>
        </div>
      </Show>

      <div class="border-t border-line p-2">
        <div class="space-y-1">
          <A
            href="/settings"
            onClick={props.onNavigate}
            class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium"
            inactiveClass="text-ink-muted hover:bg-surface-2 hover:text-ink"
            activeClass="bg-brand text-on-brand"
          >
            <Icon name="settings" size={15} />
            {t("nav.settings")}
          </A>
          <button
            type="button"
            onClick={cycleTheme}
            class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium text-ink-muted hover:bg-surface-2 hover:text-ink"
            title={`${t("nav.theme")}: ${t(`theme.${theme()}`)}`}
          >
            <Icon name={themeIcon()} size={15} />
            <span class="flex-1 text-left">{t("nav.theme")}</span>
            <span class="text-xs text-ink-faint">{t(`theme.${theme()}`)}</span>
          </button>
        </div>
      </div>

      <div class="border-t border-line p-2">
        <div class="flex items-center gap-1">
          <A
            href="/profile"
            onClick={props.onNavigate}
            class="flex min-w-0 flex-1 items-center gap-2.5 rounded-lg px-2 py-1.5 hover:bg-surface-2"
          >
            <span
              class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-brand text-xs font-semibold text-on-brand"
              aria-hidden="true"
            >
              {initials()}
            </span>
            <div class="min-w-0 flex-1">
              <p class="truncate text-sm font-medium text-ink">{currentUser()?.name}</p>
              <p class="truncate text-xs text-ink-muted">{currentUser()?.email}</p>
            </div>
          </A>
          <button
            type="button"
            onClick={() => void signOut()}
            class="rounded-md p-1.5 text-ink-muted hover:bg-surface-2 hover:text-ink"
            title={t("nav.signOut")}
            aria-label={t("nav.signOut")}
          >
            <Icon name="logout" size={15} />
          </button>
        </div>
      </div>
    </>
  );
}

export function AppShell(props: RouteSectionProps) {
  const [sidebarOpen, setSidebarOpen] = createSignal(false);
  const closeSidebar = () => setSidebarOpen(false);

  // Close the drawer with Escape while it is open.
  createEffect(() => {
    if (!sidebarOpen()) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setSidebarOpen(false);
    };
    document.addEventListener("keydown", onKey);
    onCleanup(() => document.removeEventListener("keydown", onKey));
  });

  return (
    <div class="flex h-screen bg-bg text-ink">
      <aside class="hidden w-60 shrink-0 flex-col border-r border-line bg-surface lg:flex">
        <SidebarContent />
      </aside>

      <Show when={sidebarOpen()}>
        <div class="fixed inset-0 z-50 lg:hidden">
          <div class="absolute inset-0 bg-black/40" onClick={closeSidebar} aria-hidden="true" />
          <aside class="absolute inset-y-0 left-0 flex w-60 flex-col border-r border-line bg-surface shadow-xl">
            <SidebarContent onNavigate={closeSidebar} />
          </aside>
        </div>
      </Show>

      <main class="flex-1 overflow-y-auto">
        <div class="flex items-center gap-3 border-b border-line px-4 py-3 lg:hidden">
          <button
            type="button"
            onClick={() => setSidebarOpen(true)}
            class="rounded-md p-1.5 text-ink-muted hover:bg-surface-2 hover:text-ink"
            aria-label={t("nav.menu")}
          >
            <Icon name="menu" size={20} />
          </button>
          <img src="/logo.svg" alt="Yily" class="h-6 w-auto" />
        </div>
        <div class="mx-auto w-full max-w-5xl px-6 py-8">{props.children}</div>
      </main>

      <UpdateDialog />
    </div>
  );
}

// Theme icon: sun for light, moon for dark, desktop for system.
const themeIcon = (): IconName =>
  theme() === "light" ? "sun" : theme() === "dark" ? "moon" : "computer-desktop";
