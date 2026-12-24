// Confirm variable deletion by typing the localized word ("Delete", "Supprimer", …).
import { createEffect, createSignal, Show } from "solid-js";
import { variables } from "../../api";
import { t } from "../../lib/i18n";
import { errorMessage } from "../../lib/errors";
import { toast } from "../../lib/toast";
import { Button } from "../ui";
import { ConfirmWordField, Dialog } from "../shared";

export function DeleteVariableDialog(props: {
  target: { id: string; name: string } | null;
  onClose: () => void;
  onDeleted: () => unknown;
}) {
  const [busy, setBusy] = createSignal(false);
  const [error, setError] = createSignal<string | null>(null);
  const [confirmText, setConfirmText] = createSignal("");

  // The word to type is the localized "Delete" label ("Supprimer", "Eliminar", …).
  const confirmWord = () => t("common.delete");
  const confirmed = () => confirmText().trim().toLowerCase() === confirmWord().toLowerCase();

  createEffect(() => {
    if (props.target) {
      setError(null);
      setConfirmText("");
    }
  });

  const confirm = async () => {
    const d = props.target;
    if (!d || !confirmed()) return;
    setBusy(true);
    setError(null);
    try {
      await variables.remove(d.id);
      toast.success(t("toast.variableDeleted"));
      await props.onDeleted();
      props.onClose();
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
      title={t("env.deleteVariable")}
      footer={
        <>
          <Button variant="secondary" icon="x" onClick={props.onClose}>
            {t("common.cancel")}
          </Button>
          <Button
            variant="danger"
            icon="trash"
            onClick={confirm}
            loading={busy()}
            disabled={!confirmed()}
          >
            {t("common.delete")}
          </Button>
        </>
      }
    >
      <p class="text-sm text-ink-muted">
        {t("env.deleteVariableConfirm", { name: props.target?.name ?? "" })}
      </p>
      <ConfirmWordField
        word={confirmWord()}
        value={confirmText()}
        onInput={(v) => setConfirmText(v)}
      />
      <Show when={error()}>
        <p class="mt-3 text-sm text-danger">{error()}</p>
      </Show>
    </Dialog>
  );
}
