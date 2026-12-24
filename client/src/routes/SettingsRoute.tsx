// Settings: language picker, about section, and the danger zone (delete everything).
import { createResource, createSignal, For, Show } from "solid-js";
import { projects } from "../api";
import { Button, Icon, Input } from "../components/ui";
import { Dialog } from "../components/shared";
import { ThemePicker } from "../components/settings/ThemePicker";
import { LANGUAGES, applyLang, lang, t, type LangCode } from "../lib/i18n";
import { errorMessage } from "../lib/errors";
import { toast } from "../lib/toast";
import { formatVersion, isDevVersion } from "../lib/version";
import { openUpdateDialog, serverVersion, updateInfo } from "../store";

export function SettingsRoute() {
  const [clearAllOpen, setClearAllOpen] = createSignal(false);
  const [confirmText, setConfirmText] = createSignal("");
  const [busy, setBusy] = createSignal(false);
  const [error, setError] = createSignal<string | null>(null);
  const [projectsRes, { refetch }] = createResource(() => projects.list());

  // Local builds use the server's dev version; releases use the VERSION value.
  const versionLabel = () => formatVersion(serverVersion()?.version ?? "") || "…";

  // Whether there are any projects to delete; used to disable the "Delete All" button.
  const hasProjects = () => (projectsRes() ?? []).length > 0;

  // Word the user must type to confirm a full wipe (localized).
  const confirmWord = () => t("projects.deleteAllConfirmWord");

  // Close the dialog and reset the typed confirmation.
  const closeClearAll = () => {
    setClearAllOpen(false);
    setConfirmText("");
    setError(null);
  };

  // Clear all projects and their variables, after confirmation.
  const clearAll = async () => {
    if (confirmText().trim() !== confirmWord()) return;
    setBusy(true);
    setError(null);
    try {
      await projects.clear();
      toast.success(t("toast.allDeleted"));
      closeClearAll();
      await refetch();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div class="mx-auto max-w-xl space-y-6">
      <h1 class="text-lg font-semibold text-ink">{t("settings.title")}</h1>

      <section class="rounded-xl border border-line bg-surface p-4">
        <h2 class="text-sm font-semibold text-ink">{t("settings.language")}</h2>
        <select
          class="input mt-3"
          value={lang()}
          onChange={(e) => applyLang((e.currentTarget as HTMLSelectElement).value as LangCode)}
        >
          <For each={LANGUAGES}>{(l) => <option value={l.code}>{l.native}</option>}</For>
        </select>
      </section>

      <section class="rounded-xl border border-line bg-surface p-4">
        <h2 class="text-sm font-semibold text-ink">{t("nav.theme")}</h2>
        <div class="mt-3">
          <ThemePicker />
        </div>
      </section>

      <section class="rounded-xl border border-line bg-surface p-4">
        <h2 class="text-sm font-semibold text-ink">{t("settings.about")}</h2>

        <div class="mt-4 flex flex-col items-center text-center">
          <img src="/logo.svg" alt="Yily" class="h-16 w-auto" />
          <p class="mt-2 text-sm text-ink-muted">{t("about.tagline")}</p>
          <p class="mt-1 flex items-center gap-1.5 text-xs text-ink-faint">
            <span>
              {versionLabel()} · {t("about.licenseValue")}
            </span>
            <span aria-hidden="true">·</span>
            <button
              type="button"
              onClick={openUpdateDialog}
              class="inline-flex items-center gap-1 text-brand hover:underline"
            >
              <Icon name="refresh" size={12} />
              {t("update.howTo")}
            </button>
          </p>

          <Show
            when={updateInfo()?.update_available && !isDevVersion(serverVersion()?.version ?? "")}
          >
            <button
              type="button"
              onClick={openUpdateDialog}
              class="group mt-2 inline-flex items-center gap-1 rounded-md border border-brand/40 bg-brand-subtle px-2 py-0.5 text-xs font-medium text-brand transition-colors hover:border-brand"
            >
              <span class="h-1.5 w-1.5 rounded-full bg-brand" aria-hidden="true" />
              {t("about.updateAvailable", { version: formatVersion(updateInfo()!.latest_version) })}
              <Icon
                name="chevron-right"
                size={12}
                class="transition-transform group-hover:translate-x-0.5"
              />
            </button>
          </Show>

          <div class="mt-4 flex items-center gap-1">
            <a
              href="https://github.com/yannick2009/yily"
              target="_blank"
              rel="noreferrer"
              class="rounded-md p-2 text-ink-muted hover:bg-surface-2 hover:text-ink"
              title="GitHub"
              aria-label="GitHub"
            >
              <Icon name="github" size={18} />
            </a>
            <a
              href="https://yily.dev"
              target="_blank"
              rel="noreferrer"
              class="rounded-md p-2 text-ink-muted hover:bg-surface-2 hover:text-ink"
              title={t("common.website")}
              aria-label={t("common.website")}
            >
              <Icon name="globe-alt" size={18} />
            </a>
          </div>

          <a
            href="https://github.com/yannick2009/yily/issues/new"
            target="_blank"
            rel="noreferrer"
            class="mt-3 inline-flex items-center gap-1.5 text-sm text-ink-muted transition-colors hover:text-brand"
          >
            <Icon name="x-circle" size={15} />
            {t("about.reportBug")}
          </a>
        </div>
      </section>

      <section class="rounded-xl border border-line bg-surface p-4">
        <h2 class="text-sm font-semibold text-danger">{t("settings.dangerZone")}</h2>
        <p class="mt-1 text-xs text-ink-muted">{t("settings.dangerZoneHint")}</p>
        <div class="mt-3">
          <button
            type="button"
            disabled={!hasProjects()}
            onClick={() => {
              setConfirmText("");
              setClearAllOpen(true);
            }}
            class="inline-flex h-9 select-none items-center justify-center gap-1.5 whitespace-nowrap rounded-lg border border-line px-3.5 text-sm font-medium text-ink-muted transition-colors hover:border-danger-subtle hover:bg-danger-subtle hover:text-danger disabled:pointer-events-none disabled:opacity-60"
          >
            <Icon name="trash" size={15} />
            {t("projects.deleteAll")}
          </button>
        </div>
      </section>

      <Dialog
        open={clearAllOpen()}
        onClose={closeClearAll}
        title={t("projects.deleteAllTitle")}
        footer={
          <>
            <Button variant="secondary" icon="x" onClick={closeClearAll}>
              {t("common.cancel")}
            </Button>
            <Button
              icon="trash"
              variant="danger"
              onClick={clearAll}
              loading={busy()}
              disabled={confirmText().trim() !== confirmWord()}
            >
              {t("projects.deleteAll")}
            </Button>
          </>
        }
      >
        <p class="text-sm text-ink-muted">{t("projects.deleteAllConfirm")}</p>
        <div class="mt-4 space-y-1.5">
          <span class="block text-sm font-medium text-ink">
            {t("common.confirmTypeWord", { word: confirmWord() })}
          </span>
          <code class="inline-block rounded-md bg-danger-subtle px-2 py-1 font-mono text-sm text-danger">
            {confirmWord()}
          </code>
          <Input
            value={confirmText()}
            onInput={(e) => setConfirmText(e.currentTarget.value)}
            autocomplete="off"
            autocapitalize="none"
          />
        </div>
        <Show when={error()}>
          <p class="mt-3 text-sm text-danger">{error()}</p>
        </Show>
      </Dialog>
    </div>
  );
}
