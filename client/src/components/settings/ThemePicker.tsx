// Theme picker: three mutually exclusive options (system / light / dark).
// Reads and writes the shared theme signal from lib/theme.
import { For } from "solid-js";
import { t } from "../../lib/i18n";
import { applyTheme, theme, type Theme } from "../../lib/theme";
import { Icon, type IconName } from "../ui";

type Option = { value: Theme; icon: IconName; label: string };

const OPTIONS: Option[] = [
  { value: "system", icon: "computer-desktop", label: "theme.system" },
  { value: "light", icon: "sun", label: "theme.light" },
  { value: "dark", icon: "moon", label: "theme.dark" },
];

export function ThemePicker() {
  return (
    <div class="grid grid-cols-3 gap-2" role="radiogroup" aria-label={t("nav.theme")}>
      <For each={OPTIONS}>
        {(opt) => {
          const active = () => theme() === opt.value;
          return (
            <button
              type="button"
              role="radio"
              aria-checked={active()}
              onClick={() => applyTheme(opt.value)}
              class={[
                "flex flex-col items-center gap-1.5 rounded-lg border p-3 text-sm font-medium transition-colors",
                active()
                  ? "border-brand bg-brand-subtle text-brand"
                  : "border-line text-ink-muted hover:border-ink-faint hover:text-ink",
              ].join(" ")}
            >
              <Icon name={opt.icon} size={18} />
              <span>{t(opt.label)}</span>
            </button>
          );
        }}
      </For>
    </div>
  );
}
