// Centered spinner placeholder for first-load states. `compact` is for use
// inside cards/sections where a taller placeholder would stretch the layout.
import { t } from "../../lib/i18n";
import { Spinner } from "../ui";

export function Loading(props: { label?: string; compact?: boolean }) {
  return (
    <div
      role="status"
      class={[
        "flex items-center justify-center gap-2.5 text-sm text-ink-muted",
        props.compact ? "py-4" : "py-10",
      ].join(" ")}
    >
      <Spinner size={props.compact ? 15 : 18} />
      {props.label ?? t("common.loading")}
    </div>
  );
}
