import api from "./api";
import {eventBus} from "./eventBus";
import type {NoteContentResponseModel} from "./types";

export async function saveNote(previousTitle: string | null, title: string, content: string) {
  const saved = previousTitle === null
    ? await api<NoteContentResponseModel>("/api/notes", { body: { title, content } })
    : await api<NoteContentResponseModel>(`/api/notes/${encodeURIComponent(previousTitle)}`, {
        method: "PATCH", body: { newTitle: title, newContent: content },
      });
  if (previousTitle !== saved.title) eventBus.emit("note-list-changed");
  return saved;
}

export async function removeNote(title: string): Promise<void> {
  await api<void>(`/api/notes/${encodeURIComponent(title)}`, { method: "DELETE" });
  eventBus.emit("note-list-changed");
}
