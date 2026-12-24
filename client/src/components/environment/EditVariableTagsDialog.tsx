// Edit the tags attached to a variable: toggle a selection from the project's
// tags, then save. Used from both the variable page and the variables table.
import { createEffect, createSignal, For, Show } from "solid-js";
import { variables } from "../../api";
import { t } from "../../lib/i18n";
import { errorMessage } from "../../lib/errors";
import { toast } from "../../lib/toast";
import { Button } from "../ui";
import { Dialog } from "../shared";
import type { Tag, Variable } from "../../types";

export function EditVariableTagsDialog(props: {
  target: Variable | null;
  projectTags: Tag[];
  onClose: () => void;
  onSaved: () => unknown;
}) {
  const [selectedTagIds, setSelectedTagIds] = createSignal<string[]>([]);
  const [busy, setBusy] = createSignal(false);
  const [error, setError] = createSignal<string | null>(null);

  createEffect(() => {
    if (props.target) {
      setSelectedTagIds((props.target.tags ?? []).map((tag) => tag.id));
      setError(null);
    }
  });

  const toggleTag = (id: string) =>
    setSelectedTagIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));

  const save = async () => {
    const d = props.target;
    if (!d) return;
    setBusy(true);
    setError(null);
    try {
      await variables.setTags(d.id, selectedTagIds());
      toast.success(t("toast.tagsSaved"));
      props.onClose();
      await props.onSaved();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      open={!!props.target}
      onClose={props.onClose}
      title={t("variable.editTags")}
      footer={
        <>
          <Button variant="secondary" icon="x" onClick={props.onClose}>
            {t("common.cancel")}
          </Button>
          <Button icon="check" onClick={save} loading={busy()}>
            {t("common.save")}
          </Button>
        </>
      }
    >
      <Show
        when={props.projectTags.length > 0}
        fallback={<p class="text-sm text-ink-muted">{t("project.noTags")}</p>}
      >
        <ul class="space-y-2">
          <For each={props.projectTags}>
            {(tag) => {
              const checked = () => selectedTagIds().includes(tag.id);
              return (
                <li>
                  <label class="flex cursor-pointer items-center gap-2 text-sm text-ink">
                    <input
                      type="checkbox"
                      checked={checked()}
                      onChange={() => toggleTag(tag.id)}
                      class="h-4 w-4 rounded border-line accent-brand"
                    />
                    {tag.name}
                  </label>
                </li>
              );
            }}
          </For>
        </ul>
      </Show>
      <Show when={error()}>
        <p class="mt-3 text-sm text-danger">{error()}</p>
      </Show>
    </Dialog>
  );
}
