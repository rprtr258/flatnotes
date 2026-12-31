import {shallowRef} from "vue";
import api from "./api.js";

export type Issue = {line: number, column: number, message: string};
type ConfigState = {
  settings: {
    ui: {theme: "auto" | "dark" | "light", home: string},
    editor: {lineNumbers: boolean},
  },
  fallback: "" | "previous" | "defaults",
};

export const configuration = shallowRef<ConfigState>();
let request = 0;
export async function refreshConfig() {
  const id = ++request;
  try {
    const next = await api<ConfigState>("/api/config");
    if (request === id) configuration.value = next;
  } catch {
    // Keep the last known settings if the server is temporarily unreachable.
  }
}

export const configDraft = [
  "# WildPaper settings",
  "",
  "[Configuration reference](/note/.meta/docs/CONFIG) · [Active settings](/note/.meta/CONFIG.resolved)",
  "",
  "```yaml config",
  "ui:",
  "  theme: auto",
  "```",
  "",
].join("\n");
