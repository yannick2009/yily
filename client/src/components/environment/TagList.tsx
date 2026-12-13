// Displays a variable's tags on a single row, truncating to `max` items.
// Any overflow collapses into a "+N" chip. When `onAdd` is provided, an inline
// "add tag" button is rendered at the end of the same flex flow, so it stays
// with the tags and never wraps to a separate line.
import { For, Show } from "solid-js";
import { t } from "../../lib/i18n";
import { Chip, Icon } from "../ui";

export function TagList(props: {
  tags: { id: string; name: string }[];
  max: number;
  onAdd?: () => void;
}) {
  const visible = () => props.tags.slice(0, props.max);
  const hidden = () => props.tags.slice(props.max);
  const hasTags = () => props.tags.length > 0;
  return (
    <div
      class={`flex min-w-0 flex-nowrap items-center gap-1 overflow-hidden${
        hasTags() ? "" : " justify-center"
      }`}
    >
      <For each={visible()}>
        {(tag) => (
          <Chip variant="brand" class="shrink-0 max-w-32 truncate" title={tag.name}>
            {tag.name}
          </Chip>
        )}
      </For>
      <Show when={hidden().length > 0}>
        <Chip
          variant="neutral"
          class="shrink-0"
          title={hidden()
            .map((t) => t.name)
            .join(", ")}
        >
          +{hidden().length}
        </Chip>
      </Show>
      <Show when={props.onAdd}>
        <button
          type="button"
          onClick={props.onAdd}
          class="inline-flex shrink-0 items-center justify-center rounded-md border border-dashed border-line p-1 text-ink-faint transition-colors hover:border-brand hover:text-brand"
          aria-label={t("variable.editTags")}
          title={t("variable.editTags")}
        >
          <Icon name="plus" size={13} />
        </button>
      </Show>
    </div>
  );
}
