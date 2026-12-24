// Copies a resource's id to the clipboard, briefly swapping the icon for a check.
// The button stops click propagation so it never triggers a parent row/card navigation.
import { createSignal, onCleanup } from "solid-js";
import { copyToClipboard } from "../../lib/clipboard";
import { toast } from "../../lib/toast";
import { t } from "../../lib/i18n";
import { Icon } from "../ui";

export function CopyIdButton(props: { id: string; name: string; size?: number; class?: string }) {
  const [copied, setCopied] = createSignal(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  onCleanup(() => clearTimeout(timer));

  const onClick = async (e: MouseEvent) => {
    e.stopPropagation();
    e.preventDefault();
    if (!(await copyToClipboard(props.id))) {
      toast.error(t("toast.copyFailed"));
      return;
    }
    setCopied(true);
    clearTimeout(timer);
    timer = setTimeout(() => setCopied(false), 1500);
  };

  return (
    <button
      type="button"
      onClick={onClick}
      class={`rounded-md p-1.5 ${props.class ?? ""}`}
      aria-label={t("common.copyIdAria", { name: props.name })}
      title={t("common.copyId")}
    >
      <Icon name={copied() ? "check" : "hashtag"} size={props.size ?? 15} />
    </button>
  );
}
