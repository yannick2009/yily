// Toaster: renders the active toast stack in a Portal (bottom-right) with a
// per-variant icon and a dismiss button. Toasts auto-expire via lib/toast.
import { For } from "solid-js";
import { Portal } from "solid-js/web";
import { activeToasts, dismissToast, type ToastVariant } from "../../lib/toast";
import { t } from "../../lib/i18n";
import { Icon, type IconName } from "../ui";

const ICONS: Record<ToastVariant, IconName> = {
  success: "check",
  error: "x-circle",
  info: "info",
};

const TONES: Record<ToastVariant, string> = {
  success: "text-success",
  error: "text-danger",
  info: "text-brand",
};

export function Toaster() {
  return (
    <Portal>
      <div
        class="pointer-events-none fixed bottom-4 right-4 z-60 flex w-full max-w-xs flex-col gap-2"
        role="region"
        aria-label={t("toast.region")}
      >
        <For each={activeToasts()}>
          {(item) => (
            <div
              role="status"
              class="toast-item pointer-events-auto flex items-start gap-2.5 rounded-lg border border-line bg-surface p-3 shadow-lg"
            >
              <Icon
                name={ICONS[item.variant]}
                size={16}
                class={`mt-0.5 shrink-0 ${TONES[item.variant]}`}
              />
              <p class="min-w-0 flex-1 text-sm text-ink">{item.message}</p>
              <button
                type="button"
                onClick={() => dismissToast(item.id)}
                class="shrink-0 rounded-md p-0.5 text-ink-faint hover:bg-surface-2 hover:text-ink"
                aria-label={t("common.close")}
              >
                <Icon name="x" size={14} />
              </button>
            </div>
          )}
        </For>
      </div>
    </Portal>
  );
}
