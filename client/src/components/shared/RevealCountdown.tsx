// Countdown pill shown next to a revealed secret until it re-hides. Turns a
// soft red once only a few seconds remain.
import { Icon } from "../ui";

const DANGER_THRESHOLD_SECONDS = 5;

export function RevealCountdown(props: { seconds: number }) {
  return (
    <span
      class={[
        "inline-flex shrink-0 items-center gap-1 rounded-full px-2 py-0.5 font-mono text-xs tabular-nums",
        props.seconds <= DANGER_THRESHOLD_SECONDS
          ? "bg-danger-subtle text-danger"
          : "bg-surface-2 text-ink-muted",
      ].join(" ")}
      title={`${props.seconds}s`}
    >
      <Icon name="clock" size={12} />
      {props.seconds}s
    </span>
  );
}
