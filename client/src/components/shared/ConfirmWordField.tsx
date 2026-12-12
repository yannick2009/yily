// Type-to-confirm input shared by destructive delete dialogs. It shows the word
// to type (localized "Delete"/"Supprimer"/…) and the input; the parent owns the
// value and decides when the confirmation is valid.
import { t } from "../../lib/i18n";
import { Input } from "../ui";

export function ConfirmWordField(props: {
  word: string;
  value: string;
  onInput: (value: string) => void;
}) {
  return (
    <div class="mt-4 space-y-1.5">
      <span class="block text-sm font-medium text-ink">
        {t("common.confirmTypeWord", { word: props.word })}
      </span>
      <code class="inline-block rounded-md bg-danger-subtle px-2 py-1 font-mono text-sm text-danger">
        {props.word}
      </code>
      <Input
        value={props.value}
        onInput={(e) => props.onInput(e.currentTarget.value)}
        autocomplete="off"
        autocapitalize="none"
      />
    </div>
  );
}
