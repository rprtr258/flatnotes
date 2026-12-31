import {reactive} from "vue";

type ToastVariant = "default" | "danger" | "success";

type ToastItem = {
  id: number,
  message: string,
  variant: ToastVariant,
  undo?: () => Promise<void>,
};

export const toasts = reactive<ToastItem[]>([]);

let nextId = 1;

export function toast(message: string, opts: { variant?: ToastVariant, timeout?: number, undo?: () => Promise<void> } = {}): void {
  const id = nextId++;
  toasts.push({id, message, undo:opts.undo, variant: opts.variant ?? "default"});
  const timeout = opts.timeout ?? 4000;
  if (timeout > 0) {
    setTimeout(() => removeToast(id), timeout);
  }
}

export function removeToast(id: number): void {
  const i = toasts.findIndex(t => t.id === id);
  if (i !== -1)
    toasts.splice(i, 1);
}
