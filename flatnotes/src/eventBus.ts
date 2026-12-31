import mitt from "mitt";

type NavigatePayload = { href: string; event?: Event };

type AppEvents = {
  navigate: NavigatePayload;
  "unhandled-server-error": { error: unknown };
  "update-note-title": { title: string };
  "note-list-changed": void;
  "highlight-search-input": void;
};

export const eventBus = mitt<AppEvents>();
