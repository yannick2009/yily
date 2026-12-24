// Toast notifications: a minimal reactive queue for ephemeral, non-blocking
// feedback. The queue is rendered by components/shared/Toaster.tsx, which is
// mounted once at the app root. Call toast.success()/error()/info() anywhere.
import { createSignal } from "solid-js";

export type ToastVariant = "success" | "error" | "info";

export interface ToastItem {
  id: number;
  variant: ToastVariant;
  message: string;
}

// Success/info toasts clear quickly; errors stay a little longer to be read.
const DURATIONS: Record<ToastVariant, number> = {
  success: 3000,
  info: 3000,
  error: 5000,
};

// Reactive list of active toasts (newest last). Used by <Toaster />.
const [toasts, setToasts] = createSignal<ToastItem[]>([]);
export const activeToasts = toasts;

let nextId = 0;

export function dismissToast(id: number): void {
  setToasts((list) => list.filter((item) => item.id !== id));
}

function push(variant: ToastVariant, message: string): void {
  const id = nextId++;
  setToasts((list) => [...list, { id, variant, message }]);
  setTimeout(() => dismissToast(id), DURATIONS[variant]);
}

// Public API: toast.success("…"), toast.error("…"), toast.info("…").
export const toast = {
  success: (message: string) => push("success", message),
  error: (message: string) => push("error", message),
  info: (message: string) => push("info", message),
};
