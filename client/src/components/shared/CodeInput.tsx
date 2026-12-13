// Six-cell OTP-style input for verification codes. Digits auto-advance between
// cells, backspace steps back, arrow keys move focus, and pasting a full code
// fills every cell at once.
import { For, onMount } from "solid-js";

export function CodeInput(props: {
  value: string;
  onChange: (value: string) => void;
  length?: number;
  autoFocus?: boolean;
}) {
  const length = props.length ?? 6;
  let inputs: HTMLInputElement[] = [];

  onMount(() => {
    if (props.autoFocus) inputs[0]?.focus();
  });

  const digit = (i: number) => props.value[i] ?? "";

  const setDigit = (i: number, ch: string) => {
    const chars = props.value.split("");
    while (chars.length < length) chars.push("");
    chars[i] = ch;
    props.onChange(chars.join("").slice(0, length));
  };

  const handleInput = (i: number, raw: string) => {
    const ch = raw.replace(/\D/g, "").slice(-1);
    if (!ch) return;
    setDigit(i, ch);
    if (i < length - 1) inputs[i + 1]?.focus();
  };

  const handleKeyDown = (i: number, e: KeyboardEvent) => {
    if (e.key === "Backspace") {
      e.preventDefault();
      if (props.value[i]) setDigit(i, "");
      else if (i > 0) {
        setDigit(i - 1, "");
        inputs[i - 1]?.focus();
      }
    } else if (e.key === "ArrowLeft" && i > 0) {
      e.preventDefault();
      inputs[i - 1]?.focus();
    } else if (e.key === "ArrowRight" && i < length - 1) {
      e.preventDefault();
      inputs[i + 1]?.focus();
    }
  };

  const handlePaste = (e: ClipboardEvent) => {
    e.preventDefault();
    const digits = (e.clipboardData?.getData("text") ?? "").replace(/\D/g, "").slice(0, length);
    if (!digits) return;
    props.onChange(digits);
    inputs[Math.min(digits.length, length - 1)]?.focus();
  };

  return (
    <div class="flex items-center justify-center gap-2">
      <For each={Array.from({ length }, (_, i) => i)}>
        {(i) => (
          <input
            ref={(el) => (inputs[i] = el)}
            type="text"
            inputMode="numeric"
            pattern="[0-9]*"
            maxlength={1}
            value={digit(i)}
            onInput={(e) => handleInput(i, e.currentTarget.value)}
            onKeyDown={(e) => handleKeyDown(i, e)}
            onPaste={handlePaste}
            onFocus={(e) => e.currentTarget.select()}
            aria-label={`${i + 1}`}
            class="code-cell"
          />
        )}
      </For>
    </div>
  );
}
